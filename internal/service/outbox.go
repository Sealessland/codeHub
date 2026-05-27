package service

import (
	"context"

	"genie-edgecloud-platform/internal/core"
)

type TaskOutboxStore interface {
	CreateTaskWithLogsAndOutbox(context.Context, core.Task, []core.TaskLog, []core.OutboxEvent) error
	UpdateTaskWithLogsAndOutbox(context.Context, core.Task, []core.TaskLog, []core.OutboxEvent) error
	UpdateTaskNodeWithLogsAndOutbox(context.Context, core.Task, core.Node, []core.TaskLog, []core.OutboxEvent) error
}
