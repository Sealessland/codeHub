package postgres

import (
	"context"
	"database/sql"
	"encoding/json"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
)

type execer interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}

func insertTaskTx(ctx context.Context, exec execer, task core.Task) error {
	spec, err := json.Marshal(task.TaskSpec)
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
		INSERT INTO tasks (
			id, workspace_id, task_name, task_spec, target_policy, priority,
			status, created_by, assigned_node, result, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11, $12)
	`,
		task.ID, task.WorkspaceID, task.TaskName, string(spec), task.TargetPolicy, task.Priority,
		task.Status, task.CreatedBy, nullableString(task.AssignedNode), task.Result, task.CreatedAt, task.UpdatedAt,
	)
	return err
}

func updateTaskTx(ctx context.Context, exec execer, task core.Task) error {
	spec, err := json.Marshal(task.TaskSpec)
	if err != nil {
		return err
	}
	result, err := exec.ExecContext(ctx, `
		UPDATE tasks
		SET workspace_id = $2,
			task_name = $3,
			task_spec = $4::jsonb,
			target_policy = $5,
			priority = $6,
			status = $7,
			created_by = $8,
			assigned_node = $9,
			result = $10,
			created_at = $11,
			updated_at = $12
		WHERE id = $1
	`,
		task.ID, task.WorkspaceID, task.TaskName, string(spec), task.TargetPolicy, task.Priority,
		task.Status, task.CreatedBy, nullableString(task.AssignedNode), task.Result, task.CreatedAt, task.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return apperr.NotFound("task not found")
	}
	return nil
}

func insertTaskLogsTx(ctx context.Context, exec execer, logs []core.TaskLog) error {
	for _, logEntry := range logs {
		if _, err := exec.ExecContext(ctx, `
			INSERT INTO task_logs (id, task_id, run_id, log_content, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, logEntry.ID, logEntry.TaskID, nullableString(logEntry.RunID), logEntry.LogContent, logEntry.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

func updateNodeTx(ctx context.Context, exec execer, node core.Node) error {
	tags, err := json.Marshal(emptyStringMap(node.Tags))
	if err != nil {
		return err
	}
	result, err := exec.ExecContext(ctx, `
		UPDATE nodes
		SET name = $2,
			node_type = $3,
			region = $4,
			status = $5,
			tags = $6::jsonb,
			cpu_total = $7,
			cpu_used = $8,
			memory_total_mb = $9,
			memory_used_mb = $10,
			security_level = $11,
			agent_token = $12,
			last_heartbeat = $13,
			created_at = $14,
			updated_at = $15
		WHERE id = $1
	`,
		node.ID, node.Name, node.NodeType, node.Region, node.Status, string(tags),
		node.CPUQuota, node.CPUUsed, node.MemoryQuotaMB, node.MemoryUsedMB,
		node.SecurityLevel, node.AgentToken, node.LastHeartbeat, node.CreatedAt, node.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return apperr.NotFound("node not found")
	}
	return nil
}
