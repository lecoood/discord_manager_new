package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRuntimeFixtureBundleUsesLiveDefaultsWithoutMockContamination(t *testing.T) {
	baseDir := t.TempDir()
	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		if service.historyIndex != nil {
			_ = service.historyIndex.Close()
		}
	})

	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "run-summary.json"), "{}")
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "collection-progress.json"), "{}")
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "current-user.json"), `{"id":"sample-user"}`)
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "guilds.json"), `[{"id":"guild-sample"}]`)

	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}

	if strings.TrimSpace(bundle.CurrentUser) != "{}" {
		t.Fatalf("expected live runtime default current-user payload, got %q", bundle.CurrentUser)
	}
	if strings.TrimSpace(bundle.Guilds) != "[]" {
		t.Fatalf("expected live runtime default guild catalog payload, got %q", bundle.Guilds)
	}
}

func TestLoadRuntimeFixtureBundleFallsBackToMockWhenNoLiveRuntimeExists(t *testing.T) {
	baseDir := t.TempDir()
	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		if service.historyIndex != nil {
			_ = service.historyIndex.Close()
		}
	})

	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "run-summary.json"), `{"guild_total":3}`)
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "collection-progress.json"), `{"run_status":"idle"}`)
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "current-user.json"), `{"id":"sample-user"}`)
	writeFixtureFile(t, filepath.Join(baseDir, "frontend", "public", "mock-runtime", "guilds.json"), `[{"id":"guild-sample"}]`)

	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}

	if !strings.Contains(bundle.CurrentUser, "sample-user") {
		t.Fatalf("expected mock current-user payload, got %q", bundle.CurrentUser)
	}
	if !strings.Contains(bundle.Guilds, "guild-sample") {
		t.Fatalf("expected mock guild payload, got %q", bundle.Guilds)
	}
}

func TestLoadRuntimeFixtureBundleSanitizesMalformedLiveNDJSON(t *testing.T) {
	baseDir := t.TempDir()
	service := NewBridgeService(baseDir, "")
	t.Cleanup(func() {
		if service.historyIndex != nil {
			_ = service.historyIndex.Close()
		}
	})

	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "run-summary.json"), "{}")
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "collection-progress.json"), "{}")
	writeFixtureFile(t, filepath.Join(baseDir, "data", "runtime", "collection-channel-attempts.ndjson"), `{"guild_id":"guild-1","channel_id":"channel-good","channel_name":"general","attempt":1,"result":"success"}
{"guild_id":"guild-1","channel_id":"channel-bad","channel_name":"broken","attempt":1,"result":"success"
`)

	bundle, err := service.LoadRuntimeFixtureBundle()
	if err != nil {
		t.Fatalf("LoadRuntimeFixtureBundle returned error: %v", err)
	}

	if strings.Contains(bundle.CollectionChannelAttempts, "channel-bad") {
		t.Fatalf("expected malformed ndjson line to be dropped, got %q", bundle.CollectionChannelAttempts)
	}
	if !strings.Contains(bundle.CollectionChannelAttempts, "channel-good") {
		t.Fatalf("expected valid ndjson line to remain, got %q", bundle.CollectionChannelAttempts)
	}
}

func writeFixtureFile(t *testing.T, path string, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture file %s: %v", path, err)
	}
}
