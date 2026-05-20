package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"discord_manager/internal/model"
)

func (a *App) ObservationModeEnabled() bool {
	if a == nil || a.cfg == nil {
		return false
	}
	return a.cfg.Runtime.ObservationMode
}

func (a *App) CollectionProgressSnapshot() model.CollectionProgress {
	if a == nil {
		return model.CollectionProgress{}
	}
	return a.snapshotCollectionProgress()
}

func (a *App) StartAutomaticCollection() error {
	if a == nil {
		return fmt.Errorf("app is nil")
	}
	if a.ObservationModeEnabled() {
		return fmt.Errorf("observation mode is enabled")
	}

	a.taskMu.RLock()
	runCtx := a.runCtx
	a.taskMu.RUnlock()
	if runCtx == nil {
		return fmt.Errorf("application runtime is not started")
	}

	autoTask, manualTask := a.snapshotTaskStates()
	if manualTask.Running {
		return fmt.Errorf("manual collection is already running")
	}
	if autoTask.Running {
		return fmt.Errorf("automatic collection is already running")
	}

	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.RunStatus = "starting"
		progress.GuildPhase = "starting"
		progress.ChannelPhase = ""
		progress.LastError = ""
		progress.UpdatedAt = time.Now()
	})
	a.startAutomaticCollection(runCtx)
	return nil
}

func (a *App) PauseAutomaticCollection(reason string) error {
	if a == nil {
		return fmt.Errorf("app is nil")
	}
	if strings.TrimSpace(reason) == "" {
		reason = "desktop_pause"
	}

	if _, ok := a.cancelCurrentCollection(reason); !ok {
		return fmt.Errorf("no active collection task is running")
	}

	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.RunStatus = "paused"
		progress.GuildPhase = "paused"
		progress.ChannelPhase = "paused"
		progress.LastError = ""
		progress.UpdatedAt = time.Now()
	})
	return nil
}

func (a *App) ResumeAutomaticCollection() error {
	return a.StartAutomaticCollection()
}

func (a *App) RetryAutomaticCollection() error {
	if a == nil {
		return fmt.Errorf("app is nil")
	}
	if a.ObservationModeEnabled() {
		return fmt.Errorf("observation mode is enabled")
	}

	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.RunStatus = "retrying"
		progress.GuildPhase = "retrying"
		progress.ChannelPhase = ""
		progress.LastError = ""
		progress.UpdatedAt = time.Now()
	})
	return a.StartAutomaticCollection()
}

func (a *App) BringBrowserToFront(ctx context.Context) error {
	if a == nil {
		return fmt.Errorf("app is nil")
	}
	if a.cdpClient == nil {
		return fmt.Errorf("cdp client is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	bringCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := a.cdpClient.BringToFront(bringCtx); err != nil {
		return err
	}
	return nil
}

func (a *App) ReloadBrowserTab(ctx context.Context) error {
	if a == nil {
		return fmt.Errorf("app is nil")
	}
	if a.cdpClient == nil {
		return fmt.Errorf("cdp client is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	reloadCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := a.cdpClient.Reload(reloadCtx, false); err != nil {
		return err
	}
	return nil
}
