package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const managedProfilesSchemaVersion = 1

type ManagedProfileUserSnapshot struct {
	DiscordUserID string `json:"discord_user_id,omitempty"`
	Username      string `json:"username,omitempty"`
	GlobalName    string `json:"global_name,omitempty"`
	Avatar        string `json:"avatar,omitempty"`
	Locale        string `json:"locale,omitempty"`
	Email         string `json:"email,omitempty"`
	Phone         string `json:"phone,omitempty"`
}

type ManagedProfileRecord struct {
	DeviceID        string                     `json:"device_id"`
	DisplayName     string                     `json:"display_name,omitempty"`
	DebugPort       int                        `json:"debug_port"`
	ProxyListenPort int                        `json:"proxy_listen_port,omitempty"`
	ProfileDir      string                     `json:"profile_dir"`
	RuntimeRoot     string                     `json:"runtime_root"`
	DebugAPIListen  string                     `json:"debug_api_listen,omitempty"`
	ChromePath      string                     `json:"chrome_path,omitempty"`
	CreatedAt       string                     `json:"created_at,omitempty"`
	LastOpenedAt    string                     `json:"last_opened_at,omitempty"`
	LastSeenAliveAt string                     `json:"last_seen_alive_at,omitempty"`
	LastClosedAt    string                     `json:"last_closed_at,omitempty"`
	LastError       string                     `json:"last_error,omitempty"`
	LastKnownUser   ManagedProfileUserSnapshot `json:"last_known_user,omitempty"`
}

type managedProfilesState struct {
	SchemaVersion int                    `json:"schema_version"`
	Profiles      []ManagedProfileRecord `json:"profiles"`
}

type FrontendManagedProfileSnapshot struct {
	DeviceID        string `json:"device_id"`
	DisplayName     string `json:"display_name,omitempty"`
	AccountIdentityID string `json:"account_identity_id,omitempty"`
	AccountLabel    string `json:"account_label,omitempty"`
	AccountSessionID string `json:"account_session_id,omitempty"`
	LatestRunID     string `json:"latest_run_id,omitempty"`
	DebugPort       int    `json:"debug_port"`
	ProxyListenPort int    `json:"proxy_listen_port,omitempty"`
	ProfileDir      string `json:"profile_dir,omitempty"`
	RuntimeRoot     string `json:"runtime_root,omitempty"`
	DebugAPIListen  string `json:"debug_api_listen,omitempty"`
	ChromePath      string `json:"chrome_path,omitempty"`
	CreatedAt       string `json:"created_at,omitempty"`
	LastOpenedAt    string `json:"last_opened_at,omitempty"`
	LastSeenAliveAt string `json:"last_seen_alive_at,omitempty"`
	LastClosedAt    string `json:"last_closed_at,omitempty"`
	LastError       string `json:"last_error,omitempty"`
	IsOnline        bool   `json:"is_online"`
	RuntimeMode     string `json:"runtime_mode,omitempty"`
	ChromePID       int    `json:"chrome_pid,omitempty"`
	ProxyServer     string `json:"proxy_server,omitempty"`
	UpstreamProxy   string `json:"upstream_proxy,omitempty"`
	StartedAt       string `json:"started_at,omitempty"`
	StoppedAt       string `json:"stopped_at,omitempty"`
	DiscordUserID   string `json:"discord_user_id,omitempty"`
	Username        string `json:"username,omitempty"`
	GlobalName      string `json:"global_name,omitempty"`
	Avatar          string `json:"avatar,omitempty"`
	Locale          string `json:"locale,omitempty"`
	Email           string `json:"email,omitempty"`
	Phone           string `json:"phone,omitempty"`
	SessionReady    bool   `json:"session_ready"`
	ObservationMode bool   `json:"observation_mode"`
	RunStatus       string `json:"run_status,omitempty"`
	GuildCount      int    `json:"guild_count,omitempty"`
	ChannelCount    int    `json:"channel_count,omitempty"`
	LastActivityAt  string `json:"last_activity_at,omitempty"`
	IsPrimary       bool   `json:"is_primary,omitempty"`
}

type ManagedProfileStore struct {
	path string
}

func NewManagedProfileStore(path string) *ManagedProfileStore {
	return &ManagedProfileStore{path: filepath.Clean(path)}
}

func DefaultManagedProfilesPath(baseDir string) string {
	return filepath.Join(resolveBaseDir(baseDir), "data", "state", "managed-profiles.json")
}

func DefaultManagedRuntimeRoot(baseDir string, deviceID string) string {
	return filepath.Join(resolveBaseDir(baseDir), "data", "runtime", "devices", sanitizeIdentifier(deviceID))
}

func DefaultManagedRuntimeConfigPath(baseDir string, deviceID string) string {
	return filepath.Join(resolveBaseDir(baseDir), "configs", fmt.Sprintf("config.desktop.managed.%s.json", sanitizeIdentifier(deviceID)))
}

func (s *ManagedProfileStore) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *ManagedProfileStore) Load() ([]ManagedProfileRecord, error) {
	if s == nil {
		return nil, fmt.Errorf("managed profile store is nil")
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}

	state := managedProfilesState{}
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parse managed profiles %s: %w", s.path, err)
	}

	state.SchemaVersion = managedProfilesSchemaVersion
	sortManagedProfiles(state.Profiles)
	return state.Profiles, nil
}

func (s *ManagedProfileStore) LoadOrCreate() ([]ManagedProfileRecord, error) {
	profiles, err := s.Load()
	if err == nil {
		return profiles, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	if err := s.Save(nil); err != nil {
		return nil, err
	}
	return []ManagedProfileRecord{}, nil
}

func (s *ManagedProfileStore) Save(profiles []ManagedProfileRecord) error {
	if s == nil {
		return fmt.Errorf("managed profile store is nil")
	}
	state := managedProfilesState{
		SchemaVersion: managedProfilesSchemaVersion,
		Profiles:      append([]ManagedProfileRecord(nil), profiles...),
	}
	sortManagedProfiles(state.Profiles)
	return writePrettyJSONFile(s.path, state)
}

func sortManagedProfiles(profiles []ManagedProfileRecord) {
	sort.SliceStable(profiles, func(i, j int) bool {
		left := managedProfileSortTime(profiles[i].LastOpenedAt)
		right := managedProfileSortTime(profiles[j].LastOpenedAt)
		if !left.Equal(right) {
			return left.After(right)
		}

		left = managedProfileSortTime(profiles[i].CreatedAt)
		right = managedProfileSortTime(profiles[j].CreatedAt)
		if !left.Equal(right) {
			return left.After(right)
		}

		if profiles[i].DebugPort != profiles[j].DebugPort {
			return profiles[i].DebugPort < profiles[j].DebugPort
		}
		return strings.Compare(profiles[i].DeviceID, profiles[j].DeviceID) < 0
	})
}

func managedProfileSortTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	return parsed
}

func findManagedProfileIndex(profiles []ManagedProfileRecord, deviceID string) int {
	for index, profile := range profiles {
		if strings.EqualFold(strings.TrimSpace(profile.DeviceID), strings.TrimSpace(deviceID)) {
			return index
		}
	}
	return -1
}
