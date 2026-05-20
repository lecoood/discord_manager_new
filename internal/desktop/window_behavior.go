package desktop

type WindowCloseAction string

const (
	WindowCloseActionExit        WindowCloseAction = "exit"
	WindowCloseActionHideToTray  WindowCloseAction = "hide_to_tray"
	WindowCloseActionConfirmExit WindowCloseAction = "confirm_exit"
)

type LiveRuntimeState struct {
	Available   bool   `json:"available"`
	Mode        string `json:"mode,omitempty"`
	RunStatus   string `json:"run_status,omitempty"`
	Collecting  bool   `json:"collecting"`
	Observation bool   `json:"observation"`
}

type WindowCloseDecision struct {
	Action WindowCloseAction `json:"action"`
}

func DetermineWindowCloseDecision(settings FrontendAppSettings, runtime LiveRuntimeState) WindowCloseDecision {
	switch settings.DesktopBehavior.CloseBehavior {
	case "tray":
		return WindowCloseDecision{Action: WindowCloseActionHideToTray}
	case "collecting-only-tray":
		if runtime.Collecting {
			return WindowCloseDecision{Action: WindowCloseActionHideToTray}
		}
	}

	if settings.DesktopBehavior.ExitConfirmWhileCollecting && runtime.Collecting {
		return WindowCloseDecision{Action: WindowCloseActionConfirmExit}
	}

	return WindowCloseDecision{Action: WindowCloseActionExit}
}
