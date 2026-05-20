package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	collectorapp "discord_manager/internal/app"
	"discord_manager/internal/model"
)

type runtimeLaunchMode string

const (
	runtimeLaunchModeCollect     runtimeLaunchMode = "collect"
	runtimeLaunchModeObservation runtimeLaunchMode = "observation"
)

var (
	errManagedCollectionAlreadyRunning = fmt.Errorf("managed collection is already running")
	errManagedCollectionStillStarting  = fmt.Errorf("managed collection is still starting")
)

type liveRuntimeSnapshot struct {
	app         *collectorapp.App
	cancel      context.CancelFunc
	done        chan struct{}
	mode        runtimeLaunchMode
	configPath  string
	deviceID    string
	runtimeRoot string
}

type managedRuntimeHandle struct {
	deviceID    string
	app         *collectorapp.App
	cancel      context.CancelFunc
	done        chan struct{}
	mode        runtimeLaunchMode
	configPath  string
	runtimeRoot string
	eventStop   chan struct{}
	eventUnsub  func()
}

var runtimeBundleDefaults = map[string]string{
	"run-summary.json":                           "{}",
	"collection-progress.json":                   "{}",
	"collection-target-resolution.ndjson":        "",
	"collection-channel-attempts.ndjson":         "",
	"collection-paging.ndjson":                   "",
	"browser-instance.json":                      "{}",
	"current-user.json":                          "{}",
	"session-diagnostics.json":                   "{}",
	filepath.Join("gateway", "diagnostics.json"): "{}",
	"member-results.json":                        "{}",
	"backend-diagnostics.json":                   "{}",
	"upload-queue-status.json":                   "{}",
	"guilds.json":                                "[]",
}

func (b *BridgeService) StartCollection() FrontendCommandResult {
	settings, err := b.LoadSettings()
	if err != nil {
		return criticalResult(err)
	}
	snapshot := b.snapshotLiveRuntime()
	if snapshot.deviceID != "" {
		return b.StartManagedCollection(snapshot.deviceID)
	}

	profile, err := b.selectCollectionManagedProfile(settings)
	if err != nil {
		return criticalResult(err)
	}
	return b.StartManagedCollection(profile.DeviceID)
}

func (b *BridgeService) PauseCollection() FrontendCommandResult {
	snapshot := b.snapshotLiveRuntime()
	if snapshot.app == nil {
		return warningMessage("Collector runtime is not running.")
	}
	return b.PauseManagedCollection(snapshot.deviceID)
}

func (b *BridgeService) ResumeCollection() FrontendCommandResult {
	return b.StartCollection()
}

func (b *BridgeService) StopCollection() FrontendCommandResult {
	snapshot := b.snapshotLiveRuntime()
	if snapshot.app == nil {
		return warningMessage("Collector runtime is not running.")
	}
	if err := b.stopManagedRuntime(snapshot.deviceID, 20*time.Second); err != nil {
		if strings.Contains(err.Error(), "not running") {
			return warningMessage("Collector runtime is not running.")
		}
		return criticalResult(err)
	}
	return positiveMessage("Collector runtime stopped.")
}

func (b *BridgeService) RetryFailedChannels() FrontendCommandResult {
	settings, err := b.LoadSettings()
	if err != nil {
		return criticalResult(err)
	}
	if !settings.Collection.RetryFailedChannels {
		return warningMessage("Retry failed channels is disabled in settings.")
	}

	snapshot := b.snapshotLiveRuntime()
	if snapshot.app == nil {
		return warningMessage("Collector runtime is not running.")
	}
	return b.RetryManagedCollection(snapshot.deviceID)
}

func (b *BridgeService) StartManagedCollection(deviceID string) FrontendCommandResult {
	settings, err := b.LoadSettings()
	if err != nil {
		return criticalResult(err)
	}
	if err := b.startManagedCollection(settings, deviceID); err != nil {
		switch {
		case err == errManagedCollectionAlreadyRunning:
			return infoMessage("Collector runtime is already running for this device.")
		case err == errManagedCollectionStillStarting:
			return infoMessage("Collector runtime is still starting for this device. Wait for Chrome and session bootstrap to finish.")
		}
		return criticalResult(err)
	}
	return positiveMessage("Collector runtime started.")
}

func (b *BridgeService) PauseManagedCollection(deviceID string) FrontendCommandResult {
	snapshot := b.snapshotManagedRuntime(deviceID)
	if snapshot.app == nil {
		return warningMessage("Collector runtime is not running for this device.")
	}
	if snapshot.mode == runtimeLaunchModeObservation {
		return warningMessage("Observation runtime has no active collection to pause.")
	}
	if err := snapshot.app.PauseAutomaticCollection("desktop_pause"); err != nil {
		return commandResultFromError(err, "Automatic collection paused.", nil)
	}
	return positiveMessage("Automatic collection paused.")
}

func (b *BridgeService) RetryManagedCollection(deviceID string) FrontendCommandResult {
	settings, err := b.LoadSettings()
	if err != nil {
		return criticalResult(err)
	}
	if !settings.Collection.RetryFailedChannels {
		return warningMessage("Retry failed channels is disabled in settings.")
	}

	snapshot := b.snapshotManagedRuntime(deviceID)
	if snapshot.app == nil {
		return warningMessage("Collector runtime is not running for this device.")
	}
	if snapshot.mode == runtimeLaunchModeObservation || snapshot.app.ObservationModeEnabled() {
		return warningMessage("Observation runtime cannot retry failed channels.")
	}

	progress := snapshot.app.CollectionProgressSnapshot()
	if progress.Running {
		return infoMessage("Collector runtime is already running.")
	}
	if isRuntimeStillBooting(progress.RunStatus) {
		return infoMessage("Collector runtime is still starting. Wait for session bootstrap to finish.")
	}

	if err := snapshot.app.RetryAutomaticCollection(); err != nil {
		return commandResultFromError(err, "Failed channels retry started.", nil)
	}
	return positiveMessage("Failed channels retry started.")
}

func (b *BridgeService) CreateManagedProfileAndOpen() FrontendCommandResult {
	settings, err := b.LoadSettings()
	if err != nil {
		return criticalResult(err)
	}

	profile, err := b.createManagedProfile(settings)
	if err != nil {
		return criticalResult(err)
	}
	if err := b.openManagedChrome(settings, profile.DeviceID); err != nil {
		return criticalResult(err)
	}
	return positiveMessage("Managed Chrome started in observation mode.")
}

func (b *BridgeService) OpenManagedChrome(deviceID string) FrontendCommandResult {
	settings, err := b.LoadSettings()
	if err != nil {
		return criticalResult(err)
	}
	if err := b.openManagedChrome(settings, deviceID); err != nil {
		return criticalResult(err)
	}
	return positiveMessage("Managed Chrome started in observation mode.")
}

func (b *BridgeService) StopManagedChrome(deviceID string) FrontendCommandResult {
	trimmedDeviceID := strings.TrimSpace(deviceID)
	if trimmedDeviceID == "" {
		return warningMessage("Managed device id is required.")
	}

	if err := b.stopManagedRuntime(trimmedDeviceID, 20*time.Second); err != nil {
		if strings.Contains(err.Error(), "not running") {
			return warningMessage("Managed Chrome is not running.")
		}
		return criticalResult(err)
	}
	return positiveMessage("Managed Chrome stopped.")
}

func (b *BridgeService) RefreshDiagnostics() FrontendCommandResult {
	runID, err := b.syncHistoryIndex()
	if err != nil {
		if isRuntimeMissingForIndex(err) {
			return infoMessage(fmt.Sprintf("Diagnostics refresh completed against %s. No live runtime files were indexed yet.", b.BaseDir()))
		}
		return criticalResult(err)
	}
	if runID == "" {
		return infoMessage(fmt.Sprintf("Diagnostics refresh completed against %s.", b.BaseDir()))
	}
	return positiveMessage(fmt.Sprintf("Diagnostics refreshed and indexed run %s.", runID))
}

func (b *BridgeService) openManagedChrome(settings FrontendAppSettings, deviceID string) error {
	trimmedDeviceID := strings.TrimSpace(deviceID)
	if trimmedDeviceID == "" {
		return fmt.Errorf("managed device id is required")
	}

	managedSnapshot := b.snapshotManagedRuntime(trimmedDeviceID)
	if managedSnapshot.app != nil {
		return managedSnapshot.app.BringBrowserToFront(context.Background())
	}

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return err
	}
	index := findManagedProfileIndex(profiles, trimmedDeviceID)
	if index < 0 {
		return fmt.Errorf("managed device %s was not found", trimmedDeviceID)
	}

	return b.launchManagedProfileRuntime(profiles[index], settings, runtimeLaunchModeObservation)
}

func (b *BridgeService) createManagedProfile(settings FrontendAppSettings) (ManagedProfileRecord, error) {
	cfg := b.loadBaseConfig()
	if cfg == nil {
		cfg = &model.Config{BaseDir: b.baseDir}
		cfg.ApplyDefaults()
	}

	appSettings := appSettingsFromFrontend(settings)
	appSettings.ApplyConfigBackedFields(cfg)
	cfg.BaseDir = b.baseDir
	cfg.ApplyDefaults()

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return ManagedProfileRecord{}, err
	}

	debugPort, err := b.allocateManagedDebugPort(cfg, profiles)
	if err != nil {
		return ManagedProfileRecord{}, err
	}
	proxyListenPort, err := b.allocateManagedProxyPort(cfg, profiles)
	if err != nil {
		return ManagedProfileRecord{}, err
	}
	debugAPIListen, err := b.allocateManagedDebugAPIListen(cfg, profiles)
	if err != nil {
		return ManagedProfileRecord{}, err
	}

	profileRoot := cfg.ResolvePath(cfg.Chrome.ProfileRoot)
	if strings.TrimSpace(profileRoot) == "" {
		profileRoot = filepath.Join(b.baseDir, "data", "chrome")
	}

	deviceID := fmt.Sprintf("device-%d", debugPort)
	now := time.Now().Format(time.RFC3339Nano)
	profile := ManagedProfileRecord{
		DeviceID:        deviceID,
		DisplayName:     fmt.Sprintf("Device %d", debugPort),
		DebugPort:       debugPort,
		ProxyListenPort: proxyListenPort,
		ProfileDir:      filepath.Join(profileRoot, fmt.Sprintf("%d", debugPort)),
		RuntimeRoot:     DefaultManagedRuntimeRoot(b.baseDir, deviceID),
		DebugAPIListen:  debugAPIListen,
		ChromePath:      cfg.Chrome.Path,
		CreatedAt:       now,
		LastOpenedAt:    "",
		LastSeenAliveAt: "",
		LastClosedAt:    "",
	}

	profiles = append(profiles, profile)
	if err := b.saveManagedProfiles(profiles); err != nil {
		return ManagedProfileRecord{}, err
	}
	b.emitLiveModelChanged("managed_profiles")
	return profile, nil
}

func (b *BridgeService) selectCollectionManagedProfile(settings FrontendAppSettings) (ManagedProfileRecord, error) {
	snapshot := b.snapshotLiveRuntime()
	if snapshot.deviceID != "" {
		profiles, err := b.loadManagedProfiles()
		if err != nil {
			return ManagedProfileRecord{}, err
		}
		if index := findManagedProfileIndex(profiles, snapshot.deviceID); index >= 0 {
			return profiles[index], nil
		}
	}

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return ManagedProfileRecord{}, err
	}
	if len(profiles) == 0 {
		return b.createManagedProfile(settings)
	}
	sortManagedProfiles(profiles)
	return profiles[0], nil
}

func (b *BridgeService) startManagedCollection(settings FrontendAppSettings, deviceID string) error {
	trimmedDeviceID := strings.TrimSpace(deviceID)
	if trimmedDeviceID == "" {
		return fmt.Errorf("managed device id is required")
	}

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return err
	}
	index := findManagedProfileIndex(profiles, trimmedDeviceID)
	if index < 0 {
		return fmt.Errorf("managed device %s was not found", trimmedDeviceID)
	}
	profile := profiles[index]

	snapshot := b.snapshotManagedRuntime(trimmedDeviceID)
	if snapshot.app != nil {
		if snapshot.mode == runtimeLaunchModeObservation {
			if err := b.stopManagedRuntime(trimmedDeviceID, 20*time.Second); err != nil {
				return fmt.Errorf("stop observation runtime before collection: %w", err)
			}
		} else {
			progress := snapshot.app.CollectionProgressSnapshot()
			switch {
			case progress.Running:
				return errManagedCollectionAlreadyRunning
			case isRuntimeStillBooting(progress.RunStatus):
				return errManagedCollectionStillStarting
			default:
				return snapshot.app.ResumeAutomaticCollection()
			}
		}
	}

	return b.launchManagedProfileRuntime(profile, settings, runtimeLaunchModeCollect)
}

func (b *BridgeService) launchManagedProfileRuntime(profile ManagedProfileRecord, settings FrontendAppSettings, mode runtimeLaunchMode) error {
	configPath, runtimeRoot, err := b.writeGeneratedRuntimeConfig(profile, settings, mode)
	if err != nil {
		_ = b.updateManagedProfileRecord(profile.DeviceID, func(record *ManagedProfileRecord) {
			record.LastError = err.Error()
		})
		return err
	}

	runtimeApp, err := collectorapp.New(configPath)
	if err != nil {
		_ = b.updateManagedProfileRecord(profile.DeviceID, func(record *ManagedProfileRecord) {
			record.LastError = err.Error()
		})
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	runErr := make(chan error, 1)
	handle := &managedRuntimeHandle{
		deviceID:    profile.DeviceID,
		app:         runtimeApp,
		cancel:      cancel,
		done:        done,
		mode:        mode,
		configPath:  configPath,
		runtimeRoot: runtimeRoot,
	}
	b.runtimeMu.Lock()
	b.managedRuntimes[profile.DeviceID] = handle
	if mode == runtimeLaunchModeCollect {
		b.liveApp = runtimeApp
		b.liveCancel = cancel
		b.liveDone = done
		b.liveMode = mode
		b.liveConfigPath = configPath
		b.liveDeviceID = profile.DeviceID
		b.liveRuntimeRoot = runtimeRoot
	}
	b.runtimeMu.Unlock()
	b.attachManagedRuntimeEvents(handle)

	go func() {
		defer close(done)
		err := runtimeApp.Run(ctx)
		if err != nil && ctx.Err() == nil {
			select {
			case runErr <- err:
			default:
			}
		}
		if mode == runtimeLaunchModeCollect {
			_, _ = b.syncHistoryIndex()
		}
		b.clearManagedRuntime(profile.DeviceID, runtimeApp)
	}()

	if err := b.waitForRuntimeStartup(runErr, runtimeRoot); err != nil {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		return err
	}

	now := time.Now().Format(time.RFC3339Nano)
	if err := b.updateManagedProfileRecord(profile.DeviceID, func(record *ManagedProfileRecord) {
		record.ProfileDir = firstNonEmpty(profile.ProfileDir, record.ProfileDir)
		record.RuntimeRoot = firstNonEmpty(runtimeRoot, record.RuntimeRoot)
		record.ChromePath = firstNonEmpty(profile.ChromePath, record.ChromePath)
		record.ProxyListenPort = firstNonEmptyInt(profile.ProxyListenPort, record.ProxyListenPort)
		record.DebugAPIListen = firstNonEmpty(profile.DebugAPIListen, record.DebugAPIListen)
		record.LastOpenedAt = now
		record.LastSeenAliveAt = now
		record.LastError = ""
	}); err != nil {
		return err
	}

	b.emitLiveModelChanged("runtime_started", "managed_profiles")
	return nil
}

func (b *BridgeService) waitForRuntimeStartup(runErr <-chan error, runtimeRoot string) error {
	required := []string{
		filepath.Join(runtimeRoot, "run-summary.json"),
		filepath.Join(runtimeRoot, "collection-progress.json"),
		filepath.Join(runtimeRoot, "browser-instance.json"),
	}

	deadline := time.Now().Add(20 * time.Second)
	for {
		select {
		case err := <-runErr:
			if err != nil {
				return err
			}
		default:
		}

		if hasAllAbsoluteFiles(required) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("collector runtime did not publish startup artifacts within 20s")
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (b *BridgeService) stopLiveRuntime(timeout time.Duration) error {
	snapshot := b.snapshotLiveRuntime()
	if snapshot.app == nil || snapshot.cancel == nil {
		return fmt.Errorf("collector runtime is not running")
	}
	return b.stopManagedRuntime(snapshot.deviceID, timeout)
}

func (b *BridgeService) stopManagedRuntime(deviceID string, timeout time.Duration) error {
	snapshot := b.snapshotManagedRuntime(deviceID)
	if snapshot.app == nil || snapshot.cancel == nil {
		return fmt.Errorf("managed runtime is not running")
	}

	snapshot.cancel()
	if timeout <= 0 {
		timeout = 20 * time.Second
	}

	select {
	case <-snapshot.done:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("managed runtime did not stop within %s", timeout)
	}
}

func (b *BridgeService) snapshotLiveRuntime() liveRuntimeSnapshot {
	if b == nil {
		return liveRuntimeSnapshot{}
	}

	b.runtimeMu.RLock()
	defer b.runtimeMu.RUnlock()

	if handle := b.preferredRuntimeHandleLocked(); handle != nil {
		return liveRuntimeSnapshot{
			app:         handle.app,
			cancel:      handle.cancel,
			done:        handle.done,
			mode:        handle.mode,
			configPath:  handle.configPath,
			deviceID:    handle.deviceID,
			runtimeRoot: handle.runtimeRoot,
		}
	}

	return liveRuntimeSnapshot{
		app:         b.liveApp,
		cancel:      b.liveCancel,
		done:        b.liveDone,
		mode:        b.liveMode,
		configPath:  b.liveConfigPath,
		deviceID:    b.liveDeviceID,
		runtimeRoot: b.liveRuntimeRoot,
	}
}

func (b *BridgeService) preferredRuntimeHandleLocked() *managedRuntimeHandle {
	if b == nil {
		return nil
	}

	if b.liveDeviceID != "" {
		if handle := b.managedRuntimes[b.liveDeviceID]; handle != nil {
			return handle
		}
	}

	var preferredCollect *managedRuntimeHandle
	for _, handle := range b.managedRuntimes {
		if handle == nil || handle.mode != runtimeLaunchModeCollect {
			continue
		}
		if preferredCollect == nil || strings.Compare(handle.deviceID, preferredCollect.deviceID) < 0 {
			preferredCollect = handle
		}
	}
	if preferredCollect != nil {
		return preferredCollect
	}

	var preferredAny *managedRuntimeHandle
	for _, handle := range b.managedRuntimes {
		if handle == nil {
			continue
		}
		if preferredAny == nil || strings.Compare(handle.deviceID, preferredAny.deviceID) < 0 {
			preferredAny = handle
		}
	}
	return preferredAny
}

func (b *BridgeService) snapshotManagedRuntime(deviceID string) managedRuntimeHandle {
	if b == nil {
		return managedRuntimeHandle{}
	}

	b.runtimeMu.RLock()
	defer b.runtimeMu.RUnlock()

	handle := b.managedRuntimes[strings.TrimSpace(deviceID)]
	if handle == nil {
		return managedRuntimeHandle{}
	}
	return *handle
}

func (b *BridgeService) clearManagedRuntime(deviceID string, runtimeApp *collectorapp.App) {
	if b == nil {
		return
	}

	var (
		handle      *managedRuntimeHandle
		unsubscribe func()
		stop        chan struct{}
	)

	b.runtimeMu.Lock()
	handle = b.managedRuntimes[deviceID]
	if handle == nil || handle.app != runtimeApp {
		b.runtimeMu.Unlock()
		return
	}
	stop = handle.eventStop
	unsubscribe = handle.eventUnsub
	delete(b.managedRuntimes, deviceID)
	if b.liveDeviceID == deviceID || b.liveApp == runtimeApp {
		b.liveApp = nil
		b.liveCancel = nil
		b.liveDone = nil
		b.liveMode = ""
		b.liveConfigPath = ""
		b.liveDeviceID = ""
		b.liveRuntimeRoot = ""
		b.liveEventStop = nil
		b.liveEventUnsub = nil
	}
	b.runtimeMu.Unlock()

	if unsubscribe != nil {
		unsubscribe()
	}
	if stop != nil {
		close(stop)
	}

	_ = b.persistManagedProfileRuntimeState(deviceID, handle.runtimeRoot)
	b.emitLiveModelChanged("runtime_stopped", "managed_profiles")
}

func (b *BridgeService) writeGeneratedRuntimeConfig(profile ManagedProfileRecord, settings FrontendAppSettings, mode runtimeLaunchMode) (string, string, error) {
	cfg := b.loadBaseConfig()
	if cfg == nil {
		cfg = &model.Config{BaseDir: b.baseDir}
		cfg.ApplyDefaults()
	}

	appSettings := appSettingsFromFrontend(settings)
	appSettings.ApplyConfigBackedFields(cfg)
	cfg.BaseDir = b.baseDir
	cfg.Chrome.DebugPortBase = profile.DebugPort
	cfg.Proxy.ListenPort = firstNonEmptyInt(profile.ProxyListenPort, cfg.Proxy.ListenPort)
	cfg.Chrome.ProfileRoot = filepath.Dir(profile.ProfileDir)
	cfg.Runtime.RuntimeRoot = profile.RuntimeRoot
	cfg.Runtime.DebugAPIListen = firstNonEmpty(profile.DebugAPIListen, cfg.Runtime.DebugAPIListen)
	cfg.Chrome.ProxyServer = firstNonEmpty(
		managedProfileProxyServer(profile),
		fmt.Sprintf("127.0.0.1:%d", cfg.Proxy.ListenPort),
	)

	switch mode {
	case runtimeLaunchModeObservation:
		cfg.Runtime.ObservationMode = true
		cfg.Runtime.UploadAnchorInObservation = false
		cfg.Runtime.UploadMembersInObservation = false
	default:
		cfg.Runtime.ObservationMode = false
	}

	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return "", "", err
	}

	path := DefaultManagedRuntimeConfigPath(b.baseDir, profile.DeviceID)
	if err := writePrettyJSONFile(path, cfg); err != nil {
		return "", "", err
	}
	return path, cfg.Runtime.RuntimeRoot, nil
}

func (b *BridgeService) syncHistoryIndex() (string, error) {
	runtimeRoots := b.historyRuntimeRoots()
	if len(runtimeRoots) == 0 {
		return "", fmt.Errorf("live runtime files are not ready for history indexing")
	}

	index, err := b.ensureHistoryIndex()
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	lastRunID := ""
	for _, runtimeRoot := range runtimeRoots {
		runID, err := index.IndexRuntime(ctx, runtimeRoot)
		if err != nil {
			return lastRunID, err
		}
		lastRunID = runID
	}
	return lastRunID, nil
}

func (b *BridgeService) ensureHistoryIndex() (*HistoryIndex, error) {
	if b == nil {
		return nil, fmt.Errorf("bridge service is nil")
	}

	b.historyMu.Lock()
	defer b.historyMu.Unlock()

	if b.historyIndex != nil {
		return b.historyIndex, nil
	}
	if b.historyInitErr != nil {
		return nil, b.historyInitErr
	}

	index, err := NewHistoryIndex(DefaultHistoryDBPath(b.baseDir))
	if err != nil {
		b.historyInitErr = err
		return nil, err
	}
	b.historyIndex = index
	return index, nil
}

func (b *BridgeService) Shutdown() {
	if b == nil {
		return
	}

	b.runtimeMu.RLock()
	deviceIDs := make([]string, 0, len(b.managedRuntimes))
	for deviceID := range b.managedRuntimes {
		deviceIDs = append(deviceIDs, deviceID)
	}
	b.runtimeMu.RUnlock()
	sort.Strings(deviceIDs)
	for _, deviceID := range deviceIDs {
		_ = b.stopManagedRuntime(deviceID, 10*time.Second)
	}

	b.historyMu.Lock()
	defer b.historyMu.Unlock()

	if b.historyIndex != nil {
		_ = b.historyIndex.Close()
		b.historyIndex = nil
	}
	b.historyInitErr = nil
}

func (b *BridgeService) runtimeFixtureRoots() (liveRoot string, sampleRoot string) {
	liveRoot = b.primaryRuntimeRoot()
	sampleRoot = filepath.Join(b.baseDir, "frontend", "public", "mock-runtime")
	return liveRoot, sampleRoot
}

func (b *BridgeService) primaryRuntimeRoot() string {
	snapshot := b.snapshotLiveRuntime()
	if strings.TrimSpace(snapshot.runtimeRoot) != "" {
		return snapshot.runtimeRoot
	}

	profiles, err := b.loadManagedProfiles()
	if err == nil {
		sortManagedProfiles(profiles)
		for _, profile := range profiles {
			if hasAnyAbsoluteFiles([]string{
				filepath.Join(profile.RuntimeRoot, "run-summary.json"),
				filepath.Join(profile.RuntimeRoot, "collection-progress.json"),
			}) {
				return profile.RuntimeRoot
			}
		}
	}

	return filepath.Join(b.baseDir, "data", "runtime")
}

func (b *BridgeService) historyRuntimeRoots() []string {
	if b == nil {
		return nil
	}

	roots := make([]string, 0, 4)
	seen := make(map[string]struct{})
	addRoot := func(root string) {
		trimmed := strings.TrimSpace(root)
		if trimmed == "" {
			return
		}
		if _, exists := seen[trimmed]; exists {
			return
		}
		if !hasAnyAbsoluteFiles([]string{
			filepath.Join(trimmed, "run-summary.json"),
			filepath.Join(trimmed, "collection-progress.json"),
		}) {
			return
		}
		seen[trimmed] = struct{}{}
		roots = append(roots, trimmed)
	}

	snapshot := b.snapshotLiveRuntime()
	addRoot(snapshot.runtimeRoot)

	b.runtimeMu.RLock()
	for _, handle := range b.managedRuntimes {
		if handle == nil || handle.mode != runtimeLaunchModeCollect {
			continue
		}
		addRoot(handle.runtimeRoot)
	}
	b.runtimeMu.RUnlock()

	profiles, err := b.loadManagedProfiles()
	if err == nil {
		sortManagedProfiles(profiles)
		for _, profile := range profiles {
			addRoot(profile.RuntimeRoot)
		}
	}

	if len(roots) == 0 {
		addRoot(filepath.Join(b.baseDir, "data", "runtime"))
	}
	return roots
}

func (b *BridgeService) readRuntimeFixture(relativePath string) string {
	liveRoot, sampleRoot := b.runtimeFixtureRoots()
	return b.readRuntimeFixtureFromRoots(liveRoot, sampleRoot, relativePath)
}

func (b *BridgeService) readRuntimeFixtureFromRoots(liveRoot string, sampleRoot string, relativePath string) string {
	livePath := filepath.Join(liveRoot, relativePath)
	if data, err := os.ReadFile(livePath); err == nil {
		return sanitizeRuntimeFixture(relativePath, data, runtimeBundleDefaults[relativePath])
	}

	if hasAnyAbsoluteFiles([]string{
		filepath.Join(liveRoot, "run-summary.json"),
		filepath.Join(liveRoot, "collection-progress.json"),
	}) {
		return runtimeBundleDefaults[relativePath]
	}

	if data, err := os.ReadFile(filepath.Join(sampleRoot, relativePath)); err == nil {
		return sanitizeRuntimeFixture(relativePath, data, runtimeBundleDefaults[relativePath])
	}
	return runtimeBundleDefaults[relativePath]
}

func firstNonEmptyInt(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func positiveMessage(message string) FrontendCommandResult {
	return FrontendCommandResult{
		Message: message,
		Tone:    "positive",
	}
}

func infoMessage(message string) FrontendCommandResult {
	return FrontendCommandResult{
		Message: message,
		Tone:    "info",
	}
}

func warningMessage(message string) FrontendCommandResult {
	return FrontendCommandResult{
		Message: message,
		Tone:    "warning",
	}
}

func criticalResult(err error) FrontendCommandResult {
	return FrontendCommandResult{
		Message: err.Error(),
		Tone:    "critical",
	}
}

func commandResultFromError(err error, successMessage string, infoMessages map[string]string) FrontendCommandResult {
	if err == nil {
		return positiveMessage(successMessage)
	}

	message := strings.TrimSpace(err.Error())
	for needle, replacement := range infoMessages {
		if strings.Contains(message, needle) {
			return infoMessage(replacement)
		}
	}
	switch {
	case strings.Contains(message, "already running"):
		return infoMessage(message)
	case strings.Contains(message, "not running"),
		strings.Contains(message, "observation mode"),
		strings.Contains(message, "still starting"):
		return warningMessage(message)
	default:
		return criticalResult(err)
	}
}

func isRuntimeStillBooting(status string) bool {
	switch strings.TrimSpace(status) {
	case "starting", "proxy_ready", "browser_ready", "bootstrapping", "session_ready", "observation":
		return true
	default:
		return false
	}
}

func isRuntimeMissingForIndex(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "live runtime files are not ready")
}

func hasAllAbsoluteFiles(paths []string) bool {
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	return true
}

func hasAnyAbsoluteFiles(paths []string) bool {
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

func marshalPrettyJSONString(value any) string {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}
