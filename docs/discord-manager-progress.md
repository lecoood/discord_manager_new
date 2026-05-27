# Discord Manager Progress

## Scope

This document tracks the verified implementation status of the Go clean-room
collector in this repository. Only behavior confirmed by current source code,
tests, or live runtime artifacts is marked complete.

## Completed

- [x] Research baseline is present:
  `docs/manager-starray-analysis.md`,
  `docs/discord-auto-v1.14-analysis.md`, and
  `docs/discord-auto-go-implementation.md`.
- [x] Reverse-analysis follow-up docs now capture the deeper automatic
  subscription and paging path:
  `docs/discord-auto-v1.14-analysis-addendum.md` and
  `docs/discord-auto-v1.14-analysis-supplement.md`.
- [x] Active Go application code exists under `cmd/`, `internal/`, `configs/`,
  and `third_party/`.
- [x] Chrome launch flow is implemented with isolated `--user-data-dir`,
  `--remote-debugging-port`, local `--proxy-server`, and auto-offset
  window positions `1,1`, `11,11`, `21,21`.
- [x] Proxy semantics are explicit in code and docs:
  `proxy.listen_port` is the browser-facing SunnyNet entry point, while
  `proxy.upstream_proxy` is only the SunnyNet outbound relay.
- [x] CDP access is implemented for tab discovery, WebSocket attachment,
  cookie extraction, localStorage extraction, runtime evaluation, page
  context retrieval, and Discord webpack-session recovery for
  `Authorization` plus `X-Super-Properties`, with canonical
  `X-Super-Properties` validation so short non-Discord base64 payloads are not
  accepted as a ready session.
- [x] Session aggregation is implemented from proxy HTTP callbacks and CDP
  state, including page URL, pathname, referrer tracking, and CDP-side
  credential recovery for reused Chrome sessions that no longer emit a fresh
  Discord REST request during startup.
- [x] Session page-context polling is implemented, so route changes after
  startup can update guild and channel context without restarting the
  collector, and the same poll loop now retries CDP session recovery until
  `Authorization` and `X-Super-Properties` are available.
- [x] Certificate lifecycle is implemented in Go:
  create or load CA bundle, write PEM and P12 artifacts, persist metadata,
  inject the certificate into SunnyNet, and install into Windows
  `CurrentUser\\ROOT`.
- [x] Backend `device_code` is generated at runtime from a local machine
  fingerprint and is no longer persisted as a configured static value.
- [x] Backend client flow is implemented for the local semantic API:
  `/api/v1/auth/login`,
  `/api/v1/anchors`, and
  `/api/v1/members/batches`.
- [x] Collected member usernames are imported directly into the shared
  user-pool service after each local member batch is persisted. The default
  target is `http://119.45.194.30:8080/users/import`, and the collector sends
  de-duplicated non-empty `CollectedMember.Username` values as
  `{"users":[...]}`.
- [x] A local mock backend exists under `cmd/mock_backend`, with file-backed
  storage under `data/mock_backend` and debug endpoints for sessions and latest
  uploads.
- [x] A collector-local debug API now exists for live runtime inspection,
  channel-probe history, paging state, gateway replay, and manual single-guild
  debug collection. It now also exposes attached CDP page context, live
  Discord frontend runtime store snapshots, and mutation-gated CDP actions for
  targeted live probing or forced route activation
  (`/debug/cdp/evaluate`,
  `/debug/cdp/navigate-channel`).
  The current interface contract is documented in
  `docs/collector-debug-api.md`.
- [x] Runtime diagnostics are persisted under `data/runtime`, including:
  `session-context.json`,
  `session-diagnostics.json`,
  `run-summary.json`,
  `gateway/diagnostics.json`,
  `gateway/session-state.json`,
  `gateway-recovery.ndjson`,
  `gateway/events.ndjson`,
  `gateway/member-list-updates.ndjson`,
  `gateway/members.ndjson`,
  `backend-diagnostics.json`,
  `collection-progress.json`,
  `collection-paging.ndjson`,
  `collection-channel-attempts.ndjson`,
  `collection-target.json`,
  `collection-target-resolution.ndjson`,
  `gateway-guild-catalog.json`, and
  `browser-instance.json`.
- [x] Upload backpressure handling is implemented:
  failed anchor and member uploads are queued under
  `data/runtime/upload-queue/pending`,
  retried in the background,
  and eventually moved to
  `data/runtime/upload-queue/failed`
  after the configured retry budget is exhausted.
- [x] Upload queue health is persisted to
  `data/runtime/upload-queue-status.json`,
  and collection progress now exposes degraded-mode signaling for backend
  backlog scenarios.
- [x] Run-level summary persistence is implemented in
  `data/runtime/run-summary.json`,
  including guild totals, completion counts, failure counts, recovery count,
  and last error.
- [x] Discord gateway `compress=zlib-stream` handling is implemented with
  cumulative per-connection inflation instead of naive single-frame JSON parse.
- [x] Live gateway decoding was verified on 2026-04-03 against a real Discord
  browser session:
  `decoded_payload_count = 6`,
  `decode_error_count = 0`,
  `parse_error_count = 0`,
  and `total_members_emitted = 2`.
- [x] Live gateway payloads confirmed by runtime logs now include:
  `HELLO (op 10)`,
  `READY`,
  `READY_SUPPLEMENTAL`,
  `SESSIONS_REPLACE`, and
  `HEARTBEAT_ACK (op 11)`.
- [x] Live backend integration was verified on 2026-04-03 for:
  semantic login success, anchor upload success, and member-batch upload
  success against the local backend.
- [x] Automatic collection control flow is implemented in source:
  wait for live gateway bootstrap,
  parse `READY.d.guilds`,
  resolve exactly one effective child channel per guild,
  fetch `GET /guilds/{id}` for metadata and `rules_channel_id`,
  fetch `GET /guilds/{id}/channels` for probe candidates,
  fall back to inline guild `channels` only when that request fails,
  fetch `GET /users/@me/guilds/{id}/member` for the current account's guild
  roles and base permissions,
  combine those guild-member permissions with channel
  `permission_overwrites` to statically skip known `VIEW_CHANNEL`-denied
  candidates before `GET /channels/{id}`,
  hard-filter probe candidates to `type == 0` and `last_message_id != ""`,
  treat a successful `GET /channels/{id}` probe as a valid guild text-channel
  object rather than as a `content_type` substring match,
  prefer the first successful probe candidate,
  use `rules_channel_id` only as a final direct-probe fallback when all
  candidates fail,
  then subscribe that selected child channel through the captured live gateway
  connection, and
  persist a per-channel attempt trail for UI and diagnostics.
- [x] Automatic paging now uses an observation-driven two-stage `op:37`
  state machine instead of the earlier placeholder `[[pos]]` model:
  shallow bootstrap now has two branches:
  the standard path
  `[[0,99]]` ->
  `[[0,99],[100,199]]` ->
  `[[0,99],[100,199],[200,299]]`,
  and a partial-first-page adaptive path for guilds where visible list indexes
  are consumed by group headers
  `[[0,99]]` ->
  `[[0,99],[M,M+99]]`
  where `M` now prioritizes visible member-count hints ahead of raw
  item-count hints and no longer lets maintenance-only packets rewrite an
  already confirmed first-page hint,
  then deep steady-state
  `[[0,99],[N,N+99]]` ->
  `[[0,99],[N,N+99],[N+100,N+199]]`,
  with the initial subscription now mirroring the browser-owned payload shape
  by including `members = []`,
  `member_updates = false`, and
  `thread_member_lists = []`,
  with `deep_window_compact` now promoting immediately to the expand step when
  Discord replies only with maintenance ops or other zero-valid-range packets
  instead of waiting out the full stall timer, and with empty `SYNC` ranges now
  treated as diagnostic observations only so they cannot confirm later pages or
  silently reset the stall budget, while tail detection now prefers
  `groups_total_count` over `online_count` whenever Discord exposes it, so both
  shallow first-page tails such as a real `0-99` page with only `28` visible
  members and deeper `2200-2299`-style partial pages can complete cleanly
  without being misclassified as mid-list pages.
- [x] Member extraction is now limited to valid
  `GUILD_MEMBER_LIST_UPDATE.ops[i].items` ranges, with maintenance packets such
  as `range = [-1,-1]` excluded from paging and upload decisions while still
  being persisted for diagnostics.
- [x] Automatic paging now uses conservative adaptive throttling instead of
  immediate follow-up writes:
  first paging requests wait `1500ms` to `2200ms`,
  normal paging clamps to `1200ms` to `4000ms`,
  and stall-retry or post-reconnect paths temporarily raise the delay to
  `2000ms` to `3500ms`.
- [x] First-page and later paging wait budgets are now anchored to the last
  outbound subscription write instead of being implicitly reset by every
  maintenance-only `GUILD_MEMBER_LIST_UPDATE`, so high-frequency
  `UPDATE` or `DELETE` noise cannot keep one channel attempt alive forever
  without valid page progress.
- [x] Automatic collection now tracks explicit gateway session state and uses
  reconnect-aware recovery:
  collection waits for gateway `ready` or a live active gateway stream,
  falls back to `GET /users/@me/guilds` when a reused Chrome session already
  consumed `READY` before the current collector attached,
  records disconnect and reconnect timestamps,
  replays the last `op:37` after reconnect,
  and persists session state to
  `data/runtime/gateway/session-state.json`.
- [x] Runtime paging state is now persisted with explicit UI-facing fields:
  `collection-progress.json` includes
  `phase`,
  `current_base_range_start`,
  `next_expected_range_start`,
  `last_subscription_ranges`,
  `last_effective_update_ranges`,
  `stall_count`,
  `maintenance_count`, and
  `tail_candidate`,
  while
  `collection-paging.ndjson` includes
  `trigger`,
  `phase`,
  `highest_confirmed_range_end`, and
  `tail_candidate`.
- [x] Guild target resolution is now original-compatible and single-target:
  `runtime.target_resolution_timeout_sec` caps the whole guild scan,
  `GET /guilds/{id}/channels` is used before any rules fallback scan,
  inline guild-channel data is only a fallback when that request fails,
  `GET /users/@me/guilds/{id}/member` is used to recover the current account's
  guild roles and base permissions for static access checks,
  channels whose `permission_overwrites` deterministically remove
  `VIEW_CHANNEL` for the current account are skipped before any
  `GET /channels/{id}` probe,
  probe candidates must satisfy `type == 0 && last_message_id != ""`,
  the first successful probe now becomes the subscribed child channel for that
  guild,
  and `rules_channel_id` is only direct-probed as the final fallback when all
  candidates fail.
- [x] Automatic collection now applies explicit channel-attempt pacing and
  failure boundaries:
  the first valid member-list signal must arrive within
  `runtime.channel_first_signal_timeout_sec`,
  later paging waits use
  `runtime.channel_stall_timeout_sec`,
  and the total automatic budget per guild target is capped by
  `runtime.guild_channel_attempt_budget_sec`, which now defaults to `600s`
  because live five-channel guilds exceeded the older `180s` budget before the
  queue could be exhausted.
- [x] Automatic collection now activates a concrete Discord guild-channel route
  through CDP before the first `op:37` when the attached browser tab is still
  on `/app` or `/channels/@me`, and it now also re-navigates when a later
  channel attempt targets a different concrete guild channel than the one
  currently visible in the Discord tab.
- [x] Live automatic collection was verified on 2026-04-03 with the
  `33000` Chrome profile and temporary `proxy.listen_port = 2025`:
  all `3 / 3` guilds completed, including a guild that required fallback to
  top-level `rules_channel_id` from `GET /guilds/{id}`.
- [x] Proxy listen-port and Chrome debug-port allocation are now failover-aware
  in source:
  the collector scans forward from the configured base port up to
  `runtime.port_failover_limit`,
  persists the effective ports to runtime state,
  and can reuse an existing live Chrome debug endpoint.
- [x] Live session discovery was verified on 2026-04-03 against a real channel:
  `guild_id = 1038939541639278633` and
  `channel_id = 1038940435957170277` were captured into
  `data/runtime/session-diagnostics.json`.
- [x] Current local verification passed:
  `go test ./...`,
  `go build -o bin\\mock_backend.exe .\\cmd\\mock_backend`, and
  `CGO_ENABLED=1 go build -tags mini -o bin\\collector.exe .\\cmd\\collector`.
- [x] Observation mode is implemented in runtime config:
  proxy/CDP/gateway capture can stay active while automatic collection and
  backend uploads are suppressed with
  `runtime.observation_mode = true`.
- [x] The Wails desktop shell can now drive the real in-process collector
  runtime for:
  start,
  pause,
  resume,
  stop,
  retry,
  managed Chrome observation-mode launch,
  and device-targeted collection control,
  and it now loads live runtime files with per-file defaults so a partially
  warmed-up live runtime is no longer overwritten by mock sample account data
  while the desktop history SQLite index is being refreshed.
- [x] The desktop shell now persists managed device slots under
  `data/state/managed-profiles.json`,
  assigns each slot a stable Chrome debug port,
  proxy listen port,
  debug API listen address,
  and profile directory,
  isolates each managed device runtime under
  `data/runtime/devices/<device_id>`,
  and exposes create-device, open-Chrome, start-collection, pause-collection,
  retry-failed, and stop-Chrome actions per device instead of the earlier
  single-instance or reuse-login-window model.
- [x] Desktop runtime orchestration now treats every managed device as an
  independent collector runtime:
  observation and collect modes are both device-local,
  multiple collect-mode runtimes can run in parallel,
  and generated runtime config now binds each device to its own stable
  `proxy.listen_port` instead of making every desktop device race for the
  global `2024` proxy port.
- [x] Desktop runtime loading is now corruption-tolerant:
  malformed live JSON files fall back per artifact,
  malformed NDJSON lines are skipped instead of aborting the whole UI load,
  repeated guild target-resolution snapshots are deduplicated during history
  indexing,
  and the collector now serializes live runtime NDJSON appends through the
  shared runtime file lock so older bad runtime rows are much less likely to
  block the packaged desktop shell.
- [x] The desktop UI now surfaces a live runtime and SQLite history summary in
  the Dashboard so the latest indexed run can be compared against the current
  live runtime without dropping into raw files or SQLite tooling, and the
  same history overview now also reports indexed-account count,
  indexed-device count, plus the latest and live account/device identities
  associated with those runs.
- [x] The first-use desktop route gate is now state-aware:
  the setup guide still owns the first acknowledgement,
  but once acknowledged,
  a healthy idle machine enters Dashboard while an unhealthy idle machine is
  redirected to Environment Diagnostics instead of landing on the main
  Dashboard first.
- [x] The Wails desktop shell now applies live runtime-aware native close
  behavior:
  `close_behavior = tray` always hides the window,
  `close_behavior = collecting-only-tray` only hides while a collect-mode
  runtime is actively running or still bootstrapping,
  and exit-mode close now raises a native confirmation dialog before allowing
  the desktop process to terminate during an active collection run.
- [x] The Wails desktop shell now exposes a native Windows tray menu with
  `energye/systray`,
  using left-click restore plus a minimal right-click menu for
  `show window` and `exit application`.
  The tray exit path now performs a real desktop-process exit instead of
  reusing window-close behavior, and the tray icon now shares the packaged
  application `.ico` resource.
- [x] The Wails desktop shell now also forwards debounced in-process collector
  runtime change notifications into the React shell through
  `desktop/live-model`, so active collection updates no longer depend on
  manual refresh, tray actions, or window restore events to become visible.
- [x] The desktop runtime adapters no longer hardcode fake runtime status such
  as `activeAccountCount = 1` or placeholder success notices for returned
  totals.
  Dashboard, guild, channel-task, account, and diagnostics views now prefer
  real runtime fields and otherwise render explicit `unknown` or
  `not reported` states.
- [x] The desktop React shell now uses an adaptive operator layout instead of a
  fixed three-column workspace:
  the main shell switches between
  `wide`,
  `compact-desktop`,
  and `narrow` modes,
  medium desktop widths collapse the left navigation into an icon rail,
  the detail drawer now opens as an overlay instead of consuming a permanent
  right column,
  and Dashboard has been recomposed into one primary guild-result board plus
  secondary support panels so common window sizes no longer feel crowded
  outside full-screen mode.
- [x] The desktop shell now exposes a dedicated Member Results Center backed by
  live `gateway/members.ndjson` aggregation instead of placeholder UI state:
  the Go desktop layer now scans all known managed runtime roots,
  attaches a stable
  `device_id -> account_identity_id -> account_session_id -> run_id`
  provenance chain to every raw member record,
  computes Discord-user-ID deduped records plus guild, channel, account, and
  device source buckets with coverage metrics,
  the React shell renders deduped, raw, and multi-scope source-distribution
  views with account/device filters and provenance details,
  and the visible filtered result set can be exported to CSV.
- [x] Desktop-shell regression coverage now verifies the tray and close-path
  control flow directly in Go tests:
  tray command feedback emits `desktop/toast` plus
  `desktop/refresh-model`,
  tray log-center restore emits `desktop/window-state = visible` plus
  `desktop/navigate = /logs`,
  hide-to-tray and exit actions emit the expected window-state events,
  forced quit bypasses close interception,
  and exit-mode close while collecting now has automated checks for both the
  localized native confirmation dialog copy and the confirmed-versus-canceled
  decision path.
- [x] Desktop collection-strategy settings now map into collector-native
  runtime config instead of remaining UI-only state:
  `runtime.only_largest_channel_per_guild`,
  `runtime.retry_failed_channels`, and
  `runtime.max_channel_retries`
  are emitted into the generated runtime config and now directly constrain the
  automatic per-guild candidate queue.
  The current `only largest channel` desktop setting intentionally resolves to
  `first ranked valid channel only` in the Go runtime because Discord's
  current REST guild-channel catalog still does not expose a reliable
  pre-collection member-list size for every text channel.
- [x] A desktop UI alignment review was rerun on 2026-04-08 against
  `docs/desktop-ui-architecture.md` and
  `docs/desktop-ui-implementation-checklist.md`:
  shared `appRoutes` now back the router, side navigation, setup-guide
  redirects, and tray-triggered route activation;
  all page-level detail affordances converge on the single shell-owned
  `DetailDrawer`;
  empty, loading, disconnected, and degraded placeholders are now covered
  across the implemented pages through shared `PlaceholderState` and
  `DataTable` fallbacks;
  and the packaged desktop executable rebuilt and launched successfully in a
  short smoke test.
  Manual tray UX verification remains tracked separately in the desktop UI
  checklist.

## Live Validation Notes

- One earlier live run required a temporary config with
  `proxy.listen_port = 2025` because another local collector instance was
  already bound to `2024`.
- Desktop managed devices no longer share one hard-coded local proxy port:
  each device slot now persists its own `proxy_listen_port`, so opening a
  second or third managed Chrome window no longer depends on every desktop
  runtime binding `0.0.0.0:2024`.
- Managed-device online state now follows real Chrome debug-session liveness
  instead of only checking whether an in-process runtime handle still exists:
  when an operator manually closes a managed Chrome window,
  the collector now persists a stopped `browser-instance.json`,
  updates runtime progress to `browser_stopped`,
  emits live desktop-model refresh events,
  and the device card flips offline without waiting for a later full runtime
  teardown.
- A later standard run with `configs/config.json` completed the intended flow:
  concrete guild and channel context were discovered, gateway traffic decoded,
  member batches emitted, and backend member-batch uploads succeeded.
- A later focused live run with `configs/config.live-test.json` and
  `debug_port_base = 33000` verified the full autonomous path:
  - `session.ready = true` while route context stayed at `/channels/@me`
  - guild loop completed with `guild_total = 3` and `guild_completed = 3`
  - third-guild target selection succeeded via top-level
    `rules_channel_id = 1405490387250053282`
  - runtime member emission reached at least `total_members_emitted = 233`
- The latest validated runtime snapshot shows:
  - `decoded_payload_count = 158`
  - `parse_error_count = 0`
  - `total_members_emitted = 255`
  - `guild_completed = 3 / 3`
  - successful `customer_upload` to `/api/v1/members/batches`
- Current source now imports collected usernames into the shared user pool
  separately from semantic backend uploads. This path posts to
  `POST /users/import` on `http://119.45.194.30:8080` by default and logs
  `user_pool` warnings without blocking collection if the pool is temporarily
  unavailable.
- Live debugging on 2026-04-07 isolated a frontend-activation dependency:
  - with Discord still parked on `/channels/@me`, one guild only produced a
    shallow first page and then stalled
  - after one CDP-forced navigation into any concrete guild-channel route,
    later guild paging advanced through at least
    `0-99`,
    `100-199`,
    `...`,
    `900-999`
    while the page stayed on an older concrete route
  - the collector now performs that concrete-route bootstrap automatically
    before the first live subscription when needed
- Live debugging on 2026-04-07 also isolated two later runtime corrections:
  - direct preference for `rules_channel_id` could lock the collector onto a
    low-yield rules channel even when healthier text channels existed, so the
    runtime now probes eligible text channels first and keeps `rules` only as a
    final fallback
  - a manual six-range deep `op:37` payload caused the live Discord gateway to
    close with `Error while decoding payload.`, which confirmed that aggressive
    multi-range fan-out is not a safe replacement for the observed
    compact/expand paging model
- A later short validation run on 2026-04-03 also confirmed the new
  stability-oriented runtime artifacts are emitted by the current binary:
  - `run-summary.json`
  - `gateway/session-state.json`
  - `upload-queue-status.json`
  - `collection-progress.json` with `effective_proxy_port = 2025` and
    `effective_debug_port = 33000`
- That same run also confirmed queued member replay can drain the temporary
  backlog and clear the stale UI-facing degraded marker:
  - `upload-queue-status.json` returned to
    `pending_count = 0`,
    `failed_count = 0`,
    `degraded = false`
  - `collection-progress.json` no longer retained
    `degraded_reason = "upload_queue_backlog"` once the queue was empty
- Artifact sampling from `data/runtime/gateway/events.ndjson` also confirms one
  captured member-list page with:
  - `t = GUILD_MEMBER_LIST_UPDATE`
  - `range = [0,99]`
  - `online_count = 3260`
  - `ops[0].items = 100`
  - `guild_id = 1038939541639278633`
- Artifact sampling from the latest high-volume guild also confirms that
  `online_count` is not the same thing as the upload batch size:
  - `guild_id = 1128257488375005215`
  - one captured `GUILD_MEMBER_LIST_UPDATE` reported `online_count = 149720`
  - the same frame exposed only `ops[0].items = 23`
  - the corresponding backend upload batch was `count = 18`
- Later member-list frames for the same guild were also observed with no
  `range` and no `items`, which confirms Discord is sending incremental
  member-list maintenance traffic rather than repeating a full page each time.
- Artifact sampling from `data/runtime/gateway/members.ndjson` confirms the
  emitted member DTOs carry channel attribution fields such as:
  - `channelId = 1038940435957170277`
  - `channelChildId = 1038940435957170277`
- Mock backend storage is intended to resolve from the repository root, so
  `storage.root = "data/mock_backend"` maps to `<repo>/data/mock_backend` even
  when the config file lives under `configs/`.
- Per-guild target-selection diagnostics are now persisted separately to
  `data/runtime/collection-target-resolution.ndjson`, so candidate totals,
  probe-filter results, probe success, and final single-channel selection can be
  inspected without re-reading the full gateway dump.
- Per-page throttling diagnostics are now persisted separately to
  `data/runtime/collection-paging.ndjson`, so the current delay, reason, and
  last subscription round-trip can be inspected without replaying the full
  collector log.
- Per-channel attempt diagnostics are now persisted separately to
  `data/runtime/collection-channel-attempts.ndjson`, so effective target order,
  first-signal timeouts, paging outcomes, and channel-level completion can be
  inspected without re-reading the raw gateway stream.
- Desktop packaging was revalidated on 2026-04-08 after stopping an older
  running `build\bin\discord_manager_desktop.exe` instance that was holding the
  WebView directory open:
  `wails build -clean` completed successfully,
  the fresh packaged executable launched successfully,
  and the tray-enabled desktop shell stayed resident during a short startup
  smoke test.

## Reverse Analysis Delta

The latest IDA pass added these confirmed facts for the original binary:

- the automatic collection loop writes through the live captured Discord
  gateway connection rather than through a separately confirmed standalone
  gateway client
- `sub_42F6DA` owns the gateway lifecycle bridge for:
  - connect
  - relevant message forwarding
  - disconnect cleanup
- confirmed initial and follow-up `op:37` subscription templates exist in the
  binary
- `sub_42CE8E` calls a `generateRanges(n)`-style helper, so pagination is more
  complex than a single fixed slot increment
- `sub_428ECA` depends on `d.ops[0].items`, `d.ops[0].range`, and
  `d.online_count` and enriches output with local channel metadata
- `sub_42B3EA` parses guild bootstrap data from `READY -> d.guilds`

These findings are documented in
`docs/discord-auto-v1.14-analysis-supplement.md`.

## Open Work

- [ ] Close the remaining "no valid first page" gap seen in live offscreen
  guild collection runs where `rules` and `general-chat` can still return only
  maintenance traffic even after full-flag adaptive retries, despite the
  collector now timing out and failing over correctly. Use the new CDP runtime
  inspection endpoints to confirm which Discord frontend active-state
  preconditions are still missing during those offscreen attempts.
- [ ] Validate the new compact/expand state machine and tail completion
  conditions against longer live traffic captures before declaring full parity.
- [ ] Validate the new single-target selection path against longer live runs so
  the current `type == 0 && last_message_id != ""` probe rule and
  rules-last fallback ordering are backed by broader runtime evidence across
  more guild layouts.
- [ ] Compare the current compact/expand state machine with the original
  binary's `generateRanges(n)`-style behavior and close any remaining semantic
  gaps.
- [ ] Run a dedicated live proof for proxy listen-port failover, browser
  debug-port failover, and existing-session reuse so the source-level
  stability work is backed by runtime evidence.
- [ ] Run a dedicated live proof for gateway disconnect recovery during an
  active guild collection so replay timing and post-reconnect paging can be
  validated against real traffic.
- [ ] Restart the running mock backend with the updated config path-resolution
  logic so new uploads land under `<repo>/data/mock_backend` instead of the
  older `configs/data/mock_backend` location.
- [ ] Expand diagnostics only where live Discord traffic still leaves blind
  spots; avoid noisy persistence that does not improve debugging.

## Next Focus

1. Validate the recovery-oriented runtime paths against real traffic:
   gateway reconnect,
   proxy or debug-port failover,
   and existing Chrome-session reuse.
2. Validate the automatic subscription path against real traffic:
   target discovery, first `op:37`, later range-window page requests, and
   terminal page.
3. Tighten pagination parity with the original binary where live captures show
   divergence from the current compact/expand state machine.
