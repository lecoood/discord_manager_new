package desktop

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"discord_manager/internal/model"
)

type managedProfileCurrentUser struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Avatar     string `json:"avatar"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Locale     string `json:"locale"`
}

type managedProfileRuntimeData struct {
	Browser     model.BrowserInstance
	Session     model.SessionDiagnostics
	Progress    model.CollectionProgress
	RunSummary  model.CollectionRunSummary
	CurrentUser managedProfileCurrentUser
	GuildCount  int
}

type managedProfileRuntimeGuild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (b *BridgeService) loadManagedProfiles() ([]ManagedProfileRecord, error) {
	if b == nil {
		return nil, fmt.Errorf("bridge service is nil")
	}
	if b.profileStore == nil {
		b.profileStore = NewManagedProfileStore(DefaultManagedProfilesPath(b.baseDir))
	}

	b.profileMu.Lock()
	profiles, err := b.profileStore.LoadOrCreate()
	b.profileMu.Unlock()
	if err != nil {
		return nil, err
	}

	normalized, changed, err := b.normalizeManagedProfiles(profiles)
	if err != nil {
		return nil, err
	}
	if changed {
		if err := b.saveManagedProfiles(normalized); err != nil {
			return nil, err
		}
	}
	return normalized, nil
}

func (b *BridgeService) saveManagedProfiles(profiles []ManagedProfileRecord) error {
	if b == nil {
		return fmt.Errorf("bridge service is nil")
	}
	if b.profileStore == nil {
		b.profileStore = NewManagedProfileStore(DefaultManagedProfilesPath(b.baseDir))
	}

	b.profileMu.Lock()
	defer b.profileMu.Unlock()
	return b.profileStore.Save(profiles)
}

func (b *BridgeService) updateManagedProfileRecord(deviceID string, update func(record *ManagedProfileRecord)) error {
	if b == nil {
		return fmt.Errorf("bridge service is nil")
	}
	if strings.TrimSpace(deviceID) == "" {
		return fmt.Errorf("managed device id is required")
	}

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return err
	}
	index := findManagedProfileIndex(profiles, deviceID)
	if index < 0 {
		return fmt.Errorf("managed device %s was not found", deviceID)
	}

	update(&profiles[index])
	return b.saveManagedProfiles(profiles)
}

func (b *BridgeService) normalizeManagedProfiles(profiles []ManagedProfileRecord) ([]ManagedProfileRecord, bool, error) {
	if b == nil {
		return profiles, false, fmt.Errorf("bridge service is nil")
	}
	if len(profiles) == 0 {
		return profiles, false, nil
	}

	cfg := b.loadBaseConfig()
	if cfg == nil {
		cfg = &model.Config{BaseDir: b.baseDir}
		cfg.ApplyDefaults()
	}
	cfg.BaseDir = b.baseDir
	cfg.ApplyDefaults()

	normalized := append([]ManagedProfileRecord(nil), profiles...)
	changed := false
	for index := range normalized {
		if normalized[index].ProxyListenPort > 0 {
			continue
		}

		port, err := b.allocateManagedProxyPort(cfg, normalized)
		if err != nil {
			return profiles, false, err
		}
		normalized[index].ProxyListenPort = port
		changed = true
	}

	return normalized, changed, nil
}

func (b *BridgeService) allocateManagedDebugPort(cfg *model.Config, profiles []ManagedProfileRecord) (int, error) {
	usedPorts := make(map[int]struct{}, len(profiles))
	for _, profile := range profiles {
		if profile.DebugPort > 0 {
			usedPorts[profile.DebugPort] = struct{}{}
		}
	}

	base := cfg.Chrome.DebugPortBase
	if base <= 0 {
		base = 33001
	}

	for offset := 0; offset < 4096; offset++ {
		port := base + offset
		if _, exists := usedPorts[port]; exists {
			continue
		}
		if localDebugSessionAvailable(port) || !localTCPPortAvailable(port) {
			continue
		}
		return port, nil
	}

	return 0, fmt.Errorf("no available managed Chrome debug port found starting from %d", base)
}

func (b *BridgeService) allocateManagedProxyPort(cfg *model.Config, profiles []ManagedProfileRecord) (int, error) {
	usedPorts := make(map[int]struct{}, len(profiles))
	for _, profile := range profiles {
		if profile.ProxyListenPort > 0 {
			usedPorts[profile.ProxyListenPort] = struct{}{}
		}
	}

	base := cfg.Proxy.ListenPort
	if base <= 0 {
		base = 2024
	}

	for offset := 0; offset < 4096; offset++ {
		port := base + offset
		if _, exists := usedPorts[port]; exists {
			continue
		}
		if !localTCPPortAvailableAllInterfaces(port) {
			continue
		}
		return port, nil
	}

	return 0, fmt.Errorf("no available managed proxy port found starting from %d", base)
}

func (b *BridgeService) allocateManagedDebugAPIListen(cfg *model.Config, profiles []ManagedProfileRecord) (string, error) {
	host, basePort := parseManagedListenAddress(cfg.Runtime.DebugAPIListen)
	usedPorts := make(map[int]struct{}, len(profiles))
	for _, profile := range profiles {
		_, port := parseManagedListenAddress(profile.DebugAPIListen)
		if port > 0 {
			usedPorts[port] = struct{}{}
		}
	}

	for offset := 0; offset < 4096; offset++ {
		port := basePort + offset
		if _, exists := usedPorts[port]; exists {
			continue
		}
		if !localTCPPortAvailable(port) {
			continue
		}
		return net.JoinHostPort(host, strconv.Itoa(port)), nil
	}

	return "", fmt.Errorf("no available managed debug API port found starting from %d", basePort)
}

func parseManagedListenAddress(listen string) (string, int) {
	host := "127.0.0.1"
	port := 19090

	trimmed := strings.TrimSpace(listen)
	if trimmed == "" {
		return host, port
	}

	parsedHost, parsedPort, err := net.SplitHostPort(trimmed)
	if err != nil {
		return host, port
	}

	if strings.TrimSpace(parsedHost) != "" {
		host = parsedHost
	}
	value, err := strconv.Atoi(parsedPort)
	if err != nil || value <= 0 {
		return host, port
	}
	return host, value
}

func localTCPPortAvailable(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func localTCPPortAvailableAllInterfaces(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func localDebugSessionAvailable(debugPort int) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", debugPort))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return false
	}

	var tabs []struct{}
	if err := json.NewDecoder(resp.Body).Decode(&tabs); err != nil {
		return false
	}
	return len(tabs) > 0
}

func (b *BridgeService) persistManagedProfileRuntimeState(deviceID string, runtimeRoot string) error {
	root := strings.TrimSpace(runtimeRoot)
	return b.updateManagedProfileRecord(deviceID, func(record *ManagedProfileRecord) {
		if root == "" {
			root = record.RuntimeRoot
		}
		data, _ := b.readManagedProfileRuntimeData(root)
		now := time.Now().Format(time.RFC3339Nano)

		record.RuntimeRoot = firstNonEmpty(root, record.RuntimeRoot)
		record.LastSeenAliveAt = firstNonEmpty(runtimeLastActivityAt(data), record.LastSeenAliveAt)
		record.LastClosedAt = firstNonEmpty(optionalTimeString(data.Browser.StoppedAt), now, record.LastClosedAt)
		record.LastError = firstNonEmpty(data.RunSummary.LastError, data.Progress.LastError)

		snapshot := managedProfileUserSnapshot(data.CurrentUser)
		if snapshot.DiscordUserID != "" || snapshot.Username != "" {
			record.LastKnownUser = snapshot
		}
	})
}

func (b *BridgeService) readManagedProfileRuntimeData(runtimeRoot string) (managedProfileRuntimeData, error) {
	data := managedProfileRuntimeData{}
	root := strings.TrimSpace(runtimeRoot)
	if root == "" {
		return data, nil
	}

	data.Browser, _ = readJSONFile[model.BrowserInstance](filepath.Join(root, "browser-instance.json"))
	data.Session, _ = readJSONFile[model.SessionDiagnostics](filepath.Join(root, "session-diagnostics.json"))
	data.Progress, _ = readJSONFile[model.CollectionProgress](filepath.Join(root, "collection-progress.json"))
	data.RunSummary, _ = readJSONFile[model.CollectionRunSummary](filepath.Join(root, "run-summary.json"))
	data.CurrentUser, _ = readJSONFile[managedProfileCurrentUser](filepath.Join(root, "current-user.json"))
	guilds, _ := readJSONFile[[]managedProfileRuntimeGuild](filepath.Join(root, "guilds.json"))
	data.GuildCount = len(guilds)
	return data, nil
}

func managedProfileUserSnapshot(user managedProfileCurrentUser) ManagedProfileUserSnapshot {
	return ManagedProfileUserSnapshot{
		DiscordUserID: user.ID,
		Username:      user.Username,
		GlobalName:    user.GlobalName,
		Avatar:        user.Avatar,
		Locale:        user.Locale,
		Email:         user.Email,
		Phone:         user.Phone,
	}
}

func optionalTimeString(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339Nano)
}

func runtimeLastActivityAt(data managedProfileRuntimeData) string {
	return firstNonEmpty(
		optionalTimeString(data.Session.LastHTTPEventAt),
		optionalTimeString(data.Session.LastCDPUpdateAt),
		zeroTimeString(data.Progress.UpdatedAt),
		zeroTimeString(data.RunSummary.UpdatedAt),
		zeroTimeString(data.Browser.StartedAt),
	)
}

func (b *BridgeService) buildManagedProfileSnapshots() ([]FrontendManagedProfileSnapshot, error) {
	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return nil, err
	}
	sortManagedProfiles(profiles)

	primarySnapshot := b.snapshotLiveRuntime()
	snapshots := make([]FrontendManagedProfileSnapshot, 0, len(profiles))

	for index, profile := range profiles {
		data, _ := b.readManagedProfileRuntimeData(profile.RuntimeRoot)
		runtimeSnapshot := b.snapshotManagedRuntime(profile.DeviceID)
		isPortAlive := localDebugSessionAvailable(profile.DebugPort)
		identity := deriveRuntimeIdentity(profile.RuntimeRoot, data, &profile)

		user := profile.LastKnownUser
		currentUserSnapshot := managedProfileUserSnapshot(data.CurrentUser)
		if currentUserSnapshot.DiscordUserID != "" || currentUserSnapshot.Username != "" {
			user = currentUserSnapshot
		}

		mode := ""
		switch {
		case runtimeSnapshot.app != nil:
			mode = string(runtimeSnapshot.mode)
		case isPortAlive:
			mode = string(runtimeLaunchModeObservation)
		}

		proxyServer := firstNonEmpty(
			data.Browser.ProxyServer,
			managedProfileProxyServer(profile),
		)

		snapshot := FrontendManagedProfileSnapshot{
			DeviceID:          profile.DeviceID,
			DisplayName:       firstNonEmpty(profile.DisplayName, fmt.Sprintf("Device %d", profile.DebugPort)),
			AccountIdentityID: identity.AccountIdentityID,
			AccountLabel:      identity.AccountLabel,
			AccountSessionID:  identity.AccountSessionID,
			LatestRunID:       identity.RunID,
			DebugPort:         profile.DebugPort,
			ProxyListenPort:   profile.ProxyListenPort,
			ProfileDir:        firstNonEmpty(data.Browser.ProfileDir, profile.ProfileDir),
			RuntimeRoot:       profile.RuntimeRoot,
			DebugAPIListen:    profile.DebugAPIListen,
			ChromePath:        firstNonEmpty(data.Browser.Path, profile.ChromePath),
			CreatedAt:         profile.CreatedAt,
			LastOpenedAt:      profile.LastOpenedAt,
			LastSeenAliveAt:   profile.LastSeenAliveAt,
			LastClosedAt:      profile.LastClosedAt,
			LastError:         firstNonEmpty(profile.LastError, data.RunSummary.LastError, data.Progress.LastError),
			IsOnline:          isPortAlive,
			RuntimeMode:       mode,
			ChromePID:         data.Browser.PID,
			ProxyServer:       proxyServer,
			UpstreamProxy:     data.Browser.UpstreamProxy,
			StartedAt:         zeroTimeString(data.Browser.StartedAt),
			StoppedAt:         optionalTimeString(data.Browser.StoppedAt),
			DiscordUserID:     firstNonEmpty(data.CurrentUser.ID, user.DiscordUserID),
			Username:          firstNonEmpty(data.CurrentUser.Username, user.Username),
			GlobalName:        firstNonEmpty(data.CurrentUser.GlobalName, user.GlobalName, data.CurrentUser.Username, user.Username, profile.DisplayName),
			Avatar:            firstNonEmpty(data.CurrentUser.Avatar, user.Avatar),
			Locale:            firstNonEmpty(data.CurrentUser.Locale, user.Locale),
			Email:             firstNonEmpty(data.CurrentUser.Email, user.Email),
			Phone:             firstNonEmpty(data.CurrentUser.Phone, user.Phone),
			SessionReady:      data.Session.Ready,
			ObservationMode:   mode == string(runtimeLaunchModeObservation) || data.Progress.ObservationMode,
			RunStatus:         data.Progress.RunStatus,
			GuildCount:        maxInt(data.GuildCount, data.RunSummary.GuildTotal),
			ChannelCount:      data.RunSummary.ChannelTotal,
			LastActivityAt:    firstNonEmpty(runtimeLastActivityAt(data), profile.LastSeenAliveAt, profile.LastOpenedAt),
			IsPrimary:         profile.DeviceID == primarySnapshot.deviceID || (primarySnapshot.app == nil && index == 0),
		}

		snapshots = append(snapshots, snapshot)
	}

	return snapshots, nil
}

func managedProfileProxyServer(profile ManagedProfileRecord) string {
	if profile.ProxyListenPort <= 0 {
		return ""
	}
	return fmt.Sprintf("127.0.0.1:%d", profile.ProxyListenPort)
}

func zeroTimeString(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339Nano)
}
