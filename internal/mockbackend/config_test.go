package mockbackend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigResolvesPathsFromRepoRootWhenConfigLivesInConfigsDir(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	configsDir := filepath.Join(rootDir, "configs")
	if err := os.MkdirAll(configsDir, 0o755); err != nil {
		t.Fatalf("create configs dir: %v", err)
	}

	configPath := filepath.Join(configsDir, "mock_backend.json")
	configBody := []byte(`{
  "listen": "127.0.0.1:18080",
  "shutdown_timeout_sec": 10,
  "auth": {
    "username": "tester",
    "password": "secret"
  },
  "token_ttl_sec": 3600,
  "storage": {
    "root": "data/mock_backend"
  },
  "logging": {
    "directory": "logs/mock_backend",
    "debug": true
  }
}`)
	if err := os.WriteFile(configPath, configBody, 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	wantStorageRoot := filepath.Join(rootDir, "data", "mock_backend")
	if cfg.Storage.Root != filepath.Clean(wantStorageRoot) {
		t.Fatalf("unexpected storage root: got %q want %q", cfg.Storage.Root, filepath.Clean(wantStorageRoot))
	}

	wantLogDir := filepath.Join(rootDir, "logs", "mock_backend")
	if cfg.Logging.Directory != filepath.Clean(wantLogDir) {
		t.Fatalf("unexpected log dir: got %q want %q", cfg.Logging.Directory, filepath.Clean(wantLogDir))
	}
}
