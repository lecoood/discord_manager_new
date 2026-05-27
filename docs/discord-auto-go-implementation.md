# Discord Collector Go Implementation

## Overview

This document describes the current Go clean-room implementation in this
repository. It is no longer just a phase plan. It now serves as the working
architecture and implementation baseline for the collector that reproduces the
key behavior of `Discord_Auto_v1.14.exe` without depending on an AI model.

The active implementation consists of:

- A Go collector entry point under `cmd/collector`
- A local semantic backend under `cmd/mock_backend`
- A collector-local HTTP debug API for live runtime inspection and replay
- Direct SunnyNet source integration through `third_party/SunnyNet`
- Runtime diagnostics persisted under `data/runtime`

Where this document conflicts with older planning notes, treat this document as
the current implementation truth.

## Current Runtime Baseline

The collector currently implements the following end-to-end chain:

1. Prepare or load a local CA bundle
2. Install the CA into Windows `CurrentUser\\ROOT`
3. Start SunnyNet on a local listen port
4. Launch an isolated Chrome instance with a dedicated profile directory
5. Attach to Chrome through CDP
6. Capture Discord session headers from proxy HTTP callbacks
7. Use CDP cookies, localStorage, page URL, pathname, referrer, and Discord
   webpack runtime evaluation as fallback
8. Execute Discord REST preflight calls
9. Decode Discord gateway `zlib-stream` traffic from WebSocket callbacks
10. Extract member data into local DTOs
11. Import collected member usernames into the shared user-pool service
12. Authenticate to a semantic backend and upload anchor or member data
13. Persist runtime diagnostics for each major subsystem

The runtime now also supports an explicit observation-only mode:

- `runtime.observation_mode = true` keeps proxy, CDP, session, gateway, and
  artifact persistence active
- automatic guild paging is skipped in observation mode
- backend login and uploads are skipped unless one of these toggles is enabled:
  - `runtime.upload_anchor_in_observation_mode`
  - `runtime.upload_members_in_observation_mode`

The collector-local debug API is independent from observation mode:

- the debug API listener is controlled by `runtime.debug_api_enabled` and
  `runtime.debug_api_listen`
- `observation_mode` is exposed as runtime status and does not hide debug
  fields or disable read-only debug endpoints
- mutation-capable debug actions are controlled only by
  `runtime.debug_api_allow_mutation`
- the current interface now includes direct CDP page-context inspection,
  Discord frontend runtime store snapshots, and gated CDP actions for live
  renderer probing or forced route activation
  (`/debug/cdp/evaluate`,
  `/debug/cdp/navigate-channel`)
- the full current endpoint contract is documented in
  `docs/collector-debug-api.md`

## Chrome And Proxy Model

### Browser launch behavior

The browser layer is implemented in `internal/browser/chrome.go`.

Confirmed current defaults:

- Chrome debug ports start at `33001`
- Each Chrome instance uses its own profile directory:
  `data/chrome/<debugPort>`
- Browser startup target is `https://discord.com/app`
- Window positions auto-offset by debug-port slot:
  `1,1`, `11,11`, `21,21`
- The browser-facing proxy argument is:
  `--proxy-server=127.0.0.1:<proxy.listen_port>`

The collector currently builds command lines equivalent to the captured original
program baseline:

```text
"C:\Program Files\Google\Chrome\Application\chrome.exe"
  --remote-debugging-port=33001
  --user-data-dir="...\data\chrome\33001"
  --proxy-server=127.0.0.1:2024
  --no-default-browser-check
  --no-first-run
  --window-position=1,1
  https://discord.com/app
```

### Proxy semantics

The proxy layer is implemented in `internal/proxy/service.go`.

The important distinction is:

- `proxy.listen_port` is the local SunnyNet entry port passed to Chrome
- `proxy.upstream_proxy` is only the outbound relay used by SunnyNet itself

The current traffic chain is:

```text
Chrome -> 127.0.0.1:<listen_port> -> SunnyNet -> <upstream_proxy> -> Discord
```

This matches the original program behavior more closely than sending the
upstream proxy directly into Chrome.

### Port failover and debug-session reuse

The current stability-oriented implementation no longer assumes the requested
proxy or debug port is always free.

Current behavior:

- SunnyNet scans from `proxy.listen_port` forward up to
  `runtime.port_failover_limit`
- Chrome debug allocation scans from `chrome.debug_port_base` forward across
  the same failover budget
- if an existing Chrome debug endpoint is already alive, the collector reuses
  that session instead of force-spawning another browser
- `browser-instance.json` persists both requested and effective runtime values:
  - `requested_debug_port`
  - `debug_port`
  - `requested_proxy_port`
  - `effective_proxy_port`
  - `port_failover_count`
  - `reused`

This is important for multi-instance and restart behavior because the runtime
state shown to the future desktop UI must reflect the actual chosen ports,
not only the configured base values.

### Desktop managed-device runtime model

The desktop shell now treats each managed device slot as its own collector
runtime instead of assuming one global live collector and observation-only
sidecars.

Current desktop behavior:

- each managed device persists a stable:
  - Chrome debug port
  - SunnyNet `proxy.listen_port`
  - collector debug API listen address
  - Chrome profile directory
  - runtime root
- generated per-device runtime config now writes both:
  - `proxy.listen_port = <device proxy port>`
  - `chrome.proxy_server = 127.0.0.1:<device proxy port>`
- the desktop runtime manager can now run multiple managed devices in
  `collect` mode at the same time, so parallel multi-device collection no
  longer depends on one shared proxy port or one global live runtime slot
- the packaged desktop UI still keeps one "primary" runtime view for the
  current dashboard and history summary, but device-level account cards now
  issue collection actions directly against the owning device runtime
- each collector runtime now watches its managed Chrome debug endpoint after
  startup;
  if the operator manually closes the browser window,
  the runtime marks the browser as stopped,
  persists `browser-instance.json` with `stopped_at` and
  `window_count = 0`,
  updates `collection-progress.json` to
  `run_status = "browser_stopped"`,
  and cancels the collector runtime so the desktop layer can clear the stale
  in-process handle
- desktop managed-profile online state now depends on the actual local Chrome
  debug session being alive,
  not only on whether the Wails process still has a collector-app pointer for
  that device

### Desktop runtime identity chain and cross-runtime aggregation

The desktop layer now derives a stable runtime identity chain for every live or
indexed runtime it inspects.

Current identity fields:

- `device_id`
  - stable managed-device slot ID when a managed profile exists
  - fallback browser-slot identity when the desktop layer is reading the
    primary non-managed runtime
- `account_identity_id`
  - current Discord user ID recovered from `current-user.json` when available
- `account_session_id`
  - derived desktop-side session key built from device, account, and runtime
    seed data so repeated logins on one device can still be distinguished from
    later sessions
- `run_id`
  - stable run identity derived from runtime-root and run-summary context

This identity chain is now propagated into three desktop-facing subsystems:

- managed-profile snapshots returned to React
- SQLite history rows for:
  - `runs`
  - `guild_results`
  - `channel_attempts`
- member-results aggregation records and source buckets

The history overview returned to the desktop UI now also includes:

- indexed-account count
- indexed-device count
- latest indexed account/device identity
- current live account/device identity

The member-results desktop aggregator no longer reads only one runtime root.

Current behavior:

- scan all runtime roots returned by the desktop history/runtime manager
- parse each runtime's `gateway/members.ndjson`
- attach device/account/session/run provenance to every member record
- merge the records into one UI-facing model with:
  - raw rows
  - Discord-user-ID deduped rows
  - guild buckets
  - channel buckets
  - account buckets
  - device buckets

This allows the desktop UI to answer not only "which members were collected"
but also "which managed device and which Discord account session produced each
member record."

## Certificate Lifecycle

The certificate layer is implemented in `internal/cert/service.go`.

Current behavior:

- Create a local root CA if no valid bundle exists
- Reuse the existing bundle when metadata and P12 are still valid
- Persist:
  - `data/cert/root-ca.pem`
  - `data/cert/root-key.pem`
  - `data/cert/root-ca.p12`
  - `data/cert/metadata.json`
- Inject the certificate context into SunnyNet before startup
- Install the CA into Windows `CurrentUser\\ROOT`
- Verify installation by querying the certificate store for the expected SHA-1
  thumbprint

Current defaults:

- Common Name: `Discord Manager Root CA`
- Key size: `2048`
- Validity: `365` days
- Store scope: `current_user`

The collector treats certificate installation failure as a startup blocker when
`install_mode` is `strict`.

## CDP And Session Discovery

### CDP capabilities

The CDP client is implemented in `internal/cdp/client.go`.

Current supported operations:

- Tab discovery through `http://127.0.0.1:<port>/json/list`
- WebSocket attachment to the Discord page
- `Runtime.enable`
- `Network.enable`
- `DOMStorage.enable`
- `Page.enable`
- `Network.getCookies`
- `Runtime.evaluate`
- `Page.navigate`
- Page-context retrieval through a single JSON payload containing:
  - `window.location.href`
  - `window.location.pathname`
  - `document.referrer`
- Page-context retrieval also now captures:
  - `document.title`
  - `document.visibilityState`
  - `document.hasFocus()`
- Discord session-secret recovery through runtime evaluation of the live
  Discord webpack module graph:
  - `getToken()`
  - `getSuperPropertiesBase64()`
- Discord frontend runtime inspection through runtime evaluation of the live
  webpack store graph, including:
  - discovered store names
  - selected guild or channel candidates
  - shallow snapshots for interesting store state

### Session aggregation

The session manager is implemented in `internal/session/manager.go`.

Current session inputs:

- Proxy HTTP request headers
  - `Authorization`
  - `X-Super-Properties`
  - `Referer`
- CDP cookies
- CDP localStorage
- CDP page URL
- CDP pathname
- CDP referrer
- CDP runtime-evaluated Discord session secrets:
  - `Authorization`
  - `X-Super-Properties`

The current CDP-side `X-Super-Properties` recovery path now rejects decoded
payloads that do not expose Discord's canonical keys such as:

- `client_build_number`
- `browser`
- `os`

This prevents short unrelated base64 payloads from being treated as a ready
Discord session during reused-Chrome startup.

Current context parsing rules:

- Channel context can be parsed from:
  - full URLs such as `https://discord.com/channels/<guild>/<channel>`
  - pathnames such as `/channels/<guild>/<channel>`
  - DM paths such as `/channels/@me/<channel>`
- `@me` is treated as valid parsed context, but it is not enough to identify a
  concrete guild channel for guild-scoped workflows

The collector also runs a lightweight page-context polling loop after startup.
This allows the runtime to discover guild and channel context later if the user
navigates from `/app` or `@me` into a real channel while the collector is still
running. While the session is not yet ready, the same loop also retries the
CDP-side Discord webpack credential recovery path so reused Chrome sessions are
not forced to wait for a brand-new HTTP request before REST preflight can
start.

This route-derived context is still useful for diagnostics, anchor metadata,
and UI state, but the automatic guild-driven collection path is no longer
blocked on a manually opened channel once session headers and the live gateway
bootstrap are present.

The collector now also has an explicit frontend-activation step before the
first live `op:37` for a guild target:

- if the attached page is already on the exact concrete
  `/channels/<guild>/<channel>` route for the current target, no navigation is
  performed
- if the attached page is on a different concrete guild channel than the
  current target, the collector now re-navigates to the target route before
  sending the next subscription
- if the page is still on `/app` or `/channels/@me`, the collector uses CDP
  `Page.navigate` to move the attached Discord tab onto the resolved guild
  target channel, waits for the exact pathname, and refreshes session context
  from CDP before sending the initial subscription

This step is meant to initialize Discord's own member-list frontend state.
Current live validation indicates the route only needs to be concrete once;
later guild paging can continue even when the visible page remains on an older
concrete guild-channel route.

## Discord REST And Gateway

### REST layer

The Discord REST client is implemented in `internal/discord/rest`.

Current preflight calls:

- `GET /users/@me`
- `GET /users/@me/guilds`
- `GET /users/@me/guilds/{id}/member`
- `GET /guilds/{id}` when `guild_id` is present and not `@me`
- channel probe against `GET /channels/{id}` when `channel_id` is present

Automatic collection requires the REST layer to support the original
guild-driven target-discovery flow:

- bootstrap guilds from `READY.d.guilds`
- if the current collector process attaches after Discord already consumed
  `READY`, fall back to `GET /users/@me/guilds` so reused Chrome sessions can
  still start the automatic guild loop
- if the current collector process attaches after the browser already emitted
  the last useful Discord REST request, recover `Authorization` and
  `X-Super-Properties` from the live Discord webpack runtime through CDP so the
  REST layer can still start without manual page interaction
- for each guild, load metadata from `GET /guilds/{id}`
- fetch guild channel catalog from `GET /guilds/{id}/channels`
- if that request fails, fall back to inline `channels` from `GET /guilds/{id}`
- fetch the current account's guild member object from
  `GET /users/@me/guilds/{id}/member`
- combine the returned guild-level `permissions` and `roles` with each
  channel's `permission_overwrites`
- if that static permission check deterministically removes `VIEW_CHANNEL`,
  skip the candidate before `GET /channels/{id}`
- keep only probe candidates where:
  - `type == 0`
  - `last_message_id != ""`
- probe those candidates with `GET /channels/{id}` in collector priority order
- treat a guild text-channel probe as valid when the response is a parseable
  Discord channel object with `type == 0`, not when it contains a
  `content_type` substring
- select the first successful probe candidate as the guild child channel
- only if all probe candidates fail, validate `rules_channel_id` directly with
  `GET /channels/{rules_channel_id}` as a final fallback
- once the guild is proven viable, subscribe exactly one child channel:
  the first successful probe candidate or the fallback `rules_channel_id`

### Channel type values

Discord's current channel `type` values relevant to collection planning are:

| type | official name | collector relevance |
| --- | --- | --- |
| `0` | `GUILD_TEXT` | Primary candidate for the current member-list collection flow. |
| `1` | `DM` | Ignore for guild collection. |
| `2` | `GUILD_VOICE` | Ignore for the current text-member-list flow. |
| `3` | `GROUP_DM` | Ignore for guild collection. |
| `4` | `GUILD_CATEGORY` | Structural container only; never a direct collection target. |
| `5` | `GUILD_ANNOUNCEMENT` | Not part of the current clean-room target set. |
| `10` | `ANNOUNCEMENT_THREAD` | Thread type; do not use as a primary guild-channel target. |
| `11` | `PUBLIC_THREAD` | Thread type; do not use as a primary guild-channel target. |
| `12` | `PRIVATE_THREAD` | Thread type; do not use as a primary guild-channel target. |
| `13` | `GUILD_STAGE_VOICE` | Ignore for the current text-member-list flow. |
| `14` | `GUILD_DIRECTORY` | Ignore for the current collector. |
| `15` | `GUILD_FORUM` | Requires separate handling; do not treat as `type == 0`. |
| `16` | `GUILD_MEDIA` | Requires separate handling; do not treat as `type == 0`. |

Current collector conclusion:

- the current automatic collection path probes `type == 0 && last_message_id != ""`
- the final subscribed child channel is the first successful probe candidate,
  with `rules_channel_id` used only as a last fallback
- `type == 4` is only a category container
- `type == 10`, `11`, and `12` are thread records rather than top-level guild
  text channels
- `type == 15` and `16` need a dedicated future design instead of reuse of the
  current `GUILD_TEXT` flow

Source:

- [discord-channel-types.md](discord-channel-types.md)
- Discord channel types:
  `https://docs.discord.com/developers/resources/channel#channel-object-channel-types`

Headers are constructed from the current session context, including:

- `Authorization`
- `X-Super-Properties`
- `X-Discord-Locale`
- `X-Discord-Timezone`
- `User-Agent`
- `Referer`

### Gateway layer

The gateway collector is implemented in `internal/discord/gateway/collector.go`.

This is the most important runtime correction made after live validation.

Current behavior:

- Ignore `remote-auth-gateway.discord.gg`
- Track each Discord gateway connection by:
  - PID
  - client IP
  - URL
- For `compress=zlib-stream` server frames:
  - append raw compressed chunks to per-connection history
  - inflate the full cumulative stream
  - tolerate partial-stream `unexpected EOF`
  - compute only the new decompressed delta
  - parse the new delta as a Discord gateway payload

This replaced the older incorrect behavior that tried to JSON-unmarshal each
binary server frame directly.

Live-validated payloads now include:

- `HELLO` with `op = 10`
- `READY`
- `READY_SUPPLEMENTAL`
- `SESSIONS_REPLACE`
- `HEARTBEAT_ACK` with `op = 11`

Relevant payloads are now split more precisely:

- session bootstrap and guild catalog state still come from `READY`
- member extraction is now limited to `GUILD_MEMBER_LIST_UPDATE`
- extraction ignores maintenance packets such as `range = [-1,-1]`
- extraction is evaluated per `ops[i].range / ops[i].items`, not by recursively
  scanning the full gateway payload root

### Gateway session state and recovery

The gateway collector now maintains an explicit runtime session model instead
of treating disconnects as opaque transient failures.

Persisted state:

- `status`
  - `idle`
  - `connecting`
  - `ready`
  - `recovering`
  - `disconnected`
- `active_connection`
- `last_ready_at`
- `last_disconnect_at`
- `last_reconnect_at`
- `recovery_started_at`
- `reconnect_count`

This state is persisted to:

- `data/runtime/gateway/session-state.json`

Current recovery behavior in the application layer:

- automatic collection prefers `GatewaySessionStatusReady`, but can also use a
  live active gateway stream plus REST guild fallback when the current process
  missed `READY` in an already-running Chrome session
- when a send or wait path fails during collection, the runtime can enter a
  bounded recovery loop
- the collector waits up to `runtime.gateway_reconnect_wait_sec` for a ready
  session during each recovery attempt
- total recovery time for a guild is capped by
  `runtime.gateway_recovery_timeout_sec`
- once the live Discord gateway reconnects, the collector replays the last
  successful `op:37` subscription after a recovery delay
- each successful replay increments `run-summary.recovery_count`

Focused recovery diagnostics are persisted to:

- `data/runtime/gateway-recovery.ndjson`

Each recovery diagnostic can include:

- guild and child-channel identity
- attempt number
- session status
- wait budget
- replay delay
- disconnect and reconnect timestamps
- replayed subscription payload
- terminal recovery status such as `waiting`, `wait_failed`, `replay_failed`,
  or `replayed`

## Automatic Collection

The automatic guild-driven collection loop is now implemented in
`internal/app/auto_collection.go`.

Current source behavior:

1. Wait until these prerequisites are all true:
   - `Authorization` captured
   - `X-Super-Properties` captured
   - live Discord gateway connection captured and writable
   - `READY.d.guilds` catalog available
2. Build the automatic guild loop from the `READY` guild catalog.
3. For each guild:
   - resolve guild name and `rules_channel_id`
   - fetch `GET /guilds/{id}/channels`
   - if that request fails, fall back to inline `channels` from
     `GET /guilds/{id}`
   - keep only probe candidates where
     `type == 0 && last_message_id != ""`
   - probe those candidates through `GET /channels/{id}`
   - after the first successful probe, select exactly one child channel:
     that probe candidate
   - only if all probe candidates fail, direct-probe `rules_channel_id` as the
     final fallback
   - persist that single effective target in `collection-target.json`
4. For the selected child channel:
   - emit the initial `op:37` through the live captured gateway session
   - require the first valid `GUILD_MEMBER_LIST_UPDATE` within
     `runtime.channel_first_signal_timeout_sec`
   - if the first valid page is not observed, mark the guild target as failed
   - once the first valid page is observed, continue with the paging state
     machine below
5. Consume `GUILD_MEMBER_LIST_UPDATE` feedback and emit later `op:37`
   subscriptions through an observation-driven paging state machine:
   - `subscriptions[guild_id].typing = true`
   - `activities = true`
   - `threads = true`
   - the initial subscription also now carries the browser-style member-list
     fields:
     `members = []`,
     `member_updates = false`,
     `thread_member_lists = []`
   - `channels[child_channel_id] = [[0,99]]`
   - shallow bootstrap:
     `[[0,99]]` ->
     `[[0,99],[100,199]]` ->
     `[[0,99],[100,199],[200,299]]`
   - deep steady-state:
     compact `[[0,99],[N,N+99]]`
     then expand `[[0,99],[N,N+99],[N+100,N+199]]`
   - after `N+100..N+199` is confirmed as the newest populated page, advance
     the base to `N+100` and repeat
   - short tail pages such as `items_count < 100` are treated as
     tail candidates and require one more compact/expand cycle before
     completion
   - later paging waits use
     `runtime.channel_stall_timeout_sec`
6. Attribute collected members to:
   - `channelId = guild_id`
   - `channelName = guild_name`
   - `channelChildId = child_channel_id`
7. Persist progress so the later desktop UI can show:
   - guild total
   - guild completed
   - channel total
   - channel completed
   - channel failed
   - current guild
   - current child channel
   - current guild target index
   - current paging window
   - last subscription payload
   - last error

The latest reverse-confirmed source of truth for this flow is
`docs/discord-auto-v1.14-analysis-supplement.md`.

Current clean-room runtime artifacts for this loop include:

- `data/runtime/collection-progress.json`
- `data/runtime/collection-paging.ndjson`
- `data/runtime/collection-channel-attempts.ndjson`
- `data/runtime/collection-target.json`
- `data/runtime/collection-target-resolution.ndjson`
- `data/runtime/gateway-guild-catalog.json`

Current implementation note:

- pagination now follows an explicit phase machine instead of a single
  `nextStart` heuristic:
  - `shallow_initial`
  - `shallow_expand_100`
  - `shallow_expand_200`
  - `deep_window_compact`
  - `deep_window_expand`
- maintenance-only member-list packets such as `range = [-1,-1]` are counted
  for diagnostics but do not advance paging
- empty `SYNC` ranges with no items or extracted members are also persisted for
  diagnostics, but they no longer confirm a new page and they no longer reset
  the current stall budget
- when the current phase is `deep_window_compact`, a maintenance-only packet or
  another zero-valid-range update now immediately triggers the next deep
  expand instead of waiting for the full stall timeout
- stall handling is phase-aware:
  - shallow phases replay the current expand subscription
  - deep phases alternate compact and expand retries
  - deep expand completes cleanly after a verified tail candidate fails to
    produce a newer page
- target resolution now refreshes guild metadata from `GET /guilds/{id}` so
  top-level `rules_channel_id` remains available in runtime metadata
- guild target resolution now follows the clean-room runtime probe path:
  - `runtime.target_resolution_timeout_sec` caps the full guild scan
  - `GET /guilds/{id}/channels` is attempted before any rules fallback
  - inline `channels` from `GET /guilds/{id}` are used only when the primary
    guild-channels request fails
  - `GET /users/@me/guilds/{id}/member` is used once per guild to recover the
    current account's roles and base permissions for static channel checks
  - the collector applies Discord-style overwrite resolution against
    `permission_overwrites` and skips channels that deterministically deny
    `VIEW_CHANNEL` before the REST probe stage
  - eligible probe candidates must satisfy
    `type == 0 && last_message_id != ""`
  - a successful `GET /channels/{id}` probe must decode as a normal guild text
    channel object with `type == 0`
  - the first successful probe candidate wins
  - when `runtime.only_largest_channel_per_guild = true`, the candidate queue is
    intentionally truncated to that first ranked valid candidate because the
    current Discord REST catalog does not expose a reliable pre-collection
    member-list size for every text channel
  - when `runtime.retry_failed_channels = true`, the per-guild fallback queue
    keeps the selected channel plus up to `runtime.max_channel_retries`
    additional ranked candidates; when disabled, the queue stops after the
    first selected candidate
  - `rules_channel_id` is direct-probed only after all candidate probes fail
  - the final selected child channel is either the accepted probe candidate or
    the direct-probed fallback `rules_channel_id`
- outbound subscription writes now guard against stale WebSocket theology IDs
  by waiting for the current active gateway connection before the next guild
  starts and by retrying a send after reconnect when the previous theology is
  no longer available
- the single-target guild attempt now adds explicit pacing and failure controls:
  - first valid page timeout:
    `runtime.channel_first_signal_timeout_sec`
  - later paging stall timeout:
    `runtime.channel_stall_timeout_sec`
  - total attempt budget per guild target:
    `runtime.guild_channel_attempt_budget_sec`
  - the default guild attempt budget is now `600s` so one five-channel queue can
    complete a full pass before the collector aborts the guild
- observation mode can suppress auto collection and backend uploads without
  disabling proxy/CDP/gateway capture, which is useful when comparing manual
  browser scrolling against the automatic flow
- outbound paging now uses conservative adaptive throttling instead of sending
  the next `op:37` immediately after every member-list update:
  - first paging request waits `1500ms` to `2200ms`
  - normal paging clamps to `1200ms` to `4000ms`
  - the normal delay uses `last_round_trip * 0.5 + jitter`
  - stall-retry and post-reconnect scenarios temporarily raise the delay to
    `2000ms` to `3500ms`
- tail detection now prefers `groups_total_count` whenever Discord exposes it,
  so both shallow first pages such as `0-99` with only `28` visible members and
  deeper partial pages such as `2200-2299` with `33` visible items are treated
  as real tails even when Discord's `online_count` remains much larger than
  `range_end + 1`
- automatic collection now also has three additional stability layers around
  the guild loop:
  - per-guild retry up to `runtime.guild_retry_limit`
  - REST retry with backoff up to `runtime.rest_retry_limit`
  - target caching for `runtime.target_cache_ttl_sec` so repeated guild passes
    do not always re-scan Discord REST state
- `collection-progress.json` now persists richer UI-facing paging state such as
  `phase`,
  `current_base_range_start`,
  `next_expected_range_start`,
  `last_subscription_ranges`,
  `last_effective_update_ranges`,
  `stall_count`,
  `maintenance_count`, and
  `tail_candidate`
- `collection-paging.ndjson` now persists `trigger`,
  `phase`,
  `highest_confirmed_range_end`, and
  `tail_candidate` alongside requested and observed ranges

### Clean-Room Design Constraint

The reverse evidence currently supports this compatibility target:

- capture the browser's live gateway session
- write subscription frames into that existing session
- parse resulting `GUILD_MEMBER_LIST_UPDATE` payloads

The reverse evidence now also supports a narrower statement about target
selection:

- automatic collection is guild-driven
- outbound collection still writes into the browser's live gateway session
- the active Go collector now uses an original-compatible single-target rule:
  prefer live-proven text-channel probe candidates, then fall back to
  `rules_channel_id` only if no candidate survives probing

What still remains a clean-room design choice:

- using inline guild-channel data only when `GET /guilds/{guild_id}/channels`
  is unavailable
- the exact final completion heuristic when Discord stops returning later pages

### Member extraction

Member extraction still uses structural JSON walking instead of a brittle fixed
schema, but it is now scoped only to valid `GUILD_MEMBER_LIST_UPDATE.ops[i].items`
entries. The collector emits `model.CollectedMember` values and persists them to
`data/runtime/gateway/members.ndjson`.

After each collected member batch is persisted locally, the collector extracts
non-empty `CollectedMember.Username` values, de-duplicates them within the
batch, and imports them directly into the shared user-pool service with:

- default base URL: `http://119.45.194.30:8080`
- endpoint: `POST /users/import`
- payload shape: `{"users":["username_a","username_b"]}`

This user-pool import is configured through `user_pool` in the collector config
and is separate from the semantic backend upload path. Import failures are
logged as `user_pool` warnings and do not stop local persistence, collection, or
semantic backend uploads.

`GUILD_MEMBER_LIST_UPDATE` handling is now documented more precisely:

- `online_count` is the server-side total online estimate for the subscribed
  member list, not the size of the current upload batch
- one member-list frame may expose multiple valid `ops` ranges
- one frame may also contain maintenance ops such as `range = [-1,-1]`, which
  are persisted for diagnostics but ignored for paging and member extraction
- `member-list-updates.ndjson` now records:
  - `ops_count`
  - `valid_range_count`
  - `maintenance_ops`
  - `ranges[]`
  - the highest valid `range_start / range_end`
- backend uploads are incremental batch uploads, not "all online users in one
  request"

To make this observable without scanning the full raw gateway dump, the
collector now also persists a focused summary stream to
`data/runtime/gateway/member-list-updates.ndjson` with:

- `guild_id`
- `online_count`
- `range_start`
- `range_end`
- `ops_count`
- `valid_range_count`
- `maintenance_ops`
- `items_count`
- `extracted_members`
- `ranges`

Target-resolution diagnostics are persisted separately to
`data/runtime/collection-target-resolution.ndjson` with:

- `candidate_total`
- `eligible_total`
- `filtered_non_text_count`
- `filtered_non_primary_position_count`
- `filtered_static_permission_count`
- `probe_attempt_count`
- `probe_success_count`
- `probe_success_channel_id`
- `selected_channel_id`
- `selected_by_rules_channel`
- `status`

Paging-throttle diagnostics are now persisted to
`data/runtime/collection-paging.ndjson` with:

- `requested_start`
- `delay_ms`
- `reason`
- `last_round_trip_ms`
- `requested_ranges`
- `observed_ranges`
- observed page range and item counts

Per-channel attempt diagnostics are persisted to
`data/runtime/collection-channel-attempts.ndjson` with:

- `queue_index`
- `queue_total`
- `channel_id`
- `channel_name`
- `channel_type`
- `last_message_id`
- `result`
- `failure_reason`
- `first_valid_signal_at`
- `member_pages`
- `members_observed`
- `last_range_start`
- `last_range_end`
- `duration_ms`

This gives the clean-room implementation a stable local DTO layer even when the
raw gateway payload shape shifts.

## Backend Adaptation

The backend client is implemented in `internal/backend/client.go`.

The active clean-room backend interface is semantic and no longer mirrors the
original path names:

- `POST /api/v1/auth/login`
- `POST /api/v1/anchors`
- `POST /api/v1/members/batches`

Current request model:

- Login request:
  - `username`
  - `password`
  - `deviceCode`
- Anchor upload request:
  - `memberId`
  - `record`
- Member batch upload request:
  - `memberId`
  - `items`

Current response envelope:

```json
{
  "code": 200,
  "message": "ok",
  "data": {}
}
```

The local mock backend under `cmd/mock_backend` persists:

- sessions
- anchor uploads
- member batch uploads
- request audit records

Relative paths in `configs/mock_backend.json` are intended to resolve from the
repository root, not from the `configs/` directory. For example:

- `storage.root = "data/mock_backend"` resolves to `<repo>/data/mock_backend`
- `logging.directory = "logs/mock_backend"` resolves to
  `<repo>/logs/mock_backend`

Debug endpoints currently exposed by the mock backend:

- `GET /api/v1/health`
- `GET /api/v1/debug/sessions`
- `GET /api/v1/debug/uploads/latest`

### Upload queue and degraded-mode delivery

The collector no longer drops anchor or member data when the backend is
temporarily unavailable.

Current behavior:

- if anchor upload fails, queue an `anchor` task locally
- if member-batch upload fails, queue a `members` task locally
- pending queue files live under:
  - `data/runtime/upload-queue/pending/*.json`
- permanently exhausted retry files live under:
  - `data/runtime/upload-queue/failed/*.json`
- a background retry worker wakes every `5s`
- retry delay uses exponential backoff starting at `2s` and capped at `1m`
- retry budget is capped by `runtime.upload_retry_limit`

Queue health is persisted to:

- `data/runtime/upload-queue-status.json`

The status file currently exposes:

- `pending_count`
- `failed_count`
- `last_dequeued_id`
- `last_success_at`
- `last_error`
- `degraded`

When the queue is non-empty, collection progress is marked with:

- `degraded_reason = "upload_queue_backlog"`

This is part of the future desktop UI contract because operators need to see
the difference between "Discord collection is healthy" and "Discord collection
is healthy but backend delivery is lagging."

### Run summary

The application now persists a run-level summary to:

- `data/runtime/run-summary.json`

Current fields include:

- `started_at`
- `finished_at`
- `running`
- `guild_total`
- `guild_completed`
- `guild_skipped`
- `guild_failed`
- `recovery_count`
- `last_error`

When observation mode is enabled, `run-summary.json` still tracks process
lifecycle, but guild counters remain idle because the automatic guild loop is
intentionally not started.

This file is intended to feed the future desktop overview page without forcing
the UI to recompute status from several lower-level artifacts.

## Runtime Artifacts

The collector currently persists the following runtime artifacts:

- `data/runtime/browser-instance.json`
- `data/runtime/session-context.json`
- `data/runtime/session-diagnostics.json`
- `data/runtime/current-user.json`
- `data/runtime/guilds.json`
- `data/runtime/guild.json` when guild context is available
- `data/runtime/channel.json` when channel context is available
- `data/runtime/anchor-record.json`
- `data/runtime/anchor-upload-response.json`
- `data/runtime/backend-diagnostics.json`
- `data/runtime/backend-session.ndjson`
- `data/runtime/collection-progress.json`
- `data/runtime/collection-paging.ndjson`
- `data/runtime/collection-channel-attempts.ndjson`
- `data/runtime/collection-target.json`
- `data/runtime/gateway-guild-catalog.json`
- `data/runtime/gateway/session-state.json`
- `data/runtime/gateway-recovery.ndjson`
- `data/runtime/gateway/diagnostics.json`
- `data/runtime/gateway/events.ndjson`
- `data/runtime/gateway/member-list-updates.ndjson`
- `data/runtime/gateway/members.ndjson`
- `data/runtime/upload-queue-status.json`
- `data/runtime/run-summary.json`
- `data/runtime/upload-queue/pending/*.json`
- `data/runtime/upload-queue/failed/*.json`

These files are the primary source of truth for live debugging and should be
preferred over guessing when collector behavior is in question.

Collector-side runtime file writes that feed the desktop shell now use the
shared runtime file mutex for both overwrite-style JSON artifacts and append-
style NDJSON artifacts, reducing malformed live runtime rows during active
collection.

Desktop-side readers treat these runtime artifacts as best-effort inputs:
malformed JSON falls back per file,
malformed NDJSON lines are skipped,
and history indexing now deduplicates repeated guild target-resolution
snapshots per guild instead of failing the whole desktop model load.

The in-process desktop shell now also has a collector-facing runtime change
subscription path:

- `internal/app` exposes runtime change notifications plus shallow snapshot
  accessors for run summary, session diagnostics, gateway diagnostics, backend
  diagnostics, upload queue status, and collection progress
- the Wails bridge subscribes to those change notifications while it owns a
  live in-process collector runtime
- the bridge emits debounced `desktop/live-model` events back into React so the
  desktop UI can silently reload live runtime state without waiting for manual
  refresh or tray-issued refresh events

## Current Verified State

The following has been verified from local builds, tests, and runtime artifacts
on 2026-04-03:

- `go test ./...` passes
- collector build passes with:
  `CGO_ENABLED=1 go build -tags mini -o bin\collector.exe .\cmd\collector`
- mock backend build passes with:
  `go build -o bin\mock_backend.exe .\cmd\mock_backend`
- live Discord gateway decoding works
- live member batches are emitted locally
- live concrete guild and channel context acquisition works
- automatic guild-driven bootstrap, single-target probe-first target
  resolution, and live gateway write path are implemented and test-covered
  locally
- gateway session-state tracking, reconnect-aware collection recovery, upload
  queue persistence, and run summary persistence are implemented and covered by
  local test or build validation on 2026-04-03
- a short live validation run on 2026-04-03 confirmed these runtime artifacts
  are emitted by the active binary:
  - `run-summary.json`
  - `gateway/session-state.json`
  - `upload-queue-status.json`
  - `collection-progress.json` with effective proxy and debug ports
- the same short validation also confirmed that once a queued member upload is
  replayed successfully, the runtime clears the temporary
  `upload_queue_backlog` degraded marker instead of leaving stale UI state
- a live autonomous run on 2026-04-03 completed `3 / 3` guilds from the
  `33000` profile without requiring a manually opened target channel
- backend login succeeds
- anchor upload succeeds
- backend member-batch upload succeeds
- live member-list summary artifacts now distinguish:
  - gateway `online_count`
  - page `items_count`
  - actual extracted upload count
- automatic paging now uses the observed two-stage `op:37` state machine
  instead of the older single-point `[[pos]]` placeholder
- when the first valid page is partial because the visible index space includes
  role-group headers, shallow follow-up paging can switch to an adaptive
  `[[0,99],[M,M+99]]` form where `M` is derived from visible member-count hints
  ahead of raw item-count hints instead of assuming the next usable page
  always starts at `100`
- once one valid first page has been confirmed, maintenance-only packets no
  longer overwrite the adaptive hint source for later shallow retries
- before any valid first page exists, adaptive shallow retries now keep the
  initial subscription flags (`typing`, `activities`, `threads`) plus the
  browser-style member-list fields
  (`members = []`,
  `member_updates = false`,
  `thread_member_lists = []`)
  instead of switching to the reduced follow-up payload shape too early
- first-page waits and later stall waits are now anchored to the last outbound
  subscription send time, so maintenance-only traffic cannot keep extending the
  timeout window without any valid page progress
- deep compact now promotes immediately into the next expand request when the
  response is maintenance-only or otherwise has zero valid ranges
- observation mode now allows pure proxy/CDP/gateway capture with automatic
  collection and backend uploads disabled by configuration

The following still requires additional live validation:

- automatic recovery from a real gateway disconnect during an active guild
  collection run
- proxy listen-port failover in a real collision scenario with no manual config
  change
- browser debug-port failover and reuse in a real collision or restart
  scenario
- CDP webpack credential recovery against more live Discord frontend builds and
  account states
- remaining live cases where offscreen guild-driven subscriptions still produce
  only maintenance traffic and never yield a first valid `SYNC` page
- exact live parity for automatic channel discovery and `op:37` paging against
  the original binary
- exact long-run coverage of the new probe-first, rules-last target-selection
  path and its first-page timeout behavior against more real guild/channel
  mixes
- exact channel attribution and end-of-pagination semantics for
  `GUILD_MEMBER_LIST_UPDATE`

## Differences From The Original Program

This repository is a clean-room implementation, not a byte-level clone.

Important intentional differences:

- The backend API is semantic and local-first instead of reusing
  `/loginPython`, `/anchorAdd`, and `/customerAdd`
- Runtime diagnostics are more explicit and file-backed
- Certificate verification is stricter and clearer than the original binary
- Gateway handling is documented and test-covered at the Go layer instead of
  remaining hidden inside mixed native wrappers

The compatibility target is behavioral equivalence for the main collection
workflow, not identical internal naming or binary structure.
