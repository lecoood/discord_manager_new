# Discord Collector Desktop UI Architecture

## Purpose

This document defines the desktop product architecture for the collector UI.
It remains the architectural source of truth while implementation progresses,
so the collector runtime and desktop service layer can expose stable state and
command surfaces that the desktop application consumes.

The current repository already contains:

- a React + TypeScript frontend prototype under `frontend/`
- a first Go-side desktop service-layer package under `internal/desktop/`
  for settings persistence and SQLite-backed history indexing
- native desktop window lifecycle handling for close-to-tray, restore,
  exit confirmation, and tray-issued route activation
- a minimal Wails desktop shell at the repository root that binds settings,
  runtime fixture loading, and window commands into a testable Windows exe
- an adaptive desktop shell that now switches between
  `wide`,
  `compact-desktop`,
  and `narrow` layout modes,
  collapses the left navigation into an icon rail for medium-width desktop
  windows,
  and uses an overlay detail drawer instead of a permanent third column

The current engineering priority remains:

1. Finish autonomous Discord collection without requiring the user to click a
   channel
2. Expose stable runtime state for progress, account, channel, and diagnostic
   views
3. Implement the desktop UI after the collector core behavior is stable

## Technology Decision

The recommended desktop stack for this repository is:

- Collector core: Go
- Proxy and certificate layer: SunnyNet
- Desktop shell: Wails v2
- Frontend: React + TypeScript

### Why this stack

- The current collector, mock backend, runtime diagnostics, and SunnyNet
  integration are already implemented in Go.
- Wails keeps the Go process as the real application core instead of forcing a
  separate Node-based main process.
- The application must manage Windows certificates, local proxy state, Chrome
  processes, local files, and desktop packaging. That fits a native desktop
  shell better than a browser-only UI.
- React + TypeScript provides a stable UI layer for dense operational tables,
  filters, task views, and future settings forms.

### Why not Electron

- Heavier packaging and memory footprint
- Requires a second application runtime around an already working Go core
- Adds unnecessary split ownership between desktop process logic and collector
  process logic

### Why not Tauri as the primary path

- Technically viable, but the current codebase is already centered on Go
- Wails produces a simpler path for direct Go-to-UI bindings in this project

### Why not pure web first

- The product needs local certificate handling, Chrome lifecycle management,
  proxy control, and local deployment to other Windows machines
- A pure browser UI would still need a native helper, so it does not reduce
  system complexity enough

## Product Shape

The future desktop product should be built as a local Windows application with
three clear layers:

```text
+----------------------+
| Desktop UI           |
| Wails + React + TS   |
+----------------------+
           |
+----------------------+
| App Service Layer    |
| state + commands     |
+----------------------+
           |
+----------------------+
| Collector Core       |
| Go + SunnyNet + CDP  |
+----------------------+
```

### Collector core responsibilities

- Certificate prepare, install, and validation
- SunnyNet proxy lifecycle
- Chrome launch and process tracking
- CDP attach and page-context polling
- Discord session discovery
- Discord REST discovery and preflight
- Gateway decoding, active subscription, and pagination
- Member extraction and backend upload
- Runtime diagnostics and structured logging

### App service responsibilities

- Convert collector runtime state into UI-facing models
- Maintain current overview, account list, guild summary, and channel task
  states
- Expose user commands such as start, stop, pause, retry, and refresh
- Provide a stable boundary that can later back either Wails bindings or local
  HTTP APIs

Current implementation note:

- The first service-layer pieces now live under `internal/desktop/`.
- `settings.go` owns persisted desktop settings contracts and config-backed
  field mapping.
- `history_index.go` owns the SQLite-backed run, guild, and channel history
  index used for later UI history queries.

### Desktop UI responsibilities

- Render operational state clearly
- Allow users to configure the app safely
- Display account, guild, channel, task, and diagnostic information
- Present logs in a dedicated log center instead of the main overview page
- Support operator-facing language switching with persisted desktop settings

### Language support

The desktop UI should support two operator-facing locales in the current phase:

- `zh-CN`
- `en-US`

Current implementation direction:

- Default locale is `zh-CN`
- Language is persisted as part of desktop settings
- Switching language applies immediately without requiring a restart
- Raw Discord entity names, IDs, backend payloads, and log payload bodies
  remain unmodified; only UI-owned labels, summaries, actions, and operator
  guidance are localized

## UI Layout Direction

The UI should look like a polished desktop control console rather than a web
dashboard clone.

### Visual direction

- Clean, spacious, desktop-first layout
- Light neutral base with restrained contrast
- Blue as the primary action color
- Green, orange, and red reserved for state only
- Large summary numbers, light tables, soft dividers, and restrained shadows
- Dense information, but never noisy

### Layout principles

- Keep the main overview clean
- Put live logs in a separate log center page
- Prefer right-side detail drawers over deep navigation
- Use tables for operational detail and cards for high-level summary
- Keep primary actions visible in the dashboard hero and task-control surfaces

### Recommended shell layout

```text
+----------------------------------------------------------------------------------+
| Left Navigation | Main Work Area                                  | Detail Drawer |
|                 |                                                  |               |
|                 | Dashboard / Accounts / Channels / Guilds / etc. |               |
+----------------------------------------------------------------------------------+
```

The log experience is intentionally not global. Logs should live in a dedicated
"Log Center" page to keep the rest of the application visually calm.

Current implementation note:

- The React shell now applies three desktop-oriented layout modes:
  `wide`,
  `compact-desktop`,
  and `narrow`.
- `wide` keeps the full left navigation.
- `compact-desktop` compresses navigation into an icon rail so the main work
  area can keep more usable width on common `1366` to `1600` class windows.
- `narrow` moves navigation into a top grid and keeps the main content stacked.
- The detail drawer no longer reserves a permanent shell column; it opens as an
  overlay panel with backdrop, click-outside close, and `Esc` close behavior.

## User Workflow

The desktop product should be usable by a normal operator without editing JSON
config files or understanding debug ports, CDP internals, or proxy wiring.

The intended operator journey is:

1. Configure network access
2. Open a managed Chrome window
3. Log into Discord
4. Start automatic collection
5. Review results and only open logs or diagnostics when something is wrong

### First-use guide

The first launch should open a lightweight setup guide before the full
dashboard. The setup guide should answer one question clearly: can this machine
collect right now.

The setup guide should check:

- Certificate state
- Local proxy listen port
- Optional upstream proxy connectivity
- Chrome availability
- Backend connectivity

The guide should show pass or fail results with short corrective text instead
of raw technical fields. The primary actions should be:

- Start setup
- Re-check environment

The detailed Environment Diagnostics page remains the deeper fallback when the
guide reports a failure.

Current implementation direction:

- The setup guide remains the first gate until the operator acknowledges it
- A healthy acknowledged state routes the root entry into Dashboard
- An unhealthy acknowledged state routes the root entry into Environment
  Diagnostics while the app is idle, instead of dropping the operator onto the
  main Dashboard first

### Primary collection flow

#### 1. Configure network

The operator should configure proxy behavior from Settings, not from raw config
files.

The UI should expose:

- Device proxy listen-port base
- Optional upstream proxy
- Timeout and connectivity test

The UI should explain the difference clearly:

- The local proxy setting is the allocation base used to assign each managed
  device its own stable browser-facing SunnyNet port
- Upstream proxy is the outbound relay used by the collector itself

#### 2. Open Chrome

The operator should open Chrome from the Discord Accounts page through an
explicit action such as:

- Create a new managed device
- Open Chrome for an existing managed device

The application should handle the managed launch details automatically:

- Isolated profile directory
- Proxy attachment
- Debug-port allocation
- Discord target URL

Current implementation direction:

- Discord Accounts is now a persistent device-card surface rather than a
  transient account list.
- Each card owns one stable Chrome debug port and one stable profile
  directory.
- Each card also owns one stable SunnyNet proxy listen port and one stable
  collector debug API listen address.
- Opening Chrome from a card should reuse the already-running Chrome instance
  for that device when the debug port is alive; otherwise it should launch a
  new Chrome process for that same device slot.
- Closing Chrome should not delete the card. The card remains visible and is
  marked offline until the operator opens that device again.

#### 3. Log into Discord

The operator logs in inside the managed Chrome window. The application should
detect the Discord session automatically and mark the account state in plain
product language such as:

- Waiting for login
- Session detected
- Ready for collection

#### 4. Start automatic collection

Once at least one account is ready, the Dashboard should enable the primary
action to start collection.

Current implementation direction:

- Device cards are now also allowed to issue collection actions directly.
- Observation mode versus collect mode is decided per launched device runtime,
  not as a single global desktop runtime toggle.
- Multiple managed devices may run collection in parallel; the dashboard still
  shows one primary runtime summary while the Accounts page remains the
  per-device control surface.
- The Task Control route is now presented as a merged user-pool and
  multi-window page:
  it shows shared user-pool status, the primary runtime context, per-window
  recent logs, and safe window actions such as open, refresh, and stop without
  changing the script-owned dispatch behavior.

From the operator's point of view, collection is fully automatic after that:

- Discover guilds
- Resolve effective channels
- Page member lists
- Upload collected data

The operator should not have to manually open a guild, pick a channel, or send
debug actions to make the normal collection path work.

#### 5. Review results

After collection starts, the operator should mainly use:

- Dashboard for current run health and overall status
- Member Results Center for the actual collected members, deduped result, and
  source distribution
- Guild View for final per-guild results and completion judgment

Channel Tasks, Log Center, and Environment Diagnostics remain drill-down views
for troubleshooting rather than the default workflow.

## Page Structure

The first UI version should include these top-level pages:

- Dashboard
- Discord Accounts
- Channel Tasks
- Member Results Center
- Guild View
- User Pool And Windows
- Log Center
- Environment Diagnostics
- Settings

### Dashboard

Primary goal:

- Show whether the system is ready to collect
- Show the current automatic run and its most important state
- Show overall collection progress and result quality
- Show important alerts without exposing raw logs

Recommended content:

- Hero run panel with the main collection action
- Overall collection progress
- Guild outcome board
- Account overview snapshot
- Alert panel

### Discord Accounts

Primary goal:

- Let the operator manage fixed device slots and confirm which Discord
  identities are currently ready inside those slots

Recommended content:

- Device label, debug port, and profile directory
- Device proxy port, debug API listen address, and runtime root
- Latest avatar, username, global name, and Discord user ID
- Login and runtime state
- Create-device, open-Chrome, start-collection, pause-collection, and
  stop-Chrome actions
- Chrome PID, proxy endpoint, guild count, and channel count
- Current task status plus last opened, last seen alive, and last closed times

### Channel Tasks

Primary goal:

- Operate and inspect collection work per channel when the operator needs
  details beyond the main dashboard

Recommended content:

- Account, guild, and channel filters
- Task table with status, page position, member count, retries, and last update
- Right-side detail drawer with the most recent subscription and upload context

### Member Results Center

Primary goal:

- Make the collected member data itself visible and operationally useful

Recommended content:

- Summary metrics for deduped count, raw count, duplicate count, duplicate
  rate, guild coverage, and channel coverage
- Default deduped member table keyed by Discord user ID
- Raw record table for source-level verification
- Source distribution view grouped by guild or channel
- Guild and channel filter linkage from other pages
- CSV export for the currently filtered result set
- Right-side detail drawer focused on identity, source, and supplementary
  member fields

### Guild View

Primary goal:

- Show final collection results grouped by guild instead of by channel

Recommended content:

- Guild list or grouped table
- Initial selected channel and final completed channel
- Per-guild channel totals
- Completion and failure counts
- Returned total, uploaded members, and final gap judgment

### User Pool And Windows

Primary goal:

- Provide a safe multi-window status console while keeping the primary runtime
  context visible

Recommended content:

- Shared user-pool connectivity and remaining-count state
- Primary runtime account, guild, channel, and phase context
- Batch safe actions for multiple managed windows:
  open offline windows,
  refresh online windows,
  stop all windows
- Per-device task cards that show readiness, runtime mode, current task,
  debug port, Chrome PID, recent runtime logs, and direct open, refresh, and
  stop actions for each managed slot

### Log Center

Primary goal:

- Provide structured, filterable logs in one place

Recommended content:

- Timestamp, level, module, account, guild, channel, event summary
- Filters by level, module, account, guild, channel, and time range
- Single-entry detail panel

### Environment Diagnostics

Primary goal:

- Make local deployment and troubleshooting practical on another Windows machine

Recommended content:

- Certificate state
- SunnyNet state
- Proxy connectivity
- Chrome launch state
- Discord API reachability
- Gateway availability
- Backend connectivity

This page is the detailed fallback behind the first-use guide and should not be
the first screen shown to a normal operator when the environment is healthy.

### Settings

Primary goal:

- Manage persistent application configuration

Recommended content:

- Chrome path and launch options
- Local proxy and upstream proxy, with plain-language explanations of what each
  one does
- Discord defaults
- Collection strategy
- Backend connection
- Certificate policy
- Logging and data directories

## Local Persistence Strategy

The desktop product should use layered local persistence instead of forcing one
storage technology to own every responsibility.

### Recommended storage layers

#### 1. Settings layer

Purpose:

- Persist user-editable application preferences
- Support import, export, migration, and manual recovery

Recommended format:

- JSON

Recommended contents:

- Desktop behavior settings
- Chrome settings
- Proxy settings
- Backend settings
- Collection strategy settings
- Logging and retention settings

#### 2. Runtime truth layer

Purpose:

- Preserve the collector's real-time operational truth
- Keep raw diagnostics available for debugging and replay

Recommended format:

- JSON and NDJSON files under the runtime data root

Recommended contents:

- Current session state
- Browser state
- Gateway state
- Collection progress
- Channel attempt diagnostics
- Member-list observations
- Upload queue state

The runtime truth layer should remain the collector-owned source of truth for
live state. The desktop UI should read it through the service layer rather than
replace it with UI-owned storage.

#### 3. Desktop index layer

Purpose:

- Support fast history queries, filtering, statistics, and search in the
  desktop UI

Recommended format:

- SQLite

Recommended contents:

- Historical run summaries
- Guild result summaries
- Channel result summaries
- Structured log indexes
- Recent account snapshots

SQLite should be treated as a UI-facing index and history store, not as the
collector's only truth source. Raw gateway event streams and other heavy
diagnostic artifacts do not need to be mirrored into SQLite in full.

#### 4. Archive layer

Purpose:

- Prevent indefinite growth of raw runtime files
- Keep older runs recoverable without leaving all high-volume artifacts hot

Recommended format:

- Rotated directories and compressed archives

Recommended contents:

- Older runtime snapshots
- Older raw gateway and member artifacts
- Older exported reports

### Recommended storage roots

For the current repository-driven development workflow, the existing relative
`data/runtime` layout remains valid.

For the packaged Windows desktop product, the recommended default is to move to
a per-user writable application root such as:

```text
%LocalAppData%\DiscordManager\
  settings\
  runtime\
  state\
  archive\
  logs\
```

Recommended packaged paths:

- `settings/app-settings.json`
- `runtime/...`
- `state/app.db`
- `archive/...`
- `logs/...`

## Page-to-Action Mapping

The product should make it obvious which page answers which operator question.

- Dashboard
  - Can the system collect right now, what is it doing, and is anything wrong
- Discord Accounts
  - Which accounts are logged in, which are ready, and where do I open Chrome
- Channel Tasks
  - Which channel task is active, stalled, failed, or recently completed
- Guild View
  - What each guild ultimately produced and whether the result looks complete
- User Pool And Windows
  - What the shared user pool looks like and which managed windows are online,
    idle, or need attention
- Log Center
  - What happened in detail when deeper debugging is required
- Environment Diagnostics
  - Why the machine cannot run correctly when the setup guide or dashboard says
    something is wrong
- Settings
  - Where network, Chrome, backend, certificate, and collection preferences are
    managed

## Primary Action Rules

The desktop shell should keep the most important user actions obvious and
limited.

- Dashboard primary actions should be:
  - Start collection
  - Pause current run
  - Retry failed work
- Secondary actions such as open Chrome, view logs, and open diagnostics should
  remain visible but less prominent than the collection controls
- Technical fields such as debug port, profile directory, and proxy internals
  should live in details, drawers, or diagnostics instead of dominating the
  first-run experience
- A successful first run should not require the operator to edit config files
  or understand collector-specific implementation details

## Window Lifecycle And Tray Behavior

The desktop product should assume long-running background collection is a
normal use case.

### Default close behavior

The default packaged behavior should be:

- Closing the main window minimizes the app to the system tray

This default reduces accidental collection interruption during long runs.

### User-configurable close behavior

The Settings page should expose a desktop behavior option with these modes:

- Close window to tray
- Close window and exit app
- Close to tray only while collecting, otherwise exit

The initial default should be:

- Close window to tray

### Exit rules

The application should distinguish clearly between hiding the window and
terminating the process.

- Clicking the window close button should follow the configured close mode
- Choosing `Exit` from the tray menu should perform a real application exit
- Window-close confirmation rules apply to the window close path, not the tray
  menu exit action

### Tray menu responsibilities

The tray menu should stay intentionally minimal:

- Show main window
- Exit application

## Data Deduplication Model

The desktop product should treat data deduplication as a layered concern rather
than as one late-stage cleanup step.

### Payload-level deduplication

Purpose:

- Remove duplicate member entries that appear within a single observed payload

Owner:

- Collector parsing layer

### Channel-level deduplication

Purpose:

- Build the unique member set for one channel attempt across multiple pages
- Provide the primary channel-level number used for upload and result judgment

Owner:

- Collection runtime state

Primary output:

- `channel_unique_members`

This is the main value that should be compared against the channel's reported
member-list total when the UI judges whether the final channel result looks
complete.

### Guild-level deduplication

Purpose:

- Merge results from multiple successful channels in the same guild without
  double-counting the same member

Owner:

- Guild summary aggregation layer

Primary output:

- `guild_unique_members`

This number is for guild-level summary and dashboard reporting. It should not
be treated as directly comparable to a single channel's reported total.

### Persistence-level idempotency

Purpose:

- Prevent repeated imports or retries from duplicating desktop history records

Owner:

- Desktop index layer

Recommended strategy:

- Use run-scoped unique constraints when writing summarized rows into SQLite

## UI Data Contracts

The collector should eventually expose stable service-layer models with the
following shapes.

### AppOverview

Purpose:

- Drive the dashboard summary cards and other run-control surfaces

Core fields:

- application version
- current app state
- proxy state
- certificate state
- active account count
- discovered guild count
- discovered channel count
- collecting channel count
- completed channel count
- failed channel count
- total collected members
- last upload time
- last error summary

### DiscordAccountSummary

Purpose:

- Drive the account page and any account selector

Core fields:

- account ID
- Discord user ID
- username
- global name
- avatar
- login state
- Chrome PID
- debug port
- profile directory
- start time
- last activity time
- guild count
- channel count
- current task state

### GuildCollectionSummary

Purpose:

- Drive guild aggregation views

Core fields:

- guild ID
- guild name
- initial selected channel ID
- initial selected channel name
- final completed channel ID
- final completed channel name
- total channels
- pending channels
- collecting channels
- completed channels
- failed channels
- guild unique members
- final channel unique members
- final channel reported total
- final channel gap
- final channel completion judgment
- last update time

### ChannelCollectionTask

Purpose:

- Drive the channel table and task detail drawer

Core fields:

- account ID
- guild ID
- guild name
- channel ID
- channel name
- channel type
- task state
- current page position
- pages completed
- raw members observed
- channel unique members
- channel reported total
- channel gap vs reported total
- upload batch count
- retry count
- last subscription time
- last member update time
- last upload time
- last error

### CollectionRunSummary

Purpose:

- Drive the task control page

Core fields:

- run ID
- start time
- elapsed time
- current phase
- pending task count
- active task count
- completed task count
- failed task count
- current account
- current guild
- current channel

### EnvironmentDiagnostics

Purpose:

- Drive the diagnostics page

Core fields:

- certificate generated
- certificate installed
- certificate thumbprint
- SunnyNet running
- proxy listen port
- upstream proxy reachable
- Chrome reachable
- Discord API reachable
- gateway connected
- backend reachable

### StructuredLogEntry

Purpose:

- Drive the log center page

Core fields:

- time
- level
- module
- account ID
- guild ID
- channel ID
- event
- message
- detail payload

### AppSettings

Purpose:

- Bind persisted configuration to UI forms

Core fields:

- desktop behavior settings
- Chrome settings
- proxy settings
- Discord settings
- collection strategy settings
- backend settings
- certificate settings
- logging settings
- storage and retention settings

## Commands The UI Will Need

The future desktop UI will require a small command surface from the service
layer. These commands should be designed explicitly instead of letting the UI
write config files or call runtime internals directly.

Recommended command groups:

- start collector
- stop collector
- pause current run
- resume current run
- refresh account discovery
- retry failed channels
- open Chrome instance
- close Chrome instance
- show main window
- hide window to tray
- request application exit
- re-check environment diagnostics
- save settings

## Collector Requirements For Future UI

Even before the UI is implemented, the collector should now evolve in a way
that preserves UI compatibility later.

The collector should produce and maintain:

- account-level runtime state
- guild-level aggregate state
- channel-level task state
- global collection overview state
- structured logs
- environment diagnostics
- channel-level unique member state
- guild-level unique member state
- stable run identifiers for history indexing

These states can initially be persisted under `data/runtime`, but the long-term
target is to expose them through a stable service layer consumable by Wails.

## Suggested Future Project Layout

The repository has now started moving toward a structure like:

```text
cmd/
  collector/
internal/
  app/
  browser/
  cdp/
  desktop/
  discord/
  proxy/
  service/
  ui/
frontend/
  src/
  components/
  pages/
  hooks/
docs/
```

Current implementation already includes the `frontend/` tree, an initial
`internal/desktop/` package, and a Wails desktop entry at the repository root
with native Windows tray integration and real in-process collector command
wiring. Final desktop polish, broader manual QA, and page-to-page consistency
work still remain future work.

## Current Desktop Build Entry

The repository can now build a desktop test executable with Wails.

Current local build command:

```powershell
$env:CGO_ENABLED=1
$env:USERPROFILE\go\bin\wails.exe build -clean
```

Current local output:

```text
build\bin\discord_manager_desktop.exe
```

Current scope of the desktop shell:

- loads the existing React desktop UI
- reads runtime fixture bundles from `data/runtime`, using per-file defaults
  while a live runtime is still warming up and falling back to
  `frontend/public/mock-runtime` only when no live runtime exists yet
- sanitizes malformed live JSON and NDJSON runtime artifacts during desktop
  loads so stale or partially corrupted runtime files degrade to per-file
  defaults instead of failing the whole shell startup
- syncs live runtime snapshots into the SQLite desktop history index during
  UI-side runtime loads and diagnostics refreshes
- subscribes to in-process collector runtime change notifications and now emits
  debounced Wails `desktop/live-model` events so the React shell can refresh
  silently during active collection instead of waiting for tray or window
  restore events
- deduplicates repeated per-guild target-resolution snapshots while indexing
  live history so one run with multiple observations for the same guild still
  produces one stable guild history row
- surfaces a desktop-facing history summary so the operator can see live
  runtime state and the latest indexed SQLite run side by side
- persists desktop settings through the Go settings store
- launches the Go collector in-process from Wails for:
  start collection,
  pause collection,
  resume collection,
  stop runtime,
  retry collection,
  and managed Chrome observation-mode startup
- restores an already running managed Chrome window through the live CDP-backed
  collector runtime when available
- exposes window hide, show, and exit commands through Wails bindings
- uses `github.com/energye/systray` for the Windows tray integration,
  with left-click restore, a right-click menu for show-window and real-exit,
  and a shared `.ico` resource for both the packaged desktop executable and
  the tray icon
- emits Wails runtime events back into the React shell for:
  window state,
  route navigation,
  model refresh,
  and live model refresh
- keeps dashboard, guild, channel-task, account, and diagnostics state grounded
  in runtime-owned fields where available and uses explicit `unknown` or
  `not reported` labels instead of UI-side guessed success states when the
  collector does not currently expose a dedicated contract
- applies native window-close policy in the Wails shell:
  `tray` always hides the window,
  `collecting-only-tray` only hides while a live collect-mode runtime is still
  active,
  and exit-mode close now shows a native confirmation dialog before allowing
  the process to terminate during an active collection run

Current limitations of the desktop shell:

- switching from an already running observation-mode runtime into full
  collection currently restarts the collector runtime instead of hot-swapping
  observation state in place
- the `only largest channel` desktop strategy currently resolves to
  `first ranked valid channel only` in the Go runtime because Discord's REST
  guild-channel catalog does not expose a reliable pre-collection member-list
  size for every text channel
- broader manual UX verification of tray interactions still remains pending,
  even though the desktop shell has now moved from the custom Win32 tray path
  to `energye/systray`

## Packaging Direction

The product target is a Windows desktop application that can be packaged and
run on another machine with minimal manual steps.

Packaging assumptions:

- The Go collector remains the real runtime core
- Wails bundles the desktop shell and frontend
- The app stores settings, runtime state, SQLite indexes, archives, and logs
  under local writable directories
- The app can run certificate installation and local environment checks through
  the Go layer
- The default packaged window-close behavior minimizes to tray rather than
  immediately exiting

## Relationship To Current Work

This document is now upstream of the remaining desktop implementation work but
downstream of both collector design and the current frontend prototype.

Near-term execution order:

1. Finish automatic subscription and pagination without manual channel clicks
2. Expose stable runtime state for overview, accounts, guilds, channels,
   diagnostics, and logs
3. Continue replacing prototype-only adapters with real Go service-layer
   bindings and then attach Wails

If a future collector change would make the UI harder to model, prefer changing
the collector state design now rather than making the future UI parse raw files
or infer unstable runtime behavior.
