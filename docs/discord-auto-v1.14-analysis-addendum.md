# Discord_Auto v1.14 Analysis Addendum

## Purpose

This addendum supplements `docs/discord-auto-v1.14-analysis.md` with facts that
were confirmed later by the active Go clean-room implementation and live
runtime validation on 2026-04-03.

Use the original analysis document for reverse-engineering detail and this file
for the small set of implementation-relevant confirmations listed below.

For the deeper IDA-confirmed automatic subscription and paging path, also read
`docs/discord-auto-v1.14-analysis-supplement.md`.

## Confirmed Browser And Proxy Mapping

- The captured original-program Chrome baseline remains the right compatibility
  target:
  - debug ports start at `33001`
  - each instance uses an isolated `data\chrome\<port>` profile directory
  - Chrome receives a local proxy listener as `--proxy-server=127.0.0.1:<port>`
  - window positions offset by `+10,+10`
- The browser-facing proxy and the upstream relay are separate concerns:
  Chrome talks to the local SunnyNet listener, and SunnyNet optionally relays
  through another upstream proxy.

## Confirmed Gateway Behavior

- Real Discord gateway traffic uses `compress=zlib-stream`.
- Valid gateway payloads are not obtained by JSON-decoding one binary WebSocket
  frame at a time.
- Correct decoding requires cumulative per-connection inflation of the
  compressed stream and extracting only the newly decompressed delta.
- The live Go collector validated payloads equivalent to:
  - `HELLO`
  - `READY`
  - `READY_SUPPLEMENTAL`
  - `SESSIONS_REPLACE`
  - `HEARTBEAT_ACK`

## Confirmed Session-Discovery Behavior

- `https://discord.com/app` by itself does not provide concrete guild or
  channel context.
- Live session readiness still depends first on real Discord request headers,
  especially:
  - `Authorization`
  - `X-Super-Properties`
  - `Referer`
- Concrete guild and channel context may only appear after the user navigates
  into a real channel or after later route changes are observed.

## Practical Guidance

- Use `docs/discord-auto-v1.14-analysis.md` for original-program truth.
- Use `docs/discord-auto-v1.14-analysis-supplement.md` for the later-confirmed
  `op:37`, paging, `READY`, and `GUILD_MEMBER_LIST_UPDATE` details that matter
  for automatic collection.
- Use `docs/discord-auto-go-implementation.md` for current implementation
  truth.
- If the two appear to conflict, inspect the original binary with `ida-mcp-1`
  before changing the collector design.
- If the question is specifically about SunnyNet callback, certificate, or
  WebSocket behavior, inspect `SunnyNet.dll` with `ida-mcp-2`.

## Confirmed Automatic Subscription Path

- The original automatic collection loop uses the live gateway connection that
  was already captured by SunnyNet callback handling. It is not yet evidenced
  as a second standalone gateway client.
- `sub_42F6DA` now has a confirmed lifecycle role:
  - connection established: records the current gateway context
  - message received: only forwards relevant payloads such as `READY` and
    member-list range updates
  - connection closed: clears the active gateway context
- Confirmed outbound `op:37` templates now include:
  - an initial subscription with `typing`, `activities`, `threads`, and
    `channels -> [[0,99]]`
  - later pagination subscriptions that request later ranges for the same child
    channel
- `sub_42CE8E` calls a `generateRanges(n)`-style helper, so the original range
  writer is more sophisticated than a single fixed increment.

## Confirmed Member-List Parsing Inputs

- `sub_428ECA` depends on:
  - `d.ops[0].items`
  - `d.ops[0].range`
  - `d.online_count`
- Confirmed extracted fields include:
  - `member.user.username`
  - `globalName`
  - `discordUserId`
  - `avatar`
  - `joinedAt`
  - `clientStatusData`
- Confirmed locally enriched fields include:
  - `channelId`
  - `channelName`
  - `channelChildId`
  - `recTime`

## Confirmed `READY` Mapping Inputs

- `sub_42B3EA` parses `d.guilds` from `READY`.
- Confirmed fields include:
  - `id`
  - `name`
  - `properties.rules_channel_id`
- This confirms that guild bootstrap data comes directly from gateway state
  before or alongside member-list paging.

## Remaining Gaps Before Runtime Validation

- exact channel-attribution rules for one `GUILD_MEMBER_LIST_UPDATE`
- exact end-of-pagination condition
- exact real request shape emitted by `generateRanges(n)`
- whether `/guilds/{id}/channels` is used by the original binary or is only a
  clean-room convenience
