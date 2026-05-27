package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type Store struct {
	db *sql.DB
}

func NewStore(ctx context.Context, databaseURL string) (*Store, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) DB() *sql.DB {
	return s.db
}

func (s *Store) CreateUser(ctx context.Context, user core.User) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, user.ID, user.Username, user.PasswordHash, user.Role, user.CreatedAt)
	return mapPGError(err, "username already exists")
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (core.User, error) {
	var user core.User
	err := s.db.QueryRowContext(ctx, `
		SELECT id, username, password_hash, role, created_at
		FROM users
		WHERE username = $1
	`, username).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.Role, &user.CreatedAt)
	if err != nil {
		return core.User{}, mapNotFound(err, "user not found")
	}
	return user, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (core.User, error) {
	var user core.User
	err := s.db.QueryRowContext(ctx, `
		SELECT id, username, password_hash, role, created_at
		FROM users
		WHERE id = $1
	`, id).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.Role, &user.CreatedAt)
	if err != nil {
		return core.User{}, mapNotFound(err, "user not found")
	}
	return user, nil
}

func (s *Store) CreateWorkspace(ctx context.Context, workspace core.Workspace, member core.WorkspaceMember) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workspaces (id, name, owner_id, created_at)
		VALUES ($1, $2, $3, $4)
	`, workspace.ID, workspace.Name, workspace.OwnerID, workspace.CreatedAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workspace_members (id, workspace_id, user_id, role, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, member.ID, member.WorkspaceID, member.UserID, member.Role, member.CreatedAt); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *Store) ListWorkspacesByUser(ctx context.Context, userID string) ([]core.Workspace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT w.id, w.name, w.owner_id, w.created_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON wm.workspace_id = w.id
		WHERE wm.user_id = $1
		ORDER BY w.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []core.Workspace
	for rows.Next() {
		var item core.Workspace
		if err := rows.Scan(&item.ID, &item.Name, &item.OwnerID, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) UserInWorkspace(ctx context.Context, workspaceID, userID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM workspace_members
			WHERE workspace_id = $1 AND user_id = $2
		)
	`, workspaceID, userID).Scan(&exists)
	return exists, err
}

func (s *Store) GetWorkspace(ctx context.Context, workspaceID string) (core.Workspace, error) {
	var workspace core.Workspace
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, owner_id, created_at
		FROM workspaces
		WHERE id = $1
	`, workspaceID).Scan(&workspace.ID, &workspace.Name, &workspace.OwnerID, &workspace.CreatedAt)
	if err != nil {
		return core.Workspace{}, mapNotFound(err, "workspace not found")
	}
	return workspace, nil
}

func (s *Store) CreateNode(ctx context.Context, node core.Node) error {
	tags, err := json.Marshal(emptyStringMap(node.Tags))
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO nodes (
			id, name, node_type, region, status, tags,
			cpu_total, cpu_used, memory_total_mb, memory_used_mb,
			security_level, agent_token, last_heartbeat, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`,
		node.ID, node.Name, node.NodeType, node.Region, node.Status, string(tags),
		node.CPUQuota, node.CPUUsed, node.MemoryQuotaMB, node.MemoryUsedMB,
		node.SecurityLevel, node.AgentToken, node.LastHeartbeat, node.CreatedAt, node.UpdatedAt,
	)
	return err
}

func (s *Store) UpdateNode(ctx context.Context, node core.Node) error {
	tags, err := json.Marshal(emptyStringMap(node.Tags))
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `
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

func (s *Store) GetNode(ctx context.Context, nodeID string) (core.Node, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, node_type, region, status, tags,
			cpu_total, cpu_used, memory_total_mb, memory_used_mb,
			security_level, agent_token, last_heartbeat, created_at, updated_at
		FROM nodes
		WHERE id = $1
	`, nodeID)
	node, err := scanNode(row)
	if err != nil {
		return core.Node{}, mapNotFound(err, "node not found")
	}
	return node, nil
}

func (s *Store) ListNodes(ctx context.Context) ([]core.Node, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, node_type, region, status, tags,
			cpu_total, cpu_used, memory_total_mb, memory_used_mb,
			security_level, agent_token, last_heartbeat, created_at, updated_at
		FROM nodes
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []core.Node
	for rows.Next() {
		node, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, node)
	}
	return items, rows.Err()
}

func (s *Store) CreateTask(ctx context.Context, task core.Task) error {
	return insertTaskTx(ctx, s.db, task)
}

func (s *Store) UpdateTask(ctx context.Context, task core.Task) error {
	return updateTaskTx(ctx, s.db, task)
}

func (s *Store) GetTask(ctx context.Context, taskID string) (core.Task, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, workspace_id, task_name, task_spec, target_policy, priority,
			status, created_by, assigned_node, result, created_at, updated_at
		FROM tasks
		WHERE id = $1
	`, taskID)
	task, err := scanTask(row)
	if err != nil {
		return core.Task{}, mapNotFound(err, "task not found")
	}
	return task, nil
}

func (s *Store) ListTasksByWorkspace(ctx context.Context, workspaceID string) ([]core.Task, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, workspace_id, task_name, task_spec, target_policy, priority,
			status, created_by, assigned_node, result, created_at, updated_at
		FROM tasks
		WHERE workspace_id = $1
		ORDER BY created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []core.Task
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, task)
	}
	return items, rows.Err()
}

func (s *Store) EnqueueTaskForNode(ctx context.Context, nodeID, taskID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO node_task_queue (node_id, task_id, created_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (task_id) DO NOTHING
	`, nodeID, taskID, time.Now().UTC())
	return err
}

func (s *Store) ClaimTaskForNode(ctx context.Context, nodeID string) (core.Task, core.TaskRun, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.Task{}, core.TaskRun{}, false, err
	}
	defer tx.Rollback()

	for {
		var queueID int64
		var taskID string
		err := tx.QueryRowContext(ctx, `
			SELECT id, task_id
			FROM node_task_queue
			WHERE node_id = $1
			ORDER BY id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		`, nodeID).Scan(&queueID, &taskID)
		if errors.Is(err, sql.ErrNoRows) {
			if err := tx.Commit(); err != nil {
				return core.Task{}, core.TaskRun{}, false, err
			}
			return core.Task{}, core.TaskRun{}, false, nil
		}
		if err != nil {
			return core.Task{}, core.TaskRun{}, false, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM node_task_queue WHERE id = $1`, queueID); err != nil {
			return core.Task{}, core.TaskRun{}, false, err
		}

		task, err := getTaskByIDTx(ctx, tx, taskID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return core.Task{}, core.TaskRun{}, false, err
		}
		if task.AssignedNode != nodeID || task.Status == core.TaskStatusCanceled {
			continue
		}

		run, err := getTaskRunByTaskIDTx(ctx, tx, taskID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return core.Task{}, core.TaskRun{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return core.Task{}, core.TaskRun{}, false, err
		}
		return task, run, true, nil
	}
}

func (s *Store) UpsertTaskRun(ctx context.Context, run core.TaskRun) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO task_runs (
			id, task_id, node_id, status, start_time, end_time, retry_count, error_message
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (task_id) DO UPDATE
		SET id = EXCLUDED.id,
			node_id = EXCLUDED.node_id,
			status = EXCLUDED.status,
			start_time = EXCLUDED.start_time,
			end_time = EXCLUDED.end_time,
			retry_count = EXCLUDED.retry_count,
			error_message = EXCLUDED.error_message
	`,
		run.ID, run.TaskID, run.NodeID, run.Status,
		run.StartTime, nullableTime(run.EndTime), run.RetryCount, run.ErrorMessage,
	)
	return err
}

func (s *Store) GetTaskRunByTaskID(ctx context.Context, taskID string) (core.TaskRun, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, task_id, node_id, status, start_time, end_time, retry_count, error_message
		FROM task_runs
		WHERE task_id = $1
	`, taskID)
	run, err := scanTaskRun(row)
	if err != nil {
		return core.TaskRun{}, mapNotFound(err, "task run not found")
	}
	return run, nil
}

func (s *Store) AppendTaskLog(ctx context.Context, logEntry core.TaskLog) error {
	return insertTaskLogsTx(ctx, s.db, []core.TaskLog{logEntry})
}

func (s *Store) ListTaskLogs(ctx context.Context, taskID string) ([]core.TaskLog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, task_id, run_id, log_content, created_at
		FROM task_logs
		WHERE task_id = $1
		ORDER BY created_at ASC
	`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []core.TaskLog
	for rows.Next() {
		var item core.TaskLog
		var runID sql.NullString
		if err := rows.Scan(&item.ID, &item.TaskID, &runID, &item.LogContent, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.RunID = runID.String
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) UpsertCodeAgentSession(ctx context.Context, session core.CodeAgentSession) error {
	contextBundle, err := json.Marshal(emptyMap(session.ContextBundle))
	if err != nil {
		return err
	}
	rawState, err := json.Marshal(emptyMap(session.RawState))
	if err != nil {
		return err
	}
	summary, err := json.Marshal(emptyMap(session.Summary))
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO code_agent_sessions (
			id, task_id, run_id, role, provider, provider_session_id, status,
			workspace, repo_dir, context_bundle, raw_state, summary,
			started_at, finished_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, $13, $14, $15, $16)
		ON CONFLICT (id) DO UPDATE
		SET task_id = EXCLUDED.task_id,
			run_id = EXCLUDED.run_id,
			role = EXCLUDED.role,
			provider = EXCLUDED.provider,
			provider_session_id = EXCLUDED.provider_session_id,
			status = EXCLUDED.status,
			workspace = EXCLUDED.workspace,
			repo_dir = EXCLUDED.repo_dir,
			context_bundle = EXCLUDED.context_bundle,
			raw_state = EXCLUDED.raw_state,
			summary = EXCLUDED.summary,
			started_at = EXCLUDED.started_at,
			finished_at = EXCLUDED.finished_at,
			created_at = EXCLUDED.created_at,
			updated_at = EXCLUDED.updated_at
	`,
		session.ID, session.TaskID, session.RunID, session.Role, session.Provider, session.ProviderSessionID, session.Status,
		session.Workspace, session.RepoDir, string(contextBundle), string(rawState), string(summary),
		nullableTime(session.StartedAt), nullableTime(session.FinishedAt), session.CreatedAt, session.UpdatedAt,
	)
	return err
}

func (s *Store) ListCodeAgentSessionsByTask(ctx context.Context, taskID string) ([]core.CodeAgentSession, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, task_id, run_id, role, provider, provider_session_id, status,
		       workspace, repo_dir, context_bundle, raw_state, summary,
		       started_at, finished_at, created_at, updated_at
		FROM code_agent_sessions
		WHERE task_id = $1
		ORDER BY created_at ASC
	`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []core.CodeAgentSession
	for rows.Next() {
		var item core.CodeAgentSession
		var contextBundle, rawState, summary []byte
		var startedAt, finishedAt sql.NullTime
		if err := rows.Scan(
			&item.ID, &item.TaskID, &item.RunID, &item.Role, &item.Provider, &item.ProviderSessionID, &item.Status,
			&item.Workspace, &item.RepoDir, &contextBundle, &rawState, &summary,
			&startedAt, &finishedAt, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if startedAt.Valid {
			item.StartedAt = &startedAt.Time
		}
		if finishedAt.Valid {
			item.FinishedAt = &finishedAt.Time
		}
		if err := json.Unmarshal(contextBundle, &item.ContextBundle); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rawState, &item.RawState); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(summary, &item.Summary); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func getTaskByIDTx(ctx context.Context, tx *sql.Tx, taskID string) (core.Task, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id, workspace_id, task_name, task_spec, target_policy, priority,
			status, created_by, assigned_node, result, created_at, updated_at
		FROM tasks
		WHERE id = $1
	`, taskID)
	return scanTask(row)
}

func getTaskRunByTaskIDTx(ctx context.Context, tx *sql.Tx, taskID string) (core.TaskRun, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id, task_id, node_id, status, start_time, end_time, retry_count, error_message
		FROM task_runs
		WHERE task_id = $1
	`, taskID)
	return scanTaskRun(row)
}

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanNode(row scanner) (core.Node, error) {
	var node core.Node
	var tagsRaw []byte
	if err := row.Scan(
		&node.ID, &node.Name, &node.NodeType, &node.Region, &node.Status, &tagsRaw,
		&node.CPUQuota, &node.CPUUsed, &node.MemoryQuotaMB, &node.MemoryUsedMB,
		&node.SecurityLevel, &node.AgentToken, &node.LastHeartbeat, &node.CreatedAt, &node.UpdatedAt,
	); err != nil {
		return core.Node{}, err
	}
	if len(tagsRaw) > 0 {
		if err := json.Unmarshal(tagsRaw, &node.Tags); err != nil {
			return core.Node{}, err
		}
	}
	return node, nil
}

func scanTask(row scanner) (core.Task, error) {
	var task core.Task
	var specRaw []byte
	var assignedNode sql.NullString
	if err := row.Scan(
		&task.ID, &task.WorkspaceID, &task.TaskName, &specRaw, &task.TargetPolicy, &task.Priority,
		&task.Status, &task.CreatedBy, &assignedNode, &task.Result, &task.CreatedAt, &task.UpdatedAt,
	); err != nil {
		return core.Task{}, err
	}
	task.AssignedNode = assignedNode.String
	if err := json.Unmarshal(specRaw, &task.TaskSpec); err != nil {
		return core.Task{}, err
	}
	task.TaskSpec.RequiredTags = emptyStringMap(task.TaskSpec.RequiredTags)
	return task, nil
}

func scanTaskRun(row scanner) (core.TaskRun, error) {
	var run core.TaskRun
	var endTime sql.NullTime
	if err := row.Scan(
		&run.ID, &run.TaskID, &run.NodeID, &run.Status, &run.StartTime, &endTime, &run.RetryCount, &run.ErrorMessage,
	); err != nil {
		return core.TaskRun{}, err
	}
	if endTime.Valid {
		run.EndTime = &endTime.Time
	}
	return run, nil
}

func nullableString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func nullableTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *value, Valid: true}
}

func emptyStringMap(value map[string]string) map[string]string {
	if len(value) == 0 {
		return map[string]string{}
	}
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make(map[string]string, len(value))
	for _, key := range keys {
		result[key] = value[key]
	}
	return result
}

func emptyMap(value map[string]interface{}) map[string]interface{} {
	if len(value) == 0 {
		return map[string]interface{}{}
	}
	result := make(map[string]interface{}, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func mapNotFound(err error, message string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.NotFound(message)
	}
	return err
}

func mapPGError(err error, conflictMessage string) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperr.Conflict(conflictMessage)
	}
	return err
}
