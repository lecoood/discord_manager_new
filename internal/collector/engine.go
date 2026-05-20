package collector

import (
	"sync"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type Engine struct {
	logger *logging.Logger

	mu      sync.RWMutex
	state   model.CollectorState
	history []model.StateTransition
}

func NewEngine(logger *logging.Logger) *Engine {
	return &Engine{
		logger: logger,
		state:  model.CollectorStateInit,
	}
}

func (e *Engine) State() model.CollectorState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state
}

func (e *Engine) History() []model.StateTransition {
	e.mu.RLock()
	defer e.mu.RUnlock()

	out := make([]model.StateTransition, len(e.history))
	copy(out, e.history)
	return out
}

func (e *Engine) Transition(next model.CollectorState, reason string, kv ...any) {
	e.mu.Lock()
	prev := e.state
	if prev == next && reason == "" {
		e.mu.Unlock()
		return
	}

	e.state = next
	e.history = append(e.history, model.StateTransition{
		Time:   time.Now(),
		From:   prev,
		To:     next,
		Reason: reason,
	})
	e.mu.Unlock()

	fields := []any{
		"from", prev,
		"to", next,
		"reason", reason,
	}
	fields = append(fields, kv...)
	e.logger.Info("collector", "collector state changed", fields...)
}
