package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/observability/metrics"
	pgstore "genie-edgecloud-platform/internal/store/postgres"
)

type Dispatcher interface {
	Enqueue(string) error
	Cancel(string) error
}

type Relay struct {
	cfg        config.Config
	repository *pgstore.OutboxRepository
	dispatcher Dispatcher
}

func NewRelay(cfg config.Config, repository *pgstore.OutboxRepository, dispatcher Dispatcher) *Relay {
	return &Relay{
		cfg:        cfg,
		repository: repository,
		dispatcher: dispatcher,
	}
}

func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.OutboxPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.flushBatch(ctx)
		}
	}
}

func (r *Relay) flushBatch(ctx context.Context) {
	events, err := r.repository.ClaimPending(ctx, r.cfg.OutboxBatchSize, r.cfg.OutboxLeaseTTL)
	if err != nil {
		return
	}
	for _, event := range events {
		if err := r.dispatch(ctx, event); err != nil {
			delay := retryDelay(r.cfg, event.Attempts)
			_ = r.repository.Reschedule(ctx, event.ID, time.Now().UTC().Add(delay), err.Error())
			continue
		}
		metrics.IncOutboxDispatch(event.EventType)
		_ = r.repository.MarkDispatched(ctx, event.ID)
	}
}

func (r *Relay) dispatch(ctx context.Context, event core.OutboxEvent) error {
	var payload struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}
	switch event.EventType {
	case core.OutboxEventTaskEnqueue:
		return r.dispatcher.Enqueue(payload.TaskID)
	case core.OutboxEventTaskCancel:
		return r.dispatcher.Cancel(payload.TaskID)
	default:
		return fmt.Errorf("unknown outbox event type: %s", event.EventType)
	}
}

func retryDelay(cfg config.Config, attempts int) time.Duration {
	if attempts <= 1 {
		return cfg.RetryBaseDelay
	}
	delay := cfg.RetryBaseDelay
	for i := 1; i < attempts; i++ {
		delay *= 2
		if delay >= cfg.RetryMaxDelay {
			return cfg.RetryMaxDelay
		}
	}
	if delay > cfg.RetryMaxDelay {
		return cfg.RetryMaxDelay
	}
	return delay
}
