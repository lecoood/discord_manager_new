package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"discord_manager/internal/model"
)

func TestSettingsStoreLoadOrCreate(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	cfg := &model.Config{BaseDir: baseDir}
	cfg.ApplyDefaults()

	store := NewSettingsStore(filepath.Join(baseDir, "settings", "app-settings.json"))
	settings, err := store.LoadOrCreate(cfg)
	if err != nil {
		t.Fatalf("LoadOrCreate returned error: %v", err)
	}

	if settings.SchemaVersion != settingsSchemaVersion {
		t.Fatalf("unexpected schema version: %d", settings.SchemaVersion)
	}
	if settings.Proxy.LocalProxyPort != cfg.Proxy.ListenPort {
		t.Fatalf("expected proxy port %d, got %d", cfg.Proxy.ListenPort, settings.Proxy.LocalProxyPort)
	}
	if settings.UI.Language != "zh-CN" {
		t.Fatalf("expected default ui language zh-CN, got %s", settings.UI.Language)
	}
	if _, err := os.Stat(store.Path()); err != nil {
		t.Fatalf("settings file was not created: %v", err)
	}

	loaded, err := store.Load(cfg)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if loaded.Logging.StorageRoot != filepath.Join(baseDir, "data") {
		t.Fatalf("unexpected storage root: %s", loaded.Logging.StorageRoot)
	}
}

func TestAppSettingsApplyConfigBackedFields(t *testing.T) {
	t.Parallel()

	cfg := &model.Config{}
	cfg.ApplyDefaults()

	settings := AppSettings{
		Proxy: ProxySettings{
			LocalProxyPort:        3030,
			UpstreamProxy:         "http://127.0.0.1:9000",
			ConnectTimeoutSeconds: 45,
		},
		Chrome: ChromeSettings{
			ChromePath:  "C:\\Chrome\\chrome.exe",
			ProfileRoot: "profiles",
		},
		Backend: BackendSettings{
			BaseURL: "http://127.0.0.1:18080",
		},
		Collection: CollectionSettings{
			ObservationMode:            true,
			OnlyLargestChannelPerGuild: true,
			RetryFailedChannels:        false,
			MaxChannelRetries:          0,
		},
		Certificate: CertificateSettings{
			InstallScope: "LocalMachine/ROOT",
		},
		Logging: LoggingSettings{
			StorageRoot: "state-root",
			LogLevel:    "debug",
		},
	}

	settings.ApplyConfigBackedFields(cfg)

	if cfg.Proxy.ListenPort != 3030 {
		t.Fatalf("expected listen port 3030, got %d", cfg.Proxy.ListenPort)
	}
	if cfg.Proxy.UpstreamTimeoutMS != 45000 {
		t.Fatalf("expected upstream timeout 45000, got %d", cfg.Proxy.UpstreamTimeoutMS)
	}
	if !cfg.Runtime.ObservationMode {
		t.Fatal("expected observation mode to be enabled")
	}
	if !cfg.Runtime.OnlyLargestChannelPerGuild {
		t.Fatal("expected only-largest-channel mode to be enabled")
	}
	if cfg.Runtime.RetryFailedChannelsValue() {
		t.Fatal("expected failed-channel retry to be disabled")
	}
	if cfg.Runtime.MaxChannelRetriesValue() != 0 {
		t.Fatalf("expected max channel retries 0, got %d", cfg.Runtime.MaxChannelRetriesValue())
	}
	if cfg.Certificate.StoreScope != model.CertificateStoreScopeLocalMachine {
		t.Fatalf("expected local machine scope, got %s", cfg.Certificate.StoreScope)
	}
	if cfg.Logging.Directory != filepath.Join("state-root", "logs") {
		t.Fatalf("unexpected logging directory: %s", cfg.Logging.Directory)
	}
	if !cfg.Logging.Debug {
		t.Fatal("expected debug logging to be enabled")
	}
}
