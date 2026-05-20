package desktop

import (
	"path/filepath"
	"testing"
)

func TestLoadHistoryOverviewIndexesLiveRuntime(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	runtimeRoot := filepath.Join(baseDir, "data", "runtime")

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
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-target-resolution.ndjson"), `{"observed_at":"2026-04-07T21:19:00+08:00","guild_id":"guild-1","guild_name":"Guild One","candidate_total":10,"eligible_total":3,"filtered_non_text_count":4,"filtered_non_primary_position_count":2,"filtered_static_permission_count":1,"probe_attempt_count":1,"probe_success_count":1,"probe_success_channel_id":"channel-1","selected_channel_id":"channel-1","selected_channel_name":"general","selected_by_rules_channel":false,"used_guild_channels_list":true,"resolution_timeout_ms":30000,"status":"probe_candidate_selected"}`)
	writeTestFile(t, filepath.Join(runtimeRoot, "collection-channel-attempts.ndjson"), `{"observed_at":"2026-04-07T21:19:21+08:00","source":"automatic","guild_id":"guild-1","channel_id":"channel-1","channel_name":"general","queue_index":1,"queue_total":2,"attempt":1,"result":"success","first_valid_signal_at":"2026-04-07T21:19:04+08:00","members_observed":28,"member_pages":1,"maintenance_count":0,"stall_count":1,"last_range_start":100,"last_range_end":199,"duration_ms":18954}`)

	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		service.Shutdown()
	})

	overview, err := service.LoadHistoryOverview()
	if err != nil {
		t.Fatalf("LoadHistoryOverview returned error: %v", err)
	}
	if !overview.Available {
		t.Fatal("expected history overview to be available")
	}
	if overview.IndexedRunCount != 1 {
		t.Fatalf("expected 1 indexed run, got %d", overview.IndexedRunCount)
	}
	if !overview.LiveRuntimePresent {
		t.Fatal("expected live runtime to be detected")
	}
	if overview.LiveRunID == "" {
		t.Fatal("expected live run id to be populated")
	}
	if !overview.LiveIndexed {
		t.Fatal("expected live runtime to be indexed")
	}
	if overview.LatestRunID != overview.LiveRunID {
		t.Fatalf("expected latest run %q to match live run %q", overview.LatestRunID, overview.LiveRunID)
	}
}

func TestLoadHistoryOverviewSkipsMalformedNDJSONLines(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	runtimeRoot := filepath.Join(baseDir, "data", "runtime")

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

	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		service.Shutdown()
	})

	overview, err := service.LoadHistoryOverview()
	if err != nil {
		t.Fatalf("LoadHistoryOverview returned error: %v", err)
	}
	if !overview.Available {
		t.Fatalf("expected history overview to remain available, got %+v", overview)
	}
	if overview.IndexedRunCount != 1 {
		t.Fatalf("expected 1 indexed run, got %d", overview.IndexedRunCount)
	}
}
