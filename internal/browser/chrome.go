package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type Manager struct {
	cfg           model.ChromeConfig
	proxy         model.ProxyConfig
	failoverLimit int
	logger        *logging.Logger

	mu      sync.RWMutex
	process *os.Process
	info    model.BrowserInstance
}

type Tab struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

type launchConfig struct {
	ShowMode    int
	WaitForExit bool
}

func NewManager(cfg model.ChromeConfig, proxy model.ProxyConfig, failoverLimit int, logger *logging.Logger) *Manager {
	return &Manager{
		cfg:           cfg,
		proxy:         proxy,
		failoverLimit: failoverLimit,
		logger:        logger,
	}
}

func (m *Manager) SetProxyListenPort(port int) {
	if port > 0 {
		m.mu.Lock()
		m.proxy.ListenPort = port
		m.mu.Unlock()
	}
}

func (m *Manager) Start(ctx context.Context) (model.BrowserInstance, error) {
	chromePath, err := m.findChromePath()
	if err != nil {
		return model.BrowserInstance{}, err
	}

	if info, reused, err := m.tryReuseExistingDebugSession(chromePath); err != nil {
		return model.BrowserInstance{}, err
	} else if reused {
		m.mu.Lock()
		m.info = info
		m.process = nil
		m.mu.Unlock()
		m.logger.Info(
			"browser",
			"reusing existing Chrome debug session",
			"path",
			info.Path,
			"pid",
			info.PID,
			"debug_port",
			info.DebugPort,
			"profile_dir",
			info.ProfileDir,
			"proxy_server",
			info.ProxyServer,
			"upstream_proxy",
			info.UpstreamProxy,
			"window_count",
			info.WindowCount,
			"reused",
			info.Reused,
		)
		return info, nil
	}

	debugPort, err := m.allocateDebugPort()
	if err != nil {
		return model.BrowserInstance{}, err
	}
	profileDir, err := m.profileDir(debugPort)
	if err != nil {
		return model.BrowserInstance{}, fmt.Errorf("resolve profile dir: %w", err)
	}

	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return model.BrowserInstance{}, fmt.Errorf("create profile dir: %w", err)
	}

	commandLine := m.buildCommandLine(chromePath, debugPort, profileDir)
	proxyServer := m.proxyServer()
	pid, err := startChromeProcess(commandLine, launchConfig{
		ShowMode:    m.cfg.ShowMode,
		WaitForExit: m.cfg.WaitForExit,
	})
	if err != nil {
		return model.BrowserInstance{}, fmt.Errorf("start chrome: %w", err)
	}

	process, findErr := os.FindProcess(pid)
	if findErr != nil {
		return model.BrowserInstance{}, fmt.Errorf("locate chrome process: %w", findErr)
	}
	m.mu.Lock()
	m.process = process
	m.mu.Unlock()

	waitCtx, cancel := context.WithTimeout(ctx, time.Duration(m.cfg.WaitTimeoutMS)*time.Millisecond)
	defer cancel()
	if err := waitForDebugSession(waitCtx, debugPort); err != nil {
		_ = process.Kill()
		_ = process.Release()
		m.mu.Lock()
		m.process = nil
		m.mu.Unlock()
		return model.BrowserInstance{}, err
	}

	info := model.BrowserInstance{
		Path:               chromePath,
		CommandLine:        commandLine,
		RequestedDebugPort: m.cfg.DebugPortBase,
		DebugPort:          debugPort,
		ProfileDir:         profileDir,
		RequestedProxyPort: m.proxy.ListenPort,
		EffectiveProxyPort: m.proxy.ListenPort,
		ProxyServer:        proxyServer,
		UpstreamProxy:      strings.TrimSpace(m.proxy.UpstreamProxy),
		PID:                pid,
		StartedAt:          time.Now(),
		WindowCount:        1,
		PortFailoverCount:  maxInt(debugPort-m.cfg.DebugPortBase, 0),
		Reused:             false,
	}
	m.mu.Lock()
	m.info = info
	m.mu.Unlock()

	m.logger.Info(
		"browser",
		"Chrome started",
		"path",
		chromePath,
		"pid",
		pid,
		"debug_port",
		debugPort,
		"profile_dir",
		profileDir,
		"proxy_server",
		proxyServer,
		"upstream_proxy",
		info.UpstreamProxy,
		"window_count",
		1,
		"reused",
		false,
	)
	m.logger.Debug("browser", "Chrome command line prepared", "command_line", commandLine)
	return info, nil
}

func (m *Manager) tryReuseExistingDebugSession(chromePath string) (model.BrowserInstance, bool, error) {
	limit := m.failoverLimit
	if limit < 1 {
		limit = 1
	}

	for offset := 0; offset < limit; offset++ {
		debugPort := m.cfg.DebugPortBase + offset
		active, err := debugSessionAvailable(debugPort)
		if err != nil {
			m.logger.Debug("browser", "debug port probe failed", "debug_port", debugPort, "error", err.Error())
			continue
		}
		if !active {
			continue
		}

		profileDir, err := m.profileDir(debugPort)
		if err != nil {
			return model.BrowserInstance{}, false, fmt.Errorf("resolve profile dir: %w", err)
		}

		return model.BrowserInstance{
			Path:               chromePath,
			RequestedDebugPort: m.cfg.DebugPortBase,
			DebugPort:          debugPort,
			ProfileDir:         profileDir,
			RequestedProxyPort: m.proxy.ListenPort,
			EffectiveProxyPort: m.proxy.ListenPort,
			ProxyServer:        m.proxyServer(),
			UpstreamProxy:      strings.TrimSpace(m.proxy.UpstreamProxy),
			PID:                0,
			StartedAt:          time.Now(),
			WindowCount:        1,
			PortFailoverCount:  offset,
			Reused:             true,
		}, true, nil
	}

	return model.BrowserInstance{}, false, nil
}

func (m *Manager) Snapshot() model.BrowserInstance {
	if m == nil {
		return model.BrowserInstance{}
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.info
}

func (m *Manager) DebugSessionAlive() bool {
	info := m.Snapshot()
	if info.DebugPort <= 0 || info.WindowCount == 0 {
		return false
	}

	active, err := debugSessionAvailable(info.DebugPort)
	return err == nil && active
}

func (m *Manager) MarkStopped() model.BrowserInstance {
	info, _ := m.markStopped(false)
	return info
}

func (m *Manager) Stop() model.BrowserInstance {
	info, _ := m.markStopped(true)
	return info
}

func (m *Manager) markStopped(kill bool) (model.BrowserInstance, bool) {
	if m == nil {
		return model.BrowserInstance{}, false
	}

	m.mu.Lock()
	if m.info.WindowCount == 0 {
		info := m.info
		m.mu.Unlock()
		return info, false
	}

	info := m.info
	process := m.process
	m.process = nil
	if info.StoppedAt == nil || info.StoppedAt.IsZero() {
		stoppedAt := time.Now()
		info.StoppedAt = &stoppedAt
	}
	info.WindowCount = 0
	m.info = info
	m.mu.Unlock()

	if kill && !info.Reused && process != nil {
		_ = process.Kill()
	}
	if process != nil {
		_ = process.Release()
	}

	m.logger.Info(
		"browser",
		"Chrome stopped",
		"pid", info.PID,
		"debug_port", info.DebugPort,
		"profile_dir", info.ProfileDir,
		"proxy_server", info.ProxyServer,
		"upstream_proxy", info.UpstreamProxy,
		"window_count", info.WindowCount,
		"reused", info.Reused,
	)
	return info, true
}

func (m *Manager) findChromePath() (string, error) {
	if strings.TrimSpace(m.cfg.Path) != "" {
		if _, err := os.Stat(m.cfg.Path); err == nil {
			return m.cfg.Path, nil
		}
	}

	candidates := []string{
		filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("chrome.exe not found; set chrome.path in config")
}

func (m *Manager) profileDir(debugPort int) (string, error) {
	profileDir := filepath.Join(m.cfg.ProfileRoot, strconv.Itoa(debugPort))
	absProfileDir, err := filepath.Abs(profileDir)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absProfileDir), nil
}

func (m *Manager) buildCommandLine(chromePath string, debugPort int, profileDir string) string {
	var builder strings.Builder
	builder.WriteString(syscall.EscapeArg(chromePath))
	builder.WriteString(" --remote-debugging-port=")
	builder.WriteString(strconv.Itoa(debugPort))
	builder.WriteString(" --user-data-dir=\"")
	builder.WriteString(profileDir)
	builder.WriteString("\"")

	proxyServer := m.proxyServer()
	if proxyServer != "" {
		builder.WriteString(" --proxy-server=")
		builder.WriteString(proxyServer)
	}

	if userAgent := strings.TrimSpace(m.cfg.UserAgent); userAgent != "" {
		builder.WriteString(" --user-agent=\"")
		builder.WriteString(userAgent)
		builder.WriteString("\"")
	}
	if chromeBool(m.cfg.NoDefaultBrowserCheck, true) {
		builder.WriteString(" --no-default-browser-check")
	}
	if chromeBool(m.cfg.NoFirstRun, true) {
		builder.WriteString(" --no-first-run")
	}
	if m.cfg.StartMaximized {
		builder.WriteString(" --start-maximized")
	}
	if m.cfg.IgnoreCertificateErrors {
		builder.WriteString(" --ignore-certificate-errors")
	}
	if m.cfg.NoReferrers {
		builder.WriteString(" --no-referrers")
	}
	if language := strings.TrimSpace(m.cfg.Language); language != "" {
		builder.WriteString(" --lang=\"")
		builder.WriteString(language)
		builder.WriteString("\"")
	}
	if m.cfg.DisableJava {
		builder.WriteString(" --disable-java")
	}
	if m.cfg.DisableImages {
		builder.WriteString(" --disable-images --blink-settings=imagesEnabled=false")
	}
	if m.cfg.DisablePlugins {
		builder.WriteString(" --disable-plugins")
	}
	if m.cfg.Incognito {
		builder.WriteString(" --incognito")
	}
	if m.cfg.DisableJavascript {
		builder.WriteString(" --disable-javascript")
	}
	if m.cfg.DisableWebSecurity {
		builder.WriteString(" --disable-web-security")
	}

	if posX, posY, ok := m.windowPosition(debugPort); ok {
		builder.WriteString(" --window-position=")
		builder.WriteString(strconv.Itoa(posX))
		builder.WriteString(",")
		builder.WriteString(strconv.Itoa(posY))
	}
	if m.cfg.WindowWidth > 0 && m.cfg.WindowHeight > 0 {
		builder.WriteString(" --window-size=\"")
		builder.WriteString(strconv.Itoa(m.cfg.WindowWidth))
		builder.WriteString(",")
		builder.WriteString(strconv.Itoa(m.cfg.WindowHeight))
		builder.WriteString("\"")
	}

	targetURL := strings.TrimSpace(m.cfg.TargetURL)
	if targetURL != "" {
		builder.WriteString(" ")
		builder.WriteString(targetURL)
	}
	return builder.String()
}

func (m *Manager) proxyServer() string {
	proxyServer := strings.TrimSpace(m.cfg.ProxyServer)
	if proxyServer == "" {
		proxyServer = fmt.Sprintf("127.0.0.1:%d", m.proxy.ListenPort)
	}
	return proxyServer
}

func (m *Manager) windowPosition(debugPort int) (int, int, bool) {
	if chromeBool(m.cfg.AutoWindowPosition, true) {
		slot := debugPort - m.cfg.DebugPortBase
		if slot < 0 {
			slot = 0
		}
		position := (slot * 10) + 1
		return position, position, true
	}

	posX := normalizeWindowCoordinate(m.cfg.WindowPositionX)
	posY := normalizeWindowCoordinate(m.cfg.WindowPositionY)
	if posX == 0 && posY == 0 {
		return 0, 0, false
	}
	return posX, posY, true
}

func chromeBool(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func normalizeWindowCoordinate(value int) int {
	if value == 99999 {
		return 0
	}
	return value
}

func (m *Manager) allocateDebugPort() (int, error) {
	limit := m.failoverLimit
	if limit < 1 {
		limit = 1
	}
	for offset := 0; offset < limit; offset++ {
		port := m.cfg.DebugPortBase + offset
		active, err := debugSessionAvailable(port)
		if err != nil {
			m.logger.Debug("browser", "debug port probe failed", "debug_port", port, "error", err.Error())
		}
		if active {
			m.logger.Debug("browser", "debug port already hosts an active session; scanning next port", "debug_port", port)
			continue
		}
		if !tcpPortAvailable(port) {
			m.logger.Debug("browser", "debug port is occupied by another listener; scanning next port", "debug_port", port)
			continue
		}
		return port, nil
	}
	return 0, fmt.Errorf("no available Chrome debug port found starting from %d", m.cfg.DebugPortBase)
}

func maxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}

func tcpPortAvailable(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func waitForDebugSession(ctx context.Context, debugPort int) error {
	for {
		active, err := debugSessionAvailable(debugPort)
		if active {
			return nil
		}
		if err != nil {
			select {
			case <-ctx.Done():
				return fmt.Errorf("debug port %d did not become ready: %w", debugPort, ctx.Err())
			case <-time.After(300 * time.Millisecond):
				continue
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("debug port %d did not become ready: %w", debugPort, ctx.Err())
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func debugSessionAvailable(debugPort int) (bool, error) {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", debugPort))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return false, fmt.Errorf("debug endpoint returned %s", resp.Status)
	}

	var tabs []Tab
	if err := json.NewDecoder(resp.Body).Decode(&tabs); err != nil {
		return false, err
	}
	return len(tabs) > 0, nil
}
