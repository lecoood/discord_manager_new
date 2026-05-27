package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	CertificateStoreScopeCurrentUser  = "current_user"
	CertificateStoreScopeLocalMachine = "local_machine"

	CertificateInstallModeStrict     = "strict"
	CertificateInstallModeBestEffort = "best_effort"
)

type Config struct {
	Chrome      ChromeConfig      `json:"chrome"`
	Proxy       ProxyConfig       `json:"proxy"`
	Certificate CertificateConfig `json:"certificate"`
	Discord     DiscordConfig     `json:"discord"`
	Backend     BackendConfig     `json:"backend"`
	UserPool    UserPoolConfig    `json:"user_pool"`
	Runtime     RuntimeConfig     `json:"runtime"`
	Logging     LoggingConfig     `json:"logging"`

	ConfigPath string `json:"-"`
	BaseDir    string `json:"-"`
}

type ChromeConfig struct {
	Path                    string `json:"path"`
	ProfileRoot             string `json:"profile_root"`
	DebugPortBase           int    `json:"debug_port_base"`
	Headless                bool   `json:"headless"`
	TargetURL               string `json:"target_url"`
	ProxyServer             string `json:"proxy_server"`
	UserAgent               string `json:"user_agent"`
	NoDefaultBrowserCheck   *bool  `json:"no_default_browser_check"`
	NoFirstRun              *bool  `json:"no_first_run"`
	StartMaximized          bool   `json:"start_maximized"`
	IgnoreCertificateErrors bool   `json:"ignore_certificate_errors"`
	NoReferrers             bool   `json:"no_referrers"`
	Language                string `json:"language"`
	DisableJava             bool   `json:"disable_java"`
	DisableImages           bool   `json:"disable_images"`
	DisablePlugins          bool   `json:"disable_plugins"`
	Incognito               bool   `json:"incognito"`
	DisableJavascript       bool   `json:"disable_javascript"`
	DisableWebSecurity      bool   `json:"disable_web_security"`
	AutoWindowPosition      *bool  `json:"auto_window_position"`
	WindowPositionX         int    `json:"window_position_x"`
	WindowPositionY         int    `json:"window_position_y"`
	WindowWidth             int    `json:"window_width"`
	WindowHeight            int    `json:"window_height"`
	ShowMode                int    `json:"show_mode"`
	WaitTimeoutMS           int    `json:"wait_timeout_ms"`
	WaitForExit             bool   `json:"wait_for_exit"`
}

type ProxyConfig struct {
	ListenPort        int    `json:"listen_port"`
	UpstreamProxy     string `json:"upstream_proxy"`
	UpstreamTimeoutMS int    `json:"upstream_timeout_ms"`
	BypassRules       string `json:"bypass_rules"`
}

type CertificateConfig struct {
	Enabled            bool   `json:"enabled"`
	Country            string `json:"country"`
	Organization       string `json:"organization"`
	OrganizationalUnit string `json:"organizational_unit"`
	Province           string `json:"province"`
	CommonName         string `json:"common_name"`
	Locality           string `json:"locality"`
	KeyBits            int    `json:"key_bits"`
	ValidDays          int    `json:"valid_days"`
	P12Password        string `json:"p12_password"`
	ExportDir          string `json:"export_dir"`
	StoreScope         string `json:"store_scope"`
	InstallMode        string `json:"install_mode"`
}

type DiscordConfig struct {
	APIBase   string `json:"api_base"`
	Locale    string `json:"locale"`
	Timezone  string `json:"timezone"`
	UserAgent string `json:"user_agent"`
}

type BackendConfig struct {
	Enabled           bool   `json:"enabled"`
	BaseURL           string `json:"base_url"`
	Username          string `json:"username"`
	Password          string `json:"password"`
	DeviceCode        string `json:"device_code"`
	RequestTimeoutSec int    `json:"request_timeout_sec"`
}

type UserPoolConfig struct {
	Enabled           *bool  `json:"enabled"`
	BaseURL           string `json:"base_url"`
	RequestTimeoutSec int    `json:"request_timeout_sec"`
}

type RuntimeConfig struct {
	CallbackQueueSize            int     `json:"callback_queue_size"`
	TaskQueueSize                int     `json:"task_queue_size"`
	ShutdownTimeoutSec           int     `json:"shutdown_timeout_sec"`
	SessionWaitTimeoutSec        int     `json:"session_wait_timeout_sec"`
	CDPConnectTimeoutSec         int     `json:"cdp_connect_timeout_sec"`
	TargetResolutionTimeoutSec   int     `json:"target_resolution_timeout_sec"`
	ChannelProbeTimeoutSec       int     `json:"channel_probe_timeout_sec"`
	ChannelFirstSignalTimeoutSec int     `json:"channel_first_signal_timeout_sec"`
	ChannelStallTimeoutSec       int     `json:"channel_stall_timeout_sec"`
	ChannelSwitchMinDelayMS      int     `json:"channel_switch_min_delay_ms"`
	ChannelSwitchMaxDelayMS      int     `json:"channel_switch_max_delay_ms"`
	GuildChannelAttemptBudgetSec int     `json:"guild_channel_attempt_budget_sec"`
	GatewayReconnectWaitSec      int     `json:"gateway_reconnect_wait_sec"`
	GatewayRecoveryTimeoutSec    int     `json:"gateway_recovery_timeout_sec"`
	GuildRetryLimit              int     `json:"guild_retry_limit"`
	RestRetryLimit               int     `json:"rest_retry_limit"`
	UploadRetryLimit             int     `json:"upload_retry_limit"`
	PortFailoverLimit            int     `json:"port_failover_limit"`
	TargetCacheTTLSec            int     `json:"target_cache_ttl_sec"`
	PagingMinDelayMS             int     `json:"paging_min_delay_ms"`
	PagingMaxDelayMS             int     `json:"paging_max_delay_ms"`
	PagingDelayFactor            float64 `json:"paging_delay_factor"`
	PagingJitterMinMS            int     `json:"paging_jitter_min_ms"`
	PagingJitterMaxMS            int     `json:"paging_jitter_max_ms"`
	PagingInitialMinDelayMS      int     `json:"paging_initial_min_delay_ms"`
	PagingInitialMaxDelayMS      int     `json:"paging_initial_max_delay_ms"`
	PagingRecoveryMinDelayMS     int     `json:"paging_recovery_min_delay_ms"`
	PagingRecoveryMaxDelayMS     int     `json:"paging_recovery_max_delay_ms"`
	DebugAPIEnabled              *bool   `json:"debug_api_enabled"`
	DebugAPIListen               string  `json:"debug_api_listen"`
	DebugAPIToken                string  `json:"debug_api_token"`
	DebugAPIAllowMutation        bool    `json:"debug_api_allow_mutation"`
	OnlyLargestChannelPerGuild   bool    `json:"only_largest_channel_per_guild"`
	RetryFailedChannels          *bool   `json:"retry_failed_channels"`
	MaxChannelRetries            *int    `json:"max_channel_retries"`
	ObservationMode              bool    `json:"observation_mode"`
	UploadAnchorInObservation    bool    `json:"upload_anchor_in_observation_mode"`
	UploadMembersInObservation   bool    `json:"upload_members_in_observation_mode"`
	RuntimeRoot                  string  `json:"runtime_root"`
}

type LoggingConfig struct {
	Directory string `json:"directory"`
	Debug     bool   `json:"debug"`
}

func LoadConfig(path string) (*Config, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path %s: %w", path, err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", absPath, err)
	}

	cfg := &Config{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", absPath, err)
	}

	cfg.ConfigPath = absPath
	cfg.BaseDir = inferBaseDir(absPath)
	cfg.ApplyDefaults()
	cfg.resolvePaths()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) ApplyDefaults() {
	if c.Chrome.ProfileRoot == "" {
		c.Chrome.ProfileRoot = filepath.Join("data", "chrome")
	}
	if c.Chrome.DebugPortBase == 0 {
		c.Chrome.DebugPortBase = 33001
	}
	if c.Chrome.TargetURL == "" {
		c.Chrome.TargetURL = "https://discord.com/app"
	}
	if c.Chrome.NoDefaultBrowserCheck == nil {
		c.Chrome.NoDefaultBrowserCheck = boolPtr(true)
	}
	if c.Chrome.NoFirstRun == nil {
		c.Chrome.NoFirstRun = boolPtr(true)
	}
	if c.Chrome.AutoWindowPosition == nil {
		c.Chrome.AutoWindowPosition = boolPtr(true)
	}
	if c.Chrome.WaitTimeoutMS == 0 {
		c.Chrome.WaitTimeoutMS = 60000
	}
	if c.Chrome.ShowMode == 0 {
		c.Chrome.ShowMode = 2
	}

	if c.Proxy.ListenPort == 0 {
		c.Proxy.ListenPort = 2024
	}
	if c.Proxy.UpstreamTimeoutMS == 0 {
		c.Proxy.UpstreamTimeoutMS = 60000
	}
	if c.Proxy.BypassRules == "" {
		c.Proxy.BypassRules = "127.0.0.1;[::1];localhost"
	}

	if c.Certificate.Country == "" {
		c.Certificate.Country = "CN"
	}
	if c.Certificate.Organization == "" {
		c.Certificate.Organization = "Discord Manager"
	}
	if c.Certificate.OrganizationalUnit == "" {
		c.Certificate.OrganizationalUnit = "Collector"
	}
	if c.Certificate.Province == "" {
		c.Certificate.Province = "Shanghai"
	}
	if c.Certificate.CommonName == "" {
		c.Certificate.CommonName = "Discord Manager Root CA"
	}
	if c.Certificate.Locality == "" {
		c.Certificate.Locality = "Shanghai"
	}
	if c.Certificate.KeyBits == 0 {
		c.Certificate.KeyBits = 2048
	}
	if c.Certificate.ValidDays == 0 {
		c.Certificate.ValidDays = 365
	}
	if c.Certificate.ExportDir == "" {
		c.Certificate.ExportDir = filepath.Join("data", "cert")
	}
	if c.Certificate.P12Password == "" {
		c.Certificate.P12Password = "change-me"
	}
	c.Certificate.StoreScope = normalizeCertificateStoreScope(c.Certificate.StoreScope)
	if c.Certificate.StoreScope == "" {
		c.Certificate.StoreScope = CertificateStoreScopeCurrentUser
	}
	c.Certificate.InstallMode = normalizeCertificateInstallMode(c.Certificate.InstallMode)
	if c.Certificate.InstallMode == "" {
		c.Certificate.InstallMode = CertificateInstallModeStrict
	}

	if c.Discord.APIBase == "" {
		c.Discord.APIBase = "https://discord.com/api/v9"
	}
	if c.Discord.Locale == "" {
		c.Discord.Locale = "zh-CN"
	}
	if c.Discord.Timezone == "" {
		c.Discord.Timezone = "Asia/Shanghai"
	}
	if c.Discord.UserAgent == "" {
		c.Discord.UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"
	}
	if c.Chrome.ProxyServer == "" {
		c.Chrome.ProxyServer = fmt.Sprintf("127.0.0.1:%d", c.Proxy.ListenPort)
	}

	if c.Runtime.CallbackQueueSize == 0 {
		c.Runtime.CallbackQueueSize = 2048
	}
	if c.Runtime.TaskQueueSize == 0 {
		c.Runtime.TaskQueueSize = 256
	}
	if c.Runtime.ShutdownTimeoutSec == 0 {
		c.Runtime.ShutdownTimeoutSec = 15
	}
	if c.Runtime.SessionWaitTimeoutSec == 0 {
		c.Runtime.SessionWaitTimeoutSec = 120
	}
	if c.Runtime.CDPConnectTimeoutSec == 0 {
		c.Runtime.CDPConnectTimeoutSec = 45
	}
	if c.Runtime.TargetResolutionTimeoutSec == 0 {
		c.Runtime.TargetResolutionTimeoutSec = 30
	}
	if c.Runtime.ChannelProbeTimeoutSec == 0 {
		c.Runtime.ChannelProbeTimeoutSec = 5
	}
	if c.Runtime.ChannelFirstSignalTimeoutSec == 0 {
		c.Runtime.ChannelFirstSignalTimeoutSec = 20
	}
	if c.Runtime.ChannelStallTimeoutSec == 0 {
		c.Runtime.ChannelStallTimeoutSec = 15
	}
	if c.Runtime.ChannelSwitchMinDelayMS == 0 {
		c.Runtime.ChannelSwitchMinDelayMS = 2500
	}
	if c.Runtime.ChannelSwitchMaxDelayMS == 0 {
		c.Runtime.ChannelSwitchMaxDelayMS = 4500
	}
	if c.Runtime.GuildChannelAttemptBudgetSec == 0 {
		c.Runtime.GuildChannelAttemptBudgetSec = 600
	}
	if c.Runtime.GatewayReconnectWaitSec == 0 {
		c.Runtime.GatewayReconnectWaitSec = 20
	}
	if c.Runtime.GatewayRecoveryTimeoutSec == 0 {
		c.Runtime.GatewayRecoveryTimeoutSec = 180
	}
	if c.Runtime.GuildRetryLimit == 0 {
		c.Runtime.GuildRetryLimit = 2
	}
	if c.Runtime.RestRetryLimit == 0 {
		c.Runtime.RestRetryLimit = 2
	}
	if c.Runtime.UploadRetryLimit == 0 {
		c.Runtime.UploadRetryLimit = 5
	}
	if c.Runtime.PortFailoverLimit == 0 {
		c.Runtime.PortFailoverLimit = 20
	}
	if c.Runtime.TargetCacheTTLSec == 0 {
		c.Runtime.TargetCacheTTLSec = 1800
	}
	if c.Runtime.PagingMinDelayMS == 0 {
		c.Runtime.PagingMinDelayMS = 1200
	}
	if c.Runtime.PagingMaxDelayMS == 0 {
		c.Runtime.PagingMaxDelayMS = 4000
	}
	if c.Runtime.PagingDelayFactor == 0 {
		c.Runtime.PagingDelayFactor = 0.5
	}
	if c.Runtime.PagingJitterMinMS == 0 {
		c.Runtime.PagingJitterMinMS = 150
	}
	if c.Runtime.PagingJitterMaxMS == 0 {
		c.Runtime.PagingJitterMaxMS = 350
	}
	if c.Runtime.PagingInitialMinDelayMS == 0 {
		c.Runtime.PagingInitialMinDelayMS = 1500
	}
	if c.Runtime.PagingInitialMaxDelayMS == 0 {
		c.Runtime.PagingInitialMaxDelayMS = 2200
	}
	if c.Runtime.PagingRecoveryMinDelayMS == 0 {
		c.Runtime.PagingRecoveryMinDelayMS = 2000
	}
	if c.Runtime.PagingRecoveryMaxDelayMS == 0 {
		c.Runtime.PagingRecoveryMaxDelayMS = 3500
	}
	if c.Runtime.DebugAPIEnabled == nil {
		c.Runtime.DebugAPIEnabled = boolPtr(true)
	}
	if strings.TrimSpace(c.Runtime.DebugAPIListen) == "" {
		c.Runtime.DebugAPIListen = "127.0.0.1:19090"
	}
	if c.Runtime.RetryFailedChannels == nil {
		c.Runtime.RetryFailedChannels = boolPtr(true)
	}
	if c.Runtime.MaxChannelRetries == nil {
		c.Runtime.MaxChannelRetries = intPtr(3)
	}
	if strings.TrimSpace(c.Runtime.RuntimeRoot) == "" {
		c.Runtime.RuntimeRoot = filepath.Join("data", "runtime")
	}

	if c.Backend.RequestTimeoutSec == 0 {
		c.Backend.RequestTimeoutSec = 30
	}
	if strings.TrimSpace(c.UserPool.BaseURL) == "" {
		c.UserPool.BaseURL = "http://119.45.194.30:8080"
	}
	if c.UserPool.RequestTimeoutSec == 0 {
		c.UserPool.RequestTimeoutSec = 10
	}

	if c.Logging.Directory == "" {
		c.Logging.Directory = "logs"
	}
}

func (c *Config) Validate() error {
	if c.Chrome.TargetURL == "" {
		return errors.New("chrome.target_url is required")
	}
	if c.Proxy.ListenPort <= 0 {
		return errors.New("proxy.listen_port must be > 0")
	}
	if c.Chrome.DebugPortBase <= 0 {
		return errors.New("chrome.debug_port_base must be > 0")
	}
	if c.Chrome.WaitTimeoutMS < 1 {
		return errors.New("chrome.wait_timeout_ms must be >= 1")
	}
	if c.Chrome.ShowMode < 1 || c.Chrome.ShowMode > 6 {
		return errors.New("chrome.show_mode must be between 1 and 6")
	}
	if c.Certificate.Enabled && c.Certificate.ExportDir == "" {
		return errors.New("certificate.export_dir is required when certificate.enabled=true")
	}
	if c.Certificate.Enabled && !isValidCertificateStoreScope(c.Certificate.StoreScope) {
		return fmt.Errorf("certificate.store_scope must be one of %q or %q", CertificateStoreScopeCurrentUser, CertificateStoreScopeLocalMachine)
	}
	if c.Certificate.Enabled && !isValidCertificateInstallMode(c.Certificate.InstallMode) {
		return fmt.Errorf("certificate.install_mode must be one of %q or %q", CertificateInstallModeStrict, CertificateInstallModeBestEffort)
	}
	if c.Runtime.SessionWaitTimeoutSec < 1 {
		return errors.New("runtime.session_wait_timeout_sec must be >= 1")
	}
	if c.Runtime.CDPConnectTimeoutSec < 1 {
		return errors.New("runtime.cdp_connect_timeout_sec must be >= 1")
	}
	if c.Runtime.TargetResolutionTimeoutSec < 1 {
		return errors.New("runtime.target_resolution_timeout_sec must be >= 1")
	}
	if c.Runtime.ChannelProbeTimeoutSec < 1 {
		return errors.New("runtime.channel_probe_timeout_sec must be >= 1")
	}
	if c.Runtime.ChannelFirstSignalTimeoutSec < 1 {
		return errors.New("runtime.channel_first_signal_timeout_sec must be >= 1")
	}
	if c.Runtime.ChannelStallTimeoutSec < 1 {
		return errors.New("runtime.channel_stall_timeout_sec must be >= 1")
	}
	if c.Runtime.ChannelSwitchMinDelayMS < 1 {
		return errors.New("runtime.channel_switch_min_delay_ms must be >= 1")
	}
	if c.Runtime.ChannelSwitchMaxDelayMS < c.Runtime.ChannelSwitchMinDelayMS {
		return errors.New("runtime.channel_switch_max_delay_ms must be >= runtime.channel_switch_min_delay_ms")
	}
	if c.Runtime.GuildChannelAttemptBudgetSec < 1 {
		return errors.New("runtime.guild_channel_attempt_budget_sec must be >= 1")
	}
	if c.Runtime.GatewayReconnectWaitSec < 1 {
		return errors.New("runtime.gateway_reconnect_wait_sec must be >= 1")
	}
	if c.Runtime.GatewayRecoveryTimeoutSec < c.Runtime.GatewayReconnectWaitSec {
		return errors.New("runtime.gateway_recovery_timeout_sec must be >= runtime.gateway_reconnect_wait_sec")
	}
	if c.Runtime.GuildRetryLimit < 0 {
		return errors.New("runtime.guild_retry_limit must be >= 0")
	}
	if c.Runtime.RestRetryLimit < 0 {
		return errors.New("runtime.rest_retry_limit must be >= 0")
	}
	if c.Runtime.UploadRetryLimit < 1 {
		return errors.New("runtime.upload_retry_limit must be >= 1")
	}
	if c.Runtime.PortFailoverLimit < 1 {
		return errors.New("runtime.port_failover_limit must be >= 1")
	}
	if c.Runtime.TargetCacheTTLSec < 1 {
		return errors.New("runtime.target_cache_ttl_sec must be >= 1")
	}
	if c.Runtime.PagingMinDelayMS < 1 {
		return errors.New("runtime.paging_min_delay_ms must be >= 1")
	}
	if c.Runtime.PagingMaxDelayMS < c.Runtime.PagingMinDelayMS {
		return errors.New("runtime.paging_max_delay_ms must be >= runtime.paging_min_delay_ms")
	}
	if c.Runtime.PagingDelayFactor <= 0 {
		return errors.New("runtime.paging_delay_factor must be > 0")
	}
	if c.Runtime.PagingJitterMinMS < 0 {
		return errors.New("runtime.paging_jitter_min_ms must be >= 0")
	}
	if c.Runtime.PagingJitterMaxMS < c.Runtime.PagingJitterMinMS {
		return errors.New("runtime.paging_jitter_max_ms must be >= runtime.paging_jitter_min_ms")
	}
	if c.Runtime.PagingInitialMinDelayMS < 1 {
		return errors.New("runtime.paging_initial_min_delay_ms must be >= 1")
	}
	if c.Runtime.PagingInitialMaxDelayMS < c.Runtime.PagingInitialMinDelayMS {
		return errors.New("runtime.paging_initial_max_delay_ms must be >= runtime.paging_initial_min_delay_ms")
	}
	if c.Runtime.PagingRecoveryMinDelayMS < 1 {
		return errors.New("runtime.paging_recovery_min_delay_ms must be >= 1")
	}
	if c.Runtime.PagingRecoveryMaxDelayMS < c.Runtime.PagingRecoveryMinDelayMS {
		return errors.New("runtime.paging_recovery_max_delay_ms must be >= runtime.paging_recovery_min_delay_ms")
	}
	if c.Runtime.DebugAPIEnabledValue() {
		if strings.TrimSpace(c.Runtime.DebugAPIListen) == "" {
			return errors.New("runtime.debug_api_listen is required when runtime.debug_api_enabled=true")
		}
		if _, err := net.ResolveTCPAddr("tcp", c.Runtime.DebugAPIListen); err != nil {
			return fmt.Errorf("runtime.debug_api_listen must be a valid tcp listen address: %w", err)
		}
	}
	if c.Runtime.MaxChannelRetriesValue() < 0 {
		return errors.New("runtime.max_channel_retries must be >= 0")
	}
	if c.Backend.Enabled && c.Backend.BaseURL == "" {
		return errors.New("backend.base_url is required when backend.enabled=true")
	}
	if c.Backend.RequestTimeoutSec < 1 {
		return errors.New("backend.request_timeout_sec must be >= 1")
	}
	if c.UserPool.EnabledValue() && strings.TrimSpace(c.UserPool.BaseURL) == "" {
		return errors.New("user_pool.base_url is required when user_pool.enabled=true")
	}
	if c.UserPool.RequestTimeoutSec < 1 {
		return errors.New("user_pool.request_timeout_sec must be >= 1")
	}
	return nil
}

func (c *Config) SessionWaitTimeout() time.Duration {
	return time.Duration(c.Runtime.SessionWaitTimeoutSec) * time.Second
}

func (c *Config) CDPConnectTimeout() time.Duration {
	return time.Duration(c.Runtime.CDPConnectTimeoutSec) * time.Second
}

func (c *Config) BackendRequestTimeout() time.Duration {
	return time.Duration(c.Backend.RequestTimeoutSec) * time.Second
}

func (c *Config) UserPoolRequestTimeout() time.Duration {
	return time.Duration(c.UserPool.RequestTimeoutSec) * time.Second
}

func (c *Config) TargetResolutionTimeout() time.Duration {
	return time.Duration(c.Runtime.TargetResolutionTimeoutSec) * time.Second
}

func (c *Config) ChannelProbeTimeout() time.Duration {
	return time.Duration(c.Runtime.ChannelProbeTimeoutSec) * time.Second
}

func (c *Config) ChannelFirstSignalTimeout() time.Duration {
	return time.Duration(c.Runtime.ChannelFirstSignalTimeoutSec) * time.Second
}

func (c *Config) ChannelStallTimeout() time.Duration {
	return time.Duration(c.Runtime.ChannelStallTimeoutSec) * time.Second
}

func (c *Config) ChannelSwitchMinDelay() time.Duration {
	return time.Duration(c.Runtime.ChannelSwitchMinDelayMS) * time.Millisecond
}

func (c *Config) ChannelSwitchMaxDelay() time.Duration {
	return time.Duration(c.Runtime.ChannelSwitchMaxDelayMS) * time.Millisecond
}

func (c *Config) GuildChannelAttemptBudget() time.Duration {
	return time.Duration(c.Runtime.GuildChannelAttemptBudgetSec) * time.Second
}

func (c *Config) GatewayReconnectWait() time.Duration {
	return time.Duration(c.Runtime.GatewayReconnectWaitSec) * time.Second
}

func (c *Config) GatewayRecoveryTimeout() time.Duration {
	return time.Duration(c.Runtime.GatewayRecoveryTimeoutSec) * time.Second
}

func (c *Config) TargetCacheTTL() time.Duration {
	return time.Duration(c.Runtime.TargetCacheTTLSec) * time.Second
}

func (c *Config) PagingMinDelay() time.Duration {
	return time.Duration(c.Runtime.PagingMinDelayMS) * time.Millisecond
}

func (c *Config) PagingMaxDelay() time.Duration {
	return time.Duration(c.Runtime.PagingMaxDelayMS) * time.Millisecond
}

func (c *Config) PagingJitterMin() time.Duration {
	return time.Duration(c.Runtime.PagingJitterMinMS) * time.Millisecond
}

func (c *Config) PagingJitterMax() time.Duration {
	return time.Duration(c.Runtime.PagingJitterMaxMS) * time.Millisecond
}

func (c *Config) PagingInitialMinDelay() time.Duration {
	return time.Duration(c.Runtime.PagingInitialMinDelayMS) * time.Millisecond
}

func (c *Config) PagingInitialMaxDelay() time.Duration {
	return time.Duration(c.Runtime.PagingInitialMaxDelayMS) * time.Millisecond
}

func (c *Config) PagingRecoveryMinDelay() time.Duration {
	return time.Duration(c.Runtime.PagingRecoveryMinDelayMS) * time.Millisecond
}

func (c *Config) PagingRecoveryMaxDelay() time.Duration {
	return time.Duration(c.Runtime.PagingRecoveryMaxDelayMS) * time.Millisecond
}

func (c *Config) DebugAPIEnabled() bool {
	return c.Runtime.DebugAPIEnabledValue()
}

func normalizeCertificateStoreScope(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeCertificateInstallMode(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func (c *Config) ResolvePath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	baseDir := c.BaseDir
	if strings.TrimSpace(baseDir) == "" {
		if cwd, err := os.Getwd(); err == nil {
			baseDir = cwd
		}
	}
	if strings.TrimSpace(baseDir) == "" {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(baseDir, path))
}

func (c *Config) RuntimePath(parts ...string) string {
	base := c.Runtime.RuntimeRoot
	if strings.TrimSpace(base) == "" {
		base = filepath.Join("data", "runtime")
	}
	base = c.ResolvePath(base)
	all := append([]string{base}, parts...)
	return filepath.Clean(filepath.Join(all...))
}

func isValidCertificateStoreScope(value string) bool {
	switch value {
	case CertificateStoreScopeCurrentUser, CertificateStoreScopeLocalMachine:
		return true
	default:
		return false
	}
}

func inferBaseDir(configPath string) string {
	configDir := filepath.Dir(configPath)
	if strings.EqualFold(filepath.Base(configDir), "configs") {
		return filepath.Dir(configDir)
	}
	return configDir
}

func (c *Config) resolvePaths() {
	c.Chrome.Path = c.ResolvePath(c.Chrome.Path)
	c.Chrome.ProfileRoot = c.ResolvePath(c.Chrome.ProfileRoot)
	c.Certificate.ExportDir = c.ResolvePath(c.Certificate.ExportDir)
	c.Logging.Directory = c.ResolvePath(c.Logging.Directory)
	c.Runtime.RuntimeRoot = c.ResolvePath(c.Runtime.RuntimeRoot)
}

func boolPtr(value bool) *bool {
	return &value
}

func intPtr(value int) *int {
	return &value
}

func (r RuntimeConfig) DebugAPIEnabledValue() bool {
	if r.DebugAPIEnabled == nil {
		return true
	}
	return *r.DebugAPIEnabled
}

func (r RuntimeConfig) RetryFailedChannelsValue() bool {
	if r.RetryFailedChannels == nil {
		return true
	}
	return *r.RetryFailedChannels
}

func (r RuntimeConfig) MaxChannelRetriesValue() int {
	if r.MaxChannelRetries == nil {
		return 3
	}
	return *r.MaxChannelRetries
}

func (u UserPoolConfig) EnabledValue() bool {
	if u.Enabled == nil {
		return true
	}
	return *u.Enabled
}

func isValidCertificateInstallMode(value string) bool {
	switch value {
	case CertificateInstallModeStrict, CertificateInstallModeBestEffort:
		return true
	default:
		return false
	}
}
