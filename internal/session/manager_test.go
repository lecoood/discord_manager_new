package session

import (
	"net/http"
	"os"
	"testing"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

func TestDiagnosticsTrackMissingHeadersAndContext(t *testing.T) {
	logger := newTestLogger(t)
	manager := NewManager(model.DiscordConfig{
		UserAgent: "ua",
		Locale:    "zh-CN",
		Timezone:  "Asia/Shanghai",
	}, logger)

	manager.UpdateFromHTTPEvent(model.ProxyHTTPEvent{
		Time:   time.Now(),
		Type:   1,
		URL:    "https://discord.com/api/v9/users/@me",
		Method: http.MethodGet,
		RequestHead: http.Header{
			"Referer": []string{"https://discord.com/channels/111/222"},
		},
	})

	diag := manager.Diagnostics()
	if diag.Ready {
		t.Fatal("expected diagnostics to report not ready before auth/xsp are captured")
	}
	if !diag.HasContext {
		t.Fatal("expected diagnostics to report context from referer")
	}
	if diag.ParsedGuildID != "111" || diag.ParsedChannelID != "222" {
		t.Fatalf("unexpected parsed context: guild=%q channel=%q", diag.ParsedGuildID, diag.ParsedChannelID)
	}
	assertContains(t, diag.Blockers, "missing_authorization")
	assertContains(t, diag.Blockers, "missing_x_super_properties")
	assertNotContains(t, diag.Blockers, "missing_referer")
	assertNotContains(t, diag.Blockers, "missing_guild_id")
	assertNotContains(t, diag.Blockers, "missing_channel_id")
}

func TestDiagnosticsBecomeReadyAfterRequiredHeadersArrive(t *testing.T) {
	logger := newTestLogger(t)
	manager := NewManager(model.DiscordConfig{
		UserAgent: "ua",
		Locale:    "zh-CN",
		Timezone:  "Asia/Shanghai",
	}, logger)

	manager.UpdateFromHTTPEvent(model.ProxyHTTPEvent{
		Time:   time.Now(),
		Type:   1,
		URL:    "https://discord.com/api/v9/users/@me",
		Method: http.MethodGet,
		RequestHead: http.Header{
			"Authorization":      []string{"token"},
			"X-Super-Properties": []string{"xsp"},
			"Referer":            []string{"https://discord.com/channels/111/222"},
		},
	})

	if !manager.WaitReady(100 * time.Millisecond) {
		t.Fatal("expected session manager to become ready")
	}

	diag := manager.Diagnostics()
	if !diag.Ready {
		t.Fatal("expected diagnostics to report ready")
	}
	if len(diag.Blockers) != 0 {
		t.Fatalf("expected no blockers when ready, got %v", diag.Blockers)
	}
	if !diag.HasAuthorization || !diag.HasXSuperProperties {
		t.Fatal("expected diagnostics to report required headers present")
	}
}

func TestDiagnosticsCaptureCDPFallbackDetails(t *testing.T) {
	logger := newTestLogger(t)
	manager := NewManager(model.DiscordConfig{
		UserAgent: "ua",
		Locale:    "zh-CN",
		Timezone:  "Asia/Shanghai",
	}, logger)

	manager.UpdateFromCDP(
		map[string]string{"a": "1", "b": "2"},
		map[string]string{"token": "abc"},
		"https://discord.com/channels/333/444",
		"/channels/333/444",
		"",
		"",
		"",
	)

	diag := manager.Diagnostics()
	if diag.LastSource != "cdp" {
		t.Fatalf("expected last source cdp, got %q", diag.LastSource)
	}
	if diag.CookiesCount != 2 || diag.LocalStorageCount != 1 {
		t.Fatalf("unexpected cdp counts: cookies=%d local_storage=%d", diag.CookiesCount, diag.LocalStorageCount)
	}
	if diag.ParsedGuildID != "333" || diag.ParsedChannelID != "444" {
		t.Fatalf("unexpected cdp context: guild=%q channel=%q", diag.ParsedGuildID, diag.ParsedChannelID)
	}
	if diag.CurrentPageURL != "https://discord.com/channels/333/444" || diag.CurrentPathname != "/channels/333/444" {
		t.Fatalf("unexpected page context: url=%q pathname=%q", diag.CurrentPageURL, diag.CurrentPathname)
	}
	if diag.ParsedContextSource != "cdp_current_url" {
		t.Fatalf("unexpected parsed context source: %q", diag.ParsedContextSource)
	}
}

func TestDiagnosticsCaptureDMContextFromPathname(t *testing.T) {
	logger := newTestLogger(t)
	manager := NewManager(model.DiscordConfig{
		UserAgent: "ua",
		Locale:    "zh-CN",
		Timezone:  "Asia/Shanghai",
	}, logger)

	manager.UpdateFromCDP(
		map[string]string{"a": "1"},
		map[string]string{},
		"https://discord.com/app",
		"/channels/@me/456",
		"",
		"",
		"",
	)

	diag := manager.Diagnostics()
	if !diag.HasContext {
		t.Fatal("expected DM pathname to count as valid context")
	}
	if diag.ParsedGuildID != "@me" || diag.ParsedChannelID != "456" {
		t.Fatalf("unexpected DM context: guild=%q channel=%q", diag.ParsedGuildID, diag.ParsedChannelID)
	}
	if diag.ParsedContextSource != "cdp_current_pathname" {
		t.Fatalf("unexpected parsed context source: %q", diag.ParsedContextSource)
	}
}

func TestDiagnosticsBecomeReadyAfterCDPCredentialsArrive(t *testing.T) {
	logger := newTestLogger(t)
	manager := NewManager(model.DiscordConfig{
		UserAgent: "ua",
		Locale:    "zh-CN",
		Timezone:  "Asia/Shanghai",
	}, logger)

	manager.UpdateFromCDP(
		map[string]string{"a": "1"},
		map[string]string{},
		"https://discord.com/channels/@me",
		"/channels/@me",
		"",
		"token-from-cdp",
		"xsp-from-cdp",
	)

	if !manager.WaitReady(100 * time.Millisecond) {
		t.Fatal("expected session manager to become ready from CDP credentials")
	}

	diag := manager.Diagnostics()
	if !diag.Ready {
		t.Fatal("expected diagnostics to report ready after CDP credentials")
	}
	if !diag.HasAuthorization || !diag.HasXSuperProperties {
		t.Fatal("expected diagnostics to report CDP credentials")
	}
	assertContains(t, diag.Blockers, "missing_referer")
	assertContains(t, diag.Blockers, "missing_guild_id")
	assertContains(t, diag.Blockers, "missing_channel_id")
}

func newTestLogger(t *testing.T) *logging.Logger {
	t.Helper()

	dir, err := os.MkdirTemp("", "discord-manager-session-test-logs-*")
	if err != nil {
		t.Fatalf("create temp log dir: %v", err)
	}

	logger, err := logging.New(dir, false)
	if err != nil {
		t.Fatalf("create test logger: %v", err)
	}
	t.Cleanup(func() {
		_ = logger.Close()
		_ = os.RemoveAll(dir)
	})
	return logger
}

func assertContains(t *testing.T, items []string, want string) {
	t.Helper()
	for _, item := range items {
		if item == want {
			return
		}
	}
	t.Fatalf("expected %q in %v", want, items)
}

func assertNotContains(t *testing.T, items []string, want string) {
	t.Helper()
	for _, item := range items {
		if item == want {
			t.Fatalf("did not expect %q in %v", want, items)
		}
	}
}
