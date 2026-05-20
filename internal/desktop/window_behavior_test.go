package desktop

import "testing"

func TestDetermineWindowCloseDecision(t *testing.T) {
	tests := []struct {
		name     string
		settings FrontendAppSettings
		runtime  LiveRuntimeState
		want     WindowCloseAction
	}{
		{
			name: "tray always hides",
			settings: FrontendAppSettings{
				DesktopBehavior: FrontendDesktopBehaviorSettings{
					CloseBehavior:              "tray",
					ExitConfirmWhileCollecting: true,
				},
			},
			runtime: LiveRuntimeState{Collecting: true},
			want:    WindowCloseActionHideToTray,
		},
		{
			name: "collecting only tray hides during collection",
			settings: FrontendAppSettings{
				DesktopBehavior: FrontendDesktopBehaviorSettings{
					CloseBehavior:              "collecting-only-tray",
					ExitConfirmWhileCollecting: true,
				},
			},
			runtime: LiveRuntimeState{Collecting: true},
			want:    WindowCloseActionHideToTray,
		},
		{
			name: "collecting only tray exits when idle",
			settings: FrontendAppSettings{
				DesktopBehavior: FrontendDesktopBehaviorSettings{
					CloseBehavior:              "collecting-only-tray",
					ExitConfirmWhileCollecting: true,
				},
			},
			runtime: LiveRuntimeState{Collecting: false},
			want:    WindowCloseActionExit,
		},
		{
			name: "exit mode confirms while collecting",
			settings: FrontendAppSettings{
				DesktopBehavior: FrontendDesktopBehaviorSettings{
					CloseBehavior:              "exit",
					ExitConfirmWhileCollecting: true,
				},
			},
			runtime: LiveRuntimeState{Collecting: true},
			want:    WindowCloseActionConfirmExit,
		},
		{
			name: "exit mode skips confirmation when disabled",
			settings: FrontendAppSettings{
				DesktopBehavior: FrontendDesktopBehaviorSettings{
					CloseBehavior:              "exit",
					ExitConfirmWhileCollecting: false,
				},
			},
			runtime: LiveRuntimeState{Collecting: true},
			want:    WindowCloseActionExit,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetermineWindowCloseDecision(tc.settings, tc.runtime)
			if got.Action != tc.want {
				t.Fatalf("expected %s, got %s", tc.want, got.Action)
			}
		})
	}
}
