package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"discord_manager/internal/model"
)

func TestBuildFrontendMemberResultsFiltersCurrentRunAndDedupes(t *testing.T) {
	t.Parallel()

	results, err := buildFrontendMemberResults([]memberRuntimeInput{
		{
			Identity: runtimeIdentity{
				DeviceID:          "device-33001",
				DeviceLabel:       "Device 33001",
				AccountIdentityID: "account-1",
				AccountLabel:      "Alpha",
				AccountSessionID:  "session-1",
				RunID:             "run-1",
			},
			FileUpdatedAt: time.Date(2026, time.April, 9, 10, 6, 0, 0, time.UTC),
			RunSummary: memberRuntimeRunSummary{
				StartedAt: "2026-04-09T10:00:00Z",
				UpdatedAt: "2026-04-09T10:05:00Z",
			},
			Members: []model.CollectedMember{
				{DiscordUserID: "user-old", Username: "old", ChannelID: "guild-1", ChannelChildID: "channel-1", RecTime: "2026-04-09T09:59:59Z"},
				{DiscordUserID: "user-1", Username: "alpha", GlobalName: "Alpha", ChannelID: "guild-1", ChannelChildID: "channel-1", RecTime: "2026-04-09T10:01:00Z", Extra: json.RawMessage(`{"bio":"alpha-one"}`)},
				{DiscordUserID: "user-1", Username: "alpha", GlobalName: "Alpha Prime", ChannelID: "guild-1", ChannelChildID: "channel-2", RecTime: "2026-04-09T10:02:00Z", Extra: json.RawMessage(`{"bio":"alpha-two"}`)},
				{DiscordUserID: "user-2", Username: "beta", ChannelID: "guild-2", ChannelChildID: "channel-3", RecTime: "2026-04-09T10:03:00Z", ClientStatusData: json.RawMessage(`{"desktop":"online"}`)},
			},
			Resolutions: []memberRuntimeResolution{
				{ObservedAt: "2026-04-09T10:00:05Z", GuildID: "guild-1", GuildName: "Guild One", SelectedChannelID: "channel-1", SelectedChannelName: "General"},
				{ObservedAt: "2026-04-09T10:00:06Z", GuildID: "guild-2", GuildName: "Guild Two", SelectedChannelID: "channel-3", SelectedChannelName: "Support"},
			},
			Attempts: []memberRuntimeAttempt{
				{ObservedAt: "2026-04-09T10:01:00Z", GuildID: "guild-1", GuildName: "Guild One", ChannelID: "channel-1", ChannelName: "General"},
				{ObservedAt: "2026-04-09T10:02:00Z", GuildID: "guild-1", GuildName: "Guild One", ChannelID: "channel-2", ChannelName: "Lounge"},
				{ObservedAt: "2026-04-09T10:03:00Z", GuildID: "guild-2", GuildName: "Guild Two", ChannelID: "channel-3", ChannelName: "Support"},
			},
			Guilds: []memberRuntimeGuild{
				{ID: "guild-1", Name: "Guild One"},
				{ID: "guild-2", Name: "Guild Two"},
			},
		},
	})
	if err != nil {
		t.Fatalf("buildFrontendMemberResults returned error: %v", err)
	}

	if results.RawCount != 3 {
		t.Fatalf("expected raw count 3, got %d", results.RawCount)
	}
	if len(results.FallbackRawItems) != 1 || results.FallbackRawItems[0].DiscordUserID != "user-old" {
		t.Fatalf("expected old member to remain available as channel fallback, got %+v", results.FallbackRawItems)
	}
	if results.DedupedCount != 2 {
		t.Fatalf("expected deduped count 2, got %d", results.DedupedCount)
	}
	if results.DuplicateCount != 1 {
		t.Fatalf("expected duplicate count 1, got %d", results.DuplicateCount)
	}
	if results.ChannelCoverageCount != 3 {
		t.Fatalf("expected channel coverage 3, got %d", results.ChannelCoverageCount)
	}
	if results.AccountCoverageCount != 1 {
		t.Fatalf("expected account coverage 1, got %d", results.AccountCoverageCount)
	}
	if results.DeviceCoverageCount != 1 {
		t.Fatalf("expected device coverage 1, got %d", results.DeviceCoverageCount)
	}
	if results.GuildCoverageCount != 2 {
		t.Fatalf("expected guild coverage 2, got %d", results.GuildCoverageCount)
	}
	if len(results.DedupedItems) != 2 {
		t.Fatalf("expected 2 deduped items, got %d", len(results.DedupedItems))
	}

	alpha := results.DedupedItems[1]
	if results.DedupedItems[0].DiscordUserID == "user-1" {
		alpha = results.DedupedItems[0]
	}
	if alpha.ChannelID != "channel-2" {
		t.Fatalf("expected latest user-1 source channel-2, got %q", alpha.ChannelID)
	}
	if alpha.ChannelName != "Lounge" {
		t.Fatalf("expected latest user-1 channel name Lounge, got %q", alpha.ChannelName)
	}
	if alpha.GuildName != "Guild One" {
		t.Fatalf("expected latest user-1 guild name Guild One, got %q", alpha.GuildName)
	}

	if len(results.GuildBuckets) != 2 {
		t.Fatalf("expected 2 guild buckets, got %d", len(results.GuildBuckets))
	}
	if results.GuildBuckets[0].RawCount < results.GuildBuckets[1].RawCount {
		t.Fatalf("expected guild buckets sorted by raw/dedup counts, got %+v", results.GuildBuckets)
	}
	if len(results.AccountBuckets) != 1 || results.AccountBuckets[0].DedupedCount != 2 {
		t.Fatalf("expected one account bucket with deduped count 2, got %+v", results.AccountBuckets)
	}
	if len(results.DeviceBuckets) != 1 || results.DeviceBuckets[0].DedupedCount != 2 {
		t.Fatalf("expected one device bucket with deduped count 2, got %+v", results.DeviceBuckets)
	}
}

func TestLoadRuntimeFixtureBundleFallsBackToMockMemberResultsWhenNoLiveRuntimeExists(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		service.Shutdown()
	})

	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "member-results.json"), `{"rawCount":2,"dedupedCount":1}`)

	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}
	if !strings.Contains(bundle.MemberResults, `"rawCount":2`) {
		t.Fatalf("expected mock member results payload, got %q", bundle.MemberResults)
	}
}

func TestLoadRuntimeFixtureBundlePrefersLiveComputedMemberResults(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		service.Shutdown()
	})

	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "run-summary.json"), `{"started_at":"2026-04-09T10:00:00Z","updated_at":"2026-04-09T10:05:00Z"}`)
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "collection-progress.json"), `{}`)
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-09T10:01:00Z","guild_id":"guild-1","guild_name":"Guild One","channel_id":"channel-1","channel_name":"General"}`)
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "guilds.json"), `[{"id":"guild-1","name":"Guild One"}]`)
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "gateway", "members.ndjson"), `[{"discordUserId":"user-1","username":"alpha","channelId":"guild-1","channelChildId":"channel-1","recTime":"2026-04-09T10:02:00Z"}]`)
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "member-results.json"), `{"rawCount":999}`)

	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}

	var payload FrontendMemberResults
	if err := json.Unmarshal([]byte(bundle.MemberResults), &payload); err != nil {
		t.Fatalf("unmarshal member results: %v", err)
	}

	if payload.RawCount != 1 {
		t.Fatalf("expected live computed raw count 1, got %d", payload.RawCount)
	}
	if len(payload.RawItems) != 1 || payload.RawItems[0].ChannelName != "General" {
		t.Fatalf("expected live computed channel mapping, got %+v", payload.RawItems)
	}
}

func TestLoadRuntimeFixtureBundleSkipsOversizedMemberResults(t *testing.T) {
	baseDir := t.TempDir()
	runtimeRoot := filepath.Join(baseDir, "data", "runtime")
	writeFixtureFile(t, filepath.Join(runtimeRoot, "run-summary.json"), `{"started_at":"2026-04-09T10:00:00Z"}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "collection-progress.json"), `{}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "collection-target-resolution.ndjson"), ``)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "collection-channel-attempts.ndjson"), ``)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "collection-paging.ndjson"), ``)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "browser-instance.json"), `{}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "current-user.json"), `{}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "gateway", "diagnostics.json"), `{}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "backend-diagnostics.json"), `{}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "upload-queue-status.json"), `{}`)
	writeFixtureFile(t, filepath.Join(runtimeRoot, "guilds.json"), `[]`)
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "member-results.json"), `{"rawCount":7}`)

	membersPath := filepath.Join(runtimeRoot, "gateway", "members.ndjson")
	writeFixtureFile(t, membersPath, ``)
	if err := os.Truncate(membersPath, memberResultsMaxReadBytes+1); err != nil {
		t.Fatalf("truncate oversized members fixture: %v", err)
	}

	service := NewBridgeService(baseDir, "")
	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}
	if strings.TrimSpace(bundle.MemberResults) != "{}" {
		t.Fatalf("expected oversized live member results to fall back to safe empty payload, got %q", bundle.MemberResults)
	}
}

func TestLoadRuntimeFixtureBundleAggregatesManagedRuntimeMemberResults(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		service.Shutdown()
	})

	profiles := []ManagedProfileRecord{
		{
			DeviceID:    "device-33001",
			DisplayName: "Device 33001",
			DebugPort:   33001,
			RuntimeRoot: DefaultManagedRuntimeRoot(baseDir, "device-33001"),
		},
		{
			DeviceID:    "device-33002",
			DisplayName: "Device 33002",
			DebugPort:   33002,
			RuntimeRoot: DefaultManagedRuntimeRoot(baseDir, "device-33002"),
		},
	}
	if err := service.saveManagedProfiles(profiles); err != nil {
		t.Fatalf("save managed profiles: %v", err)
	}

	writeTestFile(t, filepath.Join(profiles[0].RuntimeRoot, "run-summary.json"), `{"started_at":"2026-04-09T10:00:00Z","updated_at":"2026-04-09T10:05:00Z"}`)
	writeTestFile(t, filepath.Join(profiles[0].RuntimeRoot, "collection-progress.json"), `{}`)
	writeTestFile(t, filepath.Join(profiles[0].RuntimeRoot, "current-user.json"), `{"id":"account-1","username":"alpha","global_name":"Alpha"}`)
	writeTestFile(t, filepath.Join(profiles[0].RuntimeRoot, "guilds.json"), `[{"id":"guild-1","name":"Guild One"}]`)
	writeTestFile(t, filepath.Join(profiles[0].RuntimeRoot, "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-09T10:01:00Z","guild_id":"guild-1","guild_name":"Guild One","channel_id":"channel-1","channel_name":"General"}`)
	writeTestFile(t, filepath.Join(profiles[0].RuntimeRoot, "gateway", "members.ndjson"), `[{"discordUserId":"user-1","username":"alpha","channelId":"guild-1","channelChildId":"channel-1","recTime":"2026-04-09T10:02:00Z"}]`)

	writeTestFile(t, filepath.Join(profiles[1].RuntimeRoot, "run-summary.json"), `{"started_at":"2026-04-09T11:00:00Z","updated_at":"2026-04-09T11:05:00Z"}`)
	writeTestFile(t, filepath.Join(profiles[1].RuntimeRoot, "collection-progress.json"), `{}`)
	writeTestFile(t, filepath.Join(profiles[1].RuntimeRoot, "current-user.json"), `{"id":"account-2","username":"beta","global_name":"Beta"}`)
	writeTestFile(t, filepath.Join(profiles[1].RuntimeRoot, "guilds.json"), `[{"id":"guild-2","name":"Guild Two"}]`)
	writeTestFile(t, filepath.Join(profiles[1].RuntimeRoot, "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-09T11:01:00Z","guild_id":"guild-2","guild_name":"Guild Two","channel_id":"channel-2","channel_name":"Support"}`)
	writeTestFile(t, filepath.Join(profiles[1].RuntimeRoot, "gateway", "members.ndjson"), `[{"discordUserId":"user-1","username":"alpha","channelId":"guild-2","channelChildId":"channel-2","recTime":"2026-04-09T11:02:00Z"},{"discordUserId":"user-2","username":"beta","channelId":"guild-2","channelChildId":"channel-2","recTime":"2026-04-09T11:03:00Z"}]`)

	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}

	var payload FrontendMemberResults
	if err := json.Unmarshal([]byte(bundle.MemberResults), &payload); err != nil {
		t.Fatalf("unmarshal aggregated member results: %v", err)
	}

	if payload.RawCount != 3 {
		t.Fatalf("expected aggregated raw count 3, got %d", payload.RawCount)
	}
	if payload.GlobalDedupedCount != 2 {
		t.Fatalf("expected global deduped count 2, got %d", payload.GlobalDedupedCount)
	}
	if payload.AccountCoverageCount != 2 {
		t.Fatalf("expected account coverage 2, got %d", payload.AccountCoverageCount)
	}
	if payload.DeviceCoverageCount != 2 {
		t.Fatalf("expected device coverage 2, got %d", payload.DeviceCoverageCount)
	}
	if len(payload.AccountBuckets) != 2 {
		t.Fatalf("expected 2 account buckets, got %+v", payload.AccountBuckets)
	}
	if len(payload.DeviceBuckets) != 2 {
		t.Fatalf("expected 2 device buckets, got %+v", payload.DeviceBuckets)
	}
	if payload.DedupedItems[0].SourceAccountIdentityID != "account-2" {
		t.Fatalf("expected latest duplicate winner to come from account-2, got %+v", payload.DedupedItems[0])
	}
}
