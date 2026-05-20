package app

import (
	"time"

	"discord_manager/internal/model"
)

type RuntimeChange struct {
	Kind      string    `json:"kind"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (a *App) SubscribeRuntimeChanges(handler func(RuntimeChange)) func() {
	if a == nil || handler == nil {
		return func() {}
	}

	a.runtimeEventMu.Lock()
	if a.runtimeEventSubs == nil {
		a.runtimeEventSubs = make(map[int]func(RuntimeChange))
	}
	id := a.runtimeEventNextID
	a.runtimeEventNextID++
	a.runtimeEventSubs[id] = handler
	a.runtimeEventMu.Unlock()

	return func() {
		a.runtimeEventMu.Lock()
		delete(a.runtimeEventSubs, id)
		a.runtimeEventMu.Unlock()
	}
}

func (a *App) notifyRuntimeChanged(kind string) {
	if a == nil {
		return
	}

	a.runtimeEventMu.RLock()
	if len(a.runtimeEventSubs) == 0 {
		a.runtimeEventMu.RUnlock()
		return
	}
	subscribers := make([]func(RuntimeChange), 0, len(a.runtimeEventSubs))
	for _, handler := range a.runtimeEventSubs {
		subscribers = append(subscribers, handler)
	}
	a.runtimeEventMu.RUnlock()

	change := RuntimeChange{
		Kind:      kind,
		UpdatedAt: time.Now(),
	}
	for _, handler := range subscribers {
		func(callback func(RuntimeChange)) {
			defer func() {
				_ = recover()
			}()
			callback(change)
		}(handler)
	}
}

func (a *App) RunSummarySnapshot() model.CollectionRunSummary {
	return a.snapshotRunSummary()
}

func (a *App) SessionDiagnosticsSnapshot() model.SessionDiagnostics {
	return a.snapshotSessionDiagnostics()
}

func (a *App) GatewayDiagnosticsSnapshot() model.GatewayDiagnostics {
	return a.snapshotGatewayDiagnostics()
}

func (a *App) BackendDiagnosticsSnapshot() model.BackendDiagnostics {
	return a.snapshotBackendDiagnostics()
}

func (a *App) UploadQueueStatusSnapshot() model.UploadQueueStatus {
	return a.snapshotUploadQueueStatus()
}
