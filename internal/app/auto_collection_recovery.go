package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"discord_manager/internal/discord/rest"
	"discord_manager/internal/model"
)

type gatewayRecoveryDiagnostic struct {
	ObservedAt       time.Time                  `json:"observed_at"`
	Source           string                     `json:"source,omitempty"`
	GuildID          string                     `json:"guild_id,omitempty"`
	GuildName        string                     `json:"guild_name,omitempty"`
	ChildChannelID   string                     `json:"child_channel_id,omitempty"`
	Attempt          int                        `json:"attempt,omitempty"`
	Status           string                     `json:"status,omitempty"`
	Error            string                     `json:"error,omitempty"`
	WaitMS           int64                      `json:"wait_ms,omitempty"`
	ReplayDelayMS    int64                      `json:"replay_delay_ms,omitempty"`
	SessionStatus    model.GatewaySessionStatus `json:"session_status,omitempty"`
	LastDisconnectAt string                     `json:"last_disconnect_at,omitempty"`
	LastReconnectAt  string                     `json:"last_reconnect_at,omitempty"`
	Subscription     string                     `json:"subscription,omitempty"`
}

func (a *App) readyGatewayConnection() (model.GatewayConnection, bool) {
	state := a.gateway.SessionState()
	if state.Status == model.GatewaySessionStatusReady && state.ActiveConnection != nil && state.ActiveConnection.Theology != 0 {
		return *state.ActiveConnection, true
	}
	if conn, ok := a.gateway.ActiveConnection(); ok && len(a.gateway.Guilds()) > 0 && state.LastReadyAt != nil {
		return conn, true
	}
	if conn, ok := a.gateway.ActiveConnection(); ok && a.hasUsableGatewayTraffic(conn, state) {
		return conn, true
	}
	return model.GatewayConnection{}, false
}

func (a *App) hasUsableGatewayTraffic(conn model.GatewayConnection, state model.GatewaySessionState) bool {
	diag := a.gateway.Diagnostics()
	if diag.ParsedPayloadCount == 0 {
		return false
	}
	if diag.LastEventAt == nil || diag.LastEventAt.Before(conn.UpdatedAt) {
		return false
	}
	if state.ActiveConnection != nil && state.ActiveConnection.Theology != 0 && state.ActiveConnection.Theology != conn.Theology {
		return false
	}
	return true
}

func (a *App) waitForGatewayReady(ctx context.Context, timeout time.Duration) (model.GatewayConnection, error) {
	if conn, ok := a.readyGatewayConnection(); ok {
		return conn, nil
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		if conn, ok := a.readyGatewayConnection(); ok {
			return conn, nil
		}
		a.syncCollectionGatewayState()

		select {
		case <-ctx.Done():
			return model.GatewayConnection{}, ctx.Err()
		case <-timer.C:
			state := a.gateway.SessionState()
			return model.GatewayConnection{}, fmt.Errorf("gateway ready state not available within %s (status=%s)", timeout, state.Status)
		case <-ticker.C:
		}
	}
}

func (a *App) syncCollectionGatewayState() {
	state := a.gateway.SessionState()
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.LastDisconnectAt = formatTimePtr(state.LastDisconnectAt)
		progress.LastReconnectAt = formatTimePtr(state.LastReconnectAt)
		if state.Status == model.GatewaySessionStatusRecovering || state.Status == model.GatewaySessionStatusConnecting {
			progress.RecoveryState = string(state.Status)
		}
		progress.UpdatedAt = time.Now()
	})
}

func (a *App) cachedCollectionTarget(guildID string) (model.CollectionTarget, bool, bool) {
	a.targetCacheMu.RLock()
	entry, ok := a.targetCache[guildID]
	a.targetCacheMu.RUnlock()
	if !ok {
		return model.CollectionTarget{}, false, false
	}
	if time.Since(entry.ResolvedAt) > a.cfg.TargetCacheTTL() {
		return model.CollectionTarget{}, false, false
	}
	return entry.Target, entry.UsedRules, true
}

func (a *App) storeCollectionTarget(guildID string, target model.CollectionTarget, usedRules bool) {
	a.targetCacheMu.Lock()
	if a.targetCache == nil {
		a.targetCache = make(map[string]targetCacheEntry)
	}
	a.targetCache[guildID] = targetCacheEntry{
		Target:     target,
		UsedRules:  usedRules,
		ResolvedAt: time.Now(),
	}
	a.targetCacheMu.Unlock()
}

func (a *App) retryRESTRequest(ctx context.Context, operation string, fn func(context.Context) ([]byte, error)) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= a.cfg.Runtime.RestRetryLimit; attempt++ {
		body, err := fn(ctx)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !isRetryableRESTError(err) || attempt >= a.cfg.Runtime.RestRetryLimit {
			return nil, err
		}
		delay := restRetryDelay(attempt)
		a.logger.Debug("collection", "retrying REST request", "operation", operation, "attempt", attempt+1, "delay_ms", delay.Milliseconds(), "error", err.Error())
		if err := waitForPagingDelay(ctx, delay); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func (a *App) retryChannelProbe(ctx context.Context, channelID string) (bool, []byte, error) {
	var (
		lastBody []byte
		lastErr  error
	)
	for attempt := 0; attempt <= a.cfg.Runtime.RestRetryLimit; attempt++ {
		ok, body, err := a.restClient.ProbeChannel(ctx, channelID)
		if err == nil {
			return ok, body, nil
		}
		lastBody = body
		lastErr = err
		if !isRetryableRESTError(err) || attempt >= a.cfg.Runtime.RestRetryLimit {
			return false, lastBody, err
		}
		delay := restRetryDelay(attempt)
		a.logger.Debug("collection", "retrying channel probe", "channel_id", channelID, "attempt", attempt+1, "delay_ms", delay.Milliseconds(), "error", err.Error())
		if err := waitForPagingDelay(ctx, delay); err != nil {
			return false, lastBody, err
		}
	}
	return false, lastBody, lastErr
}

func isRetryableRESTError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var requestErr *rest.RequestError
	if errors.As(err, &requestErr) {
		return requestErr.StatusCode == 429 || requestErr.StatusCode >= 500
	}

	return strings.Contains(err.Error(), "do request") || strings.Contains(err.Error(), "connection reset")
}

func restRetryDelay(attempt int) time.Duration {
	delay := 500 * time.Millisecond
	for i := 0; i < attempt; i++ {
		delay *= 2
		if delay >= 5*time.Second {
			return 5 * time.Second
		}
	}
	return delay
}

func (a *App) recoverGuildCollection(ctx context.Context, state *guildCollectionState, cause error) error {
	if state.LastSubscription == "" {
		return cause
	}
	if state.RecoveryStartedAt.IsZero() {
		state.RecoveryStartedAt = time.Now()
	}
	if elapsed := time.Since(state.RecoveryStartedAt); elapsed >= a.cfg.GatewayRecoveryTimeout() {
		return fmt.Errorf("gateway recovery timed out after %s: %w", a.cfg.GatewayRecoveryTimeout(), cause)
	}

	state.RecoveryAttempts++
	waitBudget := minDuration(a.cfg.GatewayReconnectWait(), a.cfg.GatewayRecoveryTimeout()-time.Since(state.RecoveryStartedAt))
	sessionState := a.gateway.SessionState()
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.GuildPhase = "recovering"
		progress.RecoveryState = "recovering"
		progress.RecoveryAttempts = state.RecoveryAttempts
		progress.LastError = cause.Error()
		progress.LastDisconnectAt = formatTimePtr(sessionState.LastDisconnectAt)
		progress.LastReconnectAt = formatTimePtr(sessionState.LastReconnectAt)
		progress.RunStatus = "recovering"
		progress.UpdatedAt = time.Now()
	})

	diag := gatewayRecoveryDiagnostic{
		ObservedAt:       time.Now(),
		Source:           state.Source,
		GuildID:          state.Target.GuildID,
		GuildName:        state.Target.GuildName,
		ChildChannelID:   state.Target.ChildChannelID,
		Attempt:          state.RecoveryAttempts,
		Status:           "waiting",
		Error:            cause.Error(),
		WaitMS:           waitBudget.Milliseconds(),
		SessionStatus:    sessionState.Status,
		LastDisconnectAt: formatTimePtr(sessionState.LastDisconnectAt),
		LastReconnectAt:  formatTimePtr(sessionState.LastReconnectAt),
		Subscription:     state.LastSubscription,
	}
	if err := a.appendGatewayRecoveryDiagnostic(diag); err != nil {
		a.logger.Warn("runtime", "failed to persist gateway recovery diagnostic", "guild_id", state.Target.GuildID, "error", err.Error())
	}

	conn, err := a.waitForGatewayReady(ctx, waitBudget)
	if err != nil {
		diag.ObservedAt = time.Now()
		diag.Status = "wait_failed"
		diag.Error = err.Error()
		_ = a.appendGatewayRecoveryDiagnostic(diag)
		return err
	}

	replayDelay := a.calculatePagingDelay(pagingDelayReasonPostReconnect, calculateRoundTrip(state.LastSubscriptionSentAt, time.Now()))
	if err := waitForPagingDelay(ctx, replayDelay); err != nil {
		return err
	}

	theology, err := a.sendSubscription(ctx, conn.Theology, state.LastSubscription)
	if err != nil {
		diag.ObservedAt = time.Now()
		diag.Status = "replay_failed"
		diag.Error = err.Error()
		diag.ReplayDelayMS = replayDelay.Milliseconds()
		_ = a.appendGatewayRecoveryDiagnostic(diag)
		return err
	}

	state.Target.Theology = theology
	state.LastSubscriptionSentAt = time.Now()
	state.PendingDelayReason = pagingDelayReasonPostReconnect

	sessionState = a.gateway.SessionState()
	a.syncCollectionProgressWithState(state, nil, 0, "paging")
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.RecoveryState = "recovered"
		progress.LastReconnectAt = formatTimePtr(sessionState.LastReconnectAt)
		progress.LastDisconnectAt = formatTimePtr(sessionState.LastDisconnectAt)
		progress.RunStatus = "running"
		progress.UpdatedAt = time.Now()
	})
	a.updateRunSummary(func(summary *model.CollectionRunSummary) {
		summary.RecoveryCount++
		summary.UpdatedAt = time.Now()
	})

	diag.ObservedAt = time.Now()
	diag.Status = "replayed"
	diag.Error = ""
	diag.ReplayDelayMS = replayDelay.Milliseconds()
	diag.LastReconnectAt = formatTimePtr(sessionState.LastReconnectAt)
	diag.SessionStatus = sessionState.Status
	_ = a.appendGatewayRecoveryDiagnostic(diag)
	_ = a.appendCollectionPagingDiagnostic(collectionPagingDiagnostic{
		ObservedAt:          time.Now(),
		Source:              state.Source,
		GuildID:             state.Target.GuildID,
		GuildName:           state.Target.GuildName,
		ChildChannelID:      state.Target.ChildChannelID,
		ChildChannelName:    state.Target.ChildChannelName,
		Phase:               string(state.Phase),
		Trigger:             pagingTriggerReplayAfterRecover,
		RequestedStart:      state.LastRequestedStart,
		DelayMS:             replayDelay.Milliseconds(),
		Reason:              pagingDelayReasonPostReconnect,
		HighestConfirmedEnd: state.HighestConfirmedRangeEnd,
		TailCandidate:       state.TailCandidate,
		RequestedRanges:     cloneMemberListRanges(state.LastSubscriptionRanges),
	})
	return nil
}

func (a *App) shouldRecoverFromError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errMemberListSignalTimeout) || strings.Contains(err.Error(), "timed out waiting for member list update") {
		state := a.gateway.SessionState()
		return state.Status == model.GatewaySessionStatusRecovering || state.Status == model.GatewaySessionStatusConnecting || state.Status == model.GatewaySessionStatusDisconnected
	}
	return strings.Contains(err.Error(), "not available") || strings.Contains(err.Error(), "gateway ready state not available")
}

func (a *App) appendGatewayRecoveryDiagnostic(diag gatewayRecoveryDiagnostic) error {
	a.recordGatewayRecovery(diag)
	if err := a.appendRuntimeJSONLine("gateway-recovery.ndjson", diag); err != nil {
		return err
	}
	a.notifyRuntimeChanged("gateway_recovery")
	return nil
}

func formatTimePtr(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func minDuration(aValue time.Duration, bValue time.Duration) time.Duration {
	if aValue < bValue {
		return aValue
	}
	return bValue
}
