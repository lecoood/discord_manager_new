package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	collectorapp "discord_manager/internal/app"
	"discord_manager/internal/model"
)

type RuntimeFixtureBundle struct {
	RunSummary                 string `json:"runSummary"`
	CollectionProgress         string `json:"collectionProgress"`
	CollectionTargetResolution string `json:"collectionTargetResolution"`
	CollectionChannelAttempts  string `json:"collectionChannelAttempts"`
	CollectionPaging           string `json:"collectionPaging"`
	BrowserInstance            string `json:"browserInstance"`
	CurrentUser                string `json:"currentUser"`
	SessionDiagnostics         string `json:"sessionDiagnostics"`
	GatewayDiagnostics         string `json:"gatewayDiagnostics"`
	BackendDiagnostics         string `json:"backendDiagnostics"`
	UploadQueueStatus          string `json:"uploadQueueStatus"`
	Guilds                     string `json:"guilds"`
	MemberResults              string `json:"memberResults"`
	ManagedProfiles            string `json:"managedProfiles"`
}

type FrontendCommandResult struct {
	Message string `json:"message"`
	Tone    string `json:"tone"`
}

type FrontendAppSettings struct {
	Proxy           FrontendProxySettings           `json:"proxy"`
	Chrome          FrontendChromeSettings          `json:"chrome"`
	Backend         FrontendBackendSettings         `json:"backend"`
	Collection      FrontendCollectionSettings      `json:"collection"`
	Certificate     FrontendCertificateSettings     `json:"certificate"`
	DesktopBehavior FrontendDesktopBehaviorSettings `json:"desktopBehavior"`
	Logging         FrontendLoggingSettings         `json:"logging"`
	UI              FrontendUISettings              `json:"ui"`
}

type FrontendProxySettings struct {
	LocalProxyPort        int    `json:"localProxyPort"`
	UpstreamProxy         string `json:"upstreamProxy"`
	ConnectTimeoutSeconds int    `json:"connectTimeoutSeconds"`
}

type FrontendChromeSettings struct {
	ChromePath  string `json:"chromePath"`
	ProfileRoot string `json:"profileRoot"`
	ExtraArgs   string `json:"extraArgs"`
}

type FrontendBackendSettings struct {
	BaseURL     string `json:"baseUrl"`
	LoginPath   string `json:"loginPath"`
	MembersPath string `json:"membersPath"`
}

type FrontendCollectionSettings struct {
	ObservationMode            bool `json:"observationMode"`
	OnlyLargestChannelPerGuild bool `json:"onlyLargestChannelPerGuild"`
	RetryFailedChannels        bool `json:"retryFailedChannels"`
	MaxChannelRetries          int  `json:"maxChannelRetries"`
}

type FrontendCertificateSettings struct {
	AutoInstall  bool   `json:"autoInstall"`
	InstallScope string `json:"installScope"`
}

type FrontendDesktopBehaviorSettings struct {
	CloseBehavior              string `json:"closeBehavior"`
	ExitConfirmWhileCollecting bool   `json:"exitConfirmWhileCollecting"`
}

type FrontendLoggingSettings struct {
	StorageRoot   string `json:"storageRoot"`
	RetentionDays int    `json:"retentionDays"`
	LogLevel      string `json:"logLevel"`
}

type FrontendUISettings struct {
	Language string `json:"language"`
}

type BridgeService struct {
	baseDir         string
	configPath      string
	settingsStore   *SettingsStore
	profileStore    *ManagedProfileStore
	eventSinkMu     sync.RWMutex
	eventSink       func(name string, payload any)
	profileMu       sync.Mutex
	runtimeMu       sync.RWMutex
	liveApp         *collectorapp.App
	liveCancel      context.CancelFunc
	liveDone        chan struct{}
	liveMode        runtimeLaunchMode
	liveConfigPath  string
	liveDeviceID    string
	liveRuntimeRoot string
	liveEventStop   chan struct{}
	liveEventUnsub  func()
	managedRuntimes map[string]*managedRuntimeHandle
	historyMu       sync.Mutex
	historyIndex    *HistoryIndex
	historyInitErr  error
}

func NewBridgeService(baseDir string, configPath string) *BridgeService {
	resolvedBaseDir := discoverBaseDir(baseDir)
	resolvedConfigPath := configPath
	if resolvedConfigPath == "" {
		resolvedConfigPath = defaultConfigPath(resolvedBaseDir)
	}

	return &BridgeService{
		baseDir:         resolvedBaseDir,
		configPath:      resolvedConfigPath,
		settingsStore:   NewSettingsStore(DefaultSettingsPath(resolvedBaseDir)),
		profileStore:    NewManagedProfileStore(DefaultManagedProfilesPath(resolvedBaseDir)),
		managedRuntimes: make(map[string]*managedRuntimeHandle),
	}
}

func (b *BridgeService) BaseDir() string {
	if b == nil {
		return ""
	}
	return b.baseDir
}

func (b *BridgeService) LoadSettings() (FrontendAppSettings, error) {
	baseConfig := b.loadBaseConfig()
	settings, err := b.settingsStore.LoadOrCreate(baseConfig)
	if err != nil {
		return FrontendAppSettings{}, err
	}
	return frontendSettingsFromAppSettings(settings), nil
}

func (b *BridgeService) SaveSettings(settings FrontendAppSettings) (FrontendAppSettings, error) {
	appSettings := appSettingsFromFrontend(settings)
	if err := b.settingsStore.Save(appSettings); err != nil {
		return FrontendAppSettings{}, err
	}
	return frontendSettingsFromAppSettings(appSettings), nil
}

func (b *BridgeService) LoadRuntimeFixtureBundle() (RuntimeFixtureBundle, error) {
	return b.loadRuntimeFixtureBundle(true)
}

func (b *BridgeService) LoadRuntimeFixtureBundleLite() (RuntimeFixtureBundle, error) {
	return b.loadRuntimeFixtureBundle(false)
}

func (b *BridgeService) loadRuntimeFixtureBundle(includeMemberResults bool) (RuntimeFixtureBundle, error) {
	managedProfiles, err := b.buildManagedProfileSnapshots()
	if err != nil {
		return RuntimeFixtureBundle{}, err
	}

	bundle := RuntimeFixtureBundle{
		RunSummary:                 b.readRuntimeFixture("run-summary.json"),
		CollectionProgress:         b.readRuntimeFixture("collection-progress.json"),
		CollectionTargetResolution: b.readRuntimeFixture("collection-target-resolution.ndjson"),
		CollectionChannelAttempts:  b.readRuntimeFixture("collection-channel-attempts.ndjson"),
		CollectionPaging:           b.readRuntimeFixture("collection-paging.ndjson"),
		BrowserInstance:            b.readRuntimeFixture("browser-instance.json"),
		CurrentUser:                b.readRuntimeFixture("current-user.json"),
		SessionDiagnostics:         b.readRuntimeFixture("session-diagnostics.json"),
		GatewayDiagnostics:         b.readRuntimeFixture(filepath.Join("gateway", "diagnostics.json")),
		BackendDiagnostics:         b.readRuntimeFixture("backend-diagnostics.json"),
		UploadQueueStatus:          b.readRuntimeFixture("upload-queue-status.json"),
		Guilds:                     b.readRuntimeFixture("guilds.json"),
		ManagedProfiles:            marshalPrettyJSONString(managedProfiles),
	}
	if includeMemberResults {
		bundle.MemberResults = b.readMemberResultsFixture(bundle)
	}
	return bundle, nil
}

func (b *BridgeService) findRuntimeRoot() (string, error) {
	candidates := []string{
		filepath.Join(b.baseDir, "data", "runtime"),
		filepath.Join(b.baseDir, "frontend", "public", "mock-runtime"),
	}

	requiredFiles := []string{
		"run-summary.json",
		"collection-progress.json",
		"collection-target-resolution.ndjson",
		"collection-channel-attempts.ndjson",
		"collection-paging.ndjson",
		"browser-instance.json",
		"current-user.json",
		"session-diagnostics.json",
		filepath.Join("gateway", "diagnostics.json"),
		"backend-diagnostics.json",
		"upload-queue-status.json",
		"guilds.json",
	}

	for _, candidate := range candidates {
		if hasAllFiles(candidate, requiredFiles) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("no runtime fixture root was found under %s", b.baseDir)
}

func (b *BridgeService) loadBaseConfig() *model.Config {
	if b == nil {
		return nil
	}

	if b.configPath != "" {
		if cfg, err := model.LoadConfig(b.configPath); err == nil {
			return cfg
		}
	}

	cfg := &model.Config{BaseDir: b.baseDir}
	cfg.ApplyDefaults()
	return cfg
}

func frontendSettingsFromAppSettings(settings AppSettings) FrontendAppSettings {
	return FrontendAppSettings{
		Proxy: FrontendProxySettings{
			LocalProxyPort:        settings.Proxy.LocalProxyPort,
			UpstreamProxy:         settings.Proxy.UpstreamProxy,
			ConnectTimeoutSeconds: settings.Proxy.ConnectTimeoutSeconds,
		},
		Chrome: FrontendChromeSettings{
			ChromePath:  settings.Chrome.ChromePath,
			ProfileRoot: settings.Chrome.ProfileRoot,
			ExtraArgs:   settings.Chrome.ExtraArgs,
		},
		Backend: FrontendBackendSettings{
			BaseURL:     settings.Backend.BaseURL,
			LoginPath:   settings.Backend.LoginPath,
			MembersPath: settings.Backend.MembersPath,
		},
		Collection: FrontendCollectionSettings{
			ObservationMode:            settings.Collection.ObservationMode,
			OnlyLargestChannelPerGuild: settings.Collection.OnlyLargestChannelPerGuild,
			RetryFailedChannels:        settings.Collection.RetryFailedChannels,
			MaxChannelRetries:          settings.Collection.MaxChannelRetries,
		},
		Certificate: FrontendCertificateSettings{
			AutoInstall:  settings.Certificate.AutoInstall,
			InstallScope: settings.Certificate.InstallScope,
		},
		DesktopBehavior: FrontendDesktopBehaviorSettings{
			CloseBehavior:              settings.DesktopBehavior.CloseBehavior,
			ExitConfirmWhileCollecting: settings.DesktopBehavior.ExitConfirmWhileCollecting,
		},
		Logging: FrontendLoggingSettings{
			StorageRoot:   settings.Logging.StorageRoot,
			RetentionDays: settings.Logging.RetentionDays,
			LogLevel:      settings.Logging.LogLevel,
		},
		UI: FrontendUISettings{
			Language: settings.UI.Language,
		},
	}
}

func appSettingsFromFrontend(settings FrontendAppSettings) AppSettings {
	return AppSettings{
		SchemaVersion: settingsSchemaVersion,
		Proxy: ProxySettings{
			LocalProxyPort:        settings.Proxy.LocalProxyPort,
			UpstreamProxy:         settings.Proxy.UpstreamProxy,
			ConnectTimeoutSeconds: settings.Proxy.ConnectTimeoutSeconds,
		},
		Chrome: ChromeSettings{
			ChromePath:  settings.Chrome.ChromePath,
			ProfileRoot: settings.Chrome.ProfileRoot,
			ExtraArgs:   settings.Chrome.ExtraArgs,
		},
		Backend: BackendSettings{
			BaseURL:     settings.Backend.BaseURL,
			LoginPath:   settings.Backend.LoginPath,
			MembersPath: settings.Backend.MembersPath,
		},
		Collection: CollectionSettings{
			ObservationMode:            settings.Collection.ObservationMode,
			OnlyLargestChannelPerGuild: settings.Collection.OnlyLargestChannelPerGuild,
			RetryFailedChannels:        settings.Collection.RetryFailedChannels,
			MaxChannelRetries:          settings.Collection.MaxChannelRetries,
		},
		Certificate: CertificateSettings{
			AutoInstall:  settings.Certificate.AutoInstall,
			InstallScope: settings.Certificate.InstallScope,
		},
		DesktopBehavior: DesktopBehaviorSettings{
			CloseBehavior:              settings.DesktopBehavior.CloseBehavior,
			ExitConfirmWhileCollecting: settings.DesktopBehavior.ExitConfirmWhileCollecting,
		},
		Logging: LoggingSettings{
			StorageRoot:   settings.Logging.StorageRoot,
			RetentionDays: settings.Logging.RetentionDays,
			LogLevel:      settings.Logging.LogLevel,
		},
		UI: UISettings{
			Language: settings.UI.Language,
		},
	}
}

func discoverBaseDir(explicit string) string {
	if explicit != "" {
		return filepath.Clean(explicit)
	}

	candidates := []string{}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
	}
	if executablePath, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(executablePath))
	}

	for _, candidate := range candidates {
		if found := searchBaseDir(candidate); found != "" {
			return found
		}
	}

	if len(candidates) > 0 {
		return filepath.Clean(candidates[0])
	}
	return "."
}

func searchBaseDir(start string) string {
	current := filepath.Clean(start)
	for depth := 0; depth < 6; depth++ {
		if isDesktopProjectRoot(current) {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return ""
}

func isDesktopProjectRoot(path string) bool {
	markers := []string{
		"go.mod",
		filepath.Join("frontend", "package.json"),
		"configs",
	}

	for _, marker := range markers {
		if _, err := os.Stat(filepath.Join(path, marker)); err == nil {
			return true
		}
	}
	return false
}

func defaultConfigPath(baseDir string) string {
	candidates := []string{
		filepath.Join(baseDir, "configs", "config.json"),
		filepath.Join(baseDir, "configs", "config.observation.json"),
		filepath.Join(baseDir, "configs", "config.example.json"),
	}

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func hasAllFiles(root string, files []string) bool {
	for _, file := range files {
		if _, err := os.Stat(filepath.Join(root, file)); err != nil {
			return false
		}
	}
	return true
}

func mustReadFixtureFile(root string, relativePath string) string {
	data, err := os.ReadFile(filepath.Join(root, relativePath))
	if err != nil {
		return ""
	}
	return string(data)
}
