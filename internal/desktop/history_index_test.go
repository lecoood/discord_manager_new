package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryIndexIndexRuntimeAndQuery(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	runtimeRoot := filepath.Join(baseDir, "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o755); err != nil {
		t.Fatalf("create runtime dir: %v", err)
	}

	writeTestFile(t, filepath.Join(runtimeRoot, "run-summary.json"), `{
  "updated_at": "2026-04-07T21:33:12.4289935+08:00",
  "started_at": "2026-04-07T21:18:58+08:00",
  "finished_at": "",
  "running": true,
  "guild_total": 2,
  "guild_completed": 1,
  "guild_skipped": 0,
  "guild_failed": 0,
  "channel_total": 4,
  "channel_attempted": 2,
  "channel_completed": 1,
  "channel_failed": 1,
  "recovery_count": 0,
  "member_pages_confirmed": 32,
  "maintenance_packets_seen": 55,
  "tail_pages_confirmed": 1
}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-progress.json"), `{
  "updated_at": "2026-04-07T21:33:12.4289935+08:00",
  "running": true,
  "run_status": "running",
  "observation_mode": false,
  "current_guild_id": "guild-2",
  "current_guild_name": "Guild Two",
  "current_child_channel_id": "channel-2",
  "current_child_channel_name": "channel-two",
  "phase": "collecting"
}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-target-resolution.ndjson"), `{"observed_at":"2026-04-07T21:19:00+08:00","guild_id":"guild-1","guild_name":"Guild One","candidate_total":10,"eligible_total":3,"filtered_non_text_count":4,"filtered_non_primary_position_count":2,"filtered_static_permission_count":1,"probe_attempt_count":1,"probe_success_count":1,"probe_success_channel_id":"channel-1","selected_channel_id":"channel-1","selected_channel_name":"general","selected_by_rules_channel":false,"used_guild_channels_list":true,"resolution_timeout_ms":30000,"status":"probe_candidate_selected"}
{"observed_at":"2026-04-07T21:20:00+08:00","guild_id":"guild-2","guild_name":"Guild Two","candidate_total":12,"eligible_total":4,"filtered_non_text_count":5,"filtered_non_primary_position_count":2,"filtered_static_permission_count":1,"probe_attempt_count":1,"probe_success_count":1,"probe_success_channel_id":"channel-2","selected_channel_id":"channel-2","selected_channel_name":"chat","selected_by_rules_channel":false,"used_guild_channels_list":true,"resolution_timeout_ms":30000,"status":"probe_candidate_selected"}
`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-07T21:19:21+08:00","source":"automatic","guild_id":"guild-1","channel_id":"channel-1","channel_name":"general","queue_index":1,"queue_total":2,"attempt":1,"result":"success","first_valid_signal_at":"2026-04-07T21:19:04+08:00","members_observed":28,"member_pages":1,"maintenance_count":0,"stall_count":1,"last_range_start":100,"last_range_end":199,"duration_ms":18954}
{"observed_at":"2026-04-07T21:21:21+08:00","source":"automatic","guild_id":"guild-2","channel_id":"channel-2","channel_name":"chat","queue_index":1,"queue_total":2,"attempt":1,"result":"failed","first_valid_signal_at":"2026-04-07T21:21:04+08:00","members_observed":0,"member_pages":0,"maintenance_count":0,"stall_count":2,"last_range_start":0,"last_range_end":0,"duration_ms":12000,"failure_reason":"timeout"}
`)

	index, err := NewHistoryIndex(filepath.Join(baseDir, "state", "app.db"))
	if err != nil {
		t.Fatalf("NewHistoryIndex returned error: %v", err)
	}
	defer index.Close()

	runID, err := index.IndexRuntime(context.Background(), runtimeRoot)
	if err != nil {
		t.Fatalf("IndexRuntime returned error: %v", err)
	}
	if runID == "" {
		t.Fatal("expected non-empty run id")
	}

	if _, err := index.IndexRuntime(context.Background(), runtimeRoot); err != nil {
		t.Fatalf("second IndexRuntime returned error: %v", err)
	}

	runs, err := index.ListRuns(context.Background(), 10)
	if err != nil {
		t.Fatalf("ListRuns returned error: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runs))
	}
	if runs[0].ChannelFailed != 1 {
		t.Fatalf("expected channel_failed 1, got %d", runs[0].ChannelFailed)
	}

	guilds, err := index.ListGuildResults(context.Background(), runID)
	if err != nil {
		t.Fatalf("ListGuildResults returned error: %v", err)
	}
	if len(guilds) != 2 {
		t.Fatalf("expected 2 guilds, got %d", len(guilds))
	}

	attempts, err := index.ListChannelAttempts(context.Background(), runID, "guild-2")
	if err != nil {
		t.Fatalf("ListChannelAttempts returned error: %v", err)
	}
	if len(attempts) != 1 {
		t.Fatalf("expected 1 attempt, got %d", len(attempts))
	}
	if attempts[0].FailureReason != "timeout" {
		t.Fatalf("unexpected failure reason: %s", attempts[0].FailureReason)
	}
}

func TestHistoryIndexIndexRuntimeSkipsMalformedNDJSONLines(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	runtimeRoot := filepath.Join(baseDir, "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o755); err != nil {
		t.Fatalf("create runtime dir: %v", err)
	}

	writeTestFile(t, filepath.Join(runtimeRoot, "run-summary.json"), `{
  "updated_at": "2026-04-07T21:33:12.4289935+08:00",
  "started_at": "2026-04-07T21:18:58+08:00",
  "running": true
}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-progress.json"), `{
  "updated_at": "2026-04-07T21:33:12.4289935+08:00",
  "running": true,
  "run_status": "running"
}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-target-resolution.ndjson"), `{"observed_at":"2026-04-07T21:19:00+08:00","guild_id":"guild-1","guild_name":"Guild One","selected_channel_id":"channel-1","selected_channel_name":"general","used_guild_channels_list":true,"status":"probe_candidate_selected"}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-07T21:19:21+08:00","source":"automatic","guild_id":"guild-1","channel_id":"channel-good","channel_name":"general","queue_index":1,"queue_total":2,"attempt":1,"result":"success","duration_ms":18954}
{"observed_at":"2026-04-07T21:19:22+08:00","source":"automatic","guild_id":"guild-1","channel_id":"channel-bad","channel_name":"broken","queue_index":2,"queue_total":2,"attempt":1,"result":"failed"
`)

	index, err := NewHistoryIndex(filepath.Join(baseDir, "state", "app.db"))
	if err != nil {
		t.Fatalf("NewHistoryIndex returned error: %v", err)
	}
	defer index.Close()

	runID, err := index.IndexRuntime(context.Background(), runtimeRoot)
	if err != nil {
		t.Fatalf("IndexRuntime returned error: %v", err)
	}

	attempts, err := index.ListChannelAttempts(context.Background(), runID, "guild-1")
	if err != nil {
		t.Fatalf("ListChannelAttempts returned error: %v", err)
	}
	if len(attempts) != 1 {
		t.Fatalf("expected 1 valid attempt after skipping malformed line, got %d", len(attempts))
	}
	if attempts[0].ChannelID != "channel-good" {
		t.Fatalf("expected surviving attempt to be channel-good, got %+v", attempts[0])
	}
}

func TestHistoryIndexIndexRuntimeDeduplicatesGuildResolutions(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	runtimeRoot := filepath.Join(baseDir, "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o755); err != nil {
		t.Fatalf("create runtime dir: %v", err)
	}

	writeTestFile(t, filepath.Join(runtimeRoot, "run-summary.json"), `{
  "updated_at": "2026-04-07T21:33:12.4289935+08:00",
  "started_at": "2026-04-07T21:18:58+08:00",
  "running": true
}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-progress.json"), `{
  "updated_at": "2026-04-07T21:33:12.4289935+08:00",
  "running": true,
  "run_status": "running"
}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-target-resolution.ndjson"), `{"observed_at":"2026-04-07T21:19:00+08:00","guild_id":"guild-1","guild_name":"Guild One","selected_channel_id":"channel-old","selected_channel_name":"general","used_guild_channels_list":true,"status":"probe_candidate_selected"}
{"observed_at":"2026-04-07T21:20:00+08:00","guild_id":"guild-1","guild_name":"Guild One","selected_channel_id":"channel-new","selected_channel_name":"lounge","used_guild_channels_list":true,"status":"probe_candidate_selected"}
`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-07T21:19:21+08:00","source":"automatic","guild_id":"guild-1","channel_id":"channel-new","channel_name":"lounge","queue_index":1,"queue_total":1,"attempt":1,"result":"success","duration_ms":18954}
`)

	index, err := NewHistoryIndex(filepath.Join(baseDir, "state", "app.db"))
	if err != nil {
		t.Fatalf("NewHistoryIndex returned error: %v", err)
	}
	defer index.Close()

	runID, err := index.IndexRuntime(context.Background(), runtimeRoot)
	if err != nil {
		t.Fatalf("IndexRuntime returned error: %v", err)
	}

	guilds, err := index.ListGuildResults(context.Background(), runID)
	if err != nil {
		t.Fatalf("ListGuildResults returned error: %v", err)
	}
	if len(guilds) != 1 {
		t.Fatalf("expected 1 deduplicated guild result, got %d", len(guilds))
	}
	if guilds[0].SelectedChannelID != "channel-new" {
		t.Fatalf("expected latest guild resolution to survive, got %+v", guilds[0])
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
