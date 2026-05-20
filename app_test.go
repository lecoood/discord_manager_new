package main

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	collectorapp "discord_manager/internal/app"
	"discord_manager/internal/desktop"
	"discord_manager/internal/model"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type runtimeEventCall struct {
	name    string
	payload []any
}

type runtimeHookRecorder struct {
	showCount       int
	hideCount       int
	unminimiseCount int
	quitCount       int
	events          []runtimeEventCall
	dialogCalls     []wailsruntime.MessageDialogOptions
	dialogResult    string
	dialogErr       error
}

func installRuntimeHookRecorder(t *testing.T) *runtimeHookRecorder {
	t.Helper()

	recorder := &runtimeHookRecorder{dialogResult: "No"}

	originalShow := runtimeWindowShow
	originalHide := runtimeWindowHide
	originalUnminimise := runtimeWindowUnminimise
	originalQuit := runtimeQuit
	originalEmit := runtimeEventsEmit
	originalDialog := runtimeMessageDialog

	runtimeWindowShow = func(ctx context.Context) {
		recorder.showCount++
	}
	runtimeWindowHide = func(ctx context.Context) {
		recorder.hideCount++
	}
	runtimeWindowUnminimise = func(ctx context.Context) {
		recorder.unminimiseCount++
	}
	runtimeQuit = func(ctx context.Context) {
		recorder.quitCount++
	}
	runtimeEventsEmit = func(ctx context.Context, name string, optionalData ...interface{}) {
		payload := append([]any(nil), optionalData...)
		recorder.events = append(recorder.events, runtimeEventCall{name: name, payload: payload})
	}
	runtimeMessageDialog = func(ctx context.Context, options wailsruntime.MessageDialogOptions) (string, error) {
		recorder.dialogCalls = append(recorder.dialogCalls, options)
		return recorder.dialogResult, recorder.dialogErr
	}

	t.Cleanup(func() {
		runtimeWindowShow = originalShow
		runtimeWindowHide = originalHide
		runtimeWindowUnminimise = originalUnminimise
		runtimeQuit = originalQuit
		runtimeEventsEmit = originalEmit
		runtimeMessageDialog = originalDialog
	})

	return recorder
}

func setUnexportedField(t *testing.T, target any, fieldName string, value any) {
	t.Helper()

	field := reflect.ValueOf(target).Elem().FieldByName(fieldName)
	if !field.IsValid() {
		t.Fatalf("field %s not found", fieldName)
	}

	valueRef := reflect.ValueOf(value)
	if value == nil {
		valueRef = reflect.Zero(field.Type())
	} else if !valueRef.Type().AssignableTo(field.Type()) {
		if valueRef.Type().ConvertibleTo(field.Type()) {
			valueRef = valueRef.Convert(field.Type())
		} else {
			t.Fatalf("value type %s is not assignable to %s", valueRef.Type(), field.Type())
		}
	}

	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(valueRef)
}

func setCollectorProgressForTest(t *testing.T, app *collectorapp.App, progress model.CollectionProgress) {
	t.Helper()
	setUnexportedField(t, app, "collectionState", progress)
}

func setBridgeLiveRuntimeForTest(t *testing.T, service *desktop.BridgeService, app *collectorapp.App, mode string) {
	t.Helper()
	setUnexportedField(t, service, "liveApp", app)
	setUnexportedField(t, service, "liveMode", mode)
}

func waitForCondition(t *testing.T, timeout time.Duration, condition func() bool, message string) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal(message)
}

func TestRunTrayCommandEmitsToastAndRefreshModel(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	app := &App{ctx: context.Background()}

	app.runTrayCommand("Start or Resume Collection", func() desktop.FrontendCommandResult {
		return desktop.FrontendCommandResult{
			Message: "Collector runtime started.",
			Tone:    "positive",
		}
	})

	if len(recorder.events) != 2 {
		t.Fatalf("expected 2 runtime events, got %d", len(recorder.events))
	}
	if recorder.events[0].name != desktopEventToast {
		t.Fatalf("expected first event %q, got %q", desktopEventToast, recorder.events[0].name)
	}

	toastPayload, ok := recorder.events[0].payload[0].(desktopToastEvent)
	if !ok {
		t.Fatalf("expected desktopToastEvent payload, got %#v", recorder.events[0].payload)
	}
	if toastPayload.Title != "Start or Resume Collection" || toastPayload.Message != "Collector runtime started." || toastPayload.Tone != "positive" {
		t.Fatalf("unexpected toast payload: %+v", toastPayload)
	}

	if recorder.events[1].name != desktopEventRefreshModel {
		t.Fatalf("expected second event %q, got %q", desktopEventRefreshModel, recorder.events[1].name)
	}
}

func TestShowLogCenterFromTrayRestoresWindowAndNavigates(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	app := &App{ctx: context.Background()}

	app.showLogCenterFromTray()

	if recorder.showCount != 1 || recorder.unminimiseCount != 1 {
		t.Fatalf("expected show/unminimise once, got show=%d unminimise=%d", recorder.showCount, recorder.unminimiseCount)
	}
	if len(recorder.events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(recorder.events))
	}
	if recorder.events[0].name != desktopEventWindowState {
		t.Fatalf("expected first event %q, got %q", desktopEventWindowState, recorder.events[0].name)
	}
	if state, ok := recorder.events[0].payload[0].(string); !ok || state != "visible" {
		t.Fatalf("unexpected window-state payload: %#v", recorder.events[0].payload)
	}
	if recorder.events[1].name != desktopEventNavigate {
		t.Fatalf("expected second event %q, got %q", desktopEventNavigate, recorder.events[1].name)
	}
	navigatePayload, ok := recorder.events[1].payload[0].(desktopNavigateEvent)
	if !ok || navigatePayload.Path != "/logs" {
		t.Fatalf("unexpected navigate payload: %#v", recorder.events[1].payload)
	}
}

func TestHideWindowToTrayEmitsTrayState(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	app := &App{ctx: context.Background()}

	result := app.HideWindowToTray()

	if result.Tone != "info" {
		t.Fatalf("expected info result, got %+v", result)
	}
	if recorder.hideCount != 1 {
		t.Fatalf("expected one hide call, got %d", recorder.hideCount)
	}
	if len(recorder.events) != 1 || recorder.events[0].name != desktopEventWindowState {
		t.Fatalf("unexpected events: %+v", recorder.events)
	}
	if state, ok := recorder.events[0].payload[0].(string); !ok || state != "tray" {
		t.Fatalf("unexpected tray payload: %#v", recorder.events[0].payload)
	}
}

func TestExitApplicationSetsForceQuitAndEmitsClosedState(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	app := &App{ctx: context.Background()}

	result := app.ExitApplication()

	if result.Tone != "info" {
		t.Fatalf("expected info result, got %+v", result)
	}
	waitForCondition(t, time.Second, func() bool { return recorder.quitCount == 1 }, "expected one quit call")
	if len(recorder.events) != 1 || recorder.events[0].name != desktopEventWindowState {
		t.Fatalf("unexpected events: %+v", recorder.events)
	}
	if state, ok := recorder.events[0].payload[0].(string); !ok || state != "closed" {
		t.Fatalf("unexpected closed-state payload: %#v", recorder.events[0].payload)
	}
	if !app.consumeForceQuit() {
		t.Fatal("expected force quit flag to be set")
	}
}

func TestBeforeCloseHidesToTrayWhenConfigured(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	service := desktop.NewBridgeService(t.TempDir(), "")
	t.Cleanup(service.Shutdown)

	settings, err := service.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings returned error: %v", err)
	}
	settings.DesktopBehavior.CloseBehavior = "tray"
	if _, err := service.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings returned error: %v", err)
	}

	app := &App{
		ctx:     context.Background(),
		service: service,
	}

	shouldPreventClose := app.beforeClose(context.Background())

	if !shouldPreventClose {
		t.Fatal("expected beforeClose to keep the process alive in tray mode")
	}
	if recorder.hideCount != 1 {
		t.Fatalf("expected one hide call, got %d", recorder.hideCount)
	}
}

func TestBeforeCloseAllowsExitAfterForceQuit(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	service := desktop.NewBridgeService(t.TempDir(), "")
	t.Cleanup(service.Shutdown)

	app := &App{
		ctx:     context.Background(),
		service: service,
	}
	app.requestForceQuit()

	shouldPreventClose := app.beforeClose(context.Background())

	if shouldPreventClose {
		t.Fatal("expected forced quit to bypass beforeClose interception")
	}
	if recorder.hideCount != 0 || len(recorder.dialogCalls) != 0 {
		t.Fatalf("expected no tray hide or dialog during force quit, got hide=%d dialogs=%d", recorder.hideCount, len(recorder.dialogCalls))
	}
}

func TestBeforeCloseRequestsLocalizedExitConfirmationWhileCollecting(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	service := desktop.NewBridgeService(t.TempDir(), "")
	t.Cleanup(service.Shutdown)

	settings, err := service.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings returned error: %v", err)
	}
	settings.UI.Language = "en-US"
	settings.DesktopBehavior.CloseBehavior = "exit"
	settings.DesktopBehavior.ExitConfirmWhileCollecting = true
	if _, err := service.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings returned error: %v", err)
	}

	liveRuntime := &collectorapp.App{}
	setCollectorProgressForTest(t, liveRuntime, model.CollectionProgress{
		RunStatus: "running",
		Running:   true,
	})
	setBridgeLiveRuntimeForTest(t, service, liveRuntime, "collect")

	app := &App{
		ctx:     context.Background(),
		service: service,
	}

	recorder.dialogResult = "No"
	shouldPreventClose := app.beforeClose(context.Background())

	if !shouldPreventClose {
		t.Fatal("expected close to remain blocked when the operator cancels exit")
	}
	if len(recorder.dialogCalls) != 1 {
		t.Fatalf("expected one confirmation dialog, got %d", len(recorder.dialogCalls))
	}
	if recorder.dialogCalls[0].Title != "Exit While Collection Is Active" {
		t.Fatalf("unexpected dialog title: %q", recorder.dialogCalls[0].Title)
	}

	recorder.dialogResult = "Yes"
	shouldPreventClose = app.beforeClose(context.Background())
	if shouldPreventClose {
		t.Fatal("expected confirmed exit to allow the close path")
	}
}

func TestBeforeCloseBlocksCloseWhenConfirmationDialogFails(t *testing.T) {
	recorder := installRuntimeHookRecorder(t)
	service := desktop.NewBridgeService(t.TempDir(), "")
	t.Cleanup(service.Shutdown)

	settings, err := service.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings returned error: %v", err)
	}
	settings.DesktopBehavior.CloseBehavior = "exit"
	settings.DesktopBehavior.ExitConfirmWhileCollecting = true
	if _, err := service.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings returned error: %v", err)
	}

	liveRuntime := &collectorapp.App{}
	setCollectorProgressForTest(t, liveRuntime, model.CollectionProgress{
		RunStatus: "running",
		Running:   true,
	})
	setBridgeLiveRuntimeForTest(t, service, liveRuntime, "collect")

	app := &App{
		ctx:     context.Background(),
		service: service,
	}

	recorder.dialogErr = errors.New("dialog unavailable")
	shouldPreventClose := app.beforeClose(context.Background())

	if !shouldPreventClose {
		t.Fatal("expected close to remain blocked when the native dialog fails")
	}
	if len(recorder.dialogCalls) != 1 {
		t.Fatalf("expected one dialog attempt, got %d", len(recorder.dialogCalls))
	}
	if !strings.Contains(recorder.dialogCalls[0].Message, "结束桌面进程") {
		t.Fatalf("expected Chinese confirmation copy, got %q", recorder.dialogCalls[0].Message)
	}
}
