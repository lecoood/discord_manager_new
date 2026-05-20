package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"discord_manager/internal/model"
)

const settingsSchemaVersion = 1

type AppSettings struct {
	SchemaVersion   int                     `json:"schema_version"`
	Proxy           ProxySettings           `json:"proxy"`
	Chrome          ChromeSettings          `json:"chrome"`
	Backend         BackendSettings         `json:"backend"`
	Collection      CollectionSettings      `json:"collection"`
	Certificate     CertificateSettings     `json:"certificate"`
	DesktopBehavior DesktopBehaviorSettings `json:"desktop_behavior"`
	Logging         LoggingSettings         `json:"logging"`
	UI              UISettings              `json:"ui"`
}

type ProxySettings struct {
	LocalProxyPort        int    `json:"local_proxy_port"`
	UpstreamProxy         string `json:"upstream_proxy"`
	ConnectTimeoutSeconds int    `json:"connect_timeout_seconds"`
}

type ChromeSettings struct {
	ChromePath  string `json:"chrome_path"`
	ProfileRoot string `json:"profile_root"`
	ExtraArgs   string `json:"extra_args"`
}

type BackendSettings struct {
	BaseURL     string `json:"base_url"`
	LoginPath   string `json:"login_path"`
	MembersPath string `json:"members_path"`
}

type CollectionSettings struct {
	ObservationMode            bool `json:"observation_mode"`
	OnlyLargestChannelPerGuild bool `json:"only_largest_channel_per_guild"`
	RetryFailedChannels        bool `json:"retry_failed_channels"`
	MaxChannelRetries          int  `json:"max_channel_retries"`
}

type CertificateSettings struct {
	AutoInstall  bool   `json:"auto_install"`
	InstallScope string `json:"install_scope"`
}

type DesktopBehaviorSettings struct {
	CloseBehavior              string `json:"close_behavior"`
	ExitConfirmWhileCollecting bool   `json:"exit_confirm_while_collecting"`
}

type LoggingSettings struct {
	StorageRoot   string `json:"storage_root"`
	RetentionDays int    `json:"retention_days"`
	LogLevel      string `json:"log_level"`
}

type UISettings struct {
	Language string `json:"language"`
}

type SettingsStore struct {
	path string
}

func NewSettingsStore(path string) *SettingsStore {
	return &SettingsStore{path: filepath.Clean(path)}
}

func DefaultSettingsPath(baseDir string) string {
	return filepath.Join(resolveBaseDir(baseDir), "data", "settings", "app-settings.json")
}

func DefaultHistoryDBPath(baseDir string) string {
	return filepath.Join(resolveBaseDir(baseDir), "data", "state", "app.db")
}

func DefaultAppSettings(cfg *model.Config) AppSettings {
	config := cloneConfigWithDefaults(cfg)
	storageRoot := filepath.Join(resolveBaseDir(config.BaseDir), "data")

	return AppSettings{
		SchemaVersion: settingsSchemaVersion,
		Proxy: ProxySettings{
			LocalProxyPort:        config.Proxy.ListenPort,
			UpstreamProxy:         config.Proxy.UpstreamProxy,
			ConnectTimeoutSeconds: maxInt(config.Proxy.UpstreamTimeoutMS/1000, 1),
		},
		Chrome: ChromeSettings{
			ChromePath:  config.Chrome.Path,
			ProfileRoot: config.Chrome.ProfileRoot,
			ExtraArgs:   buildChromeExtraArgs(config),
		},
		Backend: BackendSettings{
			BaseURL:     config.Backend.BaseURL,
			LoginPath:   "/api/v1/auth/login",
			MembersPath: "/api/v1/members/batches",
		},
		Collection: CollectionSettings{
			ObservationMode:            config.Runtime.ObservationMode,
			OnlyLargestChannelPerGuild: config.Runtime.OnlyLargestChannelPerGuild,
			RetryFailedChannels:        config.Runtime.RetryFailedChannelsValue(),
			MaxChannelRetries:          config.Runtime.MaxChannelRetriesValue(),
		},
		Certificate: CertificateSettings{
			AutoInstall:  config.Certificate.Enabled,
			InstallScope: displayCertificateInstallScope(config.Certificate.StoreScope),
		},
		DesktopBehavior: DesktopBehaviorSettings{
			CloseBehavior:              "tray",
			ExitConfirmWhileCollecting: true,
		},
		Logging: LoggingSettings{
			StorageRoot:   storageRoot,
			RetentionDays: 14,
			LogLevel:      logLevelFromConfig(config.Logging.Debug),
		},
		UI: UISettings{
			Language: "zh-CN",
		},
	}
}

func (s *SettingsStore) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *SettingsStore) Load(baseConfig *model.Config) (AppSettings, error) {
	defaults := DefaultAppSettings(baseConfig)
	if s == nil {
		return defaults, fmt.Errorf("settings store is nil")
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		return defaults, err
	}

	settings := defaults
	if err := json.Unmarshal(data, &settings); err != nil {
		return defaults, fmt.Errorf("parse settings %s: %w", s.path, err)
	}
	settings.SchemaVersion = settingsSchemaVersion
	return settings, nil
}

func (s *SettingsStore) LoadOrCreate(baseConfig *model.Config) (AppSettings, error) {
	settings, err := s.Load(baseConfig)
	if err == nil {
		return settings, nil
	}
	if !os.IsNotExist(err) {
		return AppSettings{}, err
	}

	settings = DefaultAppSettings(baseConfig)
	if saveErr := s.Save(settings); saveErr != nil {
		return AppSettings{}, saveErr
	}
	return settings, nil
}

func (s *SettingsStore) Save(settings AppSettings) error {
	if s == nil {
		return fmt.Errorf("settings store is nil")
	}
	settings.SchemaVersion = settingsSchemaVersion
	return writePrettyJSONFile(s.path, settings)
}

// ApplyConfigBackedFields copies only the settings that already have a direct
// collector-config equivalent. Desktop-only fields remain settings-owned.
func (s AppSettings) ApplyConfigBackedFields(cfg *model.Config) {
	if cfg == nil {
		return
	}

	if s.Proxy.LocalProxyPort > 0 {
		cfg.Proxy.ListenPort = s.Proxy.LocalProxyPort
	}
	cfg.Proxy.UpstreamProxy = strings.TrimSpace(s.Proxy.UpstreamProxy)
	if s.Proxy.ConnectTimeoutSeconds > 0 {
		cfg.Proxy.UpstreamTimeoutMS = s.Proxy.ConnectTimeoutSeconds * 1000
	}

	cfg.Chrome.Path = strings.TrimSpace(s.Chrome.ChromePath)
	if strings.TrimSpace(s.Chrome.ProfileRoot) != "" {
		cfg.Chrome.ProfileRoot = s.Chrome.ProfileRoot
	}

	cfg.Backend.BaseURL = strings.TrimSpace(s.Backend.BaseURL)
	cfg.Runtime.ObservationMode = s.Collection.ObservationMode
	cfg.Runtime.OnlyLargestChannelPerGuild = s.Collection.OnlyLargestChannelPerGuild
	cfg.Runtime.RetryFailedChannels = boolPtr(s.Collection.RetryFailedChannels)
	cfg.Runtime.MaxChannelRetries = intPtr(s.Collection.MaxChannelRetries)
	cfg.Certificate.StoreScope = certificateStoreScopeFromInstallScope(s.Certificate.InstallScope)
	cfg.Logging.Debug = strings.EqualFold(strings.TrimSpace(s.Logging.LogLevel), "debug")
	if strings.TrimSpace(s.Logging.StorageRoot) != "" {
		cfg.Logging.Directory = filepath.Join(strings.TrimSpace(s.Logging.StorageRoot), "logs")
	}
}

func cloneConfigWithDefaults(cfg *model.Config) model.Config {
	if cfg == nil {
		out := model.Config{}
		out.ApplyDefaults()
		return out
	}

	out := *cfg
	out.ApplyDefaults()
	return out
}

func resolveBaseDir(baseDir string) string {
	if strings.TrimSpace(baseDir) != "" {
		return filepath.Clean(baseDir)
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func buildChromeExtraArgs(cfg model.Config) string {
	var args []string

	args = append(args, "--remote-debugging-port=auto")
	if strings.TrimSpace(cfg.Chrome.ProxyServer) != "" {
		args = append(args, "--proxy-server="+cfg.Chrome.ProxyServer)
	}
	if cfg.Chrome.StartMaximized {
		args = append(args, "--start-maximized")
	}
	if cfg.Chrome.Headless {
		args = append(args, "--headless=new")
	}
	if cfg.Chrome.IgnoreCertificateErrors {
		args = append(args, "--ignore-certificate-errors")
	}

	return strings.Join(args, " ")
}

func logLevelFromConfig(debug bool) string {
	if debug {
		return "debug"
	}
	return "info"
}

func displayCertificateInstallScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case model.CertificateStoreScopeLocalMachine:
		return "LocalMachine/ROOT"
	default:
		return "CurrentUser/ROOT"
	}
}

func certificateStoreScopeFromInstallScope(scope string) string {
	value := strings.ToLower(strings.TrimSpace(scope))
	switch value {
	case "localmachine/root", "local_machine", "localmachine":
		return model.CertificateStoreScopeLocalMachine
	default:
		return model.CertificateStoreScopeCurrentUser
	}
}

func writePrettyJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create settings dir %s: %w", filepath.Dir(path), err)
	}

	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings %s: %w", path, err)
	}

	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write settings temp %s: %w", tempPath, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace settings file %s: %w", path, err)
	}
	return nil
}

func maxInt(values ...int) int {
	best := 0
	for _, value := range values {
		if value > best {
			best = value
		}
	}
	return best
}

func boolPtr(value bool) *bool {
	return &value
}

func intPtr(value int) *int {
	return &value
}
