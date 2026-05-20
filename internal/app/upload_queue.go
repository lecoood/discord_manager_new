package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"discord_manager/internal/model"
)

type targetCacheEntry struct {
	Target     model.CollectionTarget
	UsedRules  bool
	ResolvedAt time.Time
}

func (a *App) queueAnchorUpload(record model.AnchorRecord, memberID string, reason error) error {
	task := model.QueuedUploadTask{
		Kind:     model.UploadTaskKindAnchor,
		MemberID: memberID,
		Record:   &record,
	}
	if err := a.queueUploadTask(task, reason); err != nil {
		return err
	}
	return nil
}

func (a *App) queueMemberUpload(items []model.CollectedMember, memberID string, reason error) error {
	if len(items) == 0 {
		return nil
	}
	task := model.QueuedUploadTask{
		Kind:     model.UploadTaskKindMembers,
		MemberID: memberID,
		Items:    append([]model.CollectedMember(nil), items...),
	}
	if err := a.queueUploadTask(task, reason); err != nil {
		return err
	}
	return nil
}

func (a *App) queueUploadTask(task model.QueuedUploadTask, reason error) error {
	now := time.Now()
	task.ID = fmt.Sprintf("%s_%d", task.Kind, now.UnixNano())
	task.CreatedAt = now
	task.UpdatedAt = now
	task.NextAttemptAt = now
	if reason != nil {
		task.LastError = reason.Error()
	}

	path := a.uploadQueuePendingPath(task.ID)
	if err := writeQueuedUploadTask(path, task); err != nil {
		return err
	}

	a.logger.Warn("backend", "upload task queued locally", "task_id", task.ID, "kind", task.Kind, "items", len(task.Items), "member_id", task.MemberID, "error", task.LastError)
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.DegradedReason = "upload_queue_backlog"
		progress.UpdatedAt = time.Now()
	})
	a.refreshUploadQueueStatus("", task.LastError)
	return nil
}

func (a *App) processUploadQueue(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	a.refreshUploadQueueStatus("", "")
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.retryQueuedUploads(ctx)
		}
	}
}

func (a *App) retryQueuedUploads(ctx context.Context) {
	if !a.backendClient.Enabled() {
		return
	}

	files, err := a.listQueuedUploadFiles(a.runtimePath("upload-queue", "pending"))
	if err != nil {
		a.refreshUploadQueueStatus("", err.Error())
		return
	}
	if len(files) == 0 {
		a.refreshUploadQueueStatus("", "")
		return
	}

	for _, path := range files {
		select {
		case <-ctx.Done():
			return
		default:
		}

		task, err := loadQueuedUploadTask(path)
		if err != nil {
			a.refreshUploadQueueStatus("", err.Error())
			continue
		}
		if time.Now().Before(task.NextAttemptAt) {
			continue
		}
		if !a.shouldUploadKind(task.Kind) {
			continue
		}

		session := a.currentBackendSession()
		if session == nil {
			loginCtx, cancel := context.WithTimeout(ctx, a.cfg.BackendRequestTimeout())
			_ = a.ensureBackendSession(loginCtx)
			cancel()
			session = a.currentBackendSession()
		}
		if session == nil {
			a.refreshUploadQueueStatus("", "backend session unavailable for retry")
			return
		}

		uploadCtx, cancel := context.WithTimeout(ctx, a.cfg.BackendRequestTimeout())
		err = a.retrySingleUpload(uploadCtx, *session, task)
		cancel()
		if err == nil {
			if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
				a.refreshUploadQueueStatus("", removeErr.Error())
				continue
			}
			a.refreshUploadQueueStatus(task.ID, "")
			continue
		}

		task.RetryCount++
		task.UpdatedAt = time.Now()
		task.LastError = err.Error()
		if task.RetryCount >= a.cfg.Runtime.UploadRetryLimit {
			if moveErr := moveQueuedUploadTask(path, a.uploadQueueFailedPath(task.ID), task); moveErr != nil {
				a.refreshUploadQueueStatus("", moveErr.Error())
				continue
			}
		} else {
			task.NextAttemptAt = time.Now().Add(uploadRetryBackoff(task.RetryCount))
			if writeErr := writeQueuedUploadTask(path, task); writeErr != nil {
				a.refreshUploadQueueStatus("", writeErr.Error())
				continue
			}
		}
		a.refreshUploadQueueStatus("", err.Error())
	}
}

func (a *App) retrySingleUpload(ctx context.Context, session model.BackendSession, task model.QueuedUploadTask) error {
	switch task.Kind {
	case model.UploadTaskKindAnchor:
		if task.Record == nil {
			return fmt.Errorf("queued anchor task %s has no record", task.ID)
		}
		_, err := a.backendClient.UploadAnchorData(ctx, model.AnchorUploadRequest{
			Session: session,
			Record:  *task.Record,
		})
		a.persistBackendDiagnostics()
		if err != nil {
			return err
		}
		a.logger.Info("backend", "queued anchor upload completed", "task_id", task.ID, "member_id", session.MemberID)
		return nil
	case model.UploadTaskKindMembers:
		if len(task.Items) == 0 {
			return fmt.Errorf("queued member task %s has no items", task.ID)
		}
		_, err := a.backendClient.UploadCustomerData(ctx, model.CustomerUploadRequest{
			Session: session,
			Items:   task.Items,
		})
		a.persistBackendDiagnostics()
		if err != nil {
			return err
		}
		a.logger.Info("backend", "queued member upload completed", "task_id", task.ID, "member_id", session.MemberID, "count", len(task.Items))
		return nil
	default:
		return fmt.Errorf("unsupported queued upload kind %q", task.Kind)
	}
}

func (a *App) refreshUploadQueueStatus(lastDequeuedID string, lastError string) {
	pendingFiles, _ := a.listQueuedUploadFiles(a.runtimePath("upload-queue", "pending"))
	failedFiles, _ := a.listQueuedUploadFiles(a.runtimePath("upload-queue", "failed"))
	degraded := len(pendingFiles) > 0 || len(failedFiles) > 0

	a.uploadQueueMu.Lock()
	a.uploadStatus.UpdatedAt = time.Now()
	a.uploadStatus.PendingCount = len(pendingFiles)
	a.uploadStatus.FailedCount = len(failedFiles)
	if lastDequeuedID != "" {
		a.uploadStatus.LastDequeuedID = lastDequeuedID
		a.uploadStatus.LastSuccessAt = time.Now().Format(time.RFC3339)
	}
	if lastError != "" {
		a.uploadStatus.LastError = lastError
	} else if !degraded {
		a.uploadStatus.LastError = ""
	}
	a.uploadStatus.Degraded = degraded
	a.uploadQueueMu.Unlock()

	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		if degraded {
			progress.DegradedReason = "upload_queue_backlog"
		} else if progress.DegradedReason == "upload_queue_backlog" {
			progress.DegradedReason = ""
		}
		progress.UpdatedAt = time.Now()
	})
	a.persistUploadQueueStatus()
}

func (a *App) listQueuedUploadFiles(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		out = append(out, filepath.Join(root, entry.Name()))
	}
	sort.Strings(out)
	return out, nil
}

func (a *App) uploadQueuePendingPath(id string) string {
	return a.runtimePath("upload-queue", "pending", id+".json")
}

func (a *App) uploadQueueFailedPath(id string) string {
	return a.runtimePath("upload-queue", "failed", id+".json")
}

func loadQueuedUploadTask(path string) (model.QueuedUploadTask, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.QueuedUploadTask{}, fmt.Errorf("read queued upload task %s: %w", path, err)
	}

	var task model.QueuedUploadTask
	if err := json.Unmarshal(data, &task); err != nil {
		return model.QueuedUploadTask{}, fmt.Errorf("decode queued upload task %s: %w", path, err)
	}
	return task, nil
}

func writeQueuedUploadTask(path string, task model.QueuedUploadTask) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create queued upload dir %s: %w", filepath.Dir(path), err)
	}
	return appendPrettyJSON(path, task)
}

func moveQueuedUploadTask(src string, dst string, task model.QueuedUploadTask) error {
	if err := writeQueuedUploadTask(dst, task); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove queued upload source %s: %w", src, err)
	}
	return nil
}

func uploadRetryBackoff(retryCount int) time.Duration {
	if retryCount < 1 {
		return 2 * time.Second
	}
	delay := 2 * time.Second
	for i := 1; i < retryCount; i++ {
		delay *= 2
		if delay >= time.Minute {
			return time.Minute
		}
	}
	return delay
}
