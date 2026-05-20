package main

import (
	"context"
	"strings"
	"sync"

	"discord_manager/internal/desktop"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	desktopEventWindowState  = "desktop/window-state"
	desktopEventNavigate     = "desktop/navigate"
	desktopEventRefreshModel = "desktop/refresh-model"
	desktopEventToast        = "desktop/toast"
	desktopEventLiveModel    = desktop.DesktopEventLiveModel
)

type desktopNavigateEvent struct {
	Path string `json:"path"`
}

type desktopToastEvent struct {
	Title   string `json:"title"`
	Message string `json:"message"`
	Tone    string `json:"tone"`
}

type App struct {
	ctx       context.Context
	service   *desktop.BridgeService
	closeMu   sync.Mutex
	forceQuit bool
	tray      *desktopTrayManager
}

func NewApp() *App {
	return &App{
		service: desktop.NewBridgeService("", ""),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.service.SetEventSink(a.emitEvent)

	language := "zh-CN"
	if settings, err := a.service.LoadSettings(); err == nil && strings.TrimSpace(settings.UI.Language) != "" {
		language = settings.UI.Language
	}

	a.tray = newDesktopTrayManager(a)
	if err := a.tray.Start(language); err != nil {
		println("tray start error:", err.Error())
	}
}

func (a *App) shutdown(ctx context.Context) {
	if a != nil && a.tray != nil {
		a.tray.Shutdown()
		a.tray = nil
	}
	if a == nil || a.service == nil {
		return
	}
	a.service.SetEventSink(nil)
	a.service.Shutdown()
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a == nil || a.service == nil {
		return false
	}
	if a.consumeForceQuit() {
		return false
	}

	settings, err := a.service.LoadSettings()
	if err != nil {
		return false
	}

	decision := desktop.DetermineWindowCloseDecision(settings, a.service.LiveRuntimeState())
	switch decision.Action {
	case desktop.WindowCloseActionHideToTray:
		a.hideWindowToTray()
		return true
	case desktop.WindowCloseActionConfirmExit:
		confirmed, dialogErr := confirmExitWhileCollecting(ctx, settings.UI.Language)
		if dialogErr != nil {
			return true
		}
		return !confirmed
	default:
		return false
	}
}

func (a *App) LoadRuntimeFixtureBundle() (desktop.RuntimeFixtureBundle, error) {
	return a.service.LoadRuntimeFixtureBundle()
}

func (a *App) LoadRuntimeFixtureBundleLite() (desktop.RuntimeFixtureBundle, error) {
	return a.service.LoadRuntimeFixtureBundleLite()
}

func (a *App) LoadHistoryOverview() (desktop.FrontendHistoryOverview, error) {
	return a.service.LoadHistoryOverview()
}

func (a *App) LoadSettings() (desktop.FrontendAppSettings, error) {
	return a.service.LoadSettings()
}

func (a *App) SaveSettings(settings desktop.FrontendAppSettings) (desktop.FrontendAppSettings, error) {
	saved, err := a.service.SaveSettings(settings)
	if err != nil {
		return desktop.FrontendAppSettings{}, err
	}
	a.updateTrayLanguage(saved.UI.Language)
	return saved, nil
}

func (a *App) StartCollection() desktop.FrontendCommandResult {
	return a.service.StartCollection()
}

func (a *App) PauseCollection() desktop.FrontendCommandResult {
	return a.service.PauseCollection()
}

func (a *App) ResumeCollection() desktop.FrontendCommandResult {
	return a.service.ResumeCollection()
}

func (a *App) StopCollection() desktop.FrontendCommandResult {
	return a.service.StopCollection()
}

func (a *App) RetryFailedChannels() desktop.FrontendCommandResult {
	return a.service.RetryFailedChannels()
}

func (a *App) CreateManagedProfileAndOpen() desktop.FrontendCommandResult {
	return a.service.CreateManagedProfileAndOpen()
}

func (a *App) OpenManagedChrome(deviceID string) desktop.FrontendCommandResult {
	return a.service.OpenManagedChrome(deviceID)
}

func (a *App) RefreshManagedChrome(deviceID string) desktop.FrontendCommandResult {
	return a.service.RefreshManagedChrome(deviceID)
}

func (a *App) StartManagedCollection(deviceID string) desktop.FrontendCommandResult {
	return a.service.StartManagedCollection(deviceID)
}

func (a *App) PauseManagedCollection(deviceID string) desktop.FrontendCommandResult {
	return a.service.PauseManagedCollection(deviceID)
}

func (a *App) RetryManagedCollection(deviceID string) desktop.FrontendCommandResult {
	return a.service.RetryManagedCollection(deviceID)
}

func (a *App) StopManagedChrome(deviceID string) desktop.FrontendCommandResult {
	return a.service.StopManagedChrome(deviceID)
}

func (a *App) LoadUserPoolStatus() desktop.FrontendUserPoolStatus {
	return a.service.LoadUserPoolStatus()
}

func (a *App) LoadManagedWindowLogs(deviceID string, limit int) ([]desktop.FrontendManagedWindowLogEntry, error) {
	return a.service.LoadManagedWindowLogs(deviceID, limit)
}

func (a *App) RefreshDiagnostics() desktop.FrontendCommandResult {
	return a.service.RefreshDiagnostics()
}

func (a *App) HideWindowToTray() desktop.FrontendCommandResult {
	a.hideWindowToTray()
	return infoResult("Window hidden from the desktop shell.")
}

func (a *App) ShowWindow() desktop.FrontendCommandResult {
	a.showWindow("")
	return infoResult("Window restored from the desktop shell.")
}

func (a *App) ExitApplication() desktop.FrontendCommandResult {
	if a.ctx != nil {
		a.requestForceQuit()
		a.emitEvent(desktopEventWindowState, "closed")
		go runtimeQuit(a.ctx)
	}
	return infoResult("Desktop shell exit requested.")
}

func (a *App) showLogCenterFromTray() {
	a.showWindow("/logs")
}

func (a *App) showWindow(path string) {
	if a.ctx != nil {
		runtimeWindowShow(a.ctx)
		runtimeWindowUnminimise(a.ctx)
		a.emitEvent(desktopEventWindowState, "visible")
		if strings.TrimSpace(path) != "" {
			a.emitEvent(desktopEventNavigate, desktopNavigateEvent{Path: path})
		}
	}
}

func (a *App) hideWindowToTray() {
	if a.ctx != nil {
		runtimeWindowHide(a.ctx)
		a.emitEvent(desktopEventWindowState, "tray")
	}
}

func (a *App) runTrayCommand(title string, command func() desktop.FrontendCommandResult) {
	if a == nil || command == nil {
		return
	}
	result := command()
	a.emitEvent(desktopEventToast, desktopToastEvent{
		Title:   title,
		Message: result.Message,
		Tone:    result.Tone,
	})
	a.emitEvent(desktopEventRefreshModel, map[string]string{
		"source": "tray",
	})
}

func (a *App) updateTrayLanguage(language string) {
	if a == nil || a.tray == nil {
		return
	}
	a.tray.UpdateLanguage(language)
}

func (a *App) emitEvent(name string, payload any) {
	if a == nil || a.ctx == nil || strings.TrimSpace(name) == "" {
		return
	}
	if payload == nil {
		runtimeEventsEmit(a.ctx, name)
		return
	}
	runtimeEventsEmit(a.ctx, name, payload)
}

func (a *App) requestForceQuit() {
	if a == nil {
		return
	}
	a.closeMu.Lock()
	defer a.closeMu.Unlock()
	a.forceQuit = true
}

func (a *App) consumeForceQuit() bool {
	if a == nil {
		return false
	}
	a.closeMu.Lock()
	defer a.closeMu.Unlock()
	if !a.forceQuit {
		return false
	}
	a.forceQuit = false
	return true
}

func confirmExitWhileCollecting(ctx context.Context, language string) (bool, error) {
	title := "采集仍在运行，是否退出"
	message := "当前仍有采集任务在运行。若确认退出，将结束桌面进程，而不是继续保留在托盘中运行。"
	if strings.EqualFold(strings.TrimSpace(language), "en-US") {
		title = "Exit While Collection Is Active"
		message = "A collection run is still active. Confirm exit if you want to stop the desktop process instead of keeping it in the tray."
	}

	result, err := runtimeMessageDialog(ctx, wailsruntime.MessageDialogOptions{
		Type:          wailsruntime.QuestionDialog,
		Title:         title,
		Message:       message,
		DefaultButton: "No",
		CancelButton:  "No",
	})
	if err != nil {
		return false, err
	}
	return strings.EqualFold(result, "Yes"), nil
}

func infoResult(message string) desktop.FrontendCommandResult {
	return desktop.FrontendCommandResult{
		Message: message,
		Tone:    "info",
	}
}
