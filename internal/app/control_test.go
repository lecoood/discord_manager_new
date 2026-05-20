package app

import (
	"context"
	"testing"
	"time"

	"discord_manager/internal/model"
)

func TestPauseAutomaticCollectionCancelsRunningTask(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})

	canceled := false
	app.automaticTask = collectionTaskController{
		snapshot: debugCollectionTaskSnapshot{
			Mode:    "automatic_collection",
			Source:  debugSourceAutomatic,
			Running: true,
		},
		cancel: func() {
			canceled = true
		},
	}
	app.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.RunStatus = "running"
	})

	if err := app.PauseAutomaticCollection("desktop_pause"); err != nil {
		t.Fatalf("PauseAutomaticCollection returned error: %v", err)
	}
	if !canceled {
		t.Fatal("expected running collection to be canceled")
	}

	progress := app.CollectionProgressSnapshot()
	if progress.RunStatus != "paused" {
		t.Fatalf("expected paused run status, got %+v", progress)
	}
	if progress.GuildPhase != "paused" || progress.ChannelPhase != "paused" {
		t.Fatalf("expected paused phases, got %+v", progress)
	}
}

func TestBringBrowserToFrontDelegatesToCDP(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})
	stub := &stubCDPClient{}
	app.cdpClient = stub

	if err := app.BringBrowserToFront(context.Background()); err != nil {
		t.Fatalf("BringBrowserToFront returned error: %v", err)
	}
	if stub.bringToFrontCalls != 1 {
		t.Fatalf("expected one bring-to-front call, got %d", stub.bringToFrontCalls)
	}
}

func TestSubscribeRuntimeChangesReceivesCollectionProgressEvents(t *testing.T) {
	app := newResolveTargetTestApp(t, stubDiscordRESTClient{})

	changes := make(chan RuntimeChange, 1)
	unsubscribe := app.SubscribeRuntimeChanges(func(change RuntimeChange) {
		select {
		case changes <- change:
		default:
		}
	})
	defer unsubscribe()

	app.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.RunStatus = "running"
		progress.UpdatedAt = time.Now()
	})

	select {
	case change := <-changes:
		if change.Kind != "collection_progress" {
			t.Fatalf("expected collection_progress change, got %+v", change)
		}
	case <-time.After(time.Second):
		t.Fatal("expected runtime change notification")
	}
}
