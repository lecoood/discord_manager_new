package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	discordgateway "discord_manager/internal/discord/gateway"
	"discord_manager/internal/model"
)

const (
	pagingDelayReasonNormal        = "normal"
	pagingDelayReasonInitial       = "initial"
	pagingDelayReasonEmptyPage     = "empty_page"
	pagingDelayReasonDuplicatePage = "duplicate_page"
	pagingDelayReasonPostReconnect = "post_reconnect"

	maxCollectionCandidateQueueSize = 5
)

var errMemberListSignalTimeout = errors.New("timed out waiting for member list update")

type collectionTargetResolutionDiagnostic struct {
	ObservedAt                    time.Time `json:"observed_at"`
	Source                        string    `json:"source,omitempty"`
	GuildID                       string    `json:"guild_id,omitempty"`
	GuildName                     string    `json:"guild_name,omitempty"`
	CandidateTotal                int       `json:"candidate_total"`
	EligibleTotal                 int       `json:"eligible_total"`
	FilteredNonTextCount          int       `json:"filtered_non_text_count"`
	FilteredNonPrimaryPos         int       `json:"filtered_non_primary_position_count"`
	FilteredStaticPermissionCount int       `json:"filtered_static_permission_count"`
	ProbeAttemptCount             int       `json:"probe_attempt_count,omitempty"`
	ProbeSuccessCount             int       `json:"probe_success_count,omitempty"`
	ProbeSuccessChannelID         string    `json:"probe_success_channel_id,omitempty"`
	SelectedChannelID             string    `json:"selected_channel_id,omitempty"`
	SelectedChannelName           string    `json:"selected_channel_name,omitempty"`
	SelectedByRules               bool      `json:"selected_by_rules_channel"`
	RulesChannelProbeStatus       string    `json:"rules_channel_probe_status,omitempty"`
	RulesChannelProbeType         int       `json:"rules_channel_probe_type,omitempty"`
	RulesChannelProbeGuildID      string    `json:"rules_channel_probe_guild_id,omitempty"`
	FallbackUsed                  bool      `json:"fallback_used,omitempty"`
	UsedGuildChannelsList         bool      `json:"used_guild_channels_list"`
	ResolutionTimeoutMS           int64     `json:"resolution_timeout_ms"`
	Status                        string    `json:"status,omitempty"`
	LastError                     string    `json:"last_error,omitempty"`
}

type collectionChannelAttemptDiagnostic struct {
	ObservedAt         time.Time `json:"observed_at"`
	Source             string    `json:"source,omitempty"`
	GuildID            string    `json:"guild_id,omitempty"`
	GuildName          string    `json:"guild_name,omitempty"`
	ChannelID          string    `json:"channel_id,omitempty"`
	ChannelName        string    `json:"channel_name,omitempty"`
	ChannelType        int       `json:"channel_type,omitempty"`
	LastMessageID      string    `json:"last_message_id,omitempty"`
	QueueIndex         int       `json:"queue_index,omitempty"`
	QueueTotal         int       `json:"queue_total,omitempty"`
	Attempt            int       `json:"attempt,omitempty"`
	Result             string    `json:"result,omitempty"`
	FailureReason      string    `json:"failure_reason,omitempty"`
	FirstValidSignalAt string    `json:"first_valid_signal_at,omitempty"`
	MembersObserved    int       `json:"members_observed,omitempty"`
	MemberPages        int       `json:"member_pages,omitempty"`
	MaintenanceCount   int       `json:"maintenance_count,omitempty"`
	StallCount         int       `json:"stall_count,omitempty"`
	LastRangeStart     int       `json:"last_range_start,omitempty"`
	LastRangeEnd       int       `json:"last_range_end,omitempty"`
	DurationMS         int64     `json:"duration_ms,omitempty"`
}

type collectionPagingDiagnostic struct {
	ObservedAt          time.Time               `json:"observed_at"`
	Source              string                  `json:"source,omitempty"`
	GuildID             string                  `json:"guild_id,omitempty"`
	GuildName           string                  `json:"guild_name,omitempty"`
	ChildChannelID      string                  `json:"child_channel_id,omitempty"`
	ChildChannelName    string                  `json:"child_channel_name,omitempty"`
	Phase               string                  `json:"phase,omitempty"`
	Trigger             string                  `json:"trigger,omitempty"`
	RequestedStart      int                     `json:"requested_start,omitempty"`
	DelayMS             int64                   `json:"delay_ms"`
	Reason              string                  `json:"reason,omitempty"`
	LastRoundTripMS     int64                   `json:"last_round_trip_ms,omitempty"`
	HighestConfirmedEnd int                     `json:"highest_confirmed_range_end,omitempty"`
	TailCandidate       bool                    `json:"tail_candidate,omitempty"`
	ObservedRangeStart  int                     `json:"observed_range_start,omitempty"`
	ObservedRangeEnd    int                     `json:"observed_range_end,omitempty"`
	ObservedItemsCount  int                     `json:"observed_items_count,omitempty"`
	ObservedOnlineCount int                     `json:"observed_online_count,omitempty"`
	RequestedRanges     []model.MemberListRange `json:"requested_ranges,omitempty"`
	ObservedRanges      []model.MemberListRange `json:"observed_ranges,omitempty"`
}

type channelCollectionResult struct {
	FirstValidSignalAt  time.Time
	LastValidRangeStart int
	LastValidRangeEnd   int
	MemberPages         int
	MembersObserved     int
	MaintenanceCount    int
	StallCount          int
}

type probedCollectionChannel struct {
	ID            string `json:"id"`
	GuildID       string `json:"guild_id"`
	Name          string `json:"name"`
	Type          int    `json:"type"`
	Position      int    `json:"position"`
	ParentID      string `json:"parent_id"`
	Flags         int    `json:"flags"`
	LastMessageID string `json:"last_message_id"`
}

func (a *App) runAutoCollection(ctx context.Context) {
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.Running = true
		progress.ObservationMode = a.cfg.Runtime.ObservationMode
		progress.RunStatus = "bootstrapping"
		progress.GuildPhase = "bootstrapping"
		progress.ChannelPhase = ""
		progress.RecoveryState = "idle"
		progress.LastError = ""
		progress.ChannelTotal = 0
		progress.ChannelCompleted = 0
		progress.ChannelFailed = 0
		progress.UpdatedAt = time.Now()
	})
	defer func() {
		a.gateway.SetCollectionTarget(model.CollectionTarget{})
		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.Running = false
			if progress.RunStatus == "" || progress.RunStatus == "running" {
				progress.RunStatus = "stopped"
			}
			progress.UpdatedAt = time.Now()
		})
	}()

	conn, guilds, err := a.waitForCollectionBootstrap(ctx, 60*time.Second)
	if err != nil {
		a.logger.Warn("collection", "automatic collection bootstrap failed", "error", err.Error())
		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.LastError = err.Error()
			progress.UpdatedAt = time.Now()
		})
		return
	}

	if err := a.writeRuntimeJSON("gateway-guild-catalog.json", guilds); err != nil {
		a.logger.Warn("runtime", "failed to persist gateway guild catalog", "error", err.Error())
	}
	a.logger.Info("collection", "automatic collection bootstrap ready", "guild_count", len(guilds), "theology", conn.Theology)

	completed := 0
	skipped := 0
	failed := 0
	channelTotal := 0
	channelAttempted := 0
	channelCompleted := 0
	channelFailed := 0

	updateSummary := func(lastErr string) {
		a.updateRunSummary(func(summary *model.CollectionRunSummary) {
			summary.GuildTotal = len(guilds)
			summary.GuildCompleted = completed
			summary.GuildSkipped = skipped
			summary.GuildFailed = failed
			summary.ChannelTotal = channelTotal
			summary.ChannelAttempted = channelAttempted
			summary.ChannelCompleted = channelCompleted
			summary.ChannelFailed = channelFailed
			summary.LastError = lastErr
			summary.UpdatedAt = time.Now()
		})
	}

	for index, guild := range guilds {
		select {
		case <-ctx.Done():
			return
		default:
		}

		activeConn, err := a.waitForGatewayReady(ctx, a.cfg.GatewayReconnectWait())
		if err != nil {
			a.logger.Warn("collection", "active gateway connection is unavailable", "guild_id", guild.ID, "guild_name", guild.Name, "error", err.Error())
			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.LastError = err.Error()
				progress.RunStatus = "degraded"
				progress.GuildFailed = failed + 1
				progress.GuildPhase = "failed"
				progress.UpdatedAt = time.Now()
			})
			failed++
			updateSummary(err.Error())
			continue
		}
		conn = activeConn

		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.RunStatus = "running"
			progress.GuildTotal = len(guilds)
			progress.GuildIndex = index + 1
			progress.GuildCompleted = completed
			progress.GuildSkipped = skipped
			progress.GuildFailed = failed
			progress.ChannelTotal = channelTotal
			progress.ChannelCompleted = channelCompleted
			progress.ChannelFailed = channelFailed
			progress.CurrentGuildID = guild.ID
			progress.CurrentGuildName = guild.Name
			progress.CurrentGuildChannelTotal = 0
			progress.CurrentGuildChannelIndex = 0
			progress.CurrentChildID = ""
			progress.CurrentChildName = ""
			progress.GuildPhase = "target_resolving"
			progress.ChannelPhase = ""
			progress.CurrentChannelType = 0
			progress.CurrentChannelLastMessage = ""
			progress.CurrentChannelAttempt = 0
			progress.CurrentRangeStart = 0
			progress.CurrentRangeEnd = 0
			progress.CurrentBaseRangeStart = 0
			progress.CurrentBaseRangeEnd = 0
			progress.NextExpectedRangeStart = 0
			progress.NextExpectedRangeEnd = 0
			progress.CurrentOnlineCount = 0
			progress.LastError = ""
			progress.LastRoundTripMS = 0
			progress.NextPageDelayMS = 0
			progress.NextChannelDelayMS = 0
			progress.PagingDelayReason = ""
			progress.RecoveryState = "idle"
			progress.RecoveryAttempts = 0
			progress.MemberPagesConfirmed = 0
			progress.MaintenanceCount = 0
			progress.StallCount = 0
			progress.TailCandidate = false
			progress.LastSubscription = ""
			progress.LastSubscriptionRanges = nil
			progress.LastEffectiveUpdateRanges = nil
			progress.UpdatedAt = time.Now()
		})

		target, usedRulesChannel, err := a.resolveCollectionTarget(ctx, guild)
		if err != nil {
			a.logger.Warn("collection", "failed to resolve collection target", "guild_id", guild.ID, "guild_name", guild.Name, "error", err.Error())
			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.LastError = err.Error()
				progress.GuildSkipped = skipped + 1
				progress.GuildPhase = "failed"
				progress.ChannelPhase = ""
				progress.UpdatedAt = time.Now()
			})
			skipped++
			updateSummary(err.Error())
			continue
		}
		channelTotal += len(target.Candidates)
		if err := a.writeRuntimeJSON("collection-target.json", target); err != nil {
			a.logger.Warn("runtime", "failed to persist collection target", "error", err.Error())
		}
		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.ChannelTotal = channelTotal
			progress.CurrentGuildChannelTotal = len(target.Candidates)
			progress.UsedRulesChannelID = usedRulesChannel
			progress.UpdatedAt = time.Now()
		})
		updateSummary("")

		if len(target.Candidates) == 0 {
			a.logger.Warn("collection", "skipping guild because no active child channel candidates were resolved", "guild_id", guild.ID, "guild_name", guild.Name)
			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.LastError = "no active child channel candidates resolved"
				progress.UsedRulesChannelID = usedRulesChannel
				progress.GuildSkipped = skipped + 1
				progress.GuildPhase = "failed"
				progress.ChannelPhase = ""
				progress.UpdatedAt = time.Now()
			})
			skipped++
			updateSummary("no active child channel candidates resolved")
			continue
		}

		guildStartedAt := time.Now()
		guildSucceeded := 0
		guildAborted := false
		var guildErr error

		for channelIndex, candidate := range target.Candidates {
			select {
			case <-ctx.Done():
				return
			default:
			}

			if channelIndex > 0 {
				delay := randomDurationBetween(a.cfg.ChannelSwitchMinDelay(), a.cfg.ChannelSwitchMaxDelay())
				a.logger.Info(
					"collection",
					"channel switch throttled",
					"guild_id", guild.ID,
					"guild_name", guild.Name,
					"next_channel_id", candidate.ID,
					"next_channel_name", candidate.Name,
					"queue_index", channelIndex+1,
					"queue_total", len(target.Candidates),
					"delay_ms", delay.Milliseconds(),
				)
				a.updateCollectionProgress(func(progress *model.CollectionProgress) {
					progress.GuildPhase = "collecting"
					progress.ChannelPhase = "switch_delay"
					progress.CurrentGuildChannelTotal = len(target.Candidates)
					progress.CurrentGuildChannelIndex = channelIndex + 1
					progress.CurrentChildID = candidate.ID
					progress.CurrentChildName = candidate.Name
					progress.CurrentChannelType = candidate.Type
					progress.CurrentChannelLastMessage = candidate.LastMessageID
					progress.NextChannelDelayMS = delay.Milliseconds()
					progress.UpdatedAt = time.Now()
				})
				if err := waitForPagingDelay(ctx, delay); err != nil {
					return
				}
			}

			if time.Since(guildStartedAt) >= a.cfg.GuildChannelAttemptBudget() {
				guildAborted = true
				guildErr = fmt.Errorf("guild channel attempt budget exceeded after %s", a.cfg.GuildChannelAttemptBudget())
				a.logger.Warn("collection", "aborting guild channel queue because attempt budget was exhausted", "guild_id", guild.ID, "guild_name", guild.Name, "budget_sec", a.cfg.Runtime.GuildChannelAttemptBudgetSec)
				break
			}

			activeConn, err := a.waitForGatewayReady(ctx, a.cfg.GatewayReconnectWait())
			if err != nil {
				guildAborted = true
				guildErr = err
				a.logger.Warn("collection", "active gateway connection is unavailable before channel attempt", "guild_id", guild.ID, "guild_name", guild.Name, "channel_id", candidate.ID, "error", err.Error())
				break
			}
			conn = activeConn

			channelAttempted++
			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.ChannelTotal = channelTotal
				progress.ChannelCompleted = channelCompleted
				progress.ChannelFailed = channelFailed
				progress.CurrentGuildChannelTotal = len(target.Candidates)
				progress.CurrentGuildChannelIndex = channelIndex + 1
				progress.CurrentChildID = candidate.ID
				progress.CurrentChildName = candidate.Name
				progress.UsedRulesChannelID = usedRulesChannel
				progress.ActiveGatewayConnID = conn.Theology
				progress.GuildPhase = "collecting"
				progress.ChannelPhase = "starting"
				progress.CurrentChannelType = candidate.Type
				progress.CurrentChannelLastMessage = candidate.LastMessageID
				progress.CurrentChannelAttempt = 1
				progress.CurrentRangeStart = 0
				progress.CurrentRangeEnd = 0
				progress.CurrentBaseRangeStart = 0
				progress.CurrentBaseRangeEnd = 0
				progress.NextExpectedRangeStart = 0
				progress.NextExpectedRangeEnd = 0
				progress.CurrentOnlineCount = 0
				progress.LastRoundTripMS = 0
				progress.NextPageDelayMS = 0
				progress.NextChannelDelayMS = 0
				progress.PagingDelayReason = ""
				progress.LastSubscription = ""
				progress.LastSubscriptionRanges = nil
				progress.LastEffectiveUpdateRanges = nil
				progress.MemberPagesConfirmed = 0
				progress.MaintenanceCount = 0
				progress.StallCount = 0
				progress.TailCandidate = false
				progress.RecoveryState = "idle"
				progress.RecoveryAttempts = 0
				progress.LastError = ""
				progress.UpdatedAt = time.Now()
			})
			updateSummary("")

			attemptStartedAt := time.Now()
			probeCtx, cancelProbe := context.WithTimeout(ctx, a.cfg.ChannelProbeTimeout())
			candidate, probeReason, probeErr := a.probeCollectionCandidate(probeCtx, guild, candidate, debugSourceAutomatic, "queued_candidate", 1)
			cancelProbe()
			if ctx.Err() != nil {
				return
			}
			if probeErr != nil || probeReason != probeReasonAccepted {
				skipErr := queuedCandidateProbeError(probeReason, probeErr)
				durationMS := time.Since(attemptStartedAt).Milliseconds()
				guildErr = skipErr
				channelFailed++
				if appendErr := a.appendCollectionChannelAttemptDiagnostic(collectionChannelAttemptDiagnostic{
					ObservedAt:    time.Now(),
					Source:        debugSourceAutomatic,
					GuildID:       guild.ID,
					GuildName:     guild.Name,
					ChannelID:     candidate.ID,
					ChannelName:   candidate.Name,
					ChannelType:   candidate.Type,
					LastMessageID: candidate.LastMessageID,
					QueueIndex:    channelIndex + 1,
					QueueTotal:    len(target.Candidates),
					Attempt:       1,
					Result:        "failed",
					FailureReason: skipErr.Error(),
					DurationMS:    durationMS,
				}); appendErr != nil {
					a.logger.Warn("runtime", "failed to persist collection channel attempt diagnostic", "guild_id", guild.ID, "channel_id", candidate.ID, "error", appendErr.Error())
				}
				a.logger.Warn(
					"collection",
					"queued channel candidate rejected before live collection",
					"guild_id", guild.ID,
					"guild_name", guild.Name,
					"channel_id", candidate.ID,
					"channel_name", candidate.Name,
					"reason", probeReason,
					"error", errorString(probeErr),
					"duration_ms", durationMS,
				)
				a.updateCollectionProgress(func(progress *model.CollectionProgress) {
					progress.ChannelFailed = channelFailed
					progress.ChannelPhase = "failed"
					progress.LastError = skipErr.Error()
					progress.UpdatedAt = time.Now()
				})
				updateSummary(skipErr.Error())
				continue
			}
			if channelIndex >= 0 && channelIndex < len(target.Candidates) {
				target.Candidates[channelIndex] = candidate
			}

			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.CurrentChildName = candidate.Name
				progress.CurrentChannelType = candidate.Type
				progress.CurrentChannelLastMessage = candidate.LastMessageID
				progress.UpdatedAt = time.Now()
			})

			a.logger.Info(
				"collection",
				"channel collection attempt started",
				"guild_id", guild.ID,
				"guild_name", guild.Name,
				"channel_id", candidate.ID,
				"channel_name", candidate.Name,
				"channel_type", candidate.Type,
				"last_message_id", candidate.LastMessageID,
				"queue_index", channelIndex+1,
				"queue_total", len(target.Candidates),
			)

			a.logger.Info(
				"collection",
				"channel collection attempt preflight passed",
				"guild_id", guild.ID,
				"guild_name", guild.Name,
				"channel_id", candidate.ID,
				"channel_name", candidate.Name,
			)

			currentTarget := target
			currentTarget.ChildChannelID = candidate.ID
			currentTarget.ChildChannelName = candidate.Name
			currentTarget.Theology = conn.Theology
			currentTarget.UpdatedAt = time.Now()

			a.gateway.SetCollectionTarget(currentTarget)
			if err := a.writeRuntimeJSON("collection-target.json", currentTarget); err != nil {
				a.logger.Warn("runtime", "failed to persist collection target", "error", err.Error())
			}

			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.ActiveGatewayConnID = currentTarget.Theology
				progress.UpdatedAt = time.Now()
			})

			result, err := a.collectGuildWithSource(ctx, currentTarget, debugSourceAutomatic)
			durationMS := time.Since(attemptStartedAt).Milliseconds()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				guildErr = err
				channelFailed++
				if appendErr := a.appendCollectionChannelAttemptDiagnostic(collectionChannelAttemptDiagnostic{
					ObservedAt:         time.Now(),
					Source:             debugSourceAutomatic,
					GuildID:            guild.ID,
					GuildName:          guild.Name,
					ChannelID:          candidate.ID,
					ChannelName:        candidate.Name,
					ChannelType:        candidate.Type,
					LastMessageID:      candidate.LastMessageID,
					QueueIndex:         channelIndex + 1,
					QueueTotal:         len(target.Candidates),
					Attempt:            1,
					Result:             "failed",
					FailureReason:      err.Error(),
					FirstValidSignalAt: formatTime(result.FirstValidSignalAt),
					MembersObserved:    result.MembersObserved,
					MemberPages:        result.MemberPages,
					MaintenanceCount:   result.MaintenanceCount,
					StallCount:         result.StallCount,
					LastRangeStart:     result.LastValidRangeStart,
					LastRangeEnd:       result.LastValidRangeEnd,
					DurationMS:         durationMS,
				}); appendErr != nil {
					a.logger.Warn("runtime", "failed to persist collection channel attempt diagnostic", "guild_id", guild.ID, "channel_id", candidate.ID, "error", appendErr.Error())
				}
				a.logger.Warn("collection", "channel collection attempt failed", "guild_id", guild.ID, "guild_name", guild.Name, "channel_id", candidate.ID, "channel_name", candidate.Name, "error", err.Error(), "duration_ms", durationMS)
				a.updateCollectionProgress(func(progress *model.CollectionProgress) {
					progress.ChannelFailed = channelFailed
					progress.ChannelPhase = "failed"
					progress.LastError = err.Error()
					progress.UpdatedAt = time.Now()
				})
				updateSummary(err.Error())
				continue
			}

			guildSucceeded++
			channelCompleted++
			if appendErr := a.appendCollectionChannelAttemptDiagnostic(collectionChannelAttemptDiagnostic{
				ObservedAt:         time.Now(),
				Source:             debugSourceAutomatic,
				GuildID:            guild.ID,
				GuildName:          guild.Name,
				ChannelID:          candidate.ID,
				ChannelName:        candidate.Name,
				ChannelType:        candidate.Type,
				LastMessageID:      candidate.LastMessageID,
				QueueIndex:         channelIndex + 1,
				QueueTotal:         len(target.Candidates),
				Attempt:            1,
				Result:             "success",
				FirstValidSignalAt: formatTime(result.FirstValidSignalAt),
				MembersObserved:    result.MembersObserved,
				MemberPages:        result.MemberPages,
				MaintenanceCount:   result.MaintenanceCount,
				StallCount:         result.StallCount,
				LastRangeStart:     result.LastValidRangeStart,
				LastRangeEnd:       result.LastValidRangeEnd,
				DurationMS:         durationMS,
			}); appendErr != nil {
				a.logger.Warn("runtime", "failed to persist collection channel attempt diagnostic", "guild_id", guild.ID, "channel_id", candidate.ID, "error", appendErr.Error())
			}
			a.logger.Info("collection", "channel collection attempt succeeded", "guild_id", guild.ID, "guild_name", guild.Name, "channel_id", candidate.ID, "channel_name", candidate.Name, "member_pages", result.MemberPages, "members_observed", result.MembersObserved, "duration_ms", durationMS)
			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.ChannelCompleted = channelCompleted
				progress.ChannelPhase = "completed"
				progress.LastError = ""
				progress.UpdatedAt = time.Now()
			})
			updateSummary("")
		}

		if guildAborted || guildSucceeded == 0 {
			if guildErr == nil {
				guildErr = fmt.Errorf("all channel collection attempts failed")
			}
			failed++
			a.updateCollectionProgress(func(progress *model.CollectionProgress) {
				progress.GuildFailed = failed
				progress.GuildPhase = "failed"
				progress.ChannelPhase = ""
				progress.RunStatus = "degraded"
				progress.LastError = guildErr.Error()
				progress.UpdatedAt = time.Now()
			})
			updateSummary(guildErr.Error())
			a.logger.Warn("collection", "automatic guild collection failed", "guild_id", guild.ID, "guild_name", guild.Name, "error", guildErr.Error())
			continue
		}

		completed++
		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.GuildCompleted = completed
			progress.GuildSkipped = skipped
			progress.GuildFailed = failed
			progress.LastCompletedGuild = guild.ID
			progress.LastCompletedAt = time.Now().Format(time.RFC3339)
			progress.GuildPhase = "completed"
			progress.ChannelPhase = ""
			progress.RecoveryState = "idle"
			progress.LastError = ""
			progress.UpdatedAt = time.Now()
		})
		updateSummary("")
		a.logger.Info("collection", "automatic guild collection completed", "guild_id", guild.ID, "guild_name", guild.Name, "completed", completed, "total", len(guilds), "channels_succeeded", guildSucceeded, "channels_total", len(target.Candidates))
	}
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		if progress.RunStatus == "running" {
			progress.RunStatus = "completed"
		}
		progress.GuildPhase = "completed"
		progress.ChannelPhase = ""
		progress.UpdatedAt = time.Now()
	})
	updateSummary("")
}

func (a *App) waitForActiveGatewayConnection(ctx context.Context, timeout time.Duration) (model.GatewayConnection, error) {
	return a.waitForGatewayReady(ctx, timeout)
}

func (a *App) waitForCollectionBootstrap(ctx context.Context, timeout time.Duration) (model.GatewayConnection, []model.GatewayGuild, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var lastFallbackAttempt time.Time

	for {
		if conn, ok := a.readyGatewayConnection(); ok {
			if guilds := a.gateway.Guilds(); len(guilds) > 0 {
				return conn, guilds, nil
			}
			if lastFallbackAttempt.IsZero() || time.Since(lastFallbackAttempt) >= 5*time.Second {
				lastFallbackAttempt = time.Now()
				if guilds := a.loadFallbackGatewayGuildCatalog(ctx); len(guilds) > 0 {
					return conn, guilds, nil
				}
			}
		}

		select {
		case <-ctx.Done():
			return model.GatewayConnection{}, nil, ctx.Err()
		case <-timer.C:
			return model.GatewayConnection{}, nil, fmt.Errorf("gateway bootstrap not ready within %s", timeout)
		case <-ticker.C:
		}
	}
}

func (a *App) loadFallbackGatewayGuildCatalog(ctx context.Context) []model.GatewayGuild {
	body, err := a.restClient.GetGuilds(ctx)
	if err != nil {
		a.logger.Debug("collection", "fallback guild bootstrap via REST failed", "error", err.Error())
		return nil
	}

	guilds := extractGatewayGuildCatalog(body)
	if len(guilds) == 0 {
		a.logger.Debug("collection", "fallback guild bootstrap via REST returned no guilds")
		return nil
	}

	a.gateway.SetGuilds(guilds)
	return guilds
}

func (a *App) resolveCollectionTarget(ctx context.Context, guild model.GatewayGuild) (target model.CollectionTarget, usedRulesChannel bool, err error) {
	return a.resolveCollectionTargetWithSource(ctx, guild, debugSourceAutomatic)
}

func (a *App) collectionCandidateQueueLimit() int {
	if a == nil || a.cfg == nil {
		return 1
	}
	if a.cfg.Runtime.OnlyLargestChannelPerGuild {
		return 1
	}
	if !a.cfg.Runtime.RetryFailedChannelsValue() {
		return 1
	}
	limit := 1 + a.cfg.Runtime.MaxChannelRetriesValue()
	if limit < 1 {
		return 1
	}
	return limit
}

func (a *App) resolveCollectionTargetWithSource(ctx context.Context, guild model.GatewayGuild, source string) (target model.CollectionTarget, usedRulesChannel bool, err error) {
	if cachedTarget, cachedUsedRules, ok := a.cachedCollectionTarget(guild.ID); ok {
		return cachedTarget, cachedUsedRules, nil
	}

	target = model.CollectionTarget{
		GuildID:        guild.ID,
		GuildName:      guild.Name,
		RulesChannelID: guild.RulesChannelID,
	}

	resolutionTimeout := a.cfg.TargetResolutionTimeout()
	requestCtx, cancel := context.WithTimeout(ctx, resolutionTimeout)
	defer cancel()

	diag := collectionTargetResolutionDiagnostic{
		ObservedAt:          time.Now(),
		Source:              source,
		GuildID:             guild.ID,
		GuildName:           guild.Name,
		ResolutionTimeoutMS: resolutionTimeout.Milliseconds(),
	}
	defer func() {
		if target.GuildName != "" {
			diag.GuildName = target.GuildName
		}
		diag.SelectedChannelID = target.ChildChannelID
		diag.SelectedChannelName = target.ChildChannelName
		if err != nil {
			diag.LastError = err.Error()
			if diag.Status == "" {
				diag.Status = "error"
			}
		}
		if diag.Status == "" {
			if target.ChildChannelID != "" {
				diag.Status = "queued"
			} else {
				diag.Status = "no_target"
			}
		}
		if persistErr := a.appendTargetResolutionDiagnostic(diag); persistErr != nil {
			a.logger.Warn("runtime", "failed to persist target resolution diagnostic", "guild_id", guild.ID, "error", persistErr.Error())
		}
	}()

	guildBody, err := a.retryRESTRequest(requestCtx, "get_guild", func(callCtx context.Context) ([]byte, error) {
		return a.restClient.GetGuild(callCtx, guild.ID)
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(requestCtx.Err(), context.DeadlineExceeded) {
			diag.Status = "resolution_timeout"
			return target, false, fmt.Errorf("target resolution timed out after %s", resolutionTimeout)
		}
		diag.Status = "guild_request_failed"
		return target, false, fmt.Errorf("get guild %s: %w", guild.ID, err)
	}
	if metadata := extractGuildMetadata(guildBody); metadata.ID != "" {
		if metadata.Name != "" {
			target.GuildName = metadata.Name
		}
		if metadata.RulesChannelID != "" {
			target.RulesChannelID = metadata.RulesChannelID
		}
	}

	var candidates []model.CollectionChannelCandidate
	channelListBody, channelListErr := a.retryRESTRequest(requestCtx, "get_guild_channels", func(callCtx context.Context) ([]byte, error) {
		return a.restClient.GetGuildChannels(callCtx, guild.ID)
	})
	switch {
	case channelListErr == nil:
		diag.UsedGuildChannelsList = true
		candidates = extractGuildChannelCandidates(channelListBody)
	case errors.Is(requestCtx.Err(), context.DeadlineExceeded):
		diag.Status = "resolution_timeout"
		return target, false, fmt.Errorf("target resolution timed out after %s", resolutionTimeout)
	default:
		candidates = extractGuildChannelCandidates(guildBody)
		if len(candidates) == 0 {
			diag.Status = "guild_channels_request_failed"
			return target, false, fmt.Errorf("get guild channels %s: %w", guild.ID, channelListErr)
		}
	}
	if requestErr := requestCtx.Err(); requestErr != nil {
		if errors.Is(requestErr, context.DeadlineExceeded) {
			diag.Status = "resolution_timeout"
			return target, false, fmt.Errorf("target resolution timed out after %s", resolutionTimeout)
		}
		diag.Status = "canceled"
		return target, false, requestErr
	}

	diag.CandidateTotal = len(candidates)
	eligible, filteredNonText, filteredNonPrimaryPos := selectCollectionChannelProbeCandidates(candidates)
	diag.FilteredNonTextCount = filteredNonText
	diag.FilteredNonPrimaryPos = filteredNonPrimaryPos

	probeStatus := ""
	currentMember := currentUserGuildMember{}
	memberKnown := false

	if len(eligible) > 0 || strings.TrimSpace(target.RulesChannelID) != "" {
		memberBody, memberErr := a.retryRESTRequest(requestCtx, "get_current_user_guild_member", func(callCtx context.Context) ([]byte, error) {
			return a.restClient.GetCurrentUserGuildMember(callCtx, guild.ID)
		})
		switch {
		case memberErr == nil:
			parsedMember, ok := parseCurrentUserGuildMember(memberBody)
			if !ok {
				a.logger.Debug("collection", "failed to parse current user guild member for static channel precheck", "guild_id", guild.ID, "guild_name", guild.Name)
			} else {
				currentMember = parsedMember
				memberKnown = true
			}
		case errors.Is(requestCtx.Err(), context.DeadlineExceeded):
			diag.Status = "resolution_timeout"
			return target, false, fmt.Errorf("target resolution timed out after %s", resolutionTimeout)
		default:
			a.logger.Debug("collection", "current user guild member lookup unavailable for static channel precheck", "guild_id", guild.ID, "guild_name", guild.Name, "error", memberErr.Error())
		}
	}

	if memberKnown {
		allowedEligible := make([]model.CollectionChannelCandidate, 0, len(eligible))
		for candidateIndex, candidate := range eligible {
			known, allowed, staticReason := evaluateStaticChannelAccess(guild.ID, currentMember.UserID, currentMember.Permissions, currentMember.Roles, candidate.PermissionOverwrites)
			if known && !allowed {
				diag.FilteredStaticPermissionCount++
				if probeStatus == "" {
					probeStatus = diagStatusForProbeReason("candidate", probeReasonStaticPermissionDenied)
				}
				a.recordChannelProbe(debugChannelProbeRecord{
					ObservedAt:   time.Now(),
					Source:       source,
					Kind:         "fallback_candidate_static_filter",
					GuildID:      guild.ID,
					GuildName:    guild.Name,
					ChannelID:    candidate.ID,
					ChannelName:  candidate.Name,
					Attempt:      candidateIndex + 1,
					Success:      false,
					ChannelType:  candidate.Type,
					GuildMatched: true,
					Reason:       probeReasonStaticPermissionDenied,
					Error:        staticReason,
				})
				a.logger.Debug(
					"collection",
					"channel candidate statically filtered before REST probe",
					"guild_id", guild.ID,
					"guild_name", guild.Name,
					"channel_id", candidate.ID,
					"channel_name", candidate.Name,
					"reason", staticReason,
				)
				continue
			}
			allowedEligible = append(allowedEligible, candidate)
		}
		eligible = allowedEligible
	}
	diag.EligibleTotal = len(eligible)

	queueLimit := a.collectionCandidateQueueLimit()

	for candidateIndex, candidate := range eligible {
		diag.ProbeAttemptCount++
		ok, body, probeErr := a.retryChannelProbe(requestCtx, candidate.ID)
		probe, probeParsed := parseProbedCollectionChannel(body)
		guildMatched := probeGuildMatches(probe, guild.ID)
		reason := classifyProbeReason(probeErr, ok, probeParsed, probe, guild.ID)
		if probeParsed {
			candidate = mergeCandidateWithProbe(candidate, probe)
		}
		a.recordChannelProbe(debugChannelProbeRecord{
			ObservedAt:      time.Now(),
			Source:          source,
			Kind:            "fallback_candidate",
			GuildID:         guild.ID,
			GuildName:       guild.Name,
			ChannelID:       candidate.ID,
			ChannelName:     candidate.Name,
			Attempt:         diag.ProbeAttemptCount,
			Success:         reason == probeReasonAccepted,
			ChannelType:     probe.Type,
			ResponseGuildID: probe.GuildID,
			GuildMatched:    guildMatched,
			Reason:          reason,
			Error:           errorString(probeErr),
			ResponsePreview: previewBytes(body, debugPreviewLimit),
		})
		if probeErr != nil {
			if probeStatus == "" {
				probeStatus = diagStatusForProbeReason("candidate", reason)
			}
			a.logger.Debug(
				"collection",
				"channel probe failed",
				"guild_id", guild.ID,
				"guild_name", guild.Name,
				"channel_id", candidate.ID,
				"channel_name", candidate.Name,
				"error", probeErr.Error(),
			)
			continue
		}
		if reason != probeReasonAccepted {
			if probeStatus == "" {
				probeStatus = diagStatusForProbeReason("candidate", reason)
			}
			a.logger.Debug(
				"collection",
				"channel probe rejected fallback candidate",
				"guild_id", guild.ID,
				"guild_name", guild.Name,
				"channel_id", candidate.ID,
				"channel_name", candidate.Name,
				"category", reason,
			)
			continue
		}

		diag.ProbeSuccessCount++
		diag.ProbeSuccessChannelID = candidate.ID

		target.ChildChannelID = candidate.ID
		target.ChildChannelName = candidate.Name
		target.Candidates = buildCollectionCandidateQueue(candidate, eligible[candidateIndex+1:], minCollectionCandidates(queueLimit, maxCollectionCandidateQueueSize))
		diag.SelectedByRules = candidate.ID == target.RulesChannelID
		if diag.SelectedByRules {
			diag.Status = "rules_channel_selected_candidate"
			a.storeCollectionTarget(guild.ID, target, true)
			return target, true, nil
		}
		diag.Status = "probe_candidate_selected"
		a.storeCollectionTarget(guild.ID, target, false)
		return target, false, nil
	}

	if strings.TrimSpace(target.RulesChannelID) == "" {
		if probeStatus != "" {
			diag.Status = probeStatus
		} else {
			diag.Status = "rules_channel_missing"
		}
		a.storeCollectionTarget(guild.ID, target, false)
		return target, false, nil
	}

	rulesCandidate := model.CollectionChannelCandidate{ID: target.RulesChannelID}
	if existingRulesCandidate, ok := findCollectionChannelCandidate(candidates, target.RulesChannelID); ok {
		rulesCandidate = existingRulesCandidate
	}
	if memberKnown {
		known, allowed, staticReason := evaluateStaticChannelAccess(guild.ID, currentMember.UserID, currentMember.Permissions, currentMember.Roles, rulesCandidate.PermissionOverwrites)
		if known && !allowed {
			diag.FilteredStaticPermissionCount++
			diag.RulesChannelProbeStatus = diagStatusForProbeReason("rules", probeReasonStaticPermissionDenied)
			a.recordChannelProbe(debugChannelProbeRecord{
				ObservedAt:   time.Now(),
				Source:       source,
				Kind:         "rules_channel_static_filter",
				GuildID:      guild.ID,
				GuildName:    target.GuildName,
				ChannelID:    target.RulesChannelID,
				ChannelName:  rulesCandidate.Name,
				Success:      false,
				ChannelType:  rulesCandidate.Type,
				GuildMatched: true,
				Reason:       probeReasonStaticPermissionDenied,
				Error:        staticReason,
			})
			if probeStatus != "" {
				diag.Status = probeStatus
			} else {
				diag.Status = diag.RulesChannelProbeStatus
			}
			a.storeCollectionTarget(guild.ID, target, false)
			return target, false, nil
		}
	}
	diag.ProbeAttemptCount++
	rulesOK, rulesBody, rulesProbeErr := a.retryChannelProbe(requestCtx, target.RulesChannelID)
	rulesProbe, rulesProbeParsed := parseProbedCollectionChannel(rulesBody)
	if rulesProbeParsed {
		rulesCandidate = mergeCandidateWithProbe(rulesCandidate, rulesProbe)
		diag.RulesChannelProbeType = rulesProbe.Type
		diag.RulesChannelProbeGuildID = rulesProbe.GuildID
	}
	rulesGuildMatched := probeGuildMatches(rulesProbe, guild.ID)
	rulesReason := classifyProbeReason(rulesProbeErr, rulesOK, rulesProbeParsed, rulesProbe, guild.ID)
	diag.RulesChannelProbeStatus = diagStatusForProbeReason("rules", rulesReason)
	a.recordChannelProbe(debugChannelProbeRecord{
		ObservedAt:      time.Now(),
		Source:          source,
		Kind:            "rules_channel_direct",
		GuildID:         guild.ID,
		GuildName:       target.GuildName,
		ChannelID:       target.RulesChannelID,
		ChannelName:     rulesCandidate.Name,
		Attempt:         diag.ProbeAttemptCount,
		Success:         rulesReason == probeReasonAccepted,
		ChannelType:     rulesProbe.Type,
		ResponseGuildID: rulesProbe.GuildID,
		GuildMatched:    rulesGuildMatched,
		Reason:          rulesReason,
		Error:           errorString(rulesProbeErr),
		ResponsePreview: previewBytes(rulesBody, debugPreviewLimit),
	})
	if rulesReason == probeReasonAccepted {
		diag.ProbeSuccessCount++
		diag.ProbeSuccessChannelID = target.RulesChannelID
		target.ChildChannelID = target.RulesChannelID
		target.ChildChannelName = firstNonEmpty(rulesCandidate.Name, target.ChildChannelName)
		target.Candidates = buildCollectionCandidateQueue(rulesCandidate, nil, minCollectionCandidates(queueLimit, maxCollectionCandidateQueueSize))
		diag.SelectedByRules = true
		diag.FallbackUsed = true
		diag.Status = "rules_channel_selected_fallback"
		a.storeCollectionTarget(guild.ID, target, true)
		return target, true, nil
	}

	if probeStatus != "" {
		diag.Status = probeStatus
	} else if diag.RulesChannelProbeStatus != "" {
		diag.Status = diag.RulesChannelProbeStatus
	} else {
		diag.Status = "probe_failed"
	}
	a.storeCollectionTarget(guild.ID, target, false)
	return target, false, nil
}

func (a *App) collectGuild(ctx context.Context, target model.CollectionTarget) (channelCollectionResult, error) {
	return a.collectGuildWithSource(ctx, target, debugSourceAutomatic)
}

func (a *App) probeCollectionCandidate(ctx context.Context, guild model.GatewayGuild, candidate model.CollectionChannelCandidate, source string, kind string, attempt int) (model.CollectionChannelCandidate, string, error) {
	ok, body, probeErr := a.retryChannelProbe(ctx, candidate.ID)
	probe, probeParsed := parseProbedCollectionChannel(body)
	guildMatched := probeGuildMatches(probe, guild.ID)
	reason := classifyProbeReason(probeErr, ok, probeParsed, probe, guild.ID)
	if probeParsed {
		candidate = mergeCandidateWithProbe(candidate, probe)
	}

	a.recordChannelProbe(debugChannelProbeRecord{
		ObservedAt:      time.Now(),
		Source:          source,
		Kind:            kind,
		GuildID:         guild.ID,
		GuildName:       guild.Name,
		ChannelID:       candidate.ID,
		ChannelName:     candidate.Name,
		Attempt:         attempt,
		Success:         reason == probeReasonAccepted,
		ChannelType:     probe.Type,
		ResponseGuildID: probe.GuildID,
		GuildMatched:    guildMatched,
		Reason:          reason,
		Error:           errorString(probeErr),
		ResponsePreview: previewBytes(body, debugPreviewLimit),
	})

	return candidate, reason, probeErr
}

func (a *App) collectGuildWithSource(ctx context.Context, target model.CollectionTarget, source string) (channelCollectionResult, error) {
	if target.Theology == 0 {
		return channelCollectionResult{}, fmt.Errorf("active gateway connection is not available")
	}

	state := newGuildCollectionStateWithSource(target, source)
	if err := a.ensureConcreteCollectionRoute(ctx, target); err != nil {
		return channelCollectionResultFromState(state), fmt.Errorf("activate concrete Discord route: %w", err)
	}
	a.drainCollectionEvents()

	initialPlan := state.planInitialSubscription()
	if err := a.executeCollectionPlan(ctx, state, initialPlan, nil, 0); err != nil {
		if a.shouldRecoverFromError(err) {
			if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr != nil {
				return channelCollectionResultFromState(state), fmt.Errorf("send initial op:37: %w", recoveryErr)
			}
			a.syncCollectionProgressWithState(state, nil, 0, "waiting_first_page")
		} else {
			return channelCollectionResultFromState(state), fmt.Errorf("send initial op:37: %w", err)
		}
	}
	a.logger.Info("collection", "initial subscription sent", "guild_id", state.Target.GuildID, "child_channel_id", state.Target.ChildChannelID)

	firstSignalDeadline := subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelFirstSignalTimeout())
	for {
		lastSubscriptionSentAt := state.LastSubscriptionSentAt
		signal, err := a.waitForMemberListSignal(ctx, state.Target, remainingUntilDeadline(firstSignalDeadline), state.LastSubscriptionSentAt, false)
		if err != nil {
			if errors.Is(err, errMemberListSignalTimeout) {
				plan := state.planForTimeout()
				switch plan.Action {
				case pagingActionComplete:
					return channelCollectionResultFromState(state), nil
				case pagingActionFail:
					return channelCollectionResultFromState(state), plan.Err
				case pagingActionSend:
					if err := a.executeCollectionPlan(ctx, state, plan, nil, 0); err != nil {
						if a.shouldRecoverFromError(err) {
							if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr == nil {
								firstSignalDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelFirstSignalTimeout())
								continue
							} else {
								return channelCollectionResultFromState(state), fmt.Errorf("send initial op:37: %w", recoveryErr)
							}
						}
						return channelCollectionResultFromState(state), fmt.Errorf("send initial op:37: %w", err)
					}
					firstSignalDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelFirstSignalTimeout())
					continue
				}
			}
			if a.shouldRecoverFromError(err) {
				if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr == nil {
					firstSignalDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelFirstSignalTimeout())
					continue
				} else {
					return channelCollectionResultFromState(state), recoveryErr
				}
			}
			return channelCollectionResultFromState(state), err
		}
		done, err := a.processCollectionSignal(ctx, state, signal)
		if err != nil {
			return channelCollectionResultFromState(state), err
		}
		if done {
			return channelCollectionResultFromState(state), nil
		}
		firstSignalDeadline = refreshSubscriptionWaitDeadline(firstSignalDeadline, lastSubscriptionSentAt, state.LastSubscriptionSentAt, a.cfg.ChannelFirstSignalTimeout())
		if state.FirstValidSignalAt.IsZero() {
			continue
		}
		break
	}

	stallDeadline := subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelStallTimeout())
	for {
		lastSubscriptionSentAt := state.LastSubscriptionSentAt
		signal, err := a.waitForMemberListSignal(ctx, state.Target, remainingUntilDeadline(stallDeadline), state.LastSubscriptionSentAt, false)
		if err != nil {
			if errors.Is(err, errMemberListSignalTimeout) {
				if a.shouldRecoverFromError(err) {
					if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr == nil {
						stallDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelStallTimeout())
						continue
					} else {
						return channelCollectionResultFromState(state), recoveryErr
					}
				}
				plan := state.planForTimeout()
				switch plan.Action {
				case pagingActionComplete:
					return channelCollectionResultFromState(state), nil
				case pagingActionFail:
					return channelCollectionResultFromState(state), plan.Err
				case pagingActionSend:
					roundTrip := calculateRoundTrip(state.LastSubscriptionSentAt, time.Now())
					if err := a.executeCollectionPlan(ctx, state, plan, nil, roundTrip); err != nil {
						if a.shouldRecoverFromError(err) {
							if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr == nil {
								stallDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelStallTimeout())
								continue
							} else {
								return channelCollectionResultFromState(state), fmt.Errorf("send paging op:37: %w", recoveryErr)
							}
						}
						return channelCollectionResultFromState(state), fmt.Errorf("send paging op:37: %w", err)
					}
					stallDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelStallTimeout())
					continue
				default:
					continue
				}
			}
			if a.shouldRecoverFromError(err) {
				if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr == nil {
					stallDeadline = subscriptionWaitDeadline(state.LastSubscriptionSentAt, a.cfg.ChannelStallTimeout())
					continue
				} else {
					return channelCollectionResultFromState(state), recoveryErr
				}
			}
			return channelCollectionResultFromState(state), err
		}

		done, err := a.processCollectionSignal(ctx, state, signal)
		if err != nil {
			return channelCollectionResultFromState(state), err
		}
		if done {
			return channelCollectionResultFromState(state), nil
		}
		stallDeadline = refreshSubscriptionWaitDeadline(stallDeadline, lastSubscriptionSentAt, state.LastSubscriptionSentAt, a.cfg.ChannelStallTimeout())
	}
}

func (a *App) processCollectionSignal(ctx context.Context, state *guildCollectionState, signal memberListSignal) (bool, error) {
	state.ReceivedAny = true
	relevantObservation := state.acceptsObservation(signal.Observation)
	hasPageContent := observationHasPageContent(signal.Observation)
	if relevantObservation {
		if hasPageContent && state.FirstValidSignalAt.IsZero() {
			state.FirstValidSignalAt = signal.Observation.ObservedAt
		}
		if signal.Observation.ExtractedMembers > 0 {
			state.ExtractedMembersObserved += signal.Observation.ExtractedMembers
		}
	}

	previousPages := state.MemberPagesConfirmed
	previousMaintenance := state.MaintenanceCount
	previousTailPages := state.TailPagesConfirmed
	plan := state.planFromObservation(signal.Observation)
	a.applyCollectionStateDeltas(state, previousPages, previousMaintenance, previousTailPages)

	roundTrip := calculateRoundTrip(state.LastSubscriptionSentAt, signal.Observation.ObservedAt)
	a.syncCollectionProgressWithState(state, &signal.Observation, roundTrip, "paging")

	switch plan.Action {
	case pagingActionWait:
		return false, nil
	case pagingActionComplete:
		return true, nil
	case pagingActionFail:
		return false, plan.Err
	case pagingActionSend:
		if err := a.executeCollectionPlan(ctx, state, plan, &signal.Observation, roundTrip); err != nil {
			if a.shouldRecoverFromError(err) {
				if recoveryErr := a.recoverGuildCollection(ctx, state, err); recoveryErr == nil {
					return false, nil
				} else {
					return false, fmt.Errorf("send paging op:37: %w", recoveryErr)
				}
			}
			return false, fmt.Errorf("send paging op:37: %w", err)
		}
	}
	return false, nil
}

func (a *App) sendSubscription(ctx context.Context, theology int, payload string) (int, error) {
	return a.sendGatewayMessage(ctx, theology, 1, []byte(payload), debugSourceAutomatic, "subscription")
}

func (a *App) waitForValidMemberListSignal(ctx context.Context, target model.CollectionTarget, timeout time.Duration, notBefore time.Time) (memberListSignal, error) {
	return a.waitForMemberListSignal(ctx, target, timeout, notBefore, true)
}

func (a *App) waitForMemberListSignal(ctx context.Context, target model.CollectionTarget, timeout time.Duration, notBefore time.Time, requireValid bool) (memberListSignal, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return memberListSignal{}, ctx.Err()
		case <-timer.C:
			return memberListSignal{}, errMemberListSignalTimeout
		case event := <-a.collectionEvents:
			if event.Payload.Type != "GUILD_MEMBER_LIST_UPDATE" {
				continue
			}
			observation, ok := memberListObservationFromEvent(event)
			if !ok {
				continue
			}
			if observation.GuildID != "" && target.GuildID != "" && observation.GuildID != target.GuildID {
				continue
			}
			if !notBefore.IsZero() && !observation.ObservedAt.IsZero() && observation.ObservedAt.Before(notBefore) {
				continue
			}
			signal := memberListSignal{
				Observation: observation,
			}
			if update, ok := memberListUpdateFromObservation(observation); ok {
				signal.Update = update
				signal.HasUpdate = true
			}
			if requireValid && !signal.HasUpdate {
				continue
			}
			return signal, nil
		}
	}
}

func (a *App) drainCollectionEvents() {
	for {
		select {
		case <-a.collectionEvents:
		default:
			return
		}
	}
}

func (a *App) updateCollectionProgress(update func(*model.CollectionProgress)) {
	a.collectionMu.Lock()
	update(&a.collectionState)
	if a.collectionState.UpdatedAt.IsZero() {
		a.collectionState.UpdatedAt = time.Now()
	}
	a.collectionMu.Unlock()
	a.persistCollectionRuntime()
}

func (a *App) appendTargetResolutionDiagnostic(diag collectionTargetResolutionDiagnostic) error {
	a.recordTargetResolutionDiagnostic(diag)
	if err := a.appendRuntimeJSONLine("collection-target-resolution.ndjson", diag); err != nil {
		return err
	}
	a.notifyRuntimeChanged("target_resolution")
	return nil
}

func (a *App) appendCollectionPagingDiagnostic(diag collectionPagingDiagnostic) error {
	a.recordCollectionPagingDiagnostic(diag)
	if err := a.appendRuntimeJSONLine("collection-paging.ndjson", diag); err != nil {
		return err
	}
	a.notifyRuntimeChanged("paging")
	return nil
}

func (a *App) appendCollectionChannelAttemptDiagnostic(diag collectionChannelAttemptDiagnostic) error {
	a.recordCollectionChannelAttempt(diag)
	if err := a.appendRuntimeJSONLine("collection-channel-attempts.ndjson", diag); err != nil {
		return err
	}
	a.notifyRuntimeChanged("channel_attempt")
	return nil
}

func selectCollectionChannelProbeCandidates(candidates []model.CollectionChannelCandidate) ([]model.CollectionChannelCandidate, int, int) {
	eligible := make([]model.CollectionChannelCandidate, 0, len(candidates))
	filteredNonText := 0
	filteredNonPrimaryPos := 0
	categoryNames := collectionChannelCategoryNames(candidates)

	for _, candidate := range candidates {
		if strings.TrimSpace(candidate.ID) == "" {
			continue
		}
		if candidate.Type != 0 {
			filteredNonText++
			continue
		}
		if candidate.Position != 0 {
			filteredNonPrimaryPos++
		}
		eligible = append(eligible, candidate)
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		leftPriority := collectionChannelPriority(eligible[i], categoryNames[eligible[i].ParentID])
		rightPriority := collectionChannelPriority(eligible[j], categoryNames[eligible[j].ParentID])
		if leftPriority != rightPriority {
			return leftPriority > rightPriority
		}

		leftMessage, leftHasMessage := snowflakeSortKey(eligible[i].LastMessageID)
		rightMessage, rightHasMessage := snowflakeSortKey(eligible[j].LastMessageID)
		if leftHasMessage != rightHasMessage {
			return leftHasMessage
		}
		if leftHasMessage && rightHasMessage && leftMessage != rightMessage {
			return leftMessage > rightMessage
		}
		if eligible[i].Position != eligible[j].Position {
			return eligible[i].Position < eligible[j].Position
		}
		return eligible[i].ID < eligible[j].ID
	})
	return eligible, filteredNonText, filteredNonPrimaryPos
}

func excludeCollectionChannelCandidates(candidates []model.CollectionChannelCandidate, excludedIDs ...string) []model.CollectionChannelCandidate {
	if len(candidates) == 0 {
		return nil
	}
	excluded := make(map[string]struct{}, len(excludedIDs))
	for _, id := range excludedIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			excluded[id] = struct{}{}
		}
	}
	if len(excluded) == 0 {
		cloned := make([]model.CollectionChannelCandidate, len(candidates))
		copy(cloned, candidates)
		return cloned
	}

	filtered := make([]model.CollectionChannelCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if _, skip := excluded[strings.TrimSpace(candidate.ID)]; skip {
			continue
		}
		filtered = append(filtered, candidate)
	}
	return filtered
}

func buildCollectionCandidateQueue(selected model.CollectionChannelCandidate, fallbacks []model.CollectionChannelCandidate, limit int) []model.CollectionChannelCandidate {
	selectedID := strings.TrimSpace(selected.ID)
	if selectedID == "" {
		return nil
	}
	if limit <= 0 {
		limit = 1
	}

	queue := make([]model.CollectionChannelCandidate, 0, minCollectionCandidates(limit, len(fallbacks)+1))
	queue = append(queue, selected)
	seen := map[string]struct{}{selectedID: {}}

	for _, candidate := range fallbacks {
		if len(queue) >= limit {
			break
		}
		candidateID := strings.TrimSpace(candidate.ID)
		if candidateID == "" {
			continue
		}
		if _, exists := seen[candidateID]; exists {
			continue
		}
		queue = append(queue, candidate)
		seen[candidateID] = struct{}{}
	}
	return queue
}

func collectionChannelCategoryNames(candidates []model.CollectionChannelCandidate) map[string]string {
	categoryNames := make(map[string]string)
	for _, candidate := range candidates {
		if candidate.Type != 4 {
			continue
		}
		candidateID := strings.TrimSpace(candidate.ID)
		if candidateID == "" {
			continue
		}
		categoryNames[candidateID] = candidate.Name
	}
	return categoryNames
}

func collectionChannelPriority(candidate model.CollectionChannelCandidate, categoryName string) int {
	priority := collectionChannelKeywordPriority(candidate.Name)
	priority += collectionChannelKeywordPriority(categoryName)
	if strings.TrimSpace(candidate.LastMessageID) != "" {
		priority += 10
	}
	return priority
}

func collectionChannelKeywordPriority(name string) int {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return 0
	}

	priority := 0
	if strings.Contains(normalized, "general") {
		priority += 35
	}
	if strings.Contains(normalized, "chat") {
		priority += 25
	}
	if strings.Contains(normalized, "lounge") {
		priority += 25
	}
	if strings.Contains(normalized, "community") || strings.Contains(normalized, "social") || strings.Contains(normalized, "talk") {
		priority += 12
	}
	if strings.Contains(normalized, "discussion") || strings.Contains(normalized, "discuss") {
		priority += 8
	}
	if strings.Contains(normalized, "strategy") || strings.Contains(normalized, "guide") {
		priority -= 12
	}
	for _, keyword := range []string{"rule", "rules", "assign", "role", "verify", "verification", "update", "updates", "announce", "announcement", "info", "information", "log", "logs", "bot", "staff", "mod", "admin", "archive"} {
		if strings.Contains(normalized, keyword) {
			priority -= 25
		}
	}
	return priority
}

func snowflakeSortKey(raw string) (uint64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func findCollectionChannelCandidate(candidates []model.CollectionChannelCandidate, channelID string) (model.CollectionChannelCandidate, bool) {
	channelID = strings.TrimSpace(channelID)
	if channelID == "" {
		return model.CollectionChannelCandidate{}, false
	}
	for _, candidate := range candidates {
		if candidate.ID == channelID {
			return candidate, true
		}
	}
	return model.CollectionChannelCandidate{}, false
}

func minCollectionCandidates(left int, right int) int {
	if left < right {
		return left
	}
	return right
}

func channelCollectionResultFromState(state *guildCollectionState) channelCollectionResult {
	result := channelCollectionResult{
		FirstValidSignalAt: state.FirstValidSignalAt,
		MemberPages:        state.MemberPagesConfirmed,
		MembersObserved:    state.ExtractedMembersObserved,
		MaintenanceCount:   state.MaintenanceCount,
		StallCount:         state.StallCount,
	}
	if state.LastEffectiveUpdate.ValidRangeCount > 0 {
		result.LastValidRangeStart = state.LastEffectiveUpdate.RangeStart
		result.LastValidRangeEnd = state.LastEffectiveUpdate.RangeEnd
		return result
	}
	result.LastValidRangeStart = state.HighestConfirmedStart
	result.LastValidRangeEnd = state.HighestConfirmedRangeEnd
	return result
}

func (a *App) selectPagingDelayReason(plan pagingPlan, state *guildCollectionState) string {
	if state.PendingDelayReason != "" {
		return state.PendingDelayReason
	}
	switch plan.Trigger {
	case pagingTriggerStallRetry:
		return pagingDelayReasonDuplicatePage
	case pagingTriggerReplayAfterRecover:
		return pagingDelayReasonPostReconnect
	}
	if state.PagingRequestsSent == 0 {
		return pagingDelayReasonInitial
	}
	return pagingDelayReasonNormal
}

func (a *App) executeCollectionPlan(ctx context.Context, state *guildCollectionState, plan pagingPlan, observation *model.MemberListObservation, roundTrip time.Duration) error {
	payload := buildSubscriptionPayload(state.Target.GuildID, state.Target.ChildChannelID, plan.Ranges, plan.IncludeFlags)
	state.commitPlan(plan, payload)

	reason := ""
	delay := time.Duration(0)
	if !(plan.Trigger == pagingTriggerInitial && plan.IncludeFlags) {
		reason = a.selectPagingDelayReason(plan, state)
		state.PendingDelayReason = ""
		delay = a.calculatePagingDelay(reason, roundTrip)
	}

	if err := a.appendCollectionPagingDiagnostic(collectionPagingDiagnostic{
		ObservedAt:          time.Now(),
		Source:              state.Source,
		GuildID:             state.Target.GuildID,
		GuildName:           state.Target.GuildName,
		ChildChannelID:      state.Target.ChildChannelID,
		ChildChannelName:    state.Target.ChildChannelName,
		Phase:               string(plan.Phase),
		Trigger:             plan.Trigger,
		RequestedStart:      plan.RequestedStart,
		DelayMS:             delay.Milliseconds(),
		Reason:              reason,
		LastRoundTripMS:     roundTrip.Milliseconds(),
		HighestConfirmedEnd: state.HighestConfirmedRangeEnd,
		TailCandidate:       state.TailCandidate,
		RequestedRanges:     cloneMemberListRanges(plan.Ranges),
		ObservedRanges:      observedRanges(observation),
		ObservedRangeStart:  observedRangeStart(observation),
		ObservedRangeEnd:    observedRangeEnd(observation),
		ObservedItemsCount:  observedItemsCount(observation),
		ObservedOnlineCount: observedOnlineCount(observation),
	}); err != nil {
		a.logger.Warn("runtime", "failed to persist collection paging diagnostic", "guild_id", state.Target.GuildID, "child_channel_id", state.Target.ChildChannelID, "error", err.Error())
	}

	if delay > 0 {
		a.updateCollectionProgress(func(progress *model.CollectionProgress) {
			progress.NextPageDelayMS = delay.Milliseconds()
			progress.PagingDelayReason = reason
			progress.UpdatedAt = time.Now()
		})
		a.logger.Debug(
			"collection",
			"paging delay scheduled",
			"guild_id", state.Target.GuildID,
			"child_channel_id", state.Target.ChildChannelID,
			"pos", plan.RequestedStart,
			"reason", reason,
			"trigger", plan.Trigger,
			"phase", plan.Phase,
			"delay_ms", delay.Milliseconds(),
			"last_round_trip_ms", roundTrip.Milliseconds(),
		)
		if err := waitForPagingDelay(ctx, delay); err != nil {
			return err
		}
	}

	theology, err := a.sendSubscription(ctx, state.Target.Theology, payload)
	if err != nil {
		return err
	}

	state.Target.Theology = theology
	state.LastSubscriptionSentAt = time.Now()
	if plan.Phase != pagingPhaseShallowInitial {
		state.PagingRequestsSent++
	}

	guildPhase := "paging"
	if plan.Phase == pagingPhaseShallowInitial {
		guildPhase = "waiting_first_page"
	}
	a.syncCollectionProgressWithState(state, nil, roundTrip, guildPhase)
	a.logger.Info(
		"collection",
		"paging subscription sent",
		"guild_id", state.Target.GuildID,
		"child_channel_id", state.Target.ChildChannelID,
		"phase", plan.Phase,
		"trigger", plan.Trigger,
		"requested_start", plan.RequestedStart,
	)
	return nil
}

func (a *App) syncCollectionProgressWithState(state *guildCollectionState, observation *model.MemberListObservation, roundTrip time.Duration, guildPhase string) {
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.GuildPhase = guildPhase
		progress.ChannelPhase = guildPhase
		progress.Phase = string(state.Phase)
		progress.RecoveryState = "idle"
		progress.RecoveryAttempts = state.RecoveryAttempts
		progress.ActiveGatewayConnID = state.Target.Theology
		progress.CurrentOnlineCount = state.LastOnlineCount
		progress.LastSubscription = state.LastSubscription
		progress.LastSubscriptionRanges = cloneMemberListRanges(state.LastSubscriptionRanges)
		progress.LastEffectiveUpdateRanges = cloneMemberListRanges(state.LastEffectiveUpdateRanges)
		progress.StallCount = state.StallCount
		progress.MaintenanceCount = state.MaintenanceCount
		progress.TailCandidate = state.TailCandidate
		progress.MemberPagesConfirmed = state.MemberPagesConfirmed
		progress.NextPageDelayMS = 0
		progress.NextChannelDelayMS = 0
		progress.PagingDelayReason = ""
		progress.LastError = ""

		if state.LastRequestedStart >= 0 {
			progress.CurrentRangeStart = state.LastRequestedStart
		} else {
			progress.CurrentRangeStart = 0
		}
		if state.LastRequestedEnd >= 0 {
			progress.CurrentRangeEnd = state.LastRequestedEnd
		} else {
			progress.CurrentRangeEnd = 0
		}
		if state.CurrentBaseRangeStart >= 0 {
			progress.CurrentBaseRangeStart = state.CurrentBaseRangeStart
			progress.CurrentBaseRangeEnd = state.CurrentBaseRangeEnd
		} else {
			progress.CurrentBaseRangeStart = 0
			progress.CurrentBaseRangeEnd = 0
		}
		if state.NextExpectedRangeStart >= 0 {
			progress.NextExpectedRangeStart = state.NextExpectedRangeStart
			progress.NextExpectedRangeEnd = state.NextExpectedRangeEnd
		} else {
			progress.NextExpectedRangeStart = 0
			progress.NextExpectedRangeEnd = 0
		}

		if observation != nil {
			progress.LastEventType = "GUILD_MEMBER_LIST_UPDATE"
			progress.LastRoundTripMS = roundTrip.Milliseconds()
			progress.LastSuccessAt = observation.ObservedAt.Format(time.RFC3339)
			if observation.ValidRangeCount > 0 {
				progress.CurrentRangeStart = observation.RangeStart
				progress.CurrentRangeEnd = observation.RangeEnd
			}
		}
		progress.UpdatedAt = time.Now()
	})
}

func (a *App) applyCollectionStateDeltas(state *guildCollectionState, previousPages int, previousMaintenance int, previousTailPages int) {
	pageDelta := state.MemberPagesConfirmed - previousPages
	maintenanceDelta := state.MaintenanceCount - previousMaintenance
	tailDelta := state.TailPagesConfirmed - previousTailPages
	if pageDelta == 0 && maintenanceDelta == 0 && tailDelta == 0 {
		return
	}

	a.updateRunSummary(func(summary *model.CollectionRunSummary) {
		summary.MemberPagesConfirmed += pageDelta
		summary.MaintenancePacketsSeen += maintenanceDelta
		summary.TailPagesConfirmed += tailDelta
		summary.UpdatedAt = time.Now()
	})
}

func memberListObservationFromEvent(event model.GatewayEvent) (model.MemberListObservation, bool) {
	if event.MemberList != nil {
		return *event.MemberList, true
	}
	return discordgateway.ParseMemberListObservation(event.Payload.Data, event.Time)
}

func memberListUpdateFromObservation(observation model.MemberListObservation) (model.MemberListUpdate, bool) {
	if observation.ValidRangeCount == 0 {
		return model.MemberListUpdate{}, false
	}
	return model.MemberListUpdate{
		GuildID:          observation.GuildID,
		OnlineCount:      observation.OnlineCount,
		RangeStart:       observation.RangeStart,
		RangeEnd:         observation.RangeEnd,
		ItemsCount:       observation.ItemsCount,
		ExtractedMembers: observation.ExtractedMembers,
		GroupCount:       observation.GroupCount,
		GroupsTotalCount: observation.GroupsTotalCount,
		OpsCount:         observation.OpsCount,
		ValidRangeCount:  observation.ValidRangeCount,
		MaintenanceOps:   observation.MaintenanceOps,
		Ranges:           cloneMemberListRanges(observation.Ranges),
		ObservedAt:       observation.ObservedAt,
	}, true
}

func observedRanges(observation *model.MemberListObservation) []model.MemberListRange {
	if observation == nil {
		return nil
	}
	return cloneMemberListRanges(observation.Ranges)
}

func observedRangeStart(observation *model.MemberListObservation) int {
	if observation == nil {
		return 0
	}
	return observation.RangeStart
}

func observedRangeEnd(observation *model.MemberListObservation) int {
	if observation == nil {
		return 0
	}
	return observation.RangeEnd
}

func observedItemsCount(observation *model.MemberListObservation) int {
	if observation == nil {
		return 0
	}
	return observation.ItemsCount
}

func observedOnlineCount(observation *model.MemberListObservation) int {
	if observation == nil {
		return 0
	}
	return observation.OnlineCount
}

func (a *App) calculatePagingDelay(reason string, lastRoundTrip time.Duration) time.Duration {
	switch reason {
	case pagingDelayReasonInitial:
		return randomDurationBetween(a.cfg.PagingInitialMinDelay(), a.cfg.PagingInitialMaxDelay())
	case pagingDelayReasonEmptyPage, pagingDelayReasonDuplicatePage, pagingDelayReasonPostReconnect:
		return randomDurationBetween(a.cfg.PagingRecoveryMinDelay(), a.cfg.PagingRecoveryMaxDelay())
	default:
		jitter := randomDurationBetween(a.cfg.PagingJitterMin(), a.cfg.PagingJitterMax())
		computed := time.Duration(float64(lastRoundTrip)*a.cfg.Runtime.PagingDelayFactor) + jitter
		return clampDuration(computed, a.cfg.PagingMinDelay(), a.cfg.PagingMaxDelay())
	}
}

func calculateRoundTrip(sentAt time.Time, observedAt time.Time) time.Duration {
	if sentAt.IsZero() {
		return 0
	}
	if observedAt.IsZero() {
		observedAt = time.Now()
	}
	if observedAt.Before(sentAt) {
		return 0
	}
	return observedAt.Sub(sentAt)
}

func subscriptionWaitDeadline(sentAt time.Time, timeout time.Duration) time.Time {
	if sentAt.IsZero() {
		return time.Now().Add(timeout)
	}
	return sentAt.Add(timeout)
}

func remainingUntilDeadline(deadline time.Time) time.Duration {
	remaining := time.Until(deadline)
	if remaining < 0 {
		return 0
	}
	return remaining
}

func refreshSubscriptionWaitDeadline(deadline time.Time, previousSentAt time.Time, currentSentAt time.Time, timeout time.Duration) time.Time {
	if currentSentAt.IsZero() {
		return deadline
	}
	if previousSentAt.Equal(currentSentAt) {
		return deadline
	}
	return subscriptionWaitDeadline(currentSentAt, timeout)
}

func waitForPagingDelay(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func randomDurationBetween(min time.Duration, max time.Duration) time.Duration {
	if max <= min {
		return min
	}
	delta := max - min
	return min + time.Duration(rand.Int63n(int64(delta)+1))
}

func clampDuration(value time.Duration, min time.Duration, max time.Duration) time.Duration {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func extractGuildChannelCandidates(raw []byte) []model.CollectionChannelCandidate {
	var object struct {
		Channels []model.CollectionChannelCandidate `json:"channels"`
	}
	if err := json.Unmarshal(raw, &object); err == nil && len(object.Channels) > 0 {
		return object.Channels
	}

	var list []model.CollectionChannelCandidate
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		return list
	}
	return nil
}

func extractGuildMetadata(raw []byte) model.GatewayGuild {
	var payload struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		RulesChannelID string `json:"rules_channel_id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return model.GatewayGuild{}
	}
	return model.GatewayGuild{
		ID:             payload.ID,
		Name:           payload.Name,
		RulesChannelID: payload.RulesChannelID,
	}
}

func extractGatewayGuildCatalog(raw []byte) []model.GatewayGuild {
	var payload []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}

	guilds := make([]model.GatewayGuild, 0, len(payload))
	for _, guild := range payload {
		if strings.TrimSpace(guild.ID) == "" {
			continue
		}
		guilds = append(guilds, model.GatewayGuild{
			ID:   guild.ID,
			Name: guild.Name,
		})
	}
	return guilds
}

func extractChannelName(raw []byte) string {
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ""
	}
	return payload.Name
}

const (
	probeReasonAccepted               = "accepted"
	probeReasonRequestError           = "request_error"
	probeReasonInvalidResponse        = "invalid_response"
	probeReasonStaticPermissionDenied = "static_permission_denied"
	probeReasonWrongType              = "wrong_type"
	probeReasonGuildMismatch          = "guild_mismatch"
)

func parseProbedCollectionChannel(raw []byte) (probedCollectionChannel, bool) {
	var payload probedCollectionChannel
	if err := json.Unmarshal(raw, &payload); err != nil {
		return probedCollectionChannel{}, false
	}
	if strings.TrimSpace(payload.ID) == "" {
		return probedCollectionChannel{}, false
	}
	return payload, true
}

func mergeCandidateWithProbe(candidate model.CollectionChannelCandidate, probe probedCollectionChannel) model.CollectionChannelCandidate {
	if candidate.ID == "" {
		candidate.ID = probe.ID
	}
	if candidate.Name == "" {
		candidate.Name = probe.Name
	}
	candidate.Type = probe.Type
	candidate.Position = probe.Position
	if candidate.ParentID == "" {
		candidate.ParentID = probe.ParentID
	}
	if candidate.Flags == 0 {
		candidate.Flags = probe.Flags
	}
	if candidate.LastMessageID == "" {
		candidate.LastMessageID = probe.LastMessageID
	}
	return candidate
}

func probeGuildMatches(probe probedCollectionChannel, guildID string) bool {
	if strings.TrimSpace(guildID) == "" || strings.TrimSpace(probe.GuildID) == "" {
		return true
	}
	return probe.GuildID == guildID
}

func classifyProbeReason(probeErr error, ok bool, parsed bool, probe probedCollectionChannel, guildID string) string {
	if probeErr != nil {
		return probeReasonRequestError
	}
	if !parsed {
		return probeReasonInvalidResponse
	}
	if probe.Type != 0 {
		return probeReasonWrongType
	}
	if !probeGuildMatches(probe, guildID) {
		return probeReasonGuildMismatch
	}
	if !ok {
		return probeReasonInvalidResponse
	}
	return probeReasonAccepted
}

func diagStatusForProbeReason(scope string, reason string) string {
	if scope == "rules" {
		switch reason {
		case probeReasonRequestError:
			return "rules_channel_probe_failed"
		case probeReasonStaticPermissionDenied:
			return "rules_channel_static_permission_denied"
		case probeReasonWrongType:
			return "rules_channel_wrong_type"
		case probeReasonGuildMismatch:
			return "rules_channel_guild_mismatch"
		case probeReasonInvalidResponse:
			return "rules_channel_invalid_response"
		case probeReasonAccepted:
			return "rules_channel_selected_direct"
		default:
			return "rules_channel_probe_failed"
		}
	}

	switch reason {
	case probeReasonRequestError:
		return "probe_candidate_inaccessible"
	case probeReasonStaticPermissionDenied:
		return "probe_candidate_static_permission_denied"
	case probeReasonWrongType:
		return "probe_candidate_wrong_type"
	case probeReasonGuildMismatch:
		return "probe_candidate_guild_mismatch"
	case probeReasonInvalidResponse:
		return "probe_candidate_invalid_response"
	case probeReasonAccepted:
		return "probe_candidate_selected"
	default:
		return "probe_failed"
	}
}

func queuedCandidateProbeError(reason string, probeErr error) error {
	switch reason {
	case probeReasonAccepted:
		return nil
	case probeReasonRequestError:
		if probeErr != nil {
			return fmt.Errorf("queued candidate preflight probe failed: %w", probeErr)
		}
		return errors.New("queued candidate preflight probe failed")
	case probeReasonStaticPermissionDenied:
		return errors.New("queued candidate preflight rejected by static permission check")
	case probeReasonWrongType:
		return errors.New("queued candidate preflight rejected non-text channel")
	case probeReasonGuildMismatch:
		return errors.New("queued candidate preflight rejected guild mismatch")
	case probeReasonInvalidResponse:
		return errors.New("queued candidate preflight returned invalid response")
	default:
		if probeErr != nil {
			return fmt.Errorf("queued candidate preflight failed: %w", probeErr)
		}
		return errors.New("queued candidate preflight failed")
	}
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func buildInitialSubscription(guildID string, childChannelID string) string {
	return buildSubscriptionPayload(guildID, childChannelID, buildInitialSubscriptionRanges(), true)
}

func parseMemberListUpdate(raw json.RawMessage, observedAt time.Time) (model.MemberListUpdate, bool) {
	return discordgateway.ParseMemberListUpdate(raw, observedAt)
}

func buildSubscriptionPayload(guildID string, childChannelID string, ranges []model.MemberListRange, includeFlags bool) string {
	channelRanges := make([][]int, 0, len(ranges))
	for _, r := range ranges {
		channelRanges = append(channelRanges, []int{r.Start, r.End})
	}

	subscription := map[string]any{
		"channels": map[string]any{
			childChannelID: channelRanges,
		},
	}
	if includeFlags {
		subscription["typing"] = true
		subscription["activities"] = true
		subscription["threads"] = true
		subscription["members"] = []any{}
		subscription["member_updates"] = false
		subscription["thread_member_lists"] = []any{}
	}

	payload := map[string]any{
		"op": 37,
		"d": map[string]any{
			"subscriptions": map[string]any{
				guildID: subscription,
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(body)
}

func alignRangeStart(value int) int {
	if value <= 0 {
		return 0
	}
	remainder := value % 100
	if remainder == 0 {
		return value
	}
	return value + (100 - remainder)
}
