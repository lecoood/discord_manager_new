package session

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

var channelRegexp = regexp.MustCompile(`/channels/(@me|\d+)/(\d+)`)
var discordAPIRegexp = regexp.MustCompile(`discord\.com/api/v[0-9]+`)

type Manager struct {
	logger *logging.Logger

	mu          sync.RWMutex
	state       model.SessionContext
	diagnostics model.SessionDiagnostics
	readyCh     chan struct{}
	once        sync.Once
}

func NewManager(cfg model.DiscordConfig, logger *logging.Logger) *Manager {
	manager := &Manager{
		logger: logger,
		state: model.SessionContext{
			UserAgent:    cfg.UserAgent,
			Locale:       cfg.Locale,
			Timezone:     cfg.Timezone,
			Cookies:      map[string]string{},
			LocalStorage: map[string]string{},
		},
		readyCh: make(chan struct{}),
	}
	manager.refreshDiagnosticsLocked(time.Now())
	return manager
}

func (m *Manager) UpdateFromHTTPEvent(event model.ProxyHTTPEvent) {
	if event.Type != 1 {
		return
	}
	if event.URL == "" || !containsDiscordAPI(event.URL) {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	eventTime := event.Time
	if eventTime.IsZero() {
		eventTime = time.Now()
	}
	m.diagnostics.LastHTTPEventAt = &eventTime
	m.diagnostics.LastHTTPURL = event.URL
	m.diagnostics.LastHTTPMethod = event.Method
	m.diagnostics.LastSource = "proxy_http"

	headers := http.Header(event.RequestHead)
	updated := false

	if auth := firstHeader(headers, "Authorization"); auth != "" && auth != m.state.Authorization {
		m.state.Authorization = auth
		updated = true
	}
	if xsp := firstHeader(headers, "X-Super-Properties"); xsp != "" && xsp != m.state.XSuperProperties {
		m.state.XSuperProperties = xsp
		updated = true
	}
	if ref := firstHeader(headers, "Referer"); ref != "" {
		if ref != m.state.Referer {
			m.state.Referer = ref
			updated = true
		}
		guildID, channelID := parseChannelContext(ref)
		if guildID != "" && channelID != "" {
			m.diagnostics.ParsedContextSource = "proxy_http_referer"
		}
		if applyParsedContextLocked(&m.state, guildID, channelID) {
			updated = true
		}
	}

	if updated {
		m.state.Source = "proxy_http"
		m.state.UpdatedAt = eventTime
		m.logger.Info("session", "session context updated from HTTP callback",
			"has_auth", m.state.Authorization != "",
			"has_xsp", m.state.XSuperProperties != "",
			"guild_id", m.state.GuildID,
			"channel_id", m.state.ChannelID)
	}

	m.refreshDiagnosticsLocked(eventTime)
	m.markReadyIfNeededLocked()
}

func (m *Manager) UpdateFromCDP(cookies map[string]string, localStorage map[string]string, currentURL string, currentPathname string, currentReferrer string, authorization string, xSuperProperties string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	m.diagnostics.LastCDPUpdateAt = &now
	m.diagnostics.LastCDPURL = currentURL
	m.diagnostics.LastSource = "cdp"
	updated := false

	if len(cookies) > 0 {
		if m.state.Cookies == nil {
			m.state.Cookies = map[string]string{}
		}
		for k, v := range cookies {
			m.state.Cookies[k] = v
		}
	}
	if len(localStorage) > 0 {
		if m.state.LocalStorage == nil {
			m.state.LocalStorage = map[string]string{}
		}
		for k, v := range localStorage {
			m.state.LocalStorage[k] = v
		}
	}
	if auth := strings.TrimSpace(authorization); auth != "" && auth != m.state.Authorization {
		m.state.Authorization = auth
		updated = true
	}
	if xsp := strings.TrimSpace(xSuperProperties); xsp != "" && xsp != m.state.XSuperProperties {
		m.state.XSuperProperties = xsp
		updated = true
	}
	if currentURL != "" {
		if currentURL != m.state.CurrentPageURL {
			m.state.CurrentPageURL = currentURL
			updated = true
		}
	}
	if currentPathname != "" {
		if currentPathname != m.state.CurrentPathname {
			m.state.CurrentPathname = currentPathname
			updated = true
		}
	}
	if currentReferrer != "" {
		if currentReferrer != m.state.Referer {
			m.state.Referer = currentReferrer
			updated = true
		}
	}

	guildID, channelID, source := parseCDPContext(currentURL, currentPathname, currentReferrer)
	if source != "" {
		m.diagnostics.ParsedContextSource = source
	}
	if applyParsedContextLocked(&m.state, guildID, channelID) {
		m.diagnostics.ParsedContextSource = source
		updated = true
	}

	if updated {
		m.logger.Info("session", "session context updated from CDP",
			"has_auth", m.state.Authorization != "",
			"has_xsp", m.state.XSuperProperties != "",
			"guild_id", m.state.GuildID,
			"channel_id", m.state.ChannelID,
			"current_page_url", m.state.CurrentPageURL)
	}

	m.state.Source = "cdp"
	m.state.UpdatedAt = now
	m.refreshDiagnosticsLocked(now)
	m.markReadyIfNeededLocked()
}

func (m *Manager) Snapshot() model.SessionContext {
	m.mu.RLock()
	defer m.mu.RUnlock()

	snap := m.state
	snap.Cookies = cloneMap(m.state.Cookies)
	snap.LocalStorage = cloneMap(m.state.LocalStorage)
	return snap
}

func (m *Manager) Diagnostics() model.SessionDiagnostics {
	m.mu.RLock()
	defer m.mu.RUnlock()

	diag := m.diagnostics
	if len(m.diagnostics.Blockers) > 0 {
		diag.Blockers = append([]string(nil), m.diagnostics.Blockers...)
	}
	return diag
}

func (m *Manager) WaitReady(timeout time.Duration) bool {
	select {
	case <-m.readyCh:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (m *Manager) markReadyIfNeededLocked() {
	if m.state.Authorization == "" || m.state.XSuperProperties == "" {
		return
	}
	m.once.Do(func() {
		close(m.readyCh)
		m.logger.Info("session", "session context ready", "guild_id", m.state.GuildID, "channel_id", m.state.ChannelID)
	})
}

func (m *Manager) refreshDiagnosticsLocked(now time.Time) {
	blockers := make([]string, 0, 5)
	if m.state.Authorization == "" {
		blockers = append(blockers, "missing_authorization")
	}
	if m.state.XSuperProperties == "" {
		blockers = append(blockers, "missing_x_super_properties")
	}
	if m.state.Referer == "" {
		blockers = append(blockers, "missing_referer")
	}
	if m.state.GuildID == "" {
		blockers = append(blockers, "missing_guild_id")
	}
	if m.state.ChannelID == "" {
		blockers = append(blockers, "missing_channel_id")
	}

	m.diagnostics.UpdatedAt = now
	m.diagnostics.Ready = m.state.Authorization != "" && m.state.XSuperProperties != ""
	m.diagnostics.HasContext = m.state.GuildID != "" && m.state.ChannelID != ""
	m.diagnostics.Blockers = blockers
	m.diagnostics.Referer = m.state.Referer
	m.diagnostics.CurrentPageURL = m.state.CurrentPageURL
	m.diagnostics.CurrentPathname = m.state.CurrentPathname
	m.diagnostics.ParsedGuildID = m.state.GuildID
	m.diagnostics.ParsedChannelID = m.state.ChannelID
	m.diagnostics.HasAuthorization = m.state.Authorization != ""
	m.diagnostics.HasXSuperProperties = m.state.XSuperProperties != ""
	m.diagnostics.CookiesCount = len(m.state.Cookies)
	m.diagnostics.LocalStorageCount = len(m.state.LocalStorage)
	if m.diagnostics.LastSource == "" {
		m.diagnostics.LastSource = m.state.Source
	}
}

func containsDiscordAPI(rawURL string) bool {
	return discordAPIRegexp.MatchString(rawURL)
}

func parseChannelContext(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}

	if guildID, channelID := parseChannelPath(raw); guildID != "" && channelID != "" {
		return guildID, channelID
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	if guildID, channelID := parseChannelPath(parsed.Path); guildID != "" && channelID != "" {
		return guildID, channelID
	}
	if guildID, channelID := parseChannelPath(parsed.Fragment); guildID != "" && channelID != "" {
		return guildID, channelID
	}
	return "", ""
}

func parseChannelPath(path string) (string, string) {
	matches := channelRegexp.FindStringSubmatch(path)
	if len(matches) != 3 {
		return "", ""
	}
	return matches[1], matches[2]
}

func parseCDPContext(currentURL string, currentPathname string, currentReferrer string) (string, string, string) {
	candidates := []struct {
		value  string
		source string
	}{
		{value: currentURL, source: "cdp_current_url"},
		{value: currentPathname, source: "cdp_current_pathname"},
		{value: currentReferrer, source: "cdp_referrer"},
	}
	for _, candidate := range candidates {
		guildID, channelID := parseChannelContext(candidate.value)
		if guildID != "" && channelID != "" {
			return guildID, channelID, candidate.source
		}
	}
	return "", "", ""
}

func applyParsedContextLocked(state *model.SessionContext, guildID string, channelID string) bool {
	updated := false
	if guildID != "" && guildID != state.GuildID {
		state.GuildID = guildID
		updated = true
	}
	if channelID != "" && channelID != state.ChannelID {
		state.ChannelID = channelID
		updated = true
	}
	return updated
}

func firstHeader(h http.Header, key string) string {
	if h == nil {
		return ""
	}
	if value := h.Get(key); value != "" {
		return value
	}
	return h.Get(http.CanonicalHeaderKey(key))
}

func cloneMap(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
