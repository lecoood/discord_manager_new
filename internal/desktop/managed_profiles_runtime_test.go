package desktop

import (
	"fmt"
	"path/filepath"
	"testing"

	collectorapp "discord_manager/internal/app"
)

func TestBuildManagedProfileSnapshotsTreatsDeadDebugSessionAsOffline(t *testing.T) {
	baseDir := t.TempDir()
	bridge := NewBridgeService(baseDir, "")

	profile := ManagedProfileRecord{
		DeviceID:        "device-33001",
		DisplayName:     "Device 33001",
		DebugPort:       65530,
		ProxyListenPort: 2024,
		ProfileDir:      filepath.Join(baseDir, "data", "chrome", "33001"),
		RuntimeRoot:     DefaultManagedRuntimeRoot(baseDir, "device-33001"),
		DebugAPIListen:  "127.0.0.1:19090",
	}
	if err := bridge.saveManagedProfiles([]ManagedProfileRecord{profile}); err != nil {
		t.Fatalf("save managed profiles: %v", err)
	}

	bridge.managedRuntimes[profile.DeviceID] = &managedRuntimeHandle{
		deviceID:    profile.DeviceID,
		app:         &collectorapp.App{},
		mode:        runtimeLaunchModeObservation,
		runtimeRoot: profile.RuntimeRoot,
	}

	snapshots, err := bridge.buildManagedProfileSnapshots()
	if err != nil {
		t.Fatalf("build managed profile snapshots: %v", err)
	}
	if len(snapshots) != 1 {
		t.Fatalf("expected one managed profile snapshot, got %d", len(snapshots))
	}
	if snapshots[0].IsOnline {
		t.Fatalf("expected offline snapshot when debug session is dead, got %+v", snapshots[0])
	}
	if snapshots[0].RuntimeMode != string(runtimeLaunchModeObservation) {
		t.Fatalf("expected observation runtime mode, got %+v", snapshots[0])
	}
	if snapshots[0].ProxyServer != fmt.Sprintf("127.0.0.1:%d", profile.ProxyListenPort) {
		t.Fatalf("expected proxy server to follow managed port, got %+v", snapshots[0])
	}
}
