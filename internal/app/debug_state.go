package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/model"
)

const (
	debugSourceAutomatic = "automatic"
	debugSourceManual    = "debug_manual"

	debugPreviewLimit           = 2048
	debugGatewayEventLimit      = 256
	debugMemberListDetailLimit  = 128
	debugMemberObservationLimit = 128
	debugTargetResolutionLimit  = 128
	debugPagingLimit            = 256
	debugProbeLimit             = 256
	debugRESTLimit              = 128
	debugGatewaySendLimit       = 128
	debugMemberBatchLimit       = 64
	debugRecentMembersLimit     = 512
	debugRecoveryLimit          = 64
	debugChannelAttemptLimit    = 128
)

type debugCollectionTaskSnapshot struct {
	Mode           string    `json:"mode,omitempty"`
	Source         string    `json:"source,omitempty"`
	Running        bool      `json:"running"`
	GuildID        string    `json:"guild_id,omitempty"`
	GuildName      string    `json:"guild_name,omitempty"`
	StartedAt      time.Time `json:"started_at,omitempty"`
	LastStoppedAt  time.Time `json:"last_stopped_at,omitempty"`
	LastStopReason string    `json:"last_stop_reason,omitempty"`
}

type collectionTaskController struct {
	snapshot debugCollectionTaskSnapshot
	cancel   context.CancelFunc
}

type debugGatewayEventRecord struct {
	Time           time.Time                    `json:"time"`
	Stage          string                       `json:"stage,omitempty"`
	Direction      string                       `json:"direction,omitempty"`
	Type           int                          `json:"type"`
	URL            string                       `json:"url,omitempty"`
	MessageType    int                          `json:"message_type,omitempty"`
	PID            int                          `json:"pid,omitempty"`
	ProcessName    string                       `json:"process_name,omitempty"`
	ClientIP       string                       `json:"client_ip,omitempty"`
	PayloadOp      int                          `json:"payload_op,omitempty"`
	PayloadType    string                       `json:"payload_type,omitempty"`
	PayloadSeq     int                          `json:"payload_sequence,omitempty"`
	PayloadPreview string                       `json:"payload_preview,omitempty"`
	RawPreview     string                       `json:"raw_preview,omitempty"`
	DecodedPreview string                       `json:"decoded_preview,omitempty"`
	MemberList     *model.MemberListObservation `json:"member_list,omitempty"`
	ParseError     string                       `json:"parse_error,omitempty"`
	DecodeError    string                       `json:"decode_error,omitempty"`
}

type debugChannelProbeRecord struct {
	ObservedAt      time.Time `json:"observed_at"`
	Source          string    `json:"source,omitempty"`
	Kind            string    `json:"kind,omitempty"`
	GuildID         string    `json:"guild_id,omitempty"`
	GuildName       string    `json:"guild_name,omitempty"`
	ChannelID       string    `json:"channel_id,omitempty"`
	ChannelName     string    `json:"channel_name,omitempty"`
	Attempt         int       `json:"attempt,omitempty"`
	Success         bool      `json:"success"`
	ChannelType     int       `json:"channel_type,omitempty"`
	ResponseGuildID string    `json:"response_guild_id,omitempty"`
	GuildMatched    bool      `json:"guild_matched,omitempty"`
	Reason          string    `json:"reason,omitempty"`
	Error           string    `json:"error,omitempty"`
	ResponsePreview string    `json:"response_preview,omitempty"`
}

type debugRESTRequestRecord struct {
	ObservedAt      time.Time `json:"observed_at"`
	Source          string    `json:"source,omitempty"`
	RequestName     string    `json:"request_name,omitempty"`
	GuildID         string    `json:"guild_id,omitempty"`
	ChannelID       string    `json:"channel_id,omitempty"`
	Success         bool      `json:"success"`
	StatusCode      int       `json:"status_code,omitempty"`
	DurationMS      int64     `json:"duration_ms,omitempty"`
	ResponseBytes   int       `json:"response_bytes,omitempty"`
	Error           string    `json:"error,omitempty"`
	ResponsePreview string    `json:"response_preview,omitempty"`
	Replayable      bool      `json:"replayable"`
}

type debugGatewaySendRecord struct {
	ObservedAt        time.Time `json:"observed_at"`
	Source            string    `json:"source,omitempty"`
	Kind              string    `json:"kind,omitempty"`
	RequestedTheology int       `json:"requested_theology,omitempty"`
	EffectiveTheology int       `json:"effective_theology,omitempty"`
	MessageType       int       `json:"message_type,omitempty"`
	URL               string    `json:"url,omitempty"`
	Bytes             int       `json:"bytes,omitempty"`
	Success           bool      `json:"success"`
	Error             string    `json:"error,omitempty"`
	Payload           string    `json:"payload,omitempty"`
	PayloadPreview    string    `json:"payload_preview,omitempty"`
}

type debugMemberBatchSummary struct {
	ObservedAt     time.Time `json:"observed_at"`
	Count          int       `json:"count"`
	ChannelID      string    `json:"channel_id,omitempty"`
	ChannelName    string    `json:"channel_name,omitempty"`
	ChannelChildID string    `json:"channel_child_id,omitempty"`
	SampleUserIDs  []string  `json:"sample_user_ids,omitempty"`
}

type debugTargetCacheEntry struct {
	GuildID    string                 `json:"guild_id"`
	UsedRules  bool                   `json:"used_rules"`
	ResolvedAt time.Time              `json:"resolved_at"`
	Target     model.CollectionTarget `json:"target"`
}

type debugRuntimeFileRecord struct {
	Path       string    `json:"path"`
	SizeBytes  int64     `json:"size_bytes"`
	ModifiedAt time.Time `json:"modified_at"`
}

type collectorDebugState struct {
	gatewayEvents      *ringBuffer[debugGatewayEventRecord]
	memberListDetails  *ringBuffer[debugMemberListRecord]
	memberObservations *ringBuffer[model.MemberListObservation]
	targetResolutions  *ringBuffer[collectionTargetResolutionDiagnostic]
	paging             *ringBuffer[collectionPagingDiagnostic]
	probes             *ringBuffer[debugChannelProbeRecord]
	restRequests       *ringBuffer[debugRESTRequestRecord]
	gatewaySends       *ringBuffer[debugGatewaySendRecord]
	memberBatches      *ringBuffer[debugMemberBatchSummary]
	recentMembers      *ringBuffer[model.CollectedMember]
	recovery           *ringBuffer[gatewayRecoveryDiagnostic]
	channelAttempts    *ringBuffer[collectionChannelAttemptDiagnostic]
}

type ringBuffer[T any] struct {
	mu    sync.RWMutex
	limit int
	items []T
}

func newCollectorDebugState() *collectorDebugState {
	return &collectorDebugState{
		gatewayEvents:      newRingBuffer[debugGatewayEventRecord](debugGatewayEventLimit),
		memberListDetails:  newRingBuffer[debugMemberListRecord](debugMemberListDetailLimit),
		memberObservations: newRingBuffer[model.MemberListObservation](debugMemberObservationLimit),
		targetResolutions:  newRingBuffer[collectionTargetResolutionDiagnostic](debugTargetResolutionLimit),
		paging:             newRingBuffer[collectionPagingDiagnostic](debugPagingLimit),
		probes:             newRingBuffer[debugChannelProbeRecord](debugProbeLimit),
		restRequests:       newRingBuffer[debugRESTRequestRecord](debugRESTLimit),
		gatewaySends:       newRingBuffer[debugGatewaySendRecord](debugGatewaySendLimit),
		memberBatches:      newRingBuffer[debugMemberBatchSummary](debugMemberBatchLimit),
		recentMembers:      newRingBuffer[model.CollectedMember](debugRecentMembersLimit),
		recovery:           newRingBuffer[gatewayRecoveryDiagnostic](debugRecoveryLimit),
		channelAttempts:    newRingBuffer[collectionChannelAttemptDiagnostic](debugChannelAttemptLimit),
	}
}

func newRingBuffer[T any](limit int) *ringBuffer[T] {
	if limit < 1 {
		limit = 1
	}
	return &ringBuffer[T]{limit: limit}
}

func (r *ringBuffer[T]) Add(item T) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.items = append(r.items, item)
	if len(r.items) > r.limit {
		drop := len(r.items) - r.limit
		r.items = append([]T(nil), r.items[drop:]...)
	}
}

func (r *ringBuffer[T]) Snapshot(limit int) []T {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.items) == 0 {
		return nil
	}
	start := 0
	if limit > 0 && limit < len(r.items) {
		start = len(r.items) - limit
	}
	out := make([]T, len(r.items[start:]))
	copy(out, r.items[start:])
	return out
}

func (r *ringBuffer[T]) Drain(limit int) []T {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.items) == 0 {
		return nil
	}
	start := 0
	if limit > 0 && limit < len(r.items) {
		start = len(r.items) - limit
	}
	out := make([]T, len(r.items[start:]))
	copy(out, r.items[start:])
	r.items = nil
	return out
}

func (r *ringBuffer[T]) Last() (T, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var zero T
	if len(r.items) == 0 {
		return zero, false
	}
	return r.items[len(r.items)-1], true
}

func (r *ringBuffer[T]) Reset() {
	r.mu.Lock()
	r.items = nil
	r.mu.Unlock()
}

func (a *App) ensureDebugState() *collectorDebugState {
	if a.debugState != nil {
		return a.debugState
	}
	a.debugState = newCollectorDebugState()
	return a.debugState
}

func (a *App) setRunContext(ctx context.Context, cancel context.CancelFunc) {
	a.taskMu.Lock()
	a.runCtx = ctx
	a.runCancel = cancel
	a.taskMu.Unlock()
}

func (a *App) clearRunContext() {
	a.taskMu.Lock()
	a.runCtx = nil
	a.runCancel = nil
	a.taskMu.Unlock()
}

func (a *App) currentRunContext() context.Context {
	a.taskMu.RLock()
	defer a.taskMu.RUnlock()

	if a.runCtx != nil {
		return a.runCtx
	}
	return context.Background()
}

func (a *App) requestRuntimeShutdown() {
	a.taskMu.RLock()
	cancel := a.runCancel
	a.taskMu.RUnlock()

	if cancel != nil {
		cancel()
	}
}

func (a *App) noteAutomaticCollectionBlocked(reason string) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()

	snapshot := a.automaticTask.snapshot
	snapshot.Mode = "automatic_collection"
	snapshot.Source = debugSourceAutomatic
	snapshot.Running = false
	snapshot.LastStoppedAt = time.Now()
	snapshot.LastStopReason = reason
	a.automaticTask.snapshot = snapshot
	a.automaticTask.cancel = nil
}

func (a *App) startAutomaticCollection(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)

	a.taskMu.Lock()
	a.automaticTask = collectionTaskController{
		snapshot: debugCollectionTaskSnapshot{
			Mode:      "automatic_collection",
			Source:    debugSourceAutomatic,
			Running:   true,
			StartedAt: time.Now(),
		},
		cancel: cancel,
	}
	a.taskMu.Unlock()

	go func() {
		a.runAutoCollection(ctx)
		a.finishAutomaticCollection(a.deriveCollectionStopReason(ctx.Err()))
	}()
}

func (a *App) beginManualCollection(guildID string, guildName string) (context.Context, error) {
	parent := a.currentRunContext()
	ctx, cancel := context.WithCancel(parent)

	a.taskMu.Lock()
	defer a.taskMu.Unlock()

	if a.automaticTask.snapshot.Running {
		cancel()
		return nil, context.Canceled
	}
	if a.manualTask.snapshot.Running {
		cancel()
		return nil, context.DeadlineExceeded
	}

	a.manualTask = collectionTaskController{
		snapshot: debugCollectionTaskSnapshot{
			Mode:      "manual_single_guild",
			Source:    debugSourceManual,
			Running:   true,
			GuildID:   guildID,
			GuildName: guildName,
			StartedAt: time.Now(),
		},
		cancel: cancel,
	}
	return ctx, nil
}

func (a *App) finishAutomaticCollection(reason string) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()

	snapshot := a.automaticTask.snapshot
	snapshot.Running = false
	snapshot.LastStoppedAt = time.Now()
	if snapshot.LastStopReason == "" {
		snapshot.LastStopReason = reason
	}
	a.automaticTask.snapshot = snapshot
	a.automaticTask.cancel = nil
}

func (a *App) finishManualCollection(reason string) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()

	snapshot := a.manualTask.snapshot
	snapshot.Running = false
	snapshot.LastStoppedAt = time.Now()
	if snapshot.LastStopReason == "" {
		snapshot.LastStopReason = reason
	}
	a.manualTask.snapshot = snapshot
	a.manualTask.cancel = nil
}

func (a *App) cancelCurrentCollection(reason string) (debugCollectionTaskSnapshot, bool) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()

	if a.manualTask.snapshot.Running {
		snapshot := a.manualTask.snapshot
		snapshot.LastStopReason = reason
		a.manualTask.snapshot = snapshot
		if a.manualTask.cancel != nil {
			a.manualTask.cancel()
		}
		return snapshot, true
	}
	if a.automaticTask.snapshot.Running {
		snapshot := a.automaticTask.snapshot
		snapshot.LastStopReason = reason
		a.automaticTask.snapshot = snapshot
		if a.automaticTask.cancel != nil {
			a.automaticTask.cancel()
		}
		return snapshot, true
	}
	return debugCollectionTaskSnapshot{}, false
}

func (a *App) snapshotTaskStates() (debugCollectionTaskSnapshot, debugCollectionTaskSnapshot) {
	a.taskMu.RLock()
	defer a.taskMu.RUnlock()

	return a.automaticTask.snapshot, a.manualTask.snapshot
}

func (a *App) currentCollectionTaskSnapshot() debugCollectionTaskSnapshot {
	autoTask, manualTask := a.snapshotTaskStates()
	switch {
	case manualTask.Running:
		return manualTask
	case autoTask.Running:
		return autoTask
	case !manualTask.LastStoppedAt.IsZero() && manualTask.LastStoppedAt.After(autoTask.LastStoppedAt):
		return manualTask
	default:
		return autoTask
	}
}

func (a *App) automaticCollectionBlockedReason() string {
	autoTask, manualTask := a.snapshotTaskStates()
	if autoTask.Running {
		return ""
	}
	if a.cfg != nil && a.cfg.Runtime.ObservationMode {
		return "observation_mode"
	}
	if manualTask.Running {
		return "manual_debug_collection_running"
	}
	return autoTask.LastStopReason
}

func (a *App) deriveCollectionStopReason(ctxErr error) string {
	if ctxErr != nil {
		if ctxErr == context.Canceled {
			return "canceled"
		}
		return ctxErr.Error()
	}

	progress := a.snapshotCollectionProgress()
	if strings.TrimSpace(progress.LastError) != "" {
		return progress.LastError
	}
	if strings.TrimSpace(progress.RunStatus) != "" {
		return progress.RunStatus
	}
	return "completed"
}

func (a *App) recordGatewayEvent(event model.GatewayEvent) {
	a.ensureDebugState().gatewayEvents.Add(debugGatewayEventFromModel(event))
	if record, ok := buildDebugMemberListRecord(event); ok {
		a.ensureDebugState().memberListDetails.Add(record)
	}
	if event.MemberList != nil {
		a.ensureDebugState().memberObservations.Add(cloneMemberListObservation(*event.MemberList))
	}
}

func (a *App) recordTargetResolutionDiagnostic(diag collectionTargetResolutionDiagnostic) {
	a.ensureDebugState().targetResolutions.Add(diag)
}

func (a *App) recordCollectionPagingDiagnostic(diag collectionPagingDiagnostic) {
	a.ensureDebugState().paging.Add(diag)
}

func (a *App) recordChannelProbe(record debugChannelProbeRecord) {
	a.ensureDebugState().probes.Add(record)
}

func (a *App) recordRESTRequest(record debugRESTRequestRecord) {
	a.ensureDebugState().restRequests.Add(record)
}

func (a *App) recordGatewaySend(record debugGatewaySendRecord) {
	a.ensureDebugState().gatewaySends.Add(record)
}

func (a *App) recordGatewayRecovery(diag gatewayRecoveryDiagnostic) {
	a.ensureDebugState().recovery.Add(diag)
}

func (a *App) recordCollectionChannelAttempt(diag collectionChannelAttemptDiagnostic) {
	a.ensureDebugState().channelAttempts.Add(diag)
}

func (a *App) recordMemberBatch(members []model.CollectedMember) {
	if len(members) == 0 {
		return
	}

	sample := make([]string, 0, minInt(len(members), 10))
	for _, member := range members {
		if member.DiscordUserID != "" && len(sample) < 10 {
			sample = append(sample, member.DiscordUserID)
		}
		a.ensureDebugState().recentMembers.Add(member)
	}

	first := members[0]
	a.ensureDebugState().memberBatches.Add(debugMemberBatchSummary{
		ObservedAt:     time.Now(),
		Count:          len(members),
		ChannelID:      first.ChannelID,
		ChannelName:    first.ChannelName,
		ChannelChildID: first.ChannelChildID,
		SampleUserIDs:  sample,
	})
}

func (a *App) resetDebugState() {
	state := a.ensureDebugState()
	state.gatewayEvents.Reset()
	state.memberListDetails.Reset()
	state.memberObservations.Reset()
	state.targetResolutions.Reset()
	state.paging.Reset()
	state.probes.Reset()
	state.restRequests.Reset()
	state.gatewaySends.Reset()
	state.memberBatches.Reset()
	state.recentMembers.Reset()
	state.recovery.Reset()
	state.channelAttempts.Reset()

	a.targetCacheMu.Lock()
	a.targetCache = make(map[string]targetCacheEntry)
	a.targetCacheMu.Unlock()

	if a.gateway != nil {
		a.gateway.SetCollectionTarget(model.CollectionTarget{})
	}
	a.drainCollectionEvents()
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		effectiveProxyPort := progress.EffectiveProxyPort
		effectiveDebugPort := progress.EffectiveDebugPort
		observationMode := progress.ObservationMode
		*progress = model.CollectionProgress{
			ObservationMode:    observationMode,
			RunStatus:          "idle",
			EffectiveProxyPort: effectiveProxyPort,
			EffectiveDebugPort: effectiveDebugPort,
			UpdatedAt:          time.Now(),
		}
	})
}

func (a *App) SnapshotDebugState() map[string]any {
	autoTask, manualTask := a.snapshotTaskStates()

	return map[string]any{
		"collector_state":                     a.snapshotCollectorState(),
		"collector_history":                   a.snapshotCollectorHistory(),
		"observation_mode":                    a.cfg != nil && a.cfg.Runtime.ObservationMode,
		"automatic_collection_running":        autoTask.Running,
		"automatic_collection_blocked_reason": a.automaticCollectionBlockedReason(),
		"automatic_collection":                autoTask,
		"manual_collection":                   manualTask,
		"session_context":                     a.snapshotSessionContext(),
		"session_diagnostics":                 a.snapshotSessionDiagnostics(),
		"gateway_diagnostics":                 a.snapshotGatewayDiagnostics(),
		"gateway_session_state":               a.snapshotGatewaySessionState(),
		"gateway_guilds":                      a.snapshotGatewayGuilds(),
		"backend_session":                     a.snapshotBackendSession(),
		"backend_diagnostics":                 a.snapshotBackendDiagnostics(),
		"collection_progress":                 a.snapshotCollectionProgress(),
		"collection_target":                   a.snapshotCurrentCollectionTarget(),
		"upload_queue_status":                 a.snapshotUploadQueueStatus(),
		"run_summary":                         a.snapshotRunSummary(),
		"debug_api": map[string]any{
			"enabled":          a.cfg != nil && a.cfg.DebugAPIEnabled(),
			"listen":           a.debugAPIListen(),
			"token_configured": a.cfg != nil && strings.TrimSpace(a.cfg.Runtime.DebugAPIToken) != "",
			"allow_mutation":   a.cfg != nil && a.cfg.Runtime.DebugAPIAllowMutation,
		},
	}
}

func (a *App) SnapshotCollectionCurrent() map[string]any {
	return map[string]any{
		"task":                                a.currentCollectionTaskSnapshot(),
		"progress":                            a.snapshotCollectionProgress(),
		"target":                              a.snapshotCurrentCollectionTarget(),
		"observation_mode":                    a.cfg != nil && a.cfg.Runtime.ObservationMode,
		"automatic_collection_running":        a.snapshotAutomaticRunning(),
		"automatic_collection_blocked_reason": a.automaticCollectionBlockedReason(),
	}
}

func (a *App) SnapshotTargetState() map[string]any {
	state := a.ensureDebugState()
	return map[string]any{
		"current_target":          a.snapshotCurrentCollectionTarget(),
		"cached_targets":          a.snapshotTargetCacheEntries(),
		"last_resolution":         snapshotLast(state.targetResolutions),
		"recent_resolutions":      state.targetResolutions.Snapshot(20),
		"probe_history":           state.probes.Snapshot(50),
		"recent_channel_attempts": state.channelAttempts.Snapshot(20),
	}
}

func (a *App) SnapshotPagingState() map[string]any {
	state := a.ensureDebugState()
	progress := a.snapshotCollectionProgress()
	return map[string]any{
		"current": map[string]any{
			"phase":                        progress.Phase,
			"guild_phase":                  progress.GuildPhase,
			"channel_phase":                progress.ChannelPhase,
			"current_range_start":          progress.CurrentRangeStart,
			"current_range_end":            progress.CurrentRangeEnd,
			"current_base_range_start":     progress.CurrentBaseRangeStart,
			"current_base_range_end":       progress.CurrentBaseRangeEnd,
			"next_expected_range_start":    progress.NextExpectedRangeStart,
			"next_expected_range_end":      progress.NextExpectedRangeEnd,
			"current_online_count":         progress.CurrentOnlineCount,
			"last_subscription":            progress.LastSubscription,
			"last_subscription_ranges":     progress.LastSubscriptionRanges,
			"last_effective_update_ranges": progress.LastEffectiveUpdateRanges,
			"member_pages_confirmed":       progress.MemberPagesConfirmed,
			"maintenance_count":            progress.MaintenanceCount,
			"stall_count":                  progress.StallCount,
			"tail_candidate":               progress.TailCandidate,
			"last_round_trip_ms":           progress.LastRoundTripMS,
			"next_page_delay_ms":           progress.NextPageDelayMS,
			"paging_delay_reason":          progress.PagingDelayReason,
			"recovery_state":               progress.RecoveryState,
			"recovery_attempts":            progress.RecoveryAttempts,
		},
		"recent_paging":       state.paging.Snapshot(50),
		"recent_recovery":     state.recovery.Snapshot(20),
		"recent_observations": state.memberObservations.Snapshot(30),
	}
}

func (a *App) SnapshotGatewayConnections() map[string]any {
	state := a.ensureDebugState()
	return map[string]any{
		"session_state":     a.snapshotGatewaySessionState(),
		"active_connection": a.snapshotActiveGatewayConnection(),
		"guilds":            a.snapshotGatewayGuilds(),
		"recent_sends":      state.gatewaySends.Snapshot(30),
		"recent_events":     state.gatewayEvents.Snapshot(30),
	}
}

func (a *App) SnapshotRecentMembers(limit int) map[string]any {
	state := a.ensureDebugState()
	return map[string]any{
		"recent_batches":      state.memberBatches.Snapshot(20),
		"recent_items":        state.recentMembers.Snapshot(limit),
		"recent_observations": state.memberObservations.Snapshot(20),
	}
}

func (a *App) SnapshotRESTDebugHistory(limit int) map[string]any {
	state := a.ensureDebugState()
	return map[string]any{
		"requests":        state.restRequests.Snapshot(limit),
		"last_request":    snapshotLast(state.restRequests),
		"last_replayable": a.lastReplayableRESTRequest(),
	}
}

func (a *App) SnapshotProbeHistory(limit int) []debugChannelProbeRecord {
	return a.ensureDebugState().probes.Snapshot(limit)
}

func (a *App) SnapshotGatewaySendHistory(limit int) []debugGatewaySendRecord {
	return a.ensureDebugState().gatewaySends.Snapshot(limit)
}

func (a *App) DrainGatewayEventHistory(limit int) []debugGatewayEventRecord {
	return a.ensureDebugState().gatewayEvents.Drain(limit)
}

func (a *App) SnapshotRuntimeFiles(limit int) ([]debugRuntimeFileRecord, error) {
	root := a.runtimePath()
	entries := make([]debugRuntimeFileRecord, 0, 64)

	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entries = append(entries, debugRuntimeFileRecord{
			Path:       filepath.ToSlash(relative),
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ModifiedAt.Equal(entries[j].ModifiedAt) {
			return entries[i].Path < entries[j].Path
		}
		return entries[i].ModifiedAt.After(entries[j].ModifiedAt)
	})
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

func (a *App) debugAPIListen() string {
	if a.cfg == nil {
		return ""
	}
	return a.cfg.Runtime.DebugAPIListen
}

func (a *App) snapshotCollectorState() model.CollectorState {
	if a.collectorEngine == nil {
		return ""
	}
	return a.collectorEngine.State()
}

func (a *App) snapshotCollectorHistory() []model.StateTransition {
	if a.collectorEngine == nil {
		return nil
	}
	return a.collectorEngine.History()
}

func (a *App) snapshotSessionContext() model.SessionContext {
	if a.sessionMgr == nil {
		return model.SessionContext{}
	}
	return a.sessionMgr.Snapshot()
}

func (a *App) snapshotSessionDiagnostics() model.SessionDiagnostics {
	if a.sessionMgr == nil {
		return model.SessionDiagnostics{}
	}
	return a.sessionMgr.Diagnostics()
}

func (a *App) snapshotGatewayDiagnostics() model.GatewayDiagnostics {
	if a.gateway == nil {
		return model.GatewayDiagnostics{}
	}
	return a.gateway.Diagnostics()
}

func (a *App) snapshotGatewaySessionState() model.GatewaySessionState {
	if a.gateway == nil {
		return model.GatewaySessionState{}
	}
	return a.gateway.SessionState()
}

func (a *App) snapshotGatewayGuilds() []model.GatewayGuild {
	if a.gateway == nil {
		return nil
	}
	return a.gateway.Guilds()
}

func (a *App) snapshotActiveGatewayConnection() *model.GatewayConnection {
	if a.gateway == nil {
		return nil
	}
	if conn, ok := a.gateway.ActiveConnection(); ok {
		return &conn
	}
	state := a.gateway.SessionState()
	return state.ActiveConnection
}

func (a *App) snapshotCurrentCollectionTarget() model.CollectionTarget {
	if a.gateway != nil {
		if target := a.gateway.CollectionTarget(); target.GuildID != "" || target.ChildChannelID != "" {
			return target
		}
	}

	progress := a.snapshotCollectionProgress()
	return model.CollectionTarget{
		GuildID:          progress.CurrentGuildID,
		GuildName:        progress.CurrentGuildName,
		ChildChannelID:   progress.CurrentChildID,
		ChildChannelName: progress.CurrentChildName,
		UpdatedAt:        progress.UpdatedAt,
	}
}

func (a *App) snapshotCollectionProgress() model.CollectionProgress {
	a.collectionMu.RLock()
	defer a.collectionMu.RUnlock()
	return a.collectionState
}

func (a *App) snapshotRunSummary() model.CollectionRunSummary {
	a.runSummaryMu.RLock()
	defer a.runSummaryMu.RUnlock()
	return a.runSummary
}

func (a *App) snapshotUploadQueueStatus() model.UploadQueueStatus {
	a.uploadQueueMu.RLock()
	defer a.uploadQueueMu.RUnlock()
	return a.uploadStatus
}

func (a *App) snapshotBackendSession() *model.BackendSession {
	a.backendMu.RLock()
	defer a.backendMu.RUnlock()
	if a.backendSession == nil {
		return nil
	}
	copy := *a.backendSession
	return &copy
}

func (a *App) snapshotBackendDiagnostics() model.BackendDiagnostics {
	if a.backendClient == nil {
		return model.BackendDiagnostics{}
	}
	return a.backendClient.Diagnostics()
}

func (a *App) snapshotTargetCacheEntries() []debugTargetCacheEntry {
	a.targetCacheMu.RLock()
	defer a.targetCacheMu.RUnlock()

	if len(a.targetCache) == 0 {
		return nil
	}
	entries := make([]debugTargetCacheEntry, 0, len(a.targetCache))
	for guildID, entry := range a.targetCache {
		entries = append(entries, debugTargetCacheEntry{
			GuildID:    guildID,
			UsedRules:  entry.UsedRules,
			ResolvedAt: entry.ResolvedAt,
			Target:     entry.Target,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ResolvedAt.Equal(entries[j].ResolvedAt) {
			return entries[i].GuildID < entries[j].GuildID
		}
		return entries[i].ResolvedAt.After(entries[j].ResolvedAt)
	})
	return entries
}

func (a *App) snapshotAutomaticRunning() bool {
	autoTask, _ := a.snapshotTaskStates()
	return autoTask.Running
}

func (a *App) lastReplayableRESTRequest() *debugRESTRequestRecord {
	state := a.ensureDebugState()
	records := state.restRequests.Snapshot(0)
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].Replayable {
			record := records[i]
			return &record
		}
	}
	return nil
}

func debugGatewayEventFromModel(event model.GatewayEvent) debugGatewayEventRecord {
	record := debugGatewayEventRecord{
		Time:           event.Time,
		Stage:          event.Stage,
		Direction:      event.Direction,
		Type:           event.Type,
		URL:            event.URL,
		MessageType:    event.MessageType,
		PID:            event.PID,
		ProcessName:    event.ProcessName,
		ClientIP:       event.ClientIP,
		PayloadOp:      event.Payload.Op,
		PayloadType:    event.Payload.Type,
		PayloadSeq:     event.Payload.Sequence,
		PayloadPreview: previewJSON(event.Payload.Data, debugPreviewLimit),
		RawPreview:     previewBytes(event.RawBody, debugPreviewLimit),
		DecodedPreview: previewBytes(event.DecodedBody, debugPreviewLimit),
		ParseError:     event.ParseError,
		DecodeError:    event.DecodeError,
	}
	if event.MemberList != nil {
		observation := cloneMemberListObservation(*event.MemberList)
		record.MemberList = &observation
	}
	return record
}

func cloneMemberListObservation(value model.MemberListObservation) model.MemberListObservation {
	value.Ranges = cloneMemberListRanges(value.Ranges)
	return value
}

func previewJSON(raw []byte, limit int) string {
	if len(raw) == 0 {
		return ""
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err == nil {
		return truncatePreview(compact.String(), limit)
	}
	return previewBytes(raw, limit)
}

func previewBytes(raw []byte, limit int) string {
	if len(raw) == 0 {
		return ""
	}
	return truncatePreview(strings.ToValidUTF8(string(raw), ""), limit)
}

func truncatePreview(value string, limit int) string {
	if limit < 1 || len(value) <= limit {
		return value
	}
	return value[:limit] + "...(truncated)"
}

func snapshotLast[T any](buffer *ringBuffer[T]) *T {
	value, ok := buffer.Last()
	if !ok {
		return nil
	}
	return &value
}

func minInt(aValue int, bValue int) int {
	if aValue < bValue {
		return aValue
	}
	return bValue
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
