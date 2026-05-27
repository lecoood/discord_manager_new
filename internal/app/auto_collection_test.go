package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"discord_manager/internal/cdp"
	discordgateway "discord_manager/internal/discord/gateway"
	"discord_manager/internal/logging"
	"discord_manager/internal/model"
	"discord_manager/internal/session"
	"discord_manager/internal/userpool"
)

func TestExtractGuildChannelCandidatesSupportsObjectAndArray(t *testing.T) {
	objectPayload := []byte(`{"channels":[{"id":"1","name":"general","type":0,"position":1,"last_message_id":"101","permission_overwrites":[{"id":"guild-1","type":0,"allow":"0","deny":"1024"}]}]}`)
	arrayPayload := []byte(`[{"id":"2","name":"chat","type":0,"position":2,"last_message_id":"202"}]`)

	objectCandidates := extractGuildChannelCandidates(objectPayload)
	if len(objectCandidates) != 1 || objectCandidates[0].ID != "1" || objectCandidates[0].Name != "general" {
		t.Fatalf("unexpected object candidates: %+v", objectCandidates)
	}
	if objectCandidates[0].LastMessageID != "101" {
		t.Fatalf("unexpected object candidate last message id: %+v", objectCandidates[0])
	}
	if len(objectCandidates[0].PermissionOverwrites) != 1 || objectCandidates[0].PermissionOverwrites[0].Deny != "1024" {
		t.Fatalf("unexpected object candidate permission overwrites: %+v", objectCandidates[0].PermissionOverwrites)
	}

	arrayCandidates := extractGuildChannelCandidates(arrayPayload)
	if len(arrayCandidates) != 1 || arrayCandidates[0].ID != "2" || arrayCandidates[0].Name != "chat" {
		t.Fatalf("unexpected array candidates: %+v", arrayCandidates)
	}
	if arrayCandidates[0].LastMessageID != "202" {
		t.Fatalf("unexpected array candidate last message id: %+v", arrayCandidates[0])
	}
}

func TestExtractGuildMetadata(t *testing.T) {
	raw := []byte(`{"id":"guild-3","name":"Heartopia","rules_channel_id":"rule-1"}`)

	metadata := extractGuildMetadata(raw)
	if metadata.ID != "guild-3" {
		t.Fatalf("unexpected guild id: %+v", metadata)
	}
	if metadata.Name != "Heartopia" {
		t.Fatalf("unexpected guild name: %+v", metadata)
	}
	if metadata.RulesChannelID != "rule-1" {
		t.Fatalf("unexpected rules channel id: %+v", metadata)
	}
}

func TestExtractGatewayGuildCatalog(t *testing.T) {
	raw := []byte(`[
		{"id":"guild-1","name":"Guild One"},
		{"id":"guild-2","name":"Guild Two"},
		{"id":"","name":"ignored"}
	]`)

	guilds := extractGatewayGuildCatalog(raw)
	if len(guilds) != 2 {
		t.Fatalf("expected two guilds, got %+v", guilds)
	}
	if guilds[0].ID != "guild-1" || guilds[0].Name != "Guild One" {
		t.Fatalf("unexpected first guild: %+v", guilds[0])
	}
	if guilds[1].ID != "guild-2" || guilds[1].Name != "Guild Two" {
		t.Fatalf("unexpected second guild: %+v", guilds[1])
	}
}

func TestParseMemberListUpdate(t *testing.T) {
	raw := json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"range":[0,99],"items":[{"member":{}},{"member":{}}]},{"range":[-1,-1],"items":[{"member":{}}]},{"range":[100,199],"items":[{"member":{}}]}]}`)

	update, ok := parseMemberListUpdate(raw, time.Unix(1700000000, 0))
	if !ok {
		t.Fatal("expected member list update to parse")
	}
	if update.GuildID != "guild-1" || update.OnlineCount != 3260 {
		t.Fatalf("unexpected update: %+v", update)
	}
	if update.RangeStart != 100 || update.RangeEnd != 199 {
		t.Fatalf("unexpected range: %+v", update)
	}
	if update.ItemsCount != 3 || update.ValidRangeCount != 2 || update.MaintenanceOps != 1 {
		t.Fatalf("unexpected items count: %+v", update)
	}
	if len(update.Ranges) != 2 || update.Ranges[0].Start != 0 || update.Ranges[1].Start != 100 {
		t.Fatalf("unexpected ranges: %+v", update.Ranges)
	}
}

func TestParseMemberListUpdateIgnoresMaintenanceOnlyPackets(t *testing.T) {
	raw := json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"range":[-1,-1],"items":[{"member":{}}]}]}`)

	if _, ok := parseMemberListUpdate(raw, time.Unix(1700000000, 0)); ok {
		t.Fatal("expected maintenance-only packet to be ignored for paging")
	}
}

func TestParseMemberListUpdateAcceptsSyncRangeWithoutItems(t *testing.T) {
	raw := json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"op":"SYNC","range":[100,199]}]}`)

	update, ok := parseMemberListUpdate(raw, time.Unix(1700000000, 0))
	if !ok {
		t.Fatal("expected empty SYNC range to be preserved for paging")
	}
	if update.RangeStart != 100 || update.RangeEnd != 199 {
		t.Fatalf("unexpected range: %+v", update)
	}
	if update.ValidRangeCount != 1 || update.ItemsCount != 0 || update.MaintenanceOps != 0 {
		t.Fatalf("unexpected empty SYNC update summary: %+v", update)
	}
}

func TestBuildInitialSubscription(t *testing.T) {
	payload := buildInitialSubscription(`guild"1`, `child\2`)
	if !strings.Contains(payload, `guild\"1`) {
		t.Fatalf("expected guild id to be JSON-escaped, got %q", payload)
	}
	if !strings.Contains(payload, `child\\2`) {
		t.Fatalf("expected child channel id to be JSON-escaped, got %q", payload)
	}
	if !strings.Contains(payload, `"op":37`) || !strings.Contains(payload, `[[0,99]]`) {
		t.Fatalf("unexpected payload: %q", payload)
	}
	if !strings.Contains(payload, `"members":[]`) || !strings.Contains(payload, `"member_updates":false`) || !strings.Contains(payload, `"thread_member_lists":[]`) {
		t.Fatalf("expected initial payload to include browser-style member list flags, got %q", payload)
	}
}

func TestBuildDeepExpandSubscription(t *testing.T) {
	payload := buildSubscriptionPayload("guild-1", "child-1", buildDeepExpandRanges(300), false)
	if !strings.Contains(payload, `[[0,99],[300,399],[400,499]]`) {
		t.Fatalf("unexpected payload: %q", payload)
	}
	if strings.Contains(payload, `"members":[]`) || strings.Contains(payload, `"member_updates":false`) || strings.Contains(payload, `"thread_member_lists":[]`) {
		t.Fatalf("expected deep paging payload to omit initial-only member list flags, got %q", payload)
	}
}

func TestResolveCollectionTargetPrefersProbeCandidateOverRulesChannel(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-1","name":"Guild One","rules_channel_id":"rules-1"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"rules-1","name":"rules","type":0,"position":1,"last_message_id":"101"},
				{"id":"general-1","name":"general-chat","type":0,"position":89,"last_message_id":"301"},
				{"id":"lounge-1","name":"astral-express-lounge","type":0,"position":90,"last_message_id":"201"},
				{"id":"log-1","name":"log","type":0,"position":61,"last_message_id":"401"},
				{"id":"voice-1","name":"voice","type":2,"position":0,"last_message_id":"501"}
			]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			switch channelID {
			case "general-1":
				return true, []byte(`{"id":"general-1","guild_id":"guild-1","name":"general-chat","type":0,"position":89}`), nil
			case "lounge-1", "log-1", "rules-1":
				return true, []byte(fmt.Sprintf(`{"id":"%s","guild_id":"guild-1","name":"%s","type":0,"position":1}`, channelID, channelID)), nil
			default:
				t.Fatalf("unexpected probe channel: %s", channelID)
			}
			return false, nil, nil
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-1", Name: "Guild One"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect rules-channel selection")
	}
	if target.ChildChannelID != "general-1" || target.ChildChannelName != "general-chat" {
		t.Fatalf("unexpected target: %+v", target)
	}
	if len(target.Candidates) != 4 {
		t.Fatalf("expected selected candidate plus remaining queue, got %+v", target.Candidates)
	}
	if target.Candidates[0].ID != "general-1" || target.Candidates[1].ID != "lounge-1" || target.Candidates[2].ID != "log-1" || target.Candidates[3].ID != "rules-1" {
		t.Fatalf("unexpected candidate queue: %+v", target.Candidates)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.CandidateTotal != 5 || diag.EligibleTotal != 4 {
		t.Fatalf("unexpected diagnostic counters: %+v", diag)
	}
	if diag.ProbeAttemptCount != 1 || diag.ProbeSuccessCount != 1 || diag.ProbeSuccessChannelID != "general-1" {
		t.Fatalf("unexpected probe counters: %+v", diag)
	}
	if diag.Status != "probe_candidate_selected" || diag.SelectedChannelID != "general-1" || diag.SelectedByRules {
		t.Fatalf("unexpected diagnostic selection: %+v", diag)
	}
	if !diag.UsedGuildChannelsList {
		t.Fatalf("expected guild channel list request marker: %+v", diag)
	}
	if diag.RulesChannelProbeStatus != "" {
		t.Fatalf("unexpected rules-channel probe status: %+v", diag)
	}
}

func TestResolveCollectionTargetHonorsOnlyLargestChannelPerGuildSetting(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-largest","name":"Guild Largest","rules_channel_id":"rules-largest"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"general-largest","name":"general-chat","type":0,"position":1,"last_message_id":"301"},
				{"id":"fallback-largest","name":"fallback-chat","type":0,"position":2,"last_message_id":"201"},
				{"id":"rules-largest","name":"rules","type":0,"position":3,"last_message_id":"101"}
			]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			return true, []byte(fmt.Sprintf(`{"id":"%s","guild_id":"guild-largest","name":"%s","type":0,"position":1}`, channelID, channelID)), nil
		},
	})
	app.cfg.Runtime.OnlyLargestChannelPerGuild = true

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-largest", Name: "Guild Largest"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect rules-channel selection")
	}
	if len(target.Candidates) != 1 || target.Candidates[0].ID != "general-largest" {
		t.Fatalf("expected single selected candidate, got %+v", target.Candidates)
	}
}

func TestResolveCollectionTargetHonorsChannelRetryLimitSetting(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-retry","name":"Guild Retry","rules_channel_id":"rules-retry"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"general-retry","name":"general-chat","type":0,"position":1,"last_message_id":"401"},
				{"id":"fallback-a","name":"fallback-a","type":0,"position":2,"last_message_id":"301"},
				{"id":"fallback-b","name":"fallback-b","type":0,"position":3,"last_message_id":"201"},
				{"id":"rules-retry","name":"rules","type":0,"position":4,"last_message_id":"101"}
			]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			return true, []byte(fmt.Sprintf(`{"id":"%s","guild_id":"guild-retry","name":"%s","type":0,"position":1}`, channelID, channelID)), nil
		},
	})
	retryEnabled := true
	maxRetries := 1
	app.cfg.Runtime.RetryFailedChannels = &retryEnabled
	app.cfg.Runtime.MaxChannelRetries = &maxRetries

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-retry", Name: "Guild Retry"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect rules-channel selection")
	}
	if len(target.Candidates) != 2 {
		t.Fatalf("expected selected candidate plus one retry candidate, got %+v", target.Candidates)
	}
	if target.Candidates[0].ID != "general-retry" || target.Candidates[1].ID != "fallback-a" {
		t.Fatalf("unexpected retry-limited candidate queue: %+v", target.Candidates)
	}

	app = newResolveTargetTestApp(t, app.restClient)
	retryDisabled := false
	app.cfg.Runtime.RetryFailedChannels = &retryDisabled

	target, usedRules, err = app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-retry", Name: "Guild Retry"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget with retry disabled returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect rules-channel selection")
	}
	if len(target.Candidates) != 1 || target.Candidates[0].ID != "general-retry" {
		t.Fatalf("expected retry-disabled queue to keep only the first candidate, got %+v", target.Candidates)
	}
}

func TestResolveCollectionTargetFallsBackToProbeCandidateWhenRulesChannelProbeFails(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-2","name":"Guild Two","rules_channel_id":"rules-2"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"probe-2","name":"probe","type":0,"position":0,"last_message_id":"999"},
				{"id":"rules-2","name":"rules","type":0,"position":1,"last_message_id":"303"}
			]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			switch channelID {
			case "rules-2":
				return false, []byte(`{"id":"rules-2","guild_id":"guild-2","name":"rules","type":15,"position":1}`), nil
			case "probe-2":
				return true, []byte(`{"id":"probe-2","guild_id":"guild-2","name":"probe","type":0,"position":0}`), nil
			default:
				t.Fatalf("unexpected probe channel: %s", channelID)
				return false, nil, nil
			}
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-2", Name: "Guild Two"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect fallback candidate selection to be marked as rules-channel selection")
	}
	if target.ChildChannelID != "probe-2" || len(target.Candidates) != 2 || target.Candidates[0].ID != "probe-2" || target.Candidates[1].ID != "rules-2" {
		t.Fatalf("unexpected target: %+v", target)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.CandidateTotal != 2 || diag.EligibleTotal != 2 {
		t.Fatalf("unexpected probe diagnostic: %+v", diag)
	}
	if diag.Status != "probe_candidate_selected" || diag.ProbeAttemptCount != 1 || diag.ProbeSuccessCount != 1 || diag.ProbeSuccessChannelID != "probe-2" {
		t.Fatalf("unexpected probe failure diagnostic: %+v", diag)
	}
	if diag.RulesChannelProbeStatus != "" || diag.FallbackUsed {
		t.Fatalf("unexpected rules/fallback diagnostic: %+v", diag)
	}
}

func TestResolveCollectionTargetSelectsRulesCandidateAfterHigherPriorityCandidatesFail(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-rules","name":"Guild Rules","rules_channel_id":"rules-r"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"general-r","name":"general-chat","type":0,"position":89,"last_message_id":"111"},
				{"id":"rules-r","name":"rules","type":0,"position":1,"last_message_id":"222"}
			]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			switch channelID {
			case "general-r":
				return false, []byte(`{"id":"general-r","guild_id":"guild-rules","name":"general-chat","type":15,"position":89}`), nil
			case "rules-r":
				return true, []byte(`{"id":"rules-r","guild_id":"guild-rules","name":"rules","type":0,"position":1}`), nil
			default:
				t.Fatalf("unexpected probe channel: %s", channelID)
				return false, nil, nil
			}
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-rules", Name: "Guild Rules"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if !usedRules {
		t.Fatal("expected rules-channel fallback selection")
	}
	if target.ChildChannelID != "rules-r" || len(target.Candidates) != 1 || target.Candidates[0].ID != "rules-r" {
		t.Fatalf("unexpected rules fallback target: %+v", target)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.Status != "rules_channel_selected_candidate" || !diag.SelectedByRules || diag.FallbackUsed {
		t.Fatalf("unexpected rules candidate diagnostic: %+v", diag)
	}
	if diag.ProbeAttemptCount != 2 || diag.ProbeSuccessCount != 1 || diag.ProbeSuccessChannelID != "rules-r" {
		t.Fatalf("unexpected rules candidate counters: %+v", diag)
	}
	if diag.RulesChannelProbeStatus != "" {
		t.Fatalf("unexpected rules probe status: %+v", diag)
	}
}

func TestResolveCollectionTargetFallsBackToDirectRulesProbeWhenRulesMissingFromCandidateList(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-rules-direct","name":"Guild Rules Direct","rules_channel_id":"rules-direct"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"general-direct","name":"general-chat","type":0,"position":89,"last_message_id":"111"}
			]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			switch channelID {
			case "general-direct":
				return false, []byte(`{"id":"general-direct","guild_id":"guild-rules-direct","name":"general-chat","type":15,"position":89}`), nil
			case "rules-direct":
				return true, []byte(`{"id":"rules-direct","guild_id":"guild-rules-direct","name":"rules","type":0,"position":1}`), nil
			default:
				t.Fatalf("unexpected probe channel: %s", channelID)
				return false, nil, nil
			}
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-rules-direct", Name: "Guild Rules Direct"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if !usedRules {
		t.Fatal("expected direct rules fallback selection")
	}
	if target.ChildChannelID != "rules-direct" || len(target.Candidates) != 1 || target.Candidates[0].ID != "rules-direct" {
		t.Fatalf("unexpected direct rules fallback target: %+v", target)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.Status != "rules_channel_selected_fallback" || !diag.SelectedByRules || !diag.FallbackUsed {
		t.Fatalf("unexpected direct rules fallback diagnostic: %+v", diag)
	}
	if diag.ProbeAttemptCount != 2 || diag.ProbeSuccessCount != 1 || diag.ProbeSuccessChannelID != "rules-direct" {
		t.Fatalf("unexpected direct rules fallback counters: %+v", diag)
	}
	if diag.RulesChannelProbeStatus != "rules_channel_selected_direct" {
		t.Fatalf("unexpected rules probe status: %+v", diag)
	}
}

func TestResolveCollectionTargetUsesProbeCandidateWhenRulesChannelIsMissing(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-3","name":"Guild Three"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[{"id":"probe-3","name":"probe","type":0,"position":0,"last_message_id":"101"}]`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			if channelID != "probe-3" {
				t.Fatalf("unexpected probe channel: %s", channelID)
			}
			return true, []byte(`{"id":"probe-3","guild_id":"guild-3","name":"probe","type":0,"position":0}`), nil
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-3", Name: "Guild Three"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect rules-channel selection when rules_channel_id is missing")
	}
	if target.ChildChannelID != "probe-3" || len(target.Candidates) != 1 || target.Candidates[0].ID != "probe-3" {
		t.Fatalf("unexpected probe target: %+v", target)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.Status != "probe_candidate_selected" || diag.SelectedChannelID != "probe-3" {
		t.Fatalf("unexpected missing-rules diagnostic: %+v", diag)
	}
}

func TestResolveCollectionTargetFallsBackToInlineGuildChannelsWhenGuildChannelsRequestFails(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{
				"id":"guild-4",
				"name":"Guild Four",
				"rules_channel_id":"rules-4",
				"channels":[
					{"id":"probe-4","name":"probe","type":0,"position":0,"last_message_id":"101"},
					{"id":"rules-4","name":"rules","type":0,"position":1,"last_message_id":"202"}
				]
			}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return nil, fmt.Errorf("discord request failed: 403 Forbidden")
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			switch channelID {
			case "rules-4":
				return false, nil, fmt.Errorf("discord request failed: 403 Forbidden")
			case "probe-4":
				return true, []byte(`{"id":"probe-4","guild_id":"guild-4","name":"probe","type":0,"position":0}`), nil
			default:
				t.Fatalf("unexpected probe channel: %s", channelID)
				return false, nil, nil
			}
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-4", Name: "Guild Four"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect inline fallback candidate to be marked as rules-channel selection")
	}
	if target.ChildChannelID != "probe-4" || len(target.Candidates) != 2 || target.Candidates[0].ID != "probe-4" || target.Candidates[1].ID != "rules-4" {
		t.Fatalf("unexpected fallback target: %+v", target)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.UsedGuildChannelsList {
		t.Fatalf("did not expect successful guild-channels request marker: %+v", diag)
	}
	if diag.Status != "probe_candidate_selected" || diag.ProbeSuccessChannelID != "probe-4" {
		t.Fatalf("unexpected inline fallback diagnostic: %+v", diag)
	}
	if diag.RulesChannelProbeStatus != "" || diag.FallbackUsed {
		t.Fatalf("unexpected inline fallback rules-channel diagnostic: %+v", diag)
	}
}

func TestResolveCollectionTargetReturnsResolutionTimeout(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	})
	app.cfg.Runtime.TargetResolutionTimeoutSec = 1

	_, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-4", Name: "Guild Four"})
	if err == nil {
		t.Fatal("expected resolution timeout error")
	}
	if usedRules {
		t.Fatal("expected resolution timeout to abort before rules fallback")
	}
	if !strings.Contains(err.Error(), "target resolution timed out") {
		t.Fatalf("unexpected error: %v", err)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.Status != "resolution_timeout" {
		t.Fatalf("unexpected diagnostic status: %+v", diag)
	}
}

func TestResolveCollectionTargetSkipsStaticPermissionDeniedCandidatesBeforeProbe(t *testing.T) {
	probedChannels := make([]string, 0, 1)
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-static","name":"Guild Static"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[
				{"id":"blocked-1","name":"general-chat","type":0,"position":10,"last_message_id":"500","permission_overwrites":[{"id":"guild-static","type":0,"allow":"0","deny":"1024"}]},
				{"id":"open-1","name":"astral-express-lounge","type":0,"position":11,"last_message_id":"400","permission_overwrites":[{"id":"guild-static","type":0,"allow":"0","deny":"0"}]}
			]`), nil
		},
		getCurrentUserGuildMemberFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"user":{"id":"user-1"},"roles":[],"permissions":"1024"}`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			probedChannels = append(probedChannels, channelID)
			if channelID != "open-1" {
				t.Fatalf("expected blocked candidate to be filtered before probe, got %s", channelID)
			}
			return true, []byte(`{"id":"open-1","guild_id":"guild-static","name":"astral-express-lounge","type":0,"position":11}`), nil
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-static", Name: "Guild Static"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect rules fallback after static filtering")
	}
	if len(probedChannels) != 1 || probedChannels[0] != "open-1" {
		t.Fatalf("unexpected probe order after static filtering: %+v", probedChannels)
	}
	if target.ChildChannelID != "open-1" || len(target.Candidates) != 1 || target.Candidates[0].ID != "open-1" {
		t.Fatalf("unexpected target after static filtering: %+v", target)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.FilteredStaticPermissionCount != 1 {
		t.Fatalf("expected one statically filtered candidate, got %+v", diag)
	}
	if diag.EligibleTotal != 1 || diag.ProbeAttemptCount != 1 || diag.Status != "probe_candidate_selected" {
		t.Fatalf("unexpected diagnostic after static filtering: %+v", diag)
	}
}

func TestResolveCollectionTargetSkipsRulesFallbackWhenStaticPermissionsDeny(t *testing.T) {
	probeCalls := 0
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"id":"guild-rules-static","name":"Guild Rules Static","rules_channel_id":"rules-static"}`), nil
		},
		getGuildChannelsFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`[{"id":"voice-1","name":"voice","type":2,"position":0,"last_message_id":"100"}]`), nil
		},
		getCurrentUserGuildMemberFunc: func(ctx context.Context, guildID string) ([]byte, error) {
			return []byte(`{"user":{"id":"user-1"},"roles":[],"permissions":"0"}`), nil
		},
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			probeCalls++
			t.Fatalf("expected rules fallback to be filtered before probe, got %s", channelID)
			return false, nil, nil
		},
	})

	target, usedRules, err := app.resolveCollectionTarget(context.Background(), model.GatewayGuild{ID: "guild-rules-static", Name: "Guild Rules Static"})
	if err != nil {
		t.Fatalf("resolveCollectionTarget returned error: %v", err)
	}
	if usedRules {
		t.Fatal("did not expect statically denied rules channel to be selected")
	}
	if target.ChildChannelID != "" {
		t.Fatalf("expected no target after statically denied rules fallback, got %+v", target)
	}
	if probeCalls != 0 {
		t.Fatalf("expected no REST probe for statically denied rules fallback, got %d", probeCalls)
	}

	diag := readLastTargetResolutionDiagnostic(t, app)
	if diag.FilteredStaticPermissionCount != 1 || diag.RulesChannelProbeStatus != "rules_channel_static_permission_denied" {
		t.Fatalf("unexpected rules static filter diagnostic: %+v", diag)
	}
	if diag.Status != "rules_channel_static_permission_denied" {
		t.Fatalf("unexpected final diagnostic status: %+v", diag)
	}
}

func TestProbeCollectionCandidateRejectsForbiddenQueuedCandidate(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			if channelID != "blocked-1" {
				t.Fatalf("unexpected probe channel: %s", channelID)
			}
			return false, nil, fmt.Errorf("discord request failed: 403 Forbidden")
		},
	})

	candidate := model.CollectionChannelCandidate{
		ID:            "blocked-1",
		Name:          "blocked",
		Type:          0,
		LastMessageID: "123",
	}
	probed, reason, err := app.probeCollectionCandidate(
		context.Background(),
		model.GatewayGuild{ID: "guild-1", Name: "Guild One"},
		candidate,
		debugSourceAutomatic,
		"queued_candidate",
		1,
	)
	if err == nil {
		t.Fatal("expected probe error")
	}
	if reason != probeReasonRequestError {
		t.Fatalf("unexpected probe reason: %s", reason)
	}
	if probed.ID != candidate.ID || probed.Name != candidate.Name {
		t.Fatalf("unexpected probed candidate: %+v", probed)
	}

	skipErr := queuedCandidateProbeError(reason, err)
	if skipErr == nil {
		t.Fatal("expected queued candidate preflight error")
	}
	if !strings.Contains(skipErr.Error(), "403 Forbidden") {
		t.Fatalf("expected wrapped 403 error, got %v", skipErr)
	}

	record := readLastProbeRecord(t, app)
	if record.Kind != "queued_candidate" || record.ChannelID != "blocked-1" {
		t.Fatalf("unexpected probe record: %+v", record)
	}
	if record.Success || record.Reason != probeReasonRequestError {
		t.Fatalf("unexpected probe record result: %+v", record)
	}
}

func TestProbeCollectionCandidateMergesAcceptedQueuedCandidateMetadata(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		probeChannelFunc: func(ctx context.Context, channelID string) (bool, []byte, error) {
			if channelID != "probe-accepted" {
				t.Fatalf("unexpected probe channel: %s", channelID)
			}
			return true, []byte(`{"id":"probe-accepted","guild_id":"guild-1","name":"general-chat","type":0,"position":89,"parent_id":"cat-1","flags":16,"last_message_id":"999"}`), nil
		},
	})

	candidate := model.CollectionChannelCandidate{ID: "probe-accepted"}
	probed, reason, err := app.probeCollectionCandidate(
		context.Background(),
		model.GatewayGuild{ID: "guild-1", Name: "Guild One"},
		candidate,
		debugSourceAutomatic,
		"queued_candidate",
		2,
	)
	if err != nil {
		t.Fatalf("expected accepted probe, got %v", err)
	}
	if reason != probeReasonAccepted {
		t.Fatalf("unexpected probe reason: %s", reason)
	}
	if probed.Name != "general-chat" || probed.Position != 89 || probed.ParentID != "cat-1" || probed.Flags != 16 || probed.LastMessageID != "999" {
		t.Fatalf("expected probe metadata to merge into candidate, got %+v", probed)
	}

	record := readLastProbeRecord(t, app)
	if record.Kind != "queued_candidate" || record.ChannelID != "probe-accepted" {
		t.Fatalf("unexpected probe record: %+v", record)
	}
	if !record.Success || record.Reason != probeReasonAccepted || record.ChannelType != 0 || record.ResponseGuildID != "guild-1" {
		t.Fatalf("unexpected accepted probe record: %+v", record)
	}
}

func TestSelectCollectionChannelProbeCandidatesFiltersNonTextAndNonPrimaryPosition(t *testing.T) {
	candidates := []model.CollectionChannelCandidate{
		{ID: "rules", Name: "rules", Type: 0, Position: 1, LastMessageID: "2"},
		{ID: "general", Name: "general-chat", Type: 0, Position: 89, LastMessageID: "3"},
		{ID: "log", Name: "log", Type: 0, Position: 61, LastMessageID: "4"},
		{ID: "voice", Type: 2, Position: 0, LastMessageID: "3"},
	}

	eligible, filteredNonText, filteredNonPrimary := selectCollectionChannelProbeCandidates(candidates)
	if len(eligible) != 3 || eligible[0].ID != "general" || eligible[1].ID != "log" || eligible[2].ID != "rules" {
		t.Fatalf("unexpected eligible probe candidates: %+v", eligible)
	}
	if filteredNonText != 1 || filteredNonPrimary != 3 {
		t.Fatalf("unexpected filter counters: non_text=%d non_primary=%d", filteredNonText, filteredNonPrimary)
	}
}

func TestSelectCollectionChannelProbeCandidatesPrioritizesGeneralChatOverStrategyDiscussion(t *testing.T) {
	candidates := []model.CollectionChannelCandidate{
		{ID: "strategy", Name: "ashveil-strategy-discussion", Type: 0, Position: 17, LastMessageID: "1488754469062840340"},
		{ID: "general", Name: "general-chat", Type: 0, Position: 89, LastMessageID: "1490659167026020484"},
		{ID: "lounge", Name: "astral-express-lounge", Type: 0, Position: 90, LastMessageID: "1490551760811724812"},
	}

	eligible, _, _ := selectCollectionChannelProbeCandidates(candidates)
	if len(eligible) != 3 {
		t.Fatalf("unexpected eligible probe candidates: %+v", eligible)
	}
	if eligible[0].ID != "general" || eligible[1].ID != "lounge" {
		t.Fatalf("expected general/lounge ahead of strategy discussion, got %+v", eligible)
	}
}

func TestSelectPagingDelayReasonPrefersPendingAndRetryTriggers(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	state := newGuildCollectionState(model.CollectionTarget{})

	state.PendingDelayReason = pagingDelayReasonDuplicatePage
	reason := app.selectPagingDelayReason(pagingPlan{Trigger: pagingTriggerExpand}, state)
	if reason != pagingDelayReasonDuplicatePage {
		t.Fatalf("expected pending reason to win, got %q", reason)
	}

	state.PendingDelayReason = ""
	reason = app.selectPagingDelayReason(pagingPlan{Trigger: pagingTriggerStallRetry}, state)
	if reason != pagingDelayReasonDuplicatePage {
		t.Fatalf("expected stall retry reason, got %q", reason)
	}

	reason = app.selectPagingDelayReason(pagingPlan{Trigger: pagingTriggerExpand}, state)
	if reason != pagingDelayReasonInitial {
		t.Fatalf("expected first paging request to use initial reason, got %q", reason)
	}
}

func TestPagingStateMachineShallowSequence(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	if initial.Phase != pagingPhaseShallowInitial {
		t.Fatalf("unexpected initial phase: %s", initial.Phase)
	}
	assertRangesEqual(t, initial.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
	})
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     512,
		RangeStart:      0,
		RangeEnd:        99,
		ValidRangeCount: 1,
		ItemsCount:      100,
		Ranges: []model.MemberListRange{
			{Start: 0, End: 99, ItemsCount: 100, ExtractedMembers: 99},
		},
		ObservedAt: time.Unix(1700000000, 0),
	})
	if plan.Phase != pagingPhaseShallowExpand100 {
		t.Fatalf("expected shallow expand 100, got %s", plan.Phase)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 100, End: 199},
	})
	state.commitPlan(plan, "")

	plan = state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     512,
		RangeStart:      100,
		RangeEnd:        199,
		ValidRangeCount: 1,
		ItemsCount:      100,
		Ranges: []model.MemberListRange{
			{Start: 100, End: 199, ItemsCount: 100, ExtractedMembers: 99},
		},
		ObservedAt: time.Unix(1700000001, 0),
	})
	if plan.Phase != pagingPhaseShallowExpand200 {
		t.Fatalf("expected shallow expand 200, got %s", plan.Phase)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 100, End: 199},
		{Start: 200, End: 299},
	})
	state.commitPlan(plan, "")

	plan = state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     512,
		RangeStart:      200,
		RangeEnd:        299,
		ValidRangeCount: 1,
		ItemsCount:      100,
		Ranges: []model.MemberListRange{
			{Start: 200, End: 299, ItemsCount: 100, ExtractedMembers: 99},
		},
		ObservedAt: time.Unix(1700000002, 0),
	})
	if plan.Phase != pagingPhaseDeepCompact {
		t.Fatalf("expected deep compact, got %s", plan.Phase)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 200, End: 299},
	})
}

func TestPagingStateMachineShallowInitialIgnoresStaleNonZeroRange(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     2048,
		RangeStart:      100,
		RangeEnd:        199,
		ValidRangeCount: 1,
		Ranges: []model.MemberListRange{
			{Start: 100, End: 199, ItemsCount: 100, ExtractedMembers: 99},
		},
		ObservedAt: time.Unix(1700000002, 0),
	})

	if plan.Action != pagingActionWait {
		t.Fatalf("expected stale non-zero first page to be ignored, got %+v", plan)
	}
	if state.MemberPagesConfirmed != 0 {
		t.Fatalf("did not expect stale range to confirm a page, got %+v", state)
	}
	if state.HighestConfirmedRangeEnd != -1 {
		t.Fatalf("did not expect confirmed range after stale packet, got %+v", state)
	}
}

func TestPagingStateMachineDeepCompactExpandSequence(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.confirmPage(model.MemberListRange{Start: 200, End: 299, ItemsCount: 100, ExtractedMembers: 99}, 2048)

	compact := state.buildDeepCompactPlan(200, pagingTriggerCompact)
	state.commitPlan(compact, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     2048,
		RangeStart:      100,
		RangeEnd:        199,
		ValidRangeCount: 1,
		Ranges: []model.MemberListRange{
			{Start: 100, End: 199},
		},
		ObservedAt: time.Unix(1700000003, 0),
	})
	if plan.Phase != pagingPhaseDeepExpand {
		t.Fatalf("expected deep expand after compact observation, got %s", plan.Phase)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 200, End: 299},
		{Start: 300, End: 399},
	})
	state.commitPlan(plan, "")

	plan = state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     2048,
		RangeStart:      300,
		RangeEnd:        399,
		ValidRangeCount: 1,
		ItemsCount:      100,
		Ranges: []model.MemberListRange{
			{Start: 300, End: 399, ItemsCount: 100, ExtractedMembers: 99},
		},
		ObservedAt: time.Unix(1700000004, 0),
	})
	if plan.Phase != pagingPhaseDeepCompact {
		t.Fatalf("expected deep compact after confirming new deep page, got %s", plan.Phase)
	}
	if state.CurrentBaseRangeStart != 300 || state.CurrentBaseRangeEnd != 399 {
		t.Fatalf("unexpected confirmed base after deep advance: %+v", state)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 300, End: 399},
	})
}

func TestPagingStateMachineMaintenanceOnlyIgnored(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.confirmPage(model.MemberListRange{Start: 200, End: 299, ItemsCount: 100, ExtractedMembers: 99}, 2048)
	plan := state.buildDeepExpandPlan(200, pagingTriggerExpand)
	state.commitPlan(plan, "")

	next := state.planFromObservation(model.MemberListObservation{
		GuildID:        "guild-1",
		OnlineCount:    2048,
		RangeStart:     -1,
		RangeEnd:       -1,
		MaintenanceOps: 2,
		ObservedAt:     time.Unix(1700000005, 0),
	})
	if next.Action != pagingActionWait {
		t.Fatalf("expected maintenance-only packet to be ignored, got %+v", next)
	}
	if state.MaintenanceCount != 2 {
		t.Fatalf("unexpected maintenance count: %d", state.MaintenanceCount)
	}
	if state.HighestConfirmedRangeEnd != 299 {
		t.Fatalf("unexpected confirmed range after maintenance-only packet: %d", state.HighestConfirmedRangeEnd)
	}
}

func TestPagingStateMachineDeepCompactMaintenanceTriggersExpand(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.confirmPage(model.MemberListRange{Start: 200, End: 299, ItemsCount: 100, ExtractedMembers: 99}, 2048)

	compact := state.buildDeepCompactPlan(200, pagingTriggerCompact)
	state.commitPlan(compact, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:        "guild-1",
		OnlineCount:    2048,
		OpsCount:       1,
		MaintenanceOps: 1,
		ObservedAt:     time.Unix(1700000005, 0),
	})
	if plan.Phase != pagingPhaseDeepExpand || plan.Trigger != pagingTriggerExpand {
		t.Fatalf("expected compact maintenance signal to trigger deep expand, got %+v", plan)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 200, End: 299},
		{Start: 300, End: 399},
	})
}

func TestPagingStateMachineTailPageCompletesAfterExpandTimeout(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.confirmPage(model.MemberListRange{Start: 300, End: 399, ItemsCount: 71, ExtractedMembers: 70}, 350)

	compact := state.buildDeepCompactPlan(300, pagingTriggerCompact)
	state.commitPlan(compact, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     2048,
		RangeStart:      200,
		RangeEnd:        299,
		ValidRangeCount: 1,
		Ranges: []model.MemberListRange{
			{Start: 200, End: 299},
		},
		ObservedAt: time.Unix(1700000006, 0),
	})
	if plan.Phase != pagingPhaseDeepExpand {
		t.Fatalf("expected tail follow-up to enter deep expand, got %s", plan.Phase)
	}
	state.commitPlan(plan, "")

	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Action != pagingActionComplete {
		t.Fatalf("expected tail follow-up timeout to complete, got %+v", timeoutPlan)
	}
}

func TestPagingStateMachineDeepPartialTailUsesGroupsTotalCount(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.confirmPage(model.MemberListRange{Start: 2100, End: 2199, ItemsCount: 100, ExtractedMembers: 98}, 2807)

	compact := state.buildDeepCompactPlan(2100, pagingTriggerCompact)
	state.commitPlan(compact, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:          "guild-1",
		OnlineCount:      2806,
		GroupCount:       12,
		GroupsTotalCount: 2213,
		RangeStart:       2200,
		RangeEnd:         2299,
		ValidRangeCount:  1,
		ItemsCount:       33,
		Ranges: []model.MemberListRange{
			{Start: 2200, End: 2299, ItemsCount: 33, ExtractedMembers: 32},
		},
		ObservedAt: time.Unix(1700000007, 0),
	})
	if !state.TailCandidate {
		t.Fatalf("expected partial deep page to become a tail candidate, got %+v", state)
	}
	if plan.Phase != pagingPhaseDeepCompact {
		t.Fatalf("expected partial deep page to compact around the confirmed tail base, got %+v", plan)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 2200, End: 2299},
	})
	state.commitPlan(plan, "")

	plan = state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     2798,
		RangeStart:      2300,
		RangeEnd:        2399,
		ValidRangeCount: 1,
		Ranges: []model.MemberListRange{
			{Start: 2300, End: 2399},
		},
		ObservedAt: time.Unix(1700000008, 0),
	})
	if plan.Phase != pagingPhaseDeepExpand {
		t.Fatalf("expected empty tail follow-up range to move into deep expand, got %+v", plan)
	}
	state.commitPlan(plan, "")

	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Action != pagingActionComplete {
		t.Fatalf("expected tail follow-up timeout to complete after partial deep tail page, got %+v", timeoutPlan)
	}
}

func TestPagingStateMachineShallowPartialTailUsesGroupsTotalCount(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:          "guild-1",
		OnlineCount:      346567,
		GroupCount:       5,
		GroupsTotalCount: 28,
		RangeStart:       0,
		RangeEnd:         99,
		ValidRangeCount:  1,
		ItemsCount:       33,
		ExtractedMembers: 28,
		Ranges: []model.MemberListRange{
			{Start: 0, End: 99, ItemsCount: 33, ExtractedMembers: 28},
		},
		ObservedAt: time.Unix(1700000008, 0),
	})
	if !state.TailCandidate {
		t.Fatalf("expected partial first page to become a tail candidate, got %+v", state)
	}
	if plan.Phase != pagingPhaseDeepExpand {
		t.Fatalf("expected partial first page tail to move into deep expand confirmation, got %+v", plan)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 100, End: 199},
	})
	state.commitPlan(plan, "")

	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Action != pagingActionComplete {
		t.Fatalf("expected first-page tail follow-up timeout to complete, got %+v", timeoutPlan)
	}
}

func TestPagingStateMachineDeepStallRetryAlternatesCompactAndExpand(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.confirmPage(model.MemberListRange{Start: 400, End: 499, ItemsCount: 100, ExtractedMembers: 99}, 2048)

	expand := state.buildDeepExpandPlan(400, pagingTriggerExpand)
	state.commitPlan(expand, "")

	plan := state.planForTimeout()
	if plan.Phase != pagingPhaseDeepCompact || plan.Trigger != pagingTriggerStallRetry {
		t.Fatalf("expected first deep stall retry to compact, got %+v", plan)
	}
	state.commitPlan(plan, "")

	plan = state.planForTimeout()
	if plan.Phase != pagingPhaseDeepExpand || plan.Trigger != pagingTriggerStallRetry {
		t.Fatalf("expected second deep stall retry to expand, got %+v", plan)
	}
}

func TestPagingStateMachineLargeGuildPartialFirstPageDoesNotSetTail(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     389891,
		RangeStart:      0,
		RangeEnd:        99,
		ValidRangeCount: 1,
		ItemsCount:      30,
		Ranges: []model.MemberListRange{
			{Start: 0, End: 99, ItemsCount: 30, ExtractedMembers: 25},
		},
		ObservedAt: time.Unix(1700000010, 0),
	})

	if state.TailCandidate {
		t.Fatal("did not expect partial first page in a large guild to become a tail candidate")
	}
	if plan.Phase != pagingPhaseShallowAdaptive {
		t.Fatalf("expected adaptive shallow expand, got %s", plan.Phase)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 25, End: 124},
	})

	state.commitPlan(plan, "")
	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Action != pagingActionSend {
		t.Fatalf("expected timeout to retry paging, got %+v", timeoutPlan)
	}
	if timeoutPlan.Phase != pagingPhaseShallowAdaptive {
		t.Fatalf("expected adaptive shallow retry after timeout, got %s", timeoutPlan.Phase)
	}
	assertRangesEqual(t, timeoutPlan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 24, End: 123},
	})
}

func TestPagingStateMachineAdaptiveRetryKeepsFirstValidHintsAfterMaintenanceOnlyUpdates(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:          "guild-1",
		OnlineCount:      389891,
		RangeStart:       0,
		RangeEnd:         99,
		ValidRangeCount:  1,
		ItemsCount:       36,
		ExtractedMembers: 31,
		GroupCount:       5,
		GroupsTotalCount: 131,
		Ranges: []model.MemberListRange{
			{Start: 0, End: 99, ItemsCount: 36, ExtractedMembers: 31},
		},
		ObservedAt: time.Unix(1700000010, 0),
	})
	if plan.Phase != pagingPhaseShallowAdaptive {
		t.Fatalf("expected adaptive shallow phase, got %+v", plan)
	}
	assertRangesEqual(t, plan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 31, End: 130},
	})
	state.commitPlan(plan, "")
	state.FirstValidSignalAt = time.Unix(1700000010, 0)

	next := state.planFromObservation(model.MemberListObservation{
		GuildID:          "guild-1",
		OnlineCount:      389900,
		MaintenanceOps:   2,
		GroupCount:       5,
		GroupsTotalCount: 28,
		ObservedAt:       time.Unix(1700000011, 0),
	})
	if next.Action != pagingActionWait {
		t.Fatalf("expected maintenance observation to wait, got %+v", next)
	}

	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Phase != pagingPhaseShallowAdaptive {
		t.Fatalf("expected adaptive retry, got %+v", timeoutPlan)
	}
	assertRangesEqual(t, timeoutPlan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 30, End: 129},
	})
}

func TestPagingStateMachineAdaptiveEmptySyncRangeWaitsWithoutConfirmingNextPage(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:          "guild-1",
		OnlineCount:      389891,
		RangeStart:       0,
		RangeEnd:         99,
		ValidRangeCount:  1,
		ItemsCount:       36,
		ExtractedMembers: 31,
		GroupCount:       5,
		GroupsTotalCount: 131,
		Ranges: []model.MemberListRange{
			{Start: 0, End: 99, ItemsCount: 36, ExtractedMembers: 31},
		},
		ObservedAt: time.Unix(1700000010, 0),
	})
	if plan.Phase != pagingPhaseShallowAdaptive {
		t.Fatalf("expected adaptive shallow phase, got %+v", plan)
	}
	state.commitPlan(plan, "")

	next := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     389891,
		RangeStart:      100,
		RangeEnd:        199,
		ValidRangeCount: 1,
		Ranges: []model.MemberListRange{
			{Start: 100, End: 199},
		},
		ObservedAt: time.Unix(1700000011, 0),
	})
	if next.Action != pagingActionWait {
		t.Fatalf("expected empty SYNC range to wait for a real page, got %+v", next)
	}
	if state.MemberPagesConfirmed != 1 {
		t.Fatalf("expected empty SYNC range to avoid confirming next page, got %+v", state)
	}
	if state.HighestConfirmedStart != 0 || state.HighestConfirmedRangeEnd != 99 {
		t.Fatalf("unexpected confirmed range after empty SYNC page: %+v", state)
	}
}

func TestPagingStateMachineShallowInitialTimeoutUsesAdaptiveHints(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	next := state.planFromObservation(model.MemberListObservation{
		GuildID:          "guild-1",
		OnlineCount:      389900,
		MaintenanceOps:   2,
		GroupCount:       5,
		GroupsTotalCount: 31,
		ObservedAt:       time.Unix(1700000012, 0),
	})
	if next.Action != pagingActionWait {
		t.Fatalf("expected maintenance observation to wait, got %+v", next)
	}

	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Phase != pagingPhaseShallowAdaptive {
		t.Fatalf("expected adaptive shallow retry from initial timeout, got %+v", timeoutPlan)
	}
	if !timeoutPlan.IncludeFlags {
		t.Fatalf("expected first-page adaptive retry to keep subscription flags, got %+v", timeoutPlan)
	}
	assertRangesEqual(t, timeoutPlan.Ranges, []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: 31, End: 130},
	})
}

func TestBuildAdaptiveShallowPlanDropsFlagsAfterFirstValidSignal(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})
	state.LastVisibleMembersHint = 31
	state.FirstValidSignalAt = time.Unix(1700000012, 0)

	plan := state.buildAdaptiveShallowPlan(pagingTriggerExpand)
	if plan.IncludeFlags {
		t.Fatalf("expected post-first-page adaptive plan to omit bootstrap flags, got %+v", plan)
	}
}

func TestPagingStateMachineShallowExpandFailsAfterReducedRetries(t *testing.T) {
	state := newGuildCollectionState(model.CollectionTarget{})

	initial := state.planInitialSubscription()
	state.commitPlan(initial, "")

	plan := state.planFromObservation(model.MemberListObservation{
		GuildID:         "guild-1",
		OnlineCount:     4096,
		RangeStart:      0,
		RangeEnd:        99,
		ValidRangeCount: 1,
		ItemsCount:      100,
		Ranges: []model.MemberListRange{
			{Start: 0, End: 99, ItemsCount: 100, ExtractedMembers: 99},
		},
		ObservedAt: time.Unix(1700000011, 0),
	})
	if plan.Phase != pagingPhaseShallowExpand100 {
		t.Fatalf("expected shallow expand phase, got %s", plan.Phase)
	}
	state.commitPlan(plan, "")

	for retry := 0; retry < 2; retry++ {
		timeoutPlan := state.planForTimeout()
		if timeoutPlan.Action != pagingActionSend {
			t.Fatalf("expected retry %d to keep sending, got %+v", retry+1, timeoutPlan)
		}
	}

	timeoutPlan := state.planForTimeout()
	if timeoutPlan.Action != pagingActionFail {
		t.Fatalf("expected reduced shallow retry budget to fail, got %+v", timeoutPlan)
	}
	if !strings.Contains(timeoutPlan.Err.Error(), "after 3 retries") {
		t.Fatalf("unexpected timeout error: %v", timeoutPlan.Err)
	}
}

func TestCalculatePagingDelayUsesConfiguredRanges(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	app.cfg.Runtime.PagingMinDelayMS = 1200
	app.cfg.Runtime.PagingMaxDelayMS = 4000
	app.cfg.Runtime.PagingDelayFactor = 0.5
	app.cfg.Runtime.PagingJitterMinMS = 200
	app.cfg.Runtime.PagingJitterMaxMS = 200
	app.cfg.Runtime.PagingInitialMinDelayMS = 1500
	app.cfg.Runtime.PagingInitialMaxDelayMS = 1500
	app.cfg.Runtime.PagingRecoveryMinDelayMS = 2200
	app.cfg.Runtime.PagingRecoveryMaxDelayMS = 2200

	if got := app.calculatePagingDelay(pagingDelayReasonInitial, 800*time.Millisecond); got != 1500*time.Millisecond {
		t.Fatalf("expected fixed initial delay, got %s", got)
	}
	if got := app.calculatePagingDelay(pagingDelayReasonDuplicatePage, 800*time.Millisecond); got != 2200*time.Millisecond {
		t.Fatalf("expected fixed recovery delay, got %s", got)
	}
	if got := app.calculatePagingDelay(pagingDelayReasonNormal, 2*time.Second); got != 1200*time.Millisecond {
		t.Fatalf("expected clamped normal delay 1.2s, got %s", got)
	}
}

func TestWaitForCollectionBootstrapFallsBackToRESTGuildCatalogWithoutReadyPayload(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{
		getGuildsFunc: func(ctx context.Context) ([]byte, error) {
			return []byte(`[{"id":"guild-1","name":"Guild One"}]`), nil
		},
	})
	app.gateway = discordgateway.NewCollector(8, stubSessionProvider{}, app.logger)

	connectedAt := time.Unix(1700000100, 0)
	app.gateway.Consume(model.ProxyWSEvent{
		Time:        connectedAt,
		Type:        1,
		URL:         "https://gateway.discord.gg/?encoding=json&v=9",
		Theology:    7,
		PID:         1234,
		ProcessName: "chrome.exe",
		ClientIP:    "127.0.0.1:9001",
	})
	app.gateway.Consume(model.ProxyWSEvent{
		Time:        connectedAt.Add(100 * time.Millisecond),
		Type:        3,
		URL:         "https://gateway.discord.gg/?encoding=json&v=9",
		MessageType: 2,
		Body:        []byte(`{"op":11}`),
		Theology:    7,
		PID:         1234,
		ProcessName: "chrome.exe",
		ClientIP:    "127.0.0.1:9001",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	conn, guilds, err := app.waitForCollectionBootstrap(ctx, time.Second)
	if err != nil {
		t.Fatalf("waitForCollectionBootstrap returned error: %v", err)
	}
	if conn.Theology != 7 {
		t.Fatalf("unexpected gateway connection: %+v", conn)
	}
	if len(guilds) != 1 || guilds[0].ID != "guild-1" || guilds[0].Name != "Guild One" {
		t.Fatalf("unexpected fallback guild catalog: %+v", guilds)
	}
	if snapshot := app.gateway.Guilds(); len(snapshot) != 1 || snapshot[0].ID != "guild-1" {
		t.Fatalf("expected fallback guilds to populate gateway snapshot, got %+v", snapshot)
	}
}

func assertRangesEqual(t *testing.T, got []model.MemberListRange, want []model.MemberListRange) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("unexpected range count: got=%+v want=%+v", got, want)
	}
	for i := range got {
		if got[i].Start != want[i].Start || got[i].End != want[i].End {
			t.Fatalf("unexpected range at %d: got=%+v want=%+v", i, got[i], want[i])
		}
	}
}

func TestCalculateRoundTripRejectsNegativeDurations(t *testing.T) {
	sentAt := time.Unix(1700000000, 0)
	if got := calculateRoundTrip(sentAt, sentAt.Add(-time.Second)); got != 0 {
		t.Fatalf("expected negative round trip to clamp to zero, got %s", got)
	}
	if got := calculateRoundTrip(sentAt, sentAt.Add(750*time.Millisecond)); got != 750*time.Millisecond {
		t.Fatalf("expected round trip 750ms, got %s", got)
	}
}

func TestSubscriptionWaitDeadlineHelpersOnlyRefreshOnNewSend(t *testing.T) {
	sentAt := time.Unix(1700000000, 0)
	timeout := 12 * time.Second
	deadline := subscriptionWaitDeadline(sentAt, timeout)

	if got := refreshSubscriptionWaitDeadline(deadline, sentAt, sentAt, timeout); !got.Equal(deadline) {
		t.Fatalf("expected unchanged deadline, got %s want %s", got, deadline)
	}

	nextSentAt := sentAt.Add(3 * time.Second)
	if got := refreshSubscriptionWaitDeadline(deadline, sentAt, nextSentAt, timeout); !got.Equal(nextSentAt.Add(timeout)) {
		t.Fatalf("expected refreshed deadline, got %s want %s", got, nextSentAt.Add(timeout))
	}
}

func TestRemainingUntilDeadlineClampsExpiredDeadlines(t *testing.T) {
	if got := remainingUntilDeadline(time.Now().Add(-time.Second)); got != 0 {
		t.Fatalf("expected expired deadline to clamp to zero, got %s", got)
	}
}

func TestQueueMemberUploadWritesPendingTask(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})

	err := app.queueMemberUpload([]model.CollectedMember{{
		DiscordUserID: "42",
		Username:      "alice",
	}}, "member-1", fmt.Errorf("backend timeout"))
	if err != nil {
		t.Fatalf("queueMemberUpload returned error: %v", err)
	}

	files, err := app.listQueuedUploadFiles(app.runtimePath("upload-queue", "pending"))
	if err != nil {
		t.Fatalf("listQueuedUploadFiles returned error: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected one queued upload file, got %d", len(files))
	}

	task, err := loadQueuedUploadTask(files[0])
	if err != nil {
		t.Fatalf("loadQueuedUploadTask returned error: %v", err)
	}
	if task.Kind != model.UploadTaskKindMembers || len(task.Items) != 1 || task.MemberID != "member-1" {
		t.Fatalf("unexpected queued task: %+v", task)
	}
}

func TestImportCollectedMembersToUserPoolPostsUsernames(t *testing.T) {
	var users []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/import" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var payload struct {
			Users []string `json:"users"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		users = payload.Users
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"added":   len(payload.Users),
			"count":   len(payload.Users),
		}); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer server.Close()

	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	app.cfg.UserPool.BaseURL = server.URL
	app.userPoolClient = userpool.NewClient(app.cfg.UserPool, app.logger, time.Second)

	app.importCollectedMembersToUserPool(context.Background(), []model.CollectedMember{
		{DiscordUserID: "1", Username: "alice"},
		{DiscordUserID: "2", Username: "alice"},
		{DiscordUserID: "3", Username: "bob"},
		{DiscordUserID: "4", Username: ""},
	})

	if len(users) != 2 || users[0] != "alice" || users[1] != "bob" {
		t.Fatalf("unexpected imported users: %#v", users)
	}
}

func TestRefreshUploadQueueStatusClearsBacklogDegradedState(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})

	if err := app.queueMemberUpload([]model.CollectedMember{{
		DiscordUserID: "42",
		Username:      "alice",
	}}, "member-1", fmt.Errorf("backend timeout")); err != nil {
		t.Fatalf("queueMemberUpload returned error: %v", err)
	}

	app.refreshUploadQueueStatus("", "backend timeout")
	if app.collectionState.DegradedReason != "upload_queue_backlog" {
		t.Fatalf("expected backlog degraded reason, got %q", app.collectionState.DegradedReason)
	}
	if app.uploadStatus.LastError != "backend timeout" {
		t.Fatalf("expected upload last error to be set, got %q", app.uploadStatus.LastError)
	}

	files, err := app.listQueuedUploadFiles(app.runtimePath("upload-queue", "pending"))
	if err != nil {
		t.Fatalf("listQueuedUploadFiles returned error: %v", err)
	}
	for _, path := range files {
		if removeErr := os.Remove(path); removeErr != nil {
			t.Fatalf("remove queued file %s: %v", path, removeErr)
		}
	}

	app.refreshUploadQueueStatus("members_1", "")
	if app.collectionState.DegradedReason != "" {
		t.Fatalf("expected degraded reason to clear after queue drain, got %q", app.collectionState.DegradedReason)
	}
	if app.uploadStatus.LastError != "" {
		t.Fatalf("expected upload last error to clear after queue drain, got %q", app.uploadStatus.LastError)
	}
	if app.uploadStatus.Degraded {
		t.Fatal("expected upload queue degraded flag to clear after queue drain")
	}
}

func TestEnsureConcreteCollectionRouteNavigatesFromAtMe(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	app.sessionMgr = session.NewManager(app.cfg.Discord, app.logger)
	app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			URL:                  "https://discord.com/channels/@me",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		pageContextSequence: []cdp.PageContext{
			{Href: "https://discord.com/channels/@me", Pathname: "/channels/@me", VisibilityState: "hidden", HasFocus: false},
			{Href: "https://discord.com/channels/@me", Pathname: "/channels/@me", VisibilityState: "hidden", HasFocus: false},
			{Href: "https://discord.com/channels/guild-1/channel-2", Pathname: "/channels/guild-1/channel-2", VisibilityState: "visible", HasFocus: true},
		},
	}

	err := app.ensureConcreteCollectionRoute(context.Background(), model.CollectionTarget{
		GuildID:        "guild-1",
		ChildChannelID: "channel-2",
	})
	if err != nil {
		t.Fatalf("ensureConcreteCollectionRoute returned error: %v", err)
	}

	stub := app.cdpClient.(*stubCDPClient)
	if stub.navigatedURL != "https://discord.com/channels/guild-1/channel-2" {
		t.Fatalf("unexpected navigated URL: %q", stub.navigatedURL)
	}
}

func TestEnsureConcreteCollectionRouteSkipsNavigationWhenAlreadyConcrete(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	app.sessionMgr = session.NewManager(app.cfg.Discord, app.logger)
	app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			URL:                  "https://discord.com/channels/guild-1/channel-2",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		pageContext: cdp.PageContext{
			Href:            "https://discord.com/channels/guild-1/channel-2",
			Pathname:        "/channels/guild-1/channel-2",
			VisibilityState: "visible",
			HasFocus:        true,
		},
	}

	err := app.ensureConcreteCollectionRoute(context.Background(), model.CollectionTarget{
		GuildID:        "guild-1",
		ChildChannelID: "channel-2",
	})
	if err != nil {
		t.Fatalf("ensureConcreteCollectionRoute returned error: %v", err)
	}

	stub := app.cdpClient.(*stubCDPClient)
	if stub.navigatedURL != "" {
		t.Fatalf("expected navigation to be skipped, got %q", stub.navigatedURL)
	}
}

func TestEnsureConcreteCollectionRouteNavigatesWhenConcreteRouteMismatchesTarget(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	app.sessionMgr = session.NewManager(app.cfg.Discord, app.logger)
	app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			URL:                  "https://discord.com/channels/guild-1/channel-1",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		pageContextSequence: []cdp.PageContext{
			{Href: "https://discord.com/channels/guild-1/channel-1", Pathname: "/channels/guild-1/channel-1", VisibilityState: "visible", HasFocus: true},
			{Href: "https://discord.com/channels/guild-1/channel-1", Pathname: "/channels/guild-1/channel-1", VisibilityState: "visible", HasFocus: true},
			{Href: "https://discord.com/channels/guild-1/channel-2", Pathname: "/channels/guild-1/channel-2", VisibilityState: "visible", HasFocus: true},
		},
	}

	err := app.ensureConcreteCollectionRoute(context.Background(), model.CollectionTarget{
		GuildID:        "guild-1",
		ChildChannelID: "channel-2",
	})
	if err != nil {
		t.Fatalf("ensureConcreteCollectionRoute returned error: %v", err)
	}

	stub := app.cdpClient.(*stubCDPClient)
	if stub.navigatedURL != "https://discord.com/channels/guild-1/channel-2" {
		t.Fatalf("expected navigation to retarget the concrete route, got %q", stub.navigatedURL)
	}
}

func TestEnsureConcreteCollectionRouteActivatesHiddenConcreteTab(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	app.sessionMgr = session.NewManager(app.cfg.Discord, app.logger)
	app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			URL:                  "https://discord.com/channels/guild-1/channel-2",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		pageContextSequence: []cdp.PageContext{
			{Href: "https://discord.com/channels/guild-1/channel-2", Pathname: "/channels/guild-1/channel-2", VisibilityState: "hidden", HasFocus: false},
			{Href: "https://discord.com/channels/guild-1/channel-2", Pathname: "/channels/guild-1/channel-2", VisibilityState: "hidden", HasFocus: false},
			{Href: "https://discord.com/channels/guild-1/channel-2", Pathname: "/channels/guild-1/channel-2", VisibilityState: "visible", HasFocus: true},
		},
	}

	err := app.ensureConcreteCollectionRoute(context.Background(), model.CollectionTarget{
		GuildID:        "guild-1",
		ChildChannelID: "channel-2",
	})
	if err != nil {
		t.Fatalf("ensureConcreteCollectionRoute returned error: %v", err)
	}

	stub := app.cdpClient.(*stubCDPClient)
	if stub.navigatedURL != "" {
		t.Fatalf("expected navigation to be skipped, got %q", stub.navigatedURL)
	}
	if stub.bringToFrontCalls != 1 {
		t.Fatalf("expected hidden concrete tab to be activated once, got %d", stub.bringToFrontCalls)
	}
}

type stubDiscordRESTClient struct {
	getCurrentUserFunc            func(ctx context.Context) ([]byte, error)
	getGuildsFunc                 func(ctx context.Context) ([]byte, error)
	getGuildFunc                  func(ctx context.Context, guildID string) ([]byte, error)
	getGuildChannelsFunc          func(ctx context.Context, guildID string) ([]byte, error)
	getCurrentUserGuildMemberFunc func(ctx context.Context, guildID string) ([]byte, error)
	getChannelFunc                func(ctx context.Context, channelID string) ([]byte, error)
	probeChannelFunc              func(ctx context.Context, channelID string) (bool, []byte, error)
}

type stubSessionProvider struct{}

func (stubSessionProvider) Snapshot() model.SessionContext {
	return model.SessionContext{}
}

func (s stubDiscordRESTClient) GetCurrentUser(ctx context.Context) ([]byte, error) {
	if s.getCurrentUserFunc == nil {
		return nil, nil
	}
	return s.getCurrentUserFunc(ctx)
}

func (s stubDiscordRESTClient) GetGuilds(ctx context.Context) ([]byte, error) {
	if s.getGuildsFunc == nil {
		return nil, nil
	}
	return s.getGuildsFunc(ctx)
}

func (s stubDiscordRESTClient) GetGuild(ctx context.Context, guildID string) ([]byte, error) {
	if s.getGuildFunc == nil {
		return nil, nil
	}
	return s.getGuildFunc(ctx, guildID)
}

func (s stubDiscordRESTClient) GetGuildChannels(ctx context.Context, guildID string) ([]byte, error) {
	if s.getGuildChannelsFunc == nil {
		return nil, nil
	}
	return s.getGuildChannelsFunc(ctx, guildID)
}

func (s stubDiscordRESTClient) GetCurrentUserGuildMember(ctx context.Context, guildID string) ([]byte, error) {
	if s.getCurrentUserGuildMemberFunc == nil {
		return nil, nil
	}
	return s.getCurrentUserGuildMemberFunc(ctx, guildID)
}

func (s stubDiscordRESTClient) GetChannel(ctx context.Context, channelID string) ([]byte, error) {
	if s.getChannelFunc == nil {
		return nil, nil
	}
	return s.getChannelFunc(ctx, channelID)
}

func (s stubDiscordRESTClient) ProbeChannel(ctx context.Context, channelID string) (bool, []byte, error) {
	if s.probeChannelFunc == nil {
		return false, nil, nil
	}
	return s.probeChannelFunc(ctx, channelID)
}

func newResolveTargetTestApp(t *testing.T, client discordRESTClient) *App {
	t.Helper()

	root := t.TempDir()
	logger, err := logging.New(filepath.Join(root, "logs"), true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	t.Cleanup(func() {
		_ = logger.Close()
	})

	cfg := &model.Config{BaseDir: root}
	cfg.ApplyDefaults()

	return &App{
		cfg:        cfg,
		logger:     logger,
		restClient: client,
	}
}

func readLastTargetResolutionDiagnostic(t *testing.T, app *App) collectionTargetResolutionDiagnostic {
	t.Helper()

	path := app.runtimePath("collection-target-resolution.ndjson")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read target resolution diagnostic %s: %v", path, err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Fatalf("expected diagnostic lines in %s", path)
	}

	var diag collectionTargetResolutionDiagnostic
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &diag); err != nil {
		t.Fatalf("decode target resolution diagnostic: %v", err)
	}
	return diag
}

func readLastProbeRecord(t *testing.T, app *App) debugChannelProbeRecord {
	t.Helper()

	history := app.SnapshotProbeHistory(1)
	if len(history) == 0 {
		t.Fatal("expected probe history")
	}
	return history[len(history)-1]
}
