# Desktop UI Implementation Checklist

## Purpose

This document is the execution checklist for the desktop UI implementation
phase. It is intentionally separate from
`docs/desktop-ui-architecture.md`.

Use this file to track real implementation progress for:

- UI foundation work
- Shared components
- Page implementation
- Integration and finish work

## Usage Rules

- This checklist is the source of truth for desktop UI implementation status.
- Every completed task must be marked as done in this document in the same pass
  as the implementation change.
- Do not treat chat messages as the progress record.
- If new UI work is discovered during implementation, add it to the relevant
  section instead of creating a scattered ad hoc note.
- Keep tasks concrete enough that a checked item clearly means a finished,
  reviewable result.

## Recommended Execution Order

1. UI foundation
2. Shared components
3. Dashboard
4. Discord Accounts
5. Guild View
6. Channel Tasks
7. Member Results Center
8. Settings
9. Log Center
10. Environment Diagnostics
11. User Pool And Windows
12. Integration and finish

## UI Foundation

Goal:

- Establish the desktop shell and frontend base needed by all pages.

Tasks:

- [x] Create the desktop UI project structure for the Wails frontend and shared UI modules.
- [x] Implement the application shell layout with left navigation, main content area, and detail drawer container.
- [x] Establish route definitions for all planned top-level pages.
- [x] Create the global app state boundary for overview, account, guild, channel, diagnostics, and settings data.
- [x] Implement the frontend service layer used to call desktop commands and consume UI-facing state.
- [x] Add bilingual `zh-CN` and `en-US` localization infrastructure with persisted UI language settings.
- [x] Add runtime state adapters for current JSON and NDJSON-backed collector outputs.
- [x] Bundle current runtime sample files under `frontend/public/mock-runtime` for prototype data loading.
- [x] Add the SQLite-backed history and index access boundary for UI history queries.
- [x] Implement desktop settings persistence and load-on-start behavior.
- [x] Implement window lifecycle behavior, including close-to-tray settings and exit confirmation hooks.
- [x] Define the theme tokens, spacing scale, color roles, and typography primitives used by all pages.
- [x] Align the frontend toolchain with the current local Node runtime and verify build and lint pass.

## Shared Components

Goal:

- Build reusable primitives before page-by-page work starts.

Tasks:

- [x] Remove the shell-level top status bar and global search after validating page-local controls cover the workflow.
- [x] Build the left navigation component.
- [x] Rework the shell into `wide`, `compact-desktop`, and `narrow` layout modes with a compact icon rail for medium desktop widths.
- [x] Build the hero run panel component.
- [x] Build reusable status badge and state pill components.
- [x] Build reusable summary card and result card components.
- [x] Build the shared data table wrapper with loading, empty, and error states.
- [x] Build the detail drawer container and drawer content pattern.
- [x] Convert the detail drawer into an overlay panel with backdrop, click-outside close, and `Esc` close behavior so detail UI no longer consumes a permanent third column.
- [x] Build the filter bar and search input pattern.
- [x] Build confirmation dialog, toast, and inline alert components.
- [x] Build shared placeholders for empty, loading, disconnected, and degraded runtime states.
- [x] Route shared shell and component copy through the localization layer.

## Dashboard

Goal:

- Deliver the main operational home page for run state and result quality.

Tasks:

- [x] Create the Dashboard page route and layout.
- [x] Connect Dashboard to the overview service model.
- [x] Render the hero run panel with the primary collection actions.
- [x] Render the overall collection progress area.
- [x] Render the guild outcome board with initial channel, final channel, totals, and gap judgment.
- [x] Render the account overview snapshot.
- [x] Render the alert and anomaly panel.
- [x] Recompose Dashboard into a primary guild-result board plus secondary support panels so medium-width desktop windows no longer rely on a fixed three-column shell.
- [x] Wire Dashboard actions for start, pause, resume, stop, and retry-failed flows.
- [x] Handle Dashboard empty, loading, disconnected, and degraded states.
- [x] Extend the Dashboard history summary and detail drawer with indexed/live account and device identity metadata.

## Discord Accounts

Goal:

- Let the operator manage persistent device slots and confirm login readiness.

Tasks:

- [x] Create the Discord Accounts page route and layout.
- [x] Connect the page to device-card summary data.
- [x] Rework the page from transient account cards into persistent managed-device cards with stable debug port and profile bindings.
- [x] Implement create-device, open Chrome, and stop Chrome actions around each managed device slot.
- [x] Expose device details such as profile path, debug port, guild and channel counts, and last-known Discord identity in the drawer.
- [x] Handle waiting-for-login, ready, collecting, offline, and stopped device states.
- [x] Add device-level collection controls and expose stable proxy/debug-API/runtime-root details for each managed device slot.
- [x] Surface account identity ID, account session ID, and latest run ID for each managed device.

## Guild View

Goal:

- Show the final collection result grouped by guild.

Tasks:

- [x] Create the Guild View page route and layout.
- [x] Connect the page to guild summary data.
- [x] Render guild cards or grouped rows with initial channel and final completed channel.
- [x] Render guild unique members, final channel unique members, reported totals, gaps, and completion judgment.
- [x] Render success and failure counts per guild.
- [x] Add filtering and search for guild name, status, and result quality.
- [x] Handle empty, loading, and partial-data states.

## Channel Tasks

Goal:

- Provide the detailed per-channel task execution view.

Tasks:

- [x] Create the Channel Tasks page route and layout.
- [x] Connect the page to channel task data.
- [x] Render the task table with task state, page progress, unique member counts, reported totals, retries, and last update.
- [x] Add filters for account, guild, channel, and task state.
- [x] Render the detail drawer with the latest subscription, latest member update, upload context, and channel gap summary.
- [x] Handle stalled, failed, and retrying task states clearly.

## Member Results Center

Goal:

- Provide a dedicated operational page for the actual collected member data.

Tasks:

- [x] Create the Member Results Center page route and layout.
- [x] Add a desktop-runtime member-results aggregation model driven by current-run collected members.
- [x] Render summary metrics for deduped count, raw count, duplicates, duplicate rate, and source coverage.
- [x] Render a default deduped member view and a raw record view.
- [x] Render a source distribution view grouped by guild and by channel.
- [x] Add filters for keyword, guild, and channel.
- [x] Add Guild View and Channel Tasks deep links into the Member Results Center.
- [x] Render the detail drawer with identity, source, client-status, tags, and raw extra preview fields.
- [x] Add CSV export for the currently filtered member or source result set.
- [x] Extend the source model to cover guild, channel, account, and device scopes with matching coverage metrics.
- [x] Add account/device filters and provenance fields to member details and source inspection.

## Settings

Goal:

- Provide a safe UI for local configuration and desktop behavior.

Tasks:

- [x] Create the Settings page route and grouped layout.
- [x] Implement proxy settings UI with local proxy and upstream proxy explanations.
- [x] Implement Chrome settings UI.
- [x] Implement backend settings UI.
- [x] Implement collection strategy settings UI.
- [x] Implement certificate settings UI.
- [x] Implement desktop behavior settings UI, including close-to-tray behavior.
- [x] Implement logging, storage root, and retention settings UI.
- [x] Wire settings save, validation, and reload behavior.
- [x] Add a persisted language selector with immediate UI apply behavior.

## Log Center

Goal:

- Provide a dedicated page for structured log inspection without polluting the main workflow.

Tasks:

- [x] Create the Log Center page route and layout.
- [x] Connect the page to structured log data.
- [x] Render the log table with timestamp, level, module, account, guild, channel, and message summary.
- [x] Add filters for level, module, account, guild, channel, and time range.
- [x] Render a single-entry detail panel for expanded payload inspection.
- [x] Handle high-volume log pagination or incremental loading behavior.

## Environment Diagnostics

Goal:

- Provide the deep troubleshooting view for setup and runtime failures.

Tasks:

- [x] Create the Environment Diagnostics page route and layout.
- [x] Connect the page to diagnostics data.
- [x] Render certificate status, proxy status, Chrome status, Discord API reachability, gateway status, and backend status.
- [x] Render actionable failure messaging for the first-use guide fallback path.
- [x] Add refresh and re-check actions for diagnostics.

## User Pool And Windows

Goal:

- Provide a safe multi-window status console for managed windows.

Tasks:

- [x] Create the merged user-pool and multi-window page route and layout.
- [x] Connect the page to current run summary data.
- [x] Render current run state, active account, active guild, active channel, and current phase for the primary runtime.
- [x] Replace batch runtime actions with safe window actions only: open, refresh, and stop.
- [x] Surface shared user-pool connectivity and remaining-count state in the merged page view.
- [x] Render per-window status cards with recent runtime logs for each managed device slot.
- [x] Handle online, ready, offline, and error states across the multi-window console.

## Integration And Finish

Goal:

- Turn the implemented pages into one coherent desktop product.

Tasks:

- [x] Normalize remaining prototype UI copy to ASCII-safe English labels to eliminate source-encoding corruption across pages and shared UI components.
- [x] Re-run frontend lint, frontend build, and `go test ./...` after the page-copy cleanup pass.
- [x] Implement a dedicated first-use setup guide route and dashboard gate backed by persisted local acknowledgement state.
- [x] Refresh the prototype desktop model from saved settings so proxy, observation, retry, and diagnostics-facing UI state update immediately after save.
- [x] Add a direct Settings entry point to reopen the first-use setup guide for repeated validation passes.
- [x] Add a minimal Wails desktop shell that binds runtime fixture loading, settings persistence, and window commands into a buildable Windows executable.
- [x] Build the desktop executable and verify the generated process can launch successfully.
- [x] Translate the implemented desktop shell, top-level pages, and runtime-facing UI copy for Chinese and English switching.
- [x] Replace the Wails collector-control stubs with an in-process runtime manager for start, pause, resume, stop, retry, and managed Chrome observation-mode launch flows.
- [x] Load live runtime fixture files with per-file defaults and sync the SQLite history index without polluting partial live state with mock sample account data.
- [x] Implement a Windows tray menu backed by `energye/systray`, with left-click restore plus a minimal right-click menu for show-window and real-exit actions.
- [x] Add a collector-driven live-model event bridge so in-process runtime changes trigger silent React model refresh without manual page reloads.
- [x] Replace fake runtime-derived overview, guild, channel-task, and diagnostics states with real runtime fields or explicit unknown and not-reported labels.
- [x] Verify navigation between all top-level pages.
- [x] Verify the detail drawer pattern works consistently across pages.
- [x] Verify settings changes affect runtime behavior correctly where intended.
- [x] Verify tray behavior, close behavior, and exit confirmation work correctly.
- [x] Verify current runtime data and SQLite history data can coexist cleanly in the UI.
- [x] Verify the first-use guide routes correctly into Dashboard or Environment Diagnostics depending on state.
- [x] Polish empty, loading, degraded, and disconnected states across all pages.
- [x] Run a final desktop UI review against the architecture and checklist before marking the page phase complete.
