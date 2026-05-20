# Collector Debug API

## Purpose

This document defines the collector-local HTTP debug API used to inspect live
runtime state while the Go collector is running. Its goal is to make target
resolution, gateway subscription, member-list paging, REST probing, and manual
debug replays observable without relying only on persisted files under
`data/runtime`.

This API is owned by the collector process itself. It is not part of the
semantic backend and it does not replace `cmd/mock_backend`.

## Scope And Runtime Model

- The debug API is served by the collector process on a separate local HTTP
  listener.
- The API is available independently of `runtime.observation_mode`.
- `runtime.observation_mode` is only exposed as status in debug responses. It
  does not hide fields and it does not disable read-only debug endpoints.
- Mutation-style debug endpoints are controlled only by
  `runtime.debug_api_allow_mutation`.
- The API reuses the collector's current Discord session, captured gateway
  connection, runtime state, and in-memory debug history.

## Configuration

The collector runtime accepts these additional options:

- `runtime.debug_api_enabled`
  - Default: `true`
  - Enables the collector-local debug HTTP server.
- `runtime.debug_api_listen`
  - Default: `127.0.0.1:19090`
  - Local listen address for the debug API.
- `runtime.debug_api_token`
  - Default: empty
  - Optional bearer token for debug API requests.
- `runtime.debug_api_allow_mutation`
  - Default: `false`
  - Enables endpoints that trigger live REST calls, gateway writes, or manual
    collection actions.

Security model:

- The API is intended for local use.
- If `runtime.debug_api_token` is set, clients must send
  `Authorization: Bearer <token>`.
- If the token is empty, only loopback requests are accepted.

## Status Semantics

The aggregate state endpoints expose these runtime signals:

- `observation_mode`
- `automatic_collection_running`
- `automatic_collection_blocked_reason`

`automatic_collection_blocked_reason` is intended to explain why the automatic
collector is not currently advancing, for example:

- `observation_mode`
- `manual_debug_collection_running`
- `canceled_by_debug_api`
- the latest recorded automatic collection stop reason

## Endpoints

Read-only endpoints:

- `GET /debug/health`
- `GET /debug/state`
- `GET /debug/runtime/files`
- `GET /debug/collection/current`
- `GET /debug/target`
- `GET /debug/channel-probe/history`
- `GET /debug/paging`
- `GET /debug/gateway/connections`
- `GET /debug/gateway/last-subscription`
- `GET /debug/events`
- `GET /debug/member-list/recent`
- `GET /debug/members/summary`
- `GET /debug/members/recent`
- `GET /debug/rest/last-requests`
- `GET /debug/cdp/page-context`
- `GET /debug/cdp/discord-runtime`

Mutation-gated endpoints:

- `POST /debug/cdp/navigate-channel`
- `POST /debug/cdp/evaluate`
- `POST /debug/rest/get-guild`
- `POST /debug/rest/get-guild-channels`
- `POST /debug/rest/get-channel`
- `POST /debug/rest/probe-channel`
- `POST /debug/rest/replay-last`
- `POST /debug/gateway/send-subscription`
- `POST /debug/gateway/replay-last-subscription`
- `POST /debug/gateway/send-raw`
- `POST /debug/gateway/drain-events`
- `POST /debug/collection/reset-state`
- `POST /debug/collection/start-single-guild`
- `POST /debug/collection/cancel-current`

## Response Shape

Responses use a simple JSON envelope:

```json
{
  "code": 200,
  "message": "ok",
  "data": {}
}
```

Read endpoints expose collector-owned snapshots and recent in-memory history.
Mutation endpoints return both the action result and the recorded debug trace
entry when applicable.

## Key Behaviors

### Target resolution and probing

- `GET /debug/target` returns the current live collection target, cached guild
  target decisions, recent target-resolution diagnostics, and recent channel
  probe history.
- `GET /debug/channel-probe/history` is the fastest way to see why a guild did
  not produce an effective child channel.

### Paging and member-list inspection

- `GET /debug/paging` returns the current paging state from
  `collection-progress.json` plus recent paging decisions, channel-attempt
  diagnostics, and gateway recovery history.
- `GET /debug/events` exposes recent gateway event summaries with payload
  previews.
- `GET /debug/member-list/recent` exposes parsed
  `GUILD_MEMBER_LIST_UPDATE` structure for recent member-list packets,
  including:
  - `list_id`
  - `groups[].id` and `groups[].count`
  - per-op `op`, `range`, `index`, and item-type counts
  - sampled member IDs and group IDs for each op
  - optional `guild_id` query filtering for one guild
- `GET /debug/members/summary` and `GET /debug/members/recent` expose recent
  member batches and recent extracted members without reading NDJSON files
  directly.

### CDP page and Discord frontend runtime inspection

- `GET /debug/cdp/page-context` returns the currently attached CDP tab summary
  plus live page context from the Discord renderer:
  - `href`
  - `pathname`
  - `referrer`
  - `title`
  - `visibility_state`
  - `has_focus`
- `GET /debug/cdp/discord-runtime` evaluates the live Discord webpack runtime
  in the attached tab and returns:
  - route-derived guild and channel IDs from the current pathname
  - the best currently detected `selected_guild_id` and `selected_channel_id`
  - candidate store outputs that produced those IDs
  - discovered Flux-like store names
  - shallow snapshots for interesting stores such as channel, guild, selected,
    member, list, navigation, or route-related stores
  - server-side comparison against both the current collector target and the
    current session context
- `POST /debug/cdp/navigate-channel` forces the attached Discord tab onto
  `https://discord.com/channels/<guild>/<channel>`, waits for the exact route
  to become active, and then refreshes collector session context from CDP.
  This is intended for cases where Discord is still parked on `/app` or
  `/channels/@me` and member-list paging must be validated against a concrete
  guild-channel route.
- When CDP is not yet attached, both endpoints still return a read snapshot
  with `connected = false` instead of requiring file inspection.

### REST and gateway replay

- The manual REST endpoints reuse the collector's current Discord session.
- The manual gateway endpoints reuse the live gateway connection already known
  to the collector.
- `POST /debug/cdp/evaluate` runs a caller-provided JavaScript expression in
  the currently attached Discord tab and returns the evaluated value. This is
  intended for focused live runtime probing when the built-in snapshot fields
  are still insufficient.
- `POST /debug/rest/replay-last` reissues the last replayable REST request from
  debug history.
- `POST /debug/gateway/replay-last-subscription` replays the last captured
  outbound subscription payload.
- `POST /debug/gateway/send-subscription` and `POST /debug/gateway/send-raw`
  are for focused mutation only. Live debugging on 2026-04-07 showed that a
  six-range deep `op:37` payload can make Discord close the browser-owned
  gateway session with `Error while decoding payload.`, so prefer small,
  hypothesis-driven payload changes over brute-force range fan-out.

### Manual single-guild collection

- `POST /debug/collection/start-single-guild` runs a collector-owned manual
  collection flow for one guild using the same resolution and paging logic as
  the automatic collector.
- This action is rejected if another collection task is already running.
- Manual debug collection actions are tagged as `source = "debug_manual"` in
  the in-memory debug history.
- `POST /debug/collection/cancel-current` cancels the currently running
  automatic or manual collection task.

### Reset behavior

- `POST /debug/collection/reset-state` clears collector-owned in-memory debug
  history, target cache, current collection target, and transient collection
  progress fields.
- It does not delete persisted runtime files or log files.

## Typical Debug Flow

For incomplete collection or paging stalls:

1. Check `GET /debug/state` for session readiness, gateway session state, and
   whether automatic collection is running or blocked.
2. Check `GET /debug/cdp/page-context` and `GET /debug/cdp/discord-runtime`
   to confirm what the live Discord frontend currently considers active and
   whether the selected guild or channel matches the collector target.
3. Check `GET /debug/target` and `GET /debug/channel-probe/history` to confirm
   how the guild target was resolved and why a candidate was accepted or
   rejected.
4. Check `GET /debug/paging`, `GET /debug/events`, and
   `GET /debug/member-list/recent` to inspect the latest subscription ranges,
   grouped member-list structure, observed ranges, per-op index semantics,
   recovery attempts, and stall loops.
5. If the page is still parked on `/app` or `/channels/@me`, use
   `POST /debug/cdp/navigate-channel` to move Discord onto a concrete guild
   route before judging whether later paging is failing because of frontend
   activation state or because of subscription logic.
6. Use `POST /debug/cdp/evaluate` only when the structured runtime snapshot is
   still missing the exact frontend value needed for the next conclusion.
7. Use the manual REST and gateway endpoints only when additional live replay is
   required.
