package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"discord_manager/internal/model"
)

func (a *App) sendGatewayMessage(ctx context.Context, theology int, messageType int, data []byte, source string, kind string) (int, error) {
	record := debugGatewaySendRecord{
		ObservedAt:        time.Now(),
		Source:            source,
		Kind:              kind,
		RequestedTheology: theology,
		MessageType:       messageType,
		Bytes:             len(data),
		Payload:           strings.ToValidUTF8(string(data), ""),
		PayloadPreview:    previewBytes(data, debugPreviewLimit),
	}

	if a.proxySvc == nil {
		record.Error = "proxy service is not initialized"
		a.recordGatewaySend(record)
		return 0, errors.New(record.Error)
	}

	if theology != 0 {
		if err := a.proxySvc.SendWebSocketToServer(theology, messageType, data); err == nil {
			record.Success = true
			record.EffectiveTheology = theology
			record.URL = activeGatewayURLForTheology(a.snapshotActiveGatewayConnection(), theology)
			a.recordGatewaySend(record)
			return theology, nil
		} else if !strings.Contains(err.Error(), "is not available") {
			record.Error = err.Error()
			record.EffectiveTheology = theology
			record.URL = activeGatewayURLForTheology(a.snapshotActiveGatewayConnection(), theology)
			a.recordGatewaySend(record)
			return theology, err
		}
	}

	conn, err := a.waitForGatewayReady(ctx, 60*time.Second)
	if err != nil {
		record.Error = err.Error()
		a.recordGatewaySend(record)
		return 0, err
	}

	record.EffectiveTheology = conn.Theology
	record.URL = conn.URL
	if err := a.proxySvc.SendWebSocketToServer(conn.Theology, messageType, data); err != nil {
		record.Error = err.Error()
		a.recordGatewaySend(record)
		return conn.Theology, err
	}

	record.Success = true
	a.recordGatewaySend(record)
	return conn.Theology, nil
}

func (a *App) startSingleGuildDebugCollection(guildID string) (debugCollectionTaskSnapshot, error) {
	guildID = strings.TrimSpace(guildID)
	if guildID == "" {
		return debugCollectionTaskSnapshot{}, fmt.Errorf("guild_id is required")
	}

	autoTask, manualTask := a.snapshotTaskStates()
	if autoTask.Running {
		return debugCollectionTaskSnapshot{}, fmt.Errorf("automatic collection is already running")
	}
	if manualTask.Running {
		return debugCollectionTaskSnapshot{}, fmt.Errorf("manual debug collection is already running")
	}

	guild, _ := a.lookupGatewayGuild(guildID)
	ctx, err := a.beginManualCollection(guildID, guild.Name)
	if err != nil {
		return debugCollectionTaskSnapshot{}, fmt.Errorf("manual debug collection could not be started")
	}
	snapshot := a.currentCollectionTaskSnapshot()

	go func() {
		reason := "completed"
		if err := a.runSingleGuildDebugCollection(ctx, guildID); err != nil {
			reason = err.Error()
		} else if ctx.Err() != nil {
			reason = a.deriveCollectionStopReason(ctx.Err())
		}
		a.finishManualCollection(reason)
	}()

	return snapshot, nil
}

func (a *App) runSingleGuildDebugCollection(ctx context.Context, guildID string) error {
	conn, err := a.waitForGatewayReady(ctx, 60*time.Second)
	if err != nil {
		return err
	}

	guild, err := a.loadDebugGuild(ctx, guildID)
	if err != nil {
		return err
	}
	a.updateManualTaskGuildName(guild.Name)

	target, usedRulesChannel, err := a.resolveCollectionTargetWithSource(ctx, guild, debugSourceManual)
	if err != nil {
		return err
	}
	if len(target.Candidates) == 0 {
		return fmt.Errorf("no active child channel candidates resolved")
	}

	target.Theology = conn.Theology
	target.UpdatedAt = time.Now()
	a.gateway.SetCollectionTarget(target)
	if err := a.writeRuntimeJSON("collection-target.json", target); err != nil {
		a.logger.Warn("runtime", "failed to persist debug collection target", "guild_id", guild.ID, "error", err.Error())
	}

	selected := target.Candidates[0]
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.Running = true
		progress.ObservationMode = a.cfg.Runtime.ObservationMode
		progress.RunStatus = "debug_manual"
		progress.GuildPhase = "collecting"
		progress.ChannelPhase = "starting"
		progress.CurrentGuildID = guild.ID
		progress.CurrentGuildName = guild.Name
		progress.CurrentGuildChannelTotal = len(target.Candidates)
		progress.CurrentGuildChannelIndex = 1
		progress.CurrentChildID = selected.ID
		progress.CurrentChildName = selected.Name
		progress.CurrentChannelType = selected.Type
		progress.CurrentChannelLastMessage = selected.LastMessageID
		progress.CurrentChannelAttempt = 1
		progress.UsedRulesChannelID = usedRulesChannel
		progress.ActiveGatewayConnID = target.Theology
		progress.LastError = ""
		progress.UpdatedAt = time.Now()
	})

	startedAt := time.Now()
	result, err := a.collectGuildWithSource(ctx, target, debugSourceManual)
	durationMS := time.Since(startedAt).Milliseconds()
	diag := collectionChannelAttemptDiagnostic{
		ObservedAt:         time.Now(),
		Source:             debugSourceManual,
		GuildID:            guild.ID,
		GuildName:          guild.Name,
		ChannelID:          selected.ID,
		ChannelName:        selected.Name,
		ChannelType:        selected.Type,
		LastMessageID:      selected.LastMessageID,
		QueueIndex:         1,
		QueueTotal:         len(target.Candidates),
		Attempt:            1,
		FirstValidSignalAt: formatTime(result.FirstValidSignalAt),
		MembersObserved:    result.MembersObserved,
		MemberPages:        result.MemberPages,
		MaintenanceCount:   result.MaintenanceCount,
		StallCount:         result.StallCount,
		LastRangeStart:     result.LastValidRangeStart,
		LastRangeEnd:       result.LastValidRangeEnd,
		DurationMS:         durationMS,
	}

	if err != nil {
		diag.Result = "failed"
		diag.FailureReason = err.Error()
		_ = a.appendCollectionChannelAttemptDiagnostic(diag)
		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.Running = false
			progress.RunStatus = "debug_manual_failed"
			progress.GuildPhase = "failed"
			progress.ChannelPhase = "failed"
			progress.LastError = err.Error()
			progress.UpdatedAt = time.Now()
		})
		return err
	}

	diag.Result = "success"
	_ = a.appendCollectionChannelAttemptDiagnostic(diag)
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.Running = false
		progress.RunStatus = "debug_manual_completed"
		progress.GuildPhase = "completed"
		progress.ChannelPhase = "completed"
		progress.MemberPagesConfirmed = result.MemberPages
		progress.MaintenanceCount = result.MaintenanceCount
		progress.StallCount = result.StallCount
		progress.LastError = ""
		progress.UpdatedAt = time.Now()
	})
	return nil
}

func (a *App) lookupGatewayGuild(guildID string) (model.GatewayGuild, bool) {
	for _, guild := range a.snapshotGatewayGuilds() {
		if guild.ID == guildID {
			return guild, true
		}
	}
	return model.GatewayGuild{}, false
}

func (a *App) loadDebugGuild(ctx context.Context, guildID string) (model.GatewayGuild, error) {
	if guild, ok := a.lookupGatewayGuild(guildID); ok {
		return guild, nil
	}

	body, err := a.debugGetGuild(ctx, guildID)
	if err != nil {
		return model.GatewayGuild{}, err
	}
	metadata := extractGuildMetadata(body)
	if metadata.ID == "" {
		return model.GatewayGuild{ID: guildID}, nil
	}
	return metadata, nil
}

func (a *App) updateManualTaskGuildName(guildName string) {
	if strings.TrimSpace(guildName) == "" {
		return
	}
	a.taskMu.Lock()
	if a.manualTask.snapshot.Running {
		a.manualTask.snapshot.GuildName = guildName
	}
	a.taskMu.Unlock()
}

func (a *App) latestSubscriptionPayload() string {
	sends := a.SnapshotGatewaySendHistory(0)
	for i := len(sends) - 1; i >= 0; i-- {
		if strings.Contains(sends[i].Kind, "subscription") && strings.TrimSpace(sends[i].Payload) != "" {
			return sends[i].Payload
		}
	}
	progress := a.snapshotCollectionProgress()
	return progress.LastSubscription
}

func activeGatewayURLForTheology(conn *model.GatewayConnection, theology int) string {
	if conn == nil {
		return ""
	}
	if theology != 0 && conn.Theology != theology {
		return ""
	}
	return conn.URL
}

func (a *App) debugGetGuild(ctx context.Context, guildID string) ([]byte, error) {
	if client, ok := a.restClient.(*trackedDiscordRESTClient); ok {
		return client.DebugGetGuild(ctx, guildID, debugSourceManual)
	}

	startedAt := time.Now()
	body, err := a.restClient.GetGuild(ctx, guildID)
	a.recordRESTRequest(buildDebugRESTRecord(startedAt, debugSourceManual, "get_guild", guildID, "", body, err))
	return body, err
}

func (a *App) debugGetGuildChannels(ctx context.Context, guildID string) ([]byte, error) {
	if client, ok := a.restClient.(*trackedDiscordRESTClient); ok {
		return client.DebugGetGuildChannels(ctx, guildID, debugSourceManual)
	}

	startedAt := time.Now()
	body, err := a.restClient.GetGuildChannels(ctx, guildID)
	a.recordRESTRequest(buildDebugRESTRecord(startedAt, debugSourceManual, "get_guild_channels", guildID, "", body, err))
	return body, err
}

func (a *App) debugGetChannel(ctx context.Context, channelID string) ([]byte, error) {
	if client, ok := a.restClient.(*trackedDiscordRESTClient); ok {
		return client.DebugGetChannel(ctx, channelID, debugSourceManual)
	}

	startedAt := time.Now()
	body, err := a.restClient.GetChannel(ctx, channelID)
	a.recordRESTRequest(buildDebugRESTRecord(startedAt, debugSourceManual, "get_channel", "", channelID, body, err))
	return body, err
}

func (a *App) debugProbeChannel(ctx context.Context, channelID string) (bool, []byte, error) {
	if client, ok := a.restClient.(*trackedDiscordRESTClient); ok {
		return client.DebugProbeChannel(ctx, channelID, debugSourceManual)
	}

	startedAt := time.Now()
	ok, body, err := a.restClient.ProbeChannel(ctx, channelID)
	record := buildDebugRESTRecord(startedAt, debugSourceManual, "probe_channel", "", channelID, body, err)
	record.Success = err == nil && ok
	a.recordRESTRequest(record)
	return ok, body, err
}

func (a *App) debugReplayLastREST(ctx context.Context) (debugRESTRequestRecord, any, error) {
	record := a.lastReplayableRESTRequest()
	if record == nil {
		return debugRESTRequestRecord{}, nil, fmt.Errorf("no replayable REST request recorded")
	}

	switch record.RequestName {
	case "get_current_user":
		var (
			body []byte
			err  error
		)
		if client, ok := a.restClient.(*trackedDiscordRESTClient); ok {
			body, err = client.DebugGetCurrentUser(ctx, debugSourceManual)
		} else {
			startedAt := time.Now()
			body, err = a.restClient.GetCurrentUser(ctx)
			a.recordRESTRequest(buildDebugRESTRecord(startedAt, debugSourceManual, "get_current_user", "", "", body, err))
		}
		return *record, rawJSONOrString(body), err
	case "get_guilds":
		var (
			body []byte
			err  error
		)
		if client, ok := a.restClient.(*trackedDiscordRESTClient); ok {
			body, err = client.DebugGetGuilds(ctx, debugSourceManual)
		} else {
			startedAt := time.Now()
			body, err = a.restClient.GetGuilds(ctx)
			a.recordRESTRequest(buildDebugRESTRecord(startedAt, debugSourceManual, "get_guilds", "", "", body, err))
		}
		return *record, rawJSONOrString(body), err
	case "get_guild":
		body, err := a.debugGetGuild(ctx, record.GuildID)
		return *record, rawJSONOrString(body), err
	case "get_guild_channels":
		body, err := a.debugGetGuildChannels(ctx, record.GuildID)
		return *record, rawJSONOrString(body), err
	case "get_channel":
		body, err := a.debugGetChannel(ctx, record.ChannelID)
		return *record, rawJSONOrString(body), err
	case "probe_channel":
		ok, body, err := a.debugProbeChannel(ctx, record.ChannelID)
		return *record, map[string]any{"ok": ok, "body": rawJSONOrString(body)}, err
	default:
		return *record, nil, fmt.Errorf("request %q is not replayable", record.RequestName)
	}
}

func rawJSONOrString(body []byte) any {
	if len(body) == 0 {
		return nil
	}
	if json.Valid(body) {
		return json.RawMessage(append([]byte(nil), body...))
	}
	return string(body)
}
