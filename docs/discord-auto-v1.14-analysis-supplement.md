# Discord_Auto v1.14 Automatic Subscription Supplement

## Purpose

This document captures the later IDA-confirmed details for the original
automatic member-collection path. It focuses on the parts that matter for
clean-room reimplementation:

- the live gateway callback lifecycle
- active `op:37` subscription writes
- `GUILD_MEMBER_LIST_UPDATE` parsing dependencies
- paging state and completion heuristics

Use `docs/discord-auto-v1.14-analysis.md` for the broader reverse-engineering
baseline. Use this supplement for the narrower auto-subscription and paging
path.

## Confirmed Architecture Boundary

- The original program does not appear to run a second standalone Discord
  gateway client just for member collection.
- The active collection path reuses the live gateway connection that was
  already observed by the SunnyNet WebSocket callback layer.
- `sub_42F6DA` records the current live gateway connection identifier into
  `dword_8D2EEC`, and later collection helpers reuse that context.

This means the compatibility target is not "start an independent gateway
session and subscribe there". The closer match is "capture the existing browser
gateway session, then write subscription frames into that live session".

## Confirmed Gateway Callback Lifecycle

The gateway callback bridge centered on `sub_42F6DA` is now confirmed as:

| Callback state | Confirmed behavior |
| --- | --- |
| `a4 == 1` | Gateway connected. The routine records the current connection or scene identifier into `dword_8D2EEC`. |
| `a4 == 3` | Gateway message received. The routine extracts the WebSocket body and only forwards payloads containing `READY` or `range":[` into deeper synchronization and parsing logic. |
| `a4 == 4` | Gateway disconnected. The routine clears `dword_8D2EEC` and `dword_8D2EF0`, ending the active collection context. |

This also explains why later collection code depends on callback-maintained
globals instead of creating its own transport abstraction.

## Confirmed `op:37` Subscription Templates

The original binary contains at least these confirmed outbound subscription
shapes.

Initial subscription:

```json
{"op":37,"d":{"subscriptions":{"[main_channel]":{"typing":true,"activities":true,"threads":true,"channels":{"[child_channel]":[[0,99]]}}}}}
```

Follow-up paging subscription:

```json
{"op":37,"d":{"subscriptions":{"[main_channel]":{"channels":{"[child_channel]":[[pos]]}}}}}
```

Confirmed related functions:

- `sub_432605`
  - starts the collection loop
  - builds the initial subscription
- `sub_42CB73`
  - sends later page requests
- `sub_42C17F`
  - advances the paging position and emits later range requests
- `sub_42CE8E`
  - calls an embedded helper that can be described as `generateRanges(n)`

The `generateRanges(n)` call is important. It means the original pagination
path is more complex than a naive "always request a single `[pos]` slot". A
clean-room implementation should be prepared for a range generator that can
emit one or more windows depending on position and server feedback.

## Confirmed `GUILD_MEMBER_LIST_UPDATE` Dependencies

`sub_428ECA` is the confirmed parser for the member list stream that arrives
after the `op:37` subscriptions.

Confirmed dependency fields:

- `d.ops[0].items`
- `d.ops[0].range`
- `d.online_count`

Confirmed extracted member-facing fields:

- `member.user.username`
- `globalName`
- `discordUserId`
- `avatar`
- `joinedAt`
- `clientStatusData`

Confirmed locally enriched business fields:

- `channelId`
- `channelName`
- `channelChildId`
- `recTime`

This matches the later upload path already documented in the broader reverse
analysis: the original program converts gateway member updates into its own
business DTOs before sending them to the backend.

## Confirmed `READY` Guild Mapping

`sub_42B3EA` parses `READY` payload data from `d.guilds`.

Confirmed fields used there:

- `id`
- `name`
- `properties.rules_channel_id`

This confirms that the original program builds a guild-level catalog directly
from gateway bootstrap data before or alongside later member-list work.

## Confirmed Automatic Target Discovery

The automatic collection loop is now confirmed to be guild-driven rather than
route-click driven.

- `sub_432605` iterates a runtime list that aligns with the `READY.d.guilds`
  catalog.
- The active loop input is the current guild identifier, not a manually clicked
  text channel.
- `dword_8D2F00` is used as the current guild name display or lookup value.
- `dword_8D2F04` becomes the selected child-channel identifier later used in
  the `op:37` subscription payload.

This means the original automatic path does not require the operator to click a
target channel before subscription starts. The program can bootstrap from the
captured session plus `READY` guild catalog.

## Confirmed Child-Channel Selection Rule

The target-selection object behind `dword_8D2F34` is now resolved far enough to
describe the original behavior.

- `sub_53488B` is the child-channel selector used by virtual offset `+20`.
- It performs a guild-scoped discovery call built from the
  `https://discord.com/api/v9/guilds/` base.
- It iterates channel entries and reads at least:
  - `].type`
  - `].position`
  - `].id`
- A candidate channel must first satisfy:
  - `type == 0`
  - meaning a regular text channel
- For each text-channel candidate, it then calls `sub_534FE2`, which performs
  a channel-scoped request from the `https://discord.com/api/v9/channels/`
  base and checks whether the response contains `content_type`.
- The first text channel that passes this second check becomes the active child
  channel.
- If no channel passes, the logic falls back to the guild-level
  `rules_channel_id` parsed earlier from `READY.d.guilds[].properties`.

This is the strongest current reverse-confirmed statement of the original
automatic target-selection path:

1. bootstrap guilds from `READY`
2. iterate guilds
3. choose a text child channel by probing guild channels
4. fall back to `rules_channel_id`

## Confirmed Paging State Variables

The following globals are now confirmed as part of the collection control loop:

- `dword_8D2EEC`
  - current live gateway connection identifier
- `dword_8D2EF0`
  - pagination or wait-in-flight state
- `dword_8D2F08`
  - value derived from `online_count`
- `dword_8D2F0C`
  - termination flag
- `dword_8D2F10`
  - consecutive empty or non-progress counter
- `dword_8D2F14`
  - main collection run flag
- `dword_8D2F18`
  - completion or feedback flag toggled by gateway progress
- `dword_8D2F24`
  - current pagination position threshold

These variables explain why the original behavior looks stateful and feedback
driven instead of stateless request iteration.

## Implementation Meaning For The Go Collector

If the clean-room collector wants to match the original behavior more closely,
the next implementation target is:

1. Hold a writable handle to the active captured Discord gateway connection.
2. Discover or choose the target guild, main channel, and child channel.
3. Emit the initial `op:37` subscription through that live connection.
4. Consume `GUILD_MEMBER_LIST_UPDATE` feedback to advance pagination.
5. Reproduce a `generateRanges`-style range scheduler instead of a single fixed
   page increment.
6. Stop based on validated end-of-pagination signals rather than only local
   counters.

The current Go collector can still use clean-room REST discovery to bootstrap
channel targets if that proves operationally simpler, but that should stay
documented as a design choice rather than as an original-program claim.

## Remaining Validation Gaps

The following details still need live validation or deeper reverse work:

- exact field priority for attributing one `GUILD_MEMBER_LIST_UPDATE` payload to
  a concrete subscribed channel
- the protocol-level end-of-pagination condition
- the exact outbound request shape produced by the internal
  `generateRanges(n)` helper
- whether the guild-scoped discovery request is byte-for-byte equivalent to a
  clean `GET /guilds/{id}` or whether the original request builder appends
  extra path or query components internally

These are now the main blockers before the collector can claim behaviorally
close automatic subscription and paging.
