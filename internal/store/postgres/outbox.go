package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"genie-edgecloud-platform/internal/core"
)

func (s *Store) CreateTaskWithLogsAndOutbox(ctx context.Context, task core.Task, logs []core.TaskLog, events []core.OutboxEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := insertTaskTx(ctx, tx, task); err != nil {
		return err
	}
	if err := insertTaskLogsTx(ctx, tx, logs); err != nil {
		return err
	}
	if err := insertOutboxEventsTx(ctx, tx, events); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *Store) UpdateTaskWithLogsAndOutbox(ctx context.Context, task core.Task, logs []core.TaskLog, events []core.OutboxEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := updateTaskTx(ctx, tx, task); err != nil {
		return err
	}
	if err := insertTaskLogsTx(ctx, tx, logs); err != nil {
		return err
	}
	if err := insertOutboxEventsTx(ctx, tx, events); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *Store) UpdateTaskNodeWithLogsAndOutbox(ctx context.Context, task core.Task, node core.Node, logs []core.TaskLog, events []core.OutboxEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := updateTaskTx(ctx, tx, task); err != nil {
		return err
	}
	if err := updateNodeTx(ctx, tx, node); err != nil {
		return err
	}
	if err := insertTaskLogsTx(ctx, tx, logs); err != nil {
		return err
	}
	if err := insertOutboxEventsTx(ctx, tx, events); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

type OutboxRepository struct {
	db *sql.DB
}

func NewOutboxRepository(db *sql.DB) *OutboxRepository {
	return &OutboxRepository{db: db}
}

func (r *OutboxRepository) ClaimPending(ctx context.Context, limit int, leaseTTL time.Duration) ([]core.OutboxEvent, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	leaseCutoff := time.Now().UTC().Add(-leaseTTL)
	rows, err := tx.QueryContext(ctx, `
		WITH picked AS (
			SELECT id
			FROM outbox_events
			WHERE dispatched_at IS NULL
			  AND available_at <= NOW()
			  AND (processing_at IS NULL OR processing_at < $2)
			ORDER BY created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox_events o
		SET processing_at = NOW(),
		    attempts = o.attempts + 1
		FROM picked
		WHERE o.id = picked.id
		RETURNING o.id, o.event_type, o.payload, o.attempts, o.available_at, o.created_at, o.processing_at, o.dispatched_at, o.last_error
	`, limit, leaseCutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []core.OutboxEvent
	for rows.Next() {
		var event core.OutboxEvent
		var processingAt, dispatchedAt sql.NullTime
		if err := rows.Scan(&event.ID, &event.EventType, &event.Payload, &event.Attempts, &event.AvailableAt, &event.CreatedAt, &processingAt, &dispatchedAt, &event.LastError); err != nil {
			return nil, err
		}
		if processingAt.Valid {
			event.ProcessingAt = &processingAt.Time
		}
		if dispatchedAt.Valid {
			event.DispatchedAt = &dispatchedAt.Time
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return events, nil
}

func (r *OutboxRepository) MarkDispatched(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET dispatched_at = NOW(),
		    processing_at = NULL,
		    last_error = ''
		WHERE id = $1
	`, id)
	return err
}

func (r *OutboxRepository) Reschedule(ctx context.Context, id string, availableAt time.Time, lastError string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE outbox_events
		SET available_at = $2,
		    processing_at = NULL,
		    last_error = $3
		WHERE id = $1
	`, id, availableAt, lastError)
	return err
}

func insertOutboxEventsTx(ctx context.Context, tx *sql.Tx, events []core.OutboxEvent) error {
	for _, event := range events {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO outbox_events (
				id, event_type, payload, attempts, available_at, created_at, processing_at, dispatched_at, last_error
			)
			VALUES ($1, $2, $3::jsonb, $4, $5, $6, $7, $8, $9)
		`, event.ID, event.EventType, string(event.Payload), event.Attempts, event.AvailableAt, event.CreatedAt, nullableTime(event.ProcessingAt), nullableTime(event.DispatchedAt), event.LastError); err != nil {
			return err
		}
	}
	return nil
}
