package browser

import (
	"path/filepath"
	"strings"
	"testing"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

func TestBuildCommandLineMatchesCapturedDefaultLaunch(t *testing.T) {
	manager := &Manager{
		cfg: model.ChromeConfig{
			ProfileRoot:           t.TempDir(),
			DebugPortBase:         33001,
			TargetURL:             "https://discord.com/app",
			NoDefaultBrowserCheck: boolPtr(true),
			NoFirstRun:            boolPtr(true),
			AutoWindowPosition:    boolPtr(true),
			ShowMode:              2,
			WaitTimeoutMS:         60000,
		},
		proxy: model.ProxyConfig{ListenPort: 2024},
	}

	cmdline := manager.buildCommandLine(
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		33001,
		`D:\project\discord_manager\data\chrome\33001`,
	)

	expectedParts := []string{
		`"C:\Program Files\Google\Chrome\Application\chrome.exe"`,
		` --remote-debugging-port=33001`,
		` --user-data-dir="D:\project\discord_manager\data\chrome\33001"`,
		` --proxy-server=127.0.0.1:2024`,
		` --no-default-browser-check`,
		` --no-first-run`,
		` --window-position=1,1`,
		` https://discord.com/app`,
	}

	for _, part := range expectedParts {
		if !strings.Contains(cmdline, part) {
			t.Fatalf("expected command line to contain %q, got %q", part, cmdline)
		}
	}

	unexpectedParts := []string{
		` --lang="`,
		` --incognito`,
		` --disable-web-security`,
		` --window-size="`,
	}
	for _, part := range unexpectedParts {
		if strings.Contains(cmdline, part) {
			t.Fatalf("expected command line to omit %q, got %q", part, cmdline)
		}
	}

	if strings.Index(cmdline, ` --remote-debugging-port=33001`) > strings.Index(cmdline, ` --user-data-dir="D:\project\discord_manager\data\chrome\33001"`) {
		t.Fatalf("expected remote-debugging-port before user-data-dir, got %q", cmdline)
	}
}

func TestBuildCommandLineOffsetsWindowPositionFromAllocatedPort(t *testing.T) {
	manager := &Manager{
		cfg: model.ChromeConfig{
			DebugPortBase:         33001,
			NoDefaultBrowserCheck: boolPtr(true),
			NoFirstRun:            boolPtr(true),
			AutoWindowPosition:    boolPtr(true),
			TargetURL:             "https://discord.com/app",
		},
		proxy: model.ProxyConfig{ListenPort: 2024},
	}

	cmdline := manager.buildCommandLine(
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		33002,
		`D:\project\discord_manager\data\chrome\33002`,
	)
	if !strings.Contains(cmdline, ` --window-position=11,11`) {
		t.Fatalf("expected second allocated port to use window position 11,11, got %q", cmdline)
	}
}

func TestBuildCommandLineIncludesExplicitOptionalFlags(t *testing.T) {
	manager := &Manager{
		cfg: model.ChromeConfig{
			DebugPortBase:           33001,
			TargetURL:               "https://discord.com/app",
			ProxyServer:             "127.0.0.1:2024",
			UserAgent:               "custom-agent",
			NoDefaultBrowserCheck:   boolPtr(true),
			NoFirstRun:              boolPtr(true),
			StartMaximized:          true,
			IgnoreCertificateErrors: true,
			NoReferrers:             true,
			Language:                "zh-CN",
			DisableJava:             true,
			DisableImages:           true,
			DisablePlugins:          true,
			Incognito:               true,
			DisableJavascript:       true,
			DisableWebSecurity:      true,
			AutoWindowPosition:      boolPtr(false),
			WindowPositionX:         21,
			WindowPositionY:         31,
			WindowWidth:             1280,
			WindowHeight:            720,
		},
		proxy: model.ProxyConfig{ListenPort: 2024},
	}

	cmdline := manager.buildCommandLine(
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		33003,
		`D:\project\discord_manager\data\chrome\33003`,
	)

	expectedParts := []string{
		` --user-agent="custom-agent"`,
		` --start-maximized`,
		` --ignore-certificate-errors`,
		` --no-referrers`,
		` --lang="zh-CN"`,
		` --disable-java`,
		` --disable-images --blink-settings=imagesEnabled=false`,
		` --disable-plugins`,
		` --incognito`,
		` --disable-javascript`,
		` --disable-web-security`,
		` --window-position=21,31`,
		` --window-size="1280,720"`,
	}

	for _, part := range expectedParts {
		if !strings.Contains(cmdline, part) {
			t.Fatalf("expected command line to contain %q, got %q", part, cmdline)
		}
	}
}

func TestNormalizeWindowCoordinateResetsSentinel(t *testing.T) {
	if got := normalizeWindowCoordinate(99999); got != 0 {
		t.Fatalf("expected sentinel 99999 to normalize to 0, got %d", got)
	}
}

func TestMarkStoppedSetsStoppedMetadata(t *testing.T) {
	logger, err := logging.New(filepath.Join(t.TempDir(), "logs"), true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	t.Cleanup(func() {
		_ = logger.Close()
	})

	manager := &Manager{
		logger: logger,
		info: model.BrowserInstance{
			DebugPort:   33001,
			PID:         1234,
			ProfileDir:  filepath.Join("data", "chrome", "33001"),
			ProxyServer: "127.0.0.1:2024",
			WindowCount: 1,
		},
	}

	info := manager.MarkStopped()
	if info.WindowCount != 0 {
		t.Fatalf("expected window count to be cleared, got %+v", info)
	}
	if info.StoppedAt == nil || info.StoppedAt.IsZero() {
		t.Fatalf("expected stopped_at to be recorded, got %+v", info)
	}

	second := manager.MarkStopped()
	if second.StoppedAt == nil || second.StoppedAt.IsZero() {
		t.Fatalf("expected idempotent stop metadata, got %+v", second)
	}
}

func boolPtr(value bool) *bool {
	return &value
}
