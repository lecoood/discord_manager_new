package model

import (
	"path/filepath"
	"testing"
)

func TestApplyDefaultsSetsCertificateInstallDefaults(t *testing.T) {
	cfg := &Config{}
	cfg.ApplyDefaults()

	if cfg.Chrome.DebugPortBase != 33001 {
		t.Fatalf("expected default debug port base 33001, got %d", cfg.Chrome.DebugPortBase)
	}
	if cfg.Certificate.StoreScope != CertificateStoreScopeCurrentUser {
		t.Fatalf("expected default store scope %q, got %q", CertificateStoreScopeCurrentUser, cfg.Certificate.StoreScope)
	}
	if cfg.Certificate.InstallMode != CertificateInstallModeStrict {
		t.Fatalf("expected default install mode %q, got %q", CertificateInstallModeStrict, cfg.Certificate.InstallMode)
	}
	if cfg.Chrome.NoDefaultBrowserCheck == nil || !*cfg.Chrome.NoDefaultBrowserCheck {
		t.Fatal("expected no_default_browser_check default to true")
	}
	if cfg.Chrome.NoFirstRun == nil || !*cfg.Chrome.NoFirstRun {
		t.Fatal("expected no_first_run default to true")
	}
	if cfg.Chrome.AutoWindowPosition == nil || !*cfg.Chrome.AutoWindowPosition {
		t.Fatal("expected auto_window_position default to true")
	}
	if cfg.Chrome.Language != "" {
		t.Fatalf("expected chrome language to default empty, got %q", cfg.Chrome.Language)
	}
	if cfg.Chrome.ShowMode != 2 {
		t.Fatalf("expected default show mode 2, got %d", cfg.Chrome.ShowMode)
	}
	if cfg.Chrome.WaitTimeoutMS != 60000 {
		t.Fatalf("expected default wait timeout 60000, got %d", cfg.Chrome.WaitTimeoutMS)
	}
	if cfg.Proxy.ListenPort != 2024 {
		t.Fatalf("expected default proxy listen port 2024, got %d", cfg.Proxy.ListenPort)
	}
	if cfg.Chrome.ProxyServer != "127.0.0.1:2024" {
		t.Fatalf("expected default chrome proxy server 127.0.0.1:2024, got %q", cfg.Chrome.ProxyServer)
	}
	if cfg.Runtime.TargetResolutionTimeoutSec != 30 {
		t.Fatalf("expected default target resolution timeout 30, got %d", cfg.Runtime.TargetResolutionTimeoutSec)
	}
	if cfg.Runtime.ChannelProbeTimeoutSec != 5 {
		t.Fatalf("expected default channel probe timeout 5, got %d", cfg.Runtime.ChannelProbeTimeoutSec)
	}
	if cfg.Runtime.ChannelFirstSignalTimeoutSec != 20 {
		t.Fatalf("expected default channel first signal timeout 20, got %d", cfg.Runtime.ChannelFirstSignalTimeoutSec)
	}
	if cfg.Runtime.ChannelStallTimeoutSec != 15 {
		t.Fatalf("expected default channel stall timeout 15, got %d", cfg.Runtime.ChannelStallTimeoutSec)
	}
	if cfg.Runtime.ChannelSwitchMinDelayMS != 2500 || cfg.Runtime.ChannelSwitchMaxDelayMS != 4500 {
		t.Fatalf("unexpected channel switch delay defaults: %+v", cfg.Runtime)
	}
	if cfg.Runtime.GuildChannelAttemptBudgetSec != 600 {
		t.Fatalf("expected default guild channel attempt budget 600, got %d", cfg.Runtime.GuildChannelAttemptBudgetSec)
	}
	if cfg.Runtime.GatewayReconnectWaitSec != 20 {
		t.Fatalf("expected default gateway reconnect wait 20, got %d", cfg.Runtime.GatewayReconnectWaitSec)
	}
	if cfg.Runtime.GatewayRecoveryTimeoutSec != 180 {
		t.Fatalf("expected default gateway recovery timeout 180, got %d", cfg.Runtime.GatewayRecoveryTimeoutSec)
	}
	if cfg.Runtime.GuildRetryLimit != 2 {
		t.Fatalf("expected default guild retry limit 2, got %d", cfg.Runtime.GuildRetryLimit)
	}
	if cfg.Runtime.RestRetryLimit != 2 {
		t.Fatalf("expected default REST retry limit 2, got %d", cfg.Runtime.RestRetryLimit)
	}
	if cfg.Runtime.UploadRetryLimit != 5 {
		t.Fatalf("expected default upload retry limit 5, got %d", cfg.Runtime.UploadRetryLimit)
	}
	if cfg.Runtime.PortFailoverLimit != 20 {
		t.Fatalf("expected default port failover limit 20, got %d", cfg.Runtime.PortFailoverLimit)
	}
	if cfg.Runtime.TargetCacheTTLSec != 1800 {
		t.Fatalf("expected default target cache TTL 1800, got %d", cfg.Runtime.TargetCacheTTLSec)
	}
	if cfg.Runtime.PagingMinDelayMS != 1200 {
		t.Fatalf("expected default paging min delay 1200, got %d", cfg.Runtime.PagingMinDelayMS)
	}
	if cfg.Runtime.PagingMaxDelayMS != 4000 {
		t.Fatalf("expected default paging max delay 4000, got %d", cfg.Runtime.PagingMaxDelayMS)
	}
	if cfg.Runtime.PagingDelayFactor != 0.5 {
		t.Fatalf("expected default paging delay factor 0.5, got %v", cfg.Runtime.PagingDelayFactor)
	}
	if cfg.Runtime.PagingInitialMinDelayMS != 1500 || cfg.Runtime.PagingInitialMaxDelayMS != 2200 {
		t.Fatalf("unexpected initial paging delay defaults: %+v", cfg.Runtime)
	}
	if cfg.Runtime.PagingRecoveryMinDelayMS != 2000 || cfg.Runtime.PagingRecoveryMaxDelayMS != 3500 {
		t.Fatalf("unexpected recovery paging delay defaults: %+v", cfg.Runtime)
	}
	if !cfg.Runtime.DebugAPIEnabledValue() {
		t.Fatal("expected debug API to default enabled")
	}
	if cfg.Runtime.DebugAPIListen != "127.0.0.1:19090" {
		t.Fatalf("expected default debug API listen address 127.0.0.1:19090, got %q", cfg.Runtime.DebugAPIListen)
	}
	if cfg.Runtime.DebugAPIAllowMutation {
		t.Fatal("expected debug API mutation to default disabled")
	}
	if !cfg.Runtime.RetryFailedChannelsValue() {
		t.Fatal("expected failed-channel retry to default enabled")
	}
	if cfg.Runtime.MaxChannelRetriesValue() != 3 {
		t.Fatalf("expected default max channel retries 3, got %d", cfg.Runtime.MaxChannelRetriesValue())
	}
	if !cfg.UserPool.EnabledValue() {
		t.Fatal("expected user pool import to default enabled")
	}
	if cfg.UserPool.BaseURL != "http://119.45.194.30:8080" {
		t.Fatalf("expected default user pool base URL http://119.45.194.30:8080, got %q", cfg.UserPool.BaseURL)
	}
	if cfg.UserPool.RequestTimeoutSec != 10 {
		t.Fatalf("expected default user pool timeout 10, got %d", cfg.UserPool.RequestTimeoutSec)
	}
}

func TestValidateRejectsInvalidCertificateInstallSettings(t *testing.T) {
	cfg := &Config{}
	cfg.ApplyDefaults()
	cfg.Certificate.Enabled = true
	cfg.Certificate.StoreScope = "bad_scope"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid store scope to fail validation")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Certificate.Enabled = true
	cfg.Certificate.InstallMode = "bad_mode"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid install mode to fail validation")
	}
}

func TestInferBaseDirUsesParentOfConfigsDirectory(t *testing.T) {
	configPath := filepath.Join("D:\\", "project", "discord_manager", "configs", "config.json")
	got := inferBaseDir(configPath)
	want := filepath.Join("D:\\", "project", "discord_manager")
	if got != want {
		t.Fatalf("expected base dir %q, got %q", want, got)
	}
}

func TestValidateRejectsInvalidPagingDelaySettings(t *testing.T) {
	cfg := &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.PagingMaxDelayMS = cfg.Runtime.PagingMinDelayMS - 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected paging max delay validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.PagingDelayFactor = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected paging delay factor validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.PagingRecoveryMaxDelayMS = cfg.Runtime.PagingRecoveryMinDelayMS - 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected paging recovery delay validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.GatewayRecoveryTimeoutSec = cfg.Runtime.GatewayReconnectWaitSec - 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected gateway recovery timeout validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.ChannelSwitchMaxDelayMS = cfg.Runtime.ChannelSwitchMinDelayMS - 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected channel switch delay validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.ChannelFirstSignalTimeoutSec = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected channel first signal timeout validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.GuildChannelAttemptBudgetSec = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected guild channel attempt budget validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.PortFailoverLimit = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected port failover limit validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.UploadRetryLimit = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected upload retry limit validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.DebugAPIListen = "bad-listen"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid debug API listen address validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.Runtime.MaxChannelRetries = intPtr(-1)
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected max channel retries validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.UserPool.RequestTimeoutSec = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected user pool timeout validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.UserPool.Enabled = boolPtr(true)
	cfg.UserPool.BaseURL = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected enabled user pool without base URL validation to fail")
	}

	cfg = &Config{}
	cfg.ApplyDefaults()
	cfg.UserPool.Enabled = boolPtr(false)
	cfg.UserPool.BaseURL = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected disabled user pool without base URL to pass validation, got %v", err)
	}
}
