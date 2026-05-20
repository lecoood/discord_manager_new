# Discord Channel Types

This document records the current Discord channel `type` values that matter to
the collector and maps them to the current clean-room implementation scope.

## Official Values

| type | official name | meaning | collector relevance |
| --- | --- | --- | --- |
| `0` | `GUILD_TEXT` | Guild text channel | Primary candidate in the current collector. |
| `1` | `DM` | Direct message | Ignore for guild collection. |
| `2` | `GUILD_VOICE` | Guild voice channel | Ignore for the current member-list flow. |
| `3` | `GROUP_DM` | Group direct message | Ignore for guild collection. |
| `4` | `GUILD_CATEGORY` | Category container | Structural only, never a direct collection target. |
| `5` | `GUILD_ANNOUNCEMENT` | Announcement channel | Not part of the current clean-room target set. |
| `10` | `ANNOUNCEMENT_THREAD` | Announcement thread | Thread type, not a primary guild-channel target. |
| `11` | `PUBLIC_THREAD` | Public thread | Thread type, not a primary guild-channel target. |
| `12` | `PRIVATE_THREAD` | Private thread | Thread type, not a primary guild-channel target. |
| `13` | `GUILD_STAGE_VOICE` | Stage voice channel | Ignore for the current member-list flow. |
| `14` | `GUILD_DIRECTORY` | Directory channel | Ignore for the current collector. |
| `15` | `GUILD_FORUM` | Forum channel | Requires a dedicated future design. |
| `16` | `GUILD_MEDIA` | Media channel | Requires a dedicated future design. |

## Current Collector Rule

The current automatic collection path is now split into two stages:

- first, the collector probes eligible guild text channels from the guild
  channel catalog
- those probe candidates must satisfy:
  - `type == 0`
  - `last_message_id != ""`
- the first successful `GET /channels/{id}` probe becomes the subscribed child
  channel for that guild
- only if all probe candidates fail does the collector direct-probe
  `rules_channel_id` as the final fallback

This means:

- `type == 4` is a category and should never enter the probe set
- `type == 10`, `11`, and `12` are thread records and should not be treated as
  top-level guild text channels
- `type == 15` and `16` need dedicated forum/media handling instead of reuse of
  the current `GUILD_TEXT` path
- `last_message_id` is now a hard filter for the current automatic probe set
- the collector keeps one effective child channel per guild rather than a
  long-lived multi-channel attempt queue

## Source

- Discord channel types:
  `https://docs.discord.com/developers/resources/channel#channel-object-channel-types`
