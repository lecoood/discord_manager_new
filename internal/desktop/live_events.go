package desktop

import (
	"sort"
	"strings"
	"time"

	collectorapp "discord_manager/internal/app"
)

const (
	DesktopEventLiveModel     = "desktop/live-model"
	liveRuntimeEventDebounce  = 1500 * time.Millisecond
	liveRuntimeEventQueueSize = 128
)

type FrontendLiveModelEvent struct {
	Source    string   `json:"source"`
	Kinds     []string `json:"kinds,omitempty"`
	UpdatedAt string   `json:"updatedAt"`
}

func (b *BridgeService) SetEventSink(sink func(name string, payload any)) {
	if b == nil {
		return
	}

	b.eventSinkMu.Lock()
	b.eventSink = sink
	b.eventSinkMu.Unlock()
}

func (b *BridgeService) emitEvent(name string, payload any) {
	if b == nil || strings.TrimSpace(name) == "" {
		return
	}

	b.eventSinkMu.RLock()
	sink := b.eventSink
	b.eventSinkMu.RUnlock()
	if sink == nil {
		return
	}

	sink(name, payload)
}

func (b *BridgeService) emitLiveModelChanged(kinds ...string) {
	if b == nil {
		return
	}

	uniqueKinds := make([]string, 0, len(kinds))
	seen := make(map[string]struct{}, len(kinds))
	for _, kind := range kinds {
		trimmed := strings.TrimSpace(kind)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		uniqueKinds = append(uniqueKinds, trimmed)
	}
	sort.Strings(uniqueKinds)

	b.emitEvent(DesktopEventLiveModel, FrontendLiveModelEvent{
		Source:    "collector_runtime",
		Kinds:     uniqueKinds,
		UpdatedAt: time.Now().Format(time.RFC3339Nano),
	})
}

func (b *BridgeService) attachLiveRuntimeEvents(runtimeApp *collectorapp.App) {
	if b == nil || runtimeApp == nil {
		return
	}

	b.detachLiveRuntimeEvents()
	stop, unsubscribe := b.startRuntimeEventForwarder(runtimeApp)

	b.runtimeMu.Lock()
	b.liveEventStop = stop
	b.liveEventUnsub = unsubscribe
	b.runtimeMu.Unlock()
}

func (b *BridgeService) attachManagedRuntimeEvents(handle *managedRuntimeHandle) {
	if b == nil || handle == nil || handle.app == nil {
		return
	}

	stop, unsubscribe := b.startRuntimeEventForwarder(handle.app)

	b.runtimeMu.Lock()
	current := b.managedRuntimes[handle.deviceID]
	if current != nil {
		current.eventStop = stop
		current.eventUnsub = unsubscribe
	}
	b.runtimeMu.Unlock()
}

func (b *BridgeService) startRuntimeEventForwarder(runtimeApp *collectorapp.App) (chan struct{}, func()) {
	changes := make(chan collectorapp.RuntimeChange, liveRuntimeEventQueueSize)
	stop := make(chan struct{})
	unsubscribe := runtimeApp.SubscribeRuntimeChanges(func(change collectorapp.RuntimeChange) {
		select {
		case changes <- change:
		default:
		}
	})

	go b.forwardLiveRuntimeEvents(changes, stop)
	return stop, unsubscribe
}

func (b *BridgeService) detachLiveRuntimeEvents() {
	if b == nil {
		return
	}

	b.runtimeMu.Lock()
	stop := b.liveEventStop
	unsubscribe := b.liveEventUnsub
	b.liveEventStop = nil
	b.liveEventUnsub = nil
	b.runtimeMu.Unlock()

	if unsubscribe != nil {
		unsubscribe()
	}
	if stop != nil {
		close(stop)
	}
}

func (b *BridgeService) forwardLiveRuntimeEvents(changes <-chan collectorapp.RuntimeChange, stop <-chan struct{}) {
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}

	pendingKinds := make(map[string]struct{})
	armed := false

	flush := func() {
		if len(pendingKinds) == 0 {
			return
		}
		kinds := make([]string, 0, len(pendingKinds))
		for kind := range pendingKinds {
			kinds = append(kinds, kind)
		}
		clear(pendingKinds)
		b.emitLiveModelChanged(kinds...)
	}

	for {
		select {
		case <-stop:
			if armed {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
			}
			flush()
			return
		case change := <-changes:
			kind := strings.TrimSpace(change.Kind)
			if kind == "" {
				continue
			}
			pendingKinds[kind] = struct{}{}
			if armed {
				continue
			}
			timer.Reset(liveRuntimeEventDebounce)
			armed = true
		case <-timer.C:
			armed = false
			flush()
		}
	}
}
