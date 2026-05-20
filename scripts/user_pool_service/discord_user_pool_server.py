#!/usr/bin/env python3
"""Minimal shared queue service with a built-in management page.

Compatible queue endpoints:
- GET /users/count
- GET /users/pop

Operational endpoints:
- GET /
- GET /admin
- GET /healthz
- GET /users
- GET /windows
- POST /users/import
- POST /users/return
- POST /users/replace
- POST /windows/report
- POST /windows/remove
- DELETE /users
"""

import argparse
import json
import logging
import os
import threading
import time
from datetime import datetime, timezone
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from socketserver import ThreadingMixIn
from typing import Iterable, List, Optional, Set, Tuple
from urllib.parse import parse_qs, urlparse

try:
    import fcntl
except ImportError as exc:  # pragma: no cover
    raise SystemExit("This service requires fcntl and must run on Linux.") from exc


LOGGER = logging.getLogger("discord-user-pool")
ADMIN_PAGE_PATH = Path(__file__).with_name("user_pool_admin.html")


def normalize_user(value: str) -> str:
    return value.strip()


def unique_users(values):
    # type: (Iterable[str]) -> List[str]
    seen = set()  # type: Set[str]
    items = []  # type: List[str]
    for raw in values:
        user = normalize_user(raw)
        if not user or user in seen:
            continue
        seen.add(user)
        items.append(user)
    return items


def utc_now_iso():
    # type: () -> str
    return datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")


def safe_int(value, default=0):
    # type: (object, int) -> int
    try:
        return int(value)
    except (TypeError, ValueError):
        return default


class WindowStatusStore:
    def __init__(self, stale_seconds=25):
        # type: (int) -> None
        self.stale_seconds = max(5, int(stale_seconds))
        self._items = {}
        self._lock = threading.Lock()

    def _cleanup_unlocked(self, now_ts):
        # type: (float) -> None
        stale_before = now_ts - self.stale_seconds
        stale_ids = [
            window_id
            for window_id, snapshot in self._items.items()
            if float(snapshot.get("_updated_ts", 0.0)) < stale_before
        ]
        for window_id in stale_ids:
            self._items.pop(window_id, None)

    def _public_snapshot(self, snapshot):
        # type: (dict) -> dict
        return {key: value for key, value in snapshot.items() if not key.startswith("_")}

    def _list_unlocked(self, now_ts):
        # type: (float) -> List[dict]
        self._cleanup_unlocked(now_ts)
        items = list(self._items.values())
        items.sort(
            key=lambda item: (
                0 if item.get("isRunning") else 1,
                -float(item.get("_updated_ts", 0.0)),
                item.get("windowLabel", ""),
            )
        )
        items = [self._public_snapshot(snapshot) for snapshot in items]
        return items

    def list_windows(self):
        # type: () -> Tuple[List[dict], int]
        now_ts = time.time()
        with self._lock:
            windows = self._list_unlocked(now_ts)
        running = len([item for item in windows if item.get("isRunning")])
        return windows, running

    def report(self, payload):
        # type: (dict) -> Tuple[dict, int, int]
        if not isinstance(payload, dict):
            raise ValueError("payload must be a JSON object")

        window_id = normalize_user(str(payload.get("windowId", "")))
        if not window_id:
            raise ValueError("windowId is required")

        now_ts = time.time()
        snapshot = {
            "windowId": window_id,
            "windowLabel": str(payload.get("windowLabel", ""))[:120] or window_id,
            "accountLabel": str(payload.get("accountLabel", ""))[:200],
            "routeLabel": str(payload.get("routeLabel", ""))[:200],
            "poolCount": max(0, safe_int(payload.get("poolCount", 0), 0)),
            "todayCount": max(0, safe_int(payload.get("todayCount", 0), 0)),
            "dailyLimit": max(0, safe_int(payload.get("dailyLimit", 0), 0)),
            "currentUser": str(payload.get("currentUser", ""))[:200],
            "isRunning": bool(payload.get("isRunning", False)),
            "serverConnected": bool(payload.get("serverConnected", False)),
            "activeServerUrl": str(payload.get("activeServerUrl", ""))[:200],
            "runLine": str(payload.get("runLine", ""))[:300],
            "serverLine": str(payload.get("serverLine", ""))[:300],
            "latestLog": str(payload.get("latestLog", ""))[:300],
            "latestLogType": str(payload.get("latestLogType", "info"))[:40],
            "updatedAt": str(payload.get("updatedAt", ""))[:80] or utc_now_iso(),
            "receivedAt": utc_now_iso(),
            "version": str(payload.get("version", ""))[:40],
            "_updated_ts": now_ts,
        }

        with self._lock:
            self._cleanup_unlocked(now_ts)
            self._items[window_id] = snapshot
            windows = self._list_unlocked(now_ts)

        running = len([item for item in windows if item.get("isRunning")])
        return self._public_snapshot(snapshot), len(windows), running

    def remove(self, window_id):
        # type: (str) -> Tuple[bool, int, int]
        normalized = normalize_user(window_id)
        if not normalized:
            raise ValueError("windowId is required")

        now_ts = time.time()
        with self._lock:
            self._cleanup_unlocked(now_ts)
            removed = self._items.pop(normalized, None) is not None
            windows = self._list_unlocked(now_ts)

        running = len([item for item in windows if item.get("isRunning")])
        return removed, len(windows), running


class UserPoolStore:
    def __init__(self, queue_path, history_path=None):
        # type: (Path, Optional[Path]) -> None
        self.queue_path = queue_path
        self.history_path = history_path
        self.queue_path.parent.mkdir(parents=True, exist_ok=True)
        self.queue_path.touch(exist_ok=True)
        if self.history_path is not None:
            self.history_path.parent.mkdir(parents=True, exist_ok=True)
            self.history_path.touch(exist_ok=True)

    def _read_queue_unlocked(self, handle):
        # type: (...) -> List[str]
        handle.seek(0)
        return [line.strip() for line in handle.readlines() if line.strip()]

    def _write_queue_unlocked(self, handle, users):
        # type: (..., List[str]) -> None
        handle.seek(0)
        handle.truncate()
        if users:
            handle.write("\n".join(users) + "\n")
        handle.flush()
        os.fsync(handle.fileno())

    def count(self):
        # type: () -> int
        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                return len(self._read_queue_unlocked(handle))
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

    def list_users(self):
        # type: () -> List[str]
        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                return self._read_queue_unlocked(handle)
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

    def list_used_users(self, users=None):
        # type: (Optional[Iterable[str]]) -> List[str]
        if self.history_path is None or not self.history_path.exists():
            return []

        allowed = None  # type: Optional[Set[str]]
        if users is not None:
            allowed = set(unique_users(users))
            if not allowed:
                return []

        used = []  # type: List[str]
        seen = set()  # type: Set[str]
        with self.history_path.open("r", encoding="utf-8") as handle:
            for raw_line in handle:
                line = raw_line.strip()
                if not line:
                    continue
                try:
                    payload = json.loads(line)
                except (TypeError, ValueError):
                    continue

                if payload.get("action") != "pop":
                    continue

                user = normalize_user(str(payload.get("value", "")))
                if not user or user in seen:
                    continue
                if allowed is not None and user not in allowed:
                    continue

                seen.add(user)
                used.append(user)
        return used

    def pop(self):
        # type: () -> Tuple[Optional[str], int]
        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                users = self._read_queue_unlocked(handle)
                if not users:
                    return None, 0
                user = users.pop(0)
                self._write_queue_unlocked(handle, users)
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        self._append_history("pop", user)
        return user, len(users)

    def append(self, users):
        # type: (Iterable[str]) -> Tuple[int, int]
        incoming = unique_users(users)
        if not incoming:
            return 0, self.count()

        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                current = self._read_queue_unlocked(handle)
                existing = set(current)
                added = [user for user in incoming if user not in existing]
                if added:
                    current.extend(added)
                    self._write_queue_unlocked(handle, current)
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        for user in incoming:
            self._append_history("append", user)
        return len([user for user in incoming if user not in existing]), len(current)

    def replace(self, users):
        # type: (Iterable[str]) -> int
        normalized = unique_users(users)
        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                self._write_queue_unlocked(handle, normalized)
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        self._append_history("replace", f"count={len(normalized)}")
        return len(normalized)

    def remove_users(self, users):
        # type: (Iterable[str]) -> Tuple[int, int]
        targets = set(unique_users(users))
        if not targets:
            return 0, self.count()

        removed_users = []  # type: List[str]
        remaining = []  # type: List[str]
        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                current = self._read_queue_unlocked(handle)
                for user in current:
                    if user in targets:
                        removed_users.append(user)
                    else:
                        remaining.append(user)
                if removed_users:
                    self._write_queue_unlocked(handle, remaining)
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        for user in removed_users:
            self._append_history("remove", user)
        return len(removed_users), len(remaining)

    def clear(self):
        # type: () -> Tuple[int, int]
        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                current = self._read_queue_unlocked(handle)
                removed = len(current)
                if removed:
                    self._write_queue_unlocked(handle, [])
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        if removed:
            self._append_history("clear", f"count={removed}")
        return removed, 0

    def return_user(self, user, prepend=False):
        # type: (str, bool) -> Tuple[bool, int]
        normalized = normalize_user(user)
        if not normalized:
            return False, self.count()

        with self.queue_path.open("r+", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                current = self._read_queue_unlocked(handle)
                if normalized in current:
                    return False, len(current)
                if prepend:
                    current.insert(0, normalized)
                else:
                    current.append(normalized)
                self._write_queue_unlocked(handle, current)
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

        self._append_history("return", normalized)
        return True, len(current)

    def _append_history(self, action, value):
        # type: (str, str) -> None
        if self.history_path is None:
            return
        record = json.dumps({"action": action, "value": value}, ensure_ascii=False)
        with self.history_path.open("a", encoding="utf-8") as handle:
            handle.write(record + "\n")


class UserPoolHandler(BaseHTTPRequestHandler):

    def do_OPTIONS(self):  # noqa: N802
        self._send_json(HTTPStatus.NO_CONTENT, {})

    def do_GET(self):  # noqa: N802
        parsed = urlparse(self.path)
        if parsed.path in ("", "/", "/admin"):
            self._send_html(self.server.admin_page)
            return
        if parsed.path == "/healthz":
            windows, running = self.server.window_store.list_windows()
            self._send_json(
                HTTPStatus.OK,
                {
                    "ok": True,
                    "count": self.server.store.count(),
                    "window_count": len(windows),
                    "running_windows": running,
                    "queue_path": str(self.server.store.queue_path),
                    "history_path": str(self.server.store.history_path) if self.server.store.history_path else "",
                },
            )
            return
        if parsed.path == "/users/count":
            self._send_json(HTTPStatus.OK, {"count": self.server.store.count()})
            return
        if parsed.path == "/users":
            users = self.server.store.list_users()
            query = parse_qs(parsed.query)
            limit = 1000
            if "limit" in query:
                try:
                    limit = max(1, min(int(query["limit"][0]), 5000))
                except (TypeError, ValueError):
                    limit = 1000
            visible_users = users[:limit]
            used_users = self.server.store.list_used_users(visible_users)
            self._send_json(
                HTTPStatus.OK,
                {
                    "count": len(users),
                    "users": visible_users,
                    "used_count": len(used_users),
                    "used_users": used_users,
                },
            )
            return
        if parsed.path == "/users/pop":
            user, remaining = self.server.store.pop()
            if user is None:
                self._send_json(
                    HTTPStatus.OK,
                    {"success": False, "message": "user pool is empty", "remaining": 0},
                )
                return
            self._send_json(
                HTTPStatus.OK,
                {"success": True, "user": user, "remaining": remaining},
            )
            return
        if parsed.path == "/windows":
            windows, running = self.server.window_store.list_windows()
            self._send_json(
                HTTPStatus.OK,
                {
                    "success": True,
                    "count": len(windows),
                    "running": running,
                    "windows": windows,
                },
            )
            return
        self._send_json(HTTPStatus.NOT_FOUND, {"error": "not_found"})

    def do_POST(self):  # noqa: N802
        parsed = urlparse(self.path)
        body = self._read_body()
        if parsed.path == "/users/import":
            users = self._extract_users(body)
            added, count = self.server.store.append(users)
            self._send_json(HTTPStatus.OK, {"success": True, "added": added, "count": count})
            return
        if parsed.path == "/users/replace":
            users = self._extract_users(body)
            count = self.server.store.replace(users)
            self._send_json(HTTPStatus.OK, {"success": True, "count": count})
            return
        if parsed.path == "/users/return":
            payload = self._parse_json(body)
            user = ""
            prepend = False
            if isinstance(payload, dict):
                user = str(payload.get("user", ""))
                prepend = bool(payload.get("prepend", False))
            added, count = self.server.store.return_user(user, prepend=prepend)
            self._send_json(
                HTTPStatus.OK,
                {"success": added, "count": count, "user": normalize_user(user)},
            )
            return
        if parsed.path == "/windows/report":
            payload = self._parse_json(body)
            try:
                snapshot, count, running = self.server.window_store.report(payload)
            except ValueError as error:
                self._send_json(HTTPStatus.BAD_REQUEST, {"success": False, "error": str(error)})
                return

            self._send_json(
                HTTPStatus.OK,
                {
                    "success": True,
                    "count": count,
                    "running": running,
                    "window": snapshot,
                },
            )
            return
        if parsed.path == "/windows/remove":
            payload = self._parse_json(body)
            window_id = ""
            if isinstance(payload, dict):
                window_id = str(payload.get("windowId", ""))
            try:
                removed, count, running = self.server.window_store.remove(window_id)
            except ValueError as error:
                self._send_json(HTTPStatus.BAD_REQUEST, {"success": False, "error": str(error)})
                return

            self._send_json(
                HTTPStatus.OK,
                {
                    "success": removed,
                    "count": count,
                    "running": running,
                    "windowId": normalize_user(window_id),
                },
            )
            return
        self._send_json(HTTPStatus.NOT_FOUND, {"error": "not_found"})

    def do_DELETE(self):  # noqa: N802
        parsed = urlparse(self.path)
        body = self._read_body()
        payload = self._parse_json(body)

        if parsed.path == "/users":
            query = parse_qs(parsed.query)
            clear_all = query.get("all", ["0"])[0] in ("1", "true", "yes")
            users = []  # type: List[str]

            if isinstance(payload, dict):
                clear_all = clear_all or bool(payload.get("all", False))
                if isinstance(payload.get("users"), list):
                    users = [str(item) for item in payload["users"]]
                elif isinstance(payload.get("user"), str):
                    users = [payload["user"]]

            if clear_all:
                removed, count = self.server.store.clear()
                self._send_json(
                    HTTPStatus.OK,
                    {"success": True, "removed": removed, "count": count},
                )
                return

            removed, count = self.server.store.remove_users(users)
            self._send_json(
                HTTPStatus.OK,
                {
                    "success": removed > 0,
                    "removed": removed,
                    "count": count,
                    "users": unique_users(users),
                },
            )
            return

        self._send_json(HTTPStatus.NOT_FOUND, {"error": "not_found"})

    def log_message(self, format_, *args):
        LOGGER.info("%s - %s", self.address_string(), format_ % args)

    def _read_body(self):
        # type: () -> bytes
        length = int(self.headers.get("Content-Length", "0") or "0")
        if length <= 0:
            return b""
        return self.rfile.read(length)

    def _parse_json(self, body: bytes):
        if not body:
            return {}
        try:
            return json.loads(body.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError):
            return {}

    def _extract_users(self, body):
        # type: (bytes) -> List[str]
        payload = self._parse_json(body)
        if isinstance(payload, dict):
            if isinstance(payload.get("users"), list):
                return [str(item) for item in payload["users"]]
            if isinstance(payload.get("text"), str):
                return payload["text"].splitlines()

        if not body:
            return []
        text = body.decode("utf-8", errors="ignore")
        return text.splitlines()

    def _send_json(self, status, payload):
        # type: (HTTPStatus, dict) -> None
        data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Content-Type")
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)

    def _send_html(self, content):
        # type: (str) -> None
        data = content.encode("utf-8")
        self.send_response(HTTPStatus.OK)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)


class UserPoolHTTPServer(ThreadingMixIn, HTTPServer):
    daemon_threads = True

    def __init__(self, server_address, handler_class, store, admin_page, window_store):
        # type: (Tuple[str, int], type, UserPoolStore, str, WindowStatusStore) -> None
        super().__init__(server_address, handler_class)
        self.store = store
        self.admin_page = admin_page
        self.window_store = window_store


def load_admin_page():
    # type: () -> str
    return ADMIN_PAGE_PATH.read_text(encoding="utf-8")


def parse_args():
    # type: () -> argparse.Namespace
    parser = argparse.ArgumentParser(description="Run the user-pool service.")
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8080)
    parser.add_argument(
        "--queue-file",
        default="/opt/discord-user-pool/data/users.txt",
        help="newline-delimited queue file",
    )
    parser.add_argument(
        "--history-file",
        default="/opt/discord-user-pool/data/history.ndjson",
        help="append-only action history file",
    )
    parser.add_argument(
        "--log-level",
        default="INFO",
        choices=["DEBUG", "INFO", "WARNING", "ERROR"],
    )
    parser.add_argument(
        "--window-stale-seconds",
        type=int,
        default=25,
        help="consider a window offline after this many seconds without a heartbeat",
    )
    return parser.parse_args()


def configure_logging(level):
    # type: (str) -> None
    logging.basicConfig(
        level=getattr(logging, level.upper(), logging.INFO),
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
    )


def main():
    # type: () -> None
    args = parse_args()
    configure_logging(args.log_level)

    queue_path = Path(args.queue_file).expanduser()
    history_path = Path(args.history_file).expanduser()
    store = UserPoolStore(queue_path=queue_path, history_path=history_path)
    window_store = WindowStatusStore(stale_seconds=args.window_stale_seconds)
    admin_page = load_admin_page()

    server = UserPoolHTTPServer(
        (args.host, args.port),
        UserPoolHandler,
        store,
        admin_page,
        window_store,
    )
    LOGGER.info(
        "starting user-pool service on %s:%s with queue=%s",
        args.host,
        args.port,
        queue_path,
    )
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        LOGGER.info("shutdown requested")
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
