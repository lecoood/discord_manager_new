package app

import (
	"context"
	"os"
	"testing"

	"discord_manager/internal/model"
)

func TestHandleBrowserDisconnectedUpdatesRuntimeStateAndCancelsRun(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	if err := os.MkdirAll(app.runtimePath(), 0o755); err != nil {
		t.Fatalf("create runtime dir: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app.setRunContext(ctx, cancel)
	defer app.clearRunContext()

	app.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.Running = true
		progress.RunStatus = "running"
	})
	app.updateRunSummary(func(summary *model.CollectionRunSummary) {
		summary.Running = true
		summary.StartedAt = "2026-04-09T12:00:00Z"
	})

	app.handleBrowserDisconnected("chrome window closed or debug session lost")

	progress := app.CollectionProgressSnapshot()
	if progress.Running {
		t.Fatalf("expected collection progress to stop, got %+v", progress)
	}
	if progress.RunStatus != "browser_stopped" {
		t.Fatalf("expected browser_stopped run status, got %+v", progress)
	}
	if progress.GuildPhase != "browser_stopped" || progress.ChannelPhase != "browser_stopped" {
		t.Fatalf("expected browser_stopped phases, got %+v", progress)
	}
	if progress.DegradedReason == "" {
		t.Fatalf("expected degraded reason to be recorded, got %+v", progress)
	}

	summary := app.RunSummarySnapshot()
	if summary.Running {
		t.Fatalf("expected run summary to stop, got %+v", summary)
	}
	if summary.FinishedAt == "" {
		t.Fatalf("expected finished timestamp, got %+v", summary)
	}

	select {
	case <-ctx.Done():
	default:
		t.Fatal("expected runtime context to be canceled")
	}
}
