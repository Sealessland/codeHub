package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/security/cryptoutil"
)

type TaskService struct {
	store      Store
	dispatcher Dispatcher
	secretKey  string
}

func NewTaskService(store Store, dispatcher Dispatcher, secretKey string) *TaskService {
	return &TaskService{store: store, dispatcher: dispatcher, secretKey: secretKey}
}

type CreateTaskInput struct {
	WorkspaceID    string
	TaskName       string
	TargetPolicy   string
	Priority       int
	TaskType       string
	AgentType      string
	RepoURL        string
	BaseBranch     string
	Workdir        string
	Instruction    string
	TestCommand    string
	ReviewRequired bool
	ModelName      string
	InputURI       string
	Resource       core.ResourceRequest
	Runtime        core.RuntimeSpec
	RequiredTags   map[string]string
	SecurityLevel  string
	SecretEnv      map[string]string
	CreatedBy      string
}

func (s *TaskService) Create(ctx context.Context, input CreateTaskInput) (core.Task, error) {
	if strings.TrimSpace(input.TaskName) == "" {
		return core.Task{}, apperr.Validation("task_name is required")
	}
	if input.TargetPolicy == "" {
		input.TargetPolicy = core.TargetAuto
	}
	switch input.TargetPolicy {
	case core.TargetAuto, core.TargetCloud, core.TargetEdge:
	default:
		return core.Task{}, apperr.Validation("target_policy must be auto, cloud, or edge")
	}
	if input.Resource.CPU <= 0 || input.Resource.MemoryMB <= 0 {
		return core.Task{}, apperr.Validation("resource cpu and memory_mb must be positive")
	}
	if strings.TrimSpace(input.Runtime.Type) == "" {
		return core.Task{}, apperr.Validation("runtime type is required")
	}
	if strings.TrimSpace(input.Runtime.Command) == "" && strings.TrimSpace(input.AgentType) == "" {
		return core.Task{}, apperr.Validation("runtime command or agent_type is required")
	}
	now := time.Now().UTC()
	encryptedSecrets, err := s.encryptSecrets(input.SecretEnv)
	if err != nil {
		return core.Task{}, err
	}
	task := core.Task{
		ID:           newID("task"),
		WorkspaceID:  input.WorkspaceID,
		TaskName:     strings.TrimSpace(input.TaskName),
		TargetPolicy: input.TargetPolicy,
		Priority:     input.Priority,
		Status:       core.TaskStatusPending,
		CreatedBy:    input.CreatedBy,
		TaskSpec: core.TaskSpec{
			TaskType:           strings.TrimSpace(input.TaskType),
			AgentType:          strings.TrimSpace(input.AgentType),
			RepoURL:            strings.TrimSpace(input.RepoURL),
			BaseBranch:         strings.TrimSpace(input.BaseBranch),
			Workdir:            strings.TrimSpace(input.Workdir),
			Instruction:        strings.TrimSpace(input.Instruction),
			TestCommand:        strings.TrimSpace(input.TestCommand),
			ReviewRequired:     input.ReviewRequired,
			ModelName:          strings.TrimSpace(input.ModelName),
			InputURI:           strings.TrimSpace(input.InputURI),
			Resource:           input.Resource,
			Runtime:            input.Runtime,
			RequiredTags:       cloneStringMap(input.RequiredTags),
			SecurityLevel:      normalizeSecurityLevel(input.SecurityLevel),
			SecretEnvEncrypted: encryptedSecrets,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	initialLog := core.TaskLog{
		ID:         newID("log"),
		TaskID:     task.ID,
		LogContent: "task accepted and queued for scheduling",
		CreatedAt:  now,
	}
	if txStore, ok := s.store.(TaskOutboxStore); ok {
		payload, err := json.Marshal(map[string]string{"task_id": task.ID})
		if err != nil {
			return core.Task{}, apperr.Internal("failed to marshal outbox payload")
		}
		if err := txStore.CreateTaskWithLogsAndOutbox(ctx, task, []core.TaskLog{initialLog}, []core.OutboxEvent{
			{
				ID:          newID("outbox"),
				EventType:   core.OutboxEventTaskEnqueue,
				Payload:     payload,
				Attempts:    0,
				AvailableAt: now,
				CreatedAt:   now,
			},
		}); err != nil {
			return core.Task{}, err
		}
		return task, nil
	}
	if err := s.store.CreateTask(ctx, task); err != nil {
		return core.Task{}, err
	}
	_ = s.store.AppendTaskLog(ctx, initialLog)
	if err := s.dispatcher.Enqueue(task.ID); err != nil {
		task.Result = "task enqueue failed"
		task.UpdatedAt = time.Now().UTC()
		_ = s.store.UpdateTask(ctx, task)
		_ = s.store.AppendTaskLog(ctx, core.TaskLog{
			ID:         newID("log"),
			TaskID:     task.ID,
			LogContent: "task enqueue failed: " + err.Error(),
			CreatedAt:  time.Now().UTC(),
		})
		return core.Task{}, apperr.Internal("failed to enqueue task")
	}
	return task, nil
}

func (s *TaskService) ListByWorkspace(ctx context.Context, workspaceID string) ([]core.Task, error) {
	return s.store.ListTasksByWorkspace(ctx, workspaceID)
}

func (s *TaskService) Get(ctx context.Context, taskID string) (core.Task, core.TaskRun, error) {
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return core.Task{}, core.TaskRun{}, err
	}
	run, err := s.store.GetTaskRunByTaskID(ctx, taskID)
	if err != nil {
		if apperr.Code(err) == "not_found" {
			return task, core.TaskRun{}, nil
		}
		return core.Task{}, core.TaskRun{}, err
	}
	return task, run, nil
}

func (s *TaskService) Cancel(ctx context.Context, taskID string) (core.Task, error) {
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return core.Task{}, err
	}
	if core.IsTaskTerminal(task.Status) {
		return core.Task{}, apperr.Conflict("task already finished")
	}
	task.Status = core.TaskStatusCanceled
	task.UpdatedAt = time.Now().UTC()
	cancelLog := core.TaskLog{
		ID:         newID("log"),
		TaskID:     task.ID,
		LogContent: "task canceled by user",
		CreatedAt:  time.Now().UTC(),
	}
	var releaseNode core.Node
	var hasNode bool
	if task.AssignedNode != "" {
		if node, nodeErr := s.store.GetNode(ctx, task.AssignedNode); nodeErr == nil {
			releaseNode = node
			releaseNode.CPUUsed -= task.TaskSpec.Resource.CPU
			if releaseNode.CPUUsed < 0 {
				releaseNode.CPUUsed = 0
			}
			releaseNode.MemoryUsedMB -= task.TaskSpec.Resource.MemoryMB
			if releaseNode.MemoryUsedMB < 0 {
				releaseNode.MemoryUsedMB = 0
			}
			releaseNode.Status = core.NodeStatusOnline
			releaseNode.UpdatedAt = time.Now().UTC()
			hasNode = true
		}
	}
	if txStore, ok := s.store.(TaskOutboxStore); ok {
		payload, err := json.Marshal(map[string]string{"task_id": task.ID})
		if err != nil {
			return core.Task{}, apperr.Internal("failed to marshal outbox payload")
		}
		events := []core.OutboxEvent{
			{
				ID:          newID("outbox"),
				EventType:   core.OutboxEventTaskCancel,
				Payload:     payload,
				Attempts:    0,
				AvailableAt: time.Now().UTC(),
				CreatedAt:   time.Now().UTC(),
			},
		}
		if hasNode {
			if err := txStore.UpdateTaskNodeWithLogsAndOutbox(ctx, task, releaseNode, []core.TaskLog{cancelLog}, events); err != nil {
				return core.Task{}, err
			}
		} else {
			if err := txStore.UpdateTaskWithLogsAndOutbox(ctx, task, []core.TaskLog{cancelLog}, events); err != nil {
				return core.Task{}, err
			}
		}
	} else {
		if err := s.store.UpdateTask(ctx, task); err != nil {
			return core.Task{}, err
		}
		_ = s.store.AppendTaskLog(ctx, cancelLog)
		if hasNode {
			_ = releaseNodeResources(ctx, s.store, releaseNode, task)
		}
	}
	if _, ok := s.store.(TaskOutboxStore); ok {
		return task, nil
	}
	if err := s.dispatcher.Cancel(task.ID); err != nil {
		_ = s.store.AppendTaskLog(ctx, core.TaskLog{
			ID:         newID("log"),
			TaskID:     task.ID,
			LogContent: "task cancel enqueue failed: " + err.Error(),
			CreatedAt:  time.Now().UTC(),
		})
	}
	return task, nil
}

func (s *TaskService) Logs(ctx context.Context, taskID string) ([]core.TaskLog, error) {
	if _, err := s.store.GetTask(ctx, taskID); err != nil {
		return nil, err
	}
	return s.store.ListTaskLogs(ctx, taskID)
}

func (s *TaskService) encryptSecrets(secretEnv map[string]string) (map[string]string, error) {
	if len(secretEnv) == 0 {
		return nil, nil
	}
	if s.secretKey == "" {
		return nil, apperr.Validation("task secret key is not configured")
	}
	encrypted, err := cryptoutil.EncryptStringMap(s.secretKey, secretEnv)
	if err != nil {
		return nil, apperr.Internal("failed to encrypt task secrets")
	}
	return encrypted, nil
}
