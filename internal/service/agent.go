package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
)

type AgentService struct {
	store          Store
	bootstrapToken string
}

type AgentRegisterInput struct {
	BootstrapToken string
	Name           string
	Region         string
	Tags           map[string]string
	CPUQuota       int
	MemoryQuotaMB  int
	SecurityLevel  string
}

type AgentHeartbeatInput struct {
	NodeID       string
	AgentToken   string
	CPUUsed      int
	MemoryUsedMB int
}

type AgentTaskResultInput struct {
	NodeID       string
	AgentToken   string
	TaskID       string
	RunID        string
	Status       string
	Result       string
	ErrorMessage string
	Logs         []string
}

func NewAgentService(store Store, bootstrapToken string) *AgentService {
	return &AgentService{store: store, bootstrapToken: bootstrapToken}
}

func (s *AgentService) Register(ctx context.Context, input AgentRegisterInput) (core.Node, string, error) {
	if strings.TrimSpace(input.BootstrapToken) != s.bootstrapToken {
		return core.Node{}, "", apperr.Unauthorized("invalid agent bootstrap token")
	}
	if strings.TrimSpace(input.Name) == "" {
		return core.Node{}, "", apperr.Validation("agent name is required")
	}
	if input.CPUQuota <= 0 || input.MemoryQuotaMB <= 0 {
		return core.Node{}, "", apperr.Validation("agent resources must be positive")
	}
	now := time.Now().UTC()
	token := newSecret()
	node := core.Node{
		ID:            newID("node"),
		Name:          strings.TrimSpace(input.Name),
		NodeType:      core.NodeTypeEdge,
		Region:        strings.TrimSpace(input.Region),
		Status:        core.NodeStatusOnline,
		Tags:          cloneStringMap(input.Tags),
		CPUQuota:      input.CPUQuota,
		MemoryQuotaMB: input.MemoryQuotaMB,
		LastHeartbeat: now,
		SecurityLevel: normalizeSecurityLevel(input.SecurityLevel),
		AgentToken:    token,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.store.CreateNode(ctx, node); err != nil {
		return core.Node{}, "", err
	}
	return node, token, nil
}

func (s *AgentService) Heartbeat(ctx context.Context, input AgentHeartbeatInput) (core.Node, error) {
	node, err := s.authenticateNode(ctx, input.NodeID, input.AgentToken)
	if err != nil {
		return core.Node{}, err
	}
	node.CPUUsed = input.CPUUsed
	node.MemoryUsedMB = input.MemoryUsedMB
	node.LastHeartbeat = time.Now().UTC()
	if node.Status == core.NodeStatusOffline || node.Status == core.NodeStatusUnhealthy {
		node.Status = core.NodeStatusOnline
	}
	node.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateNode(ctx, node); err != nil {
		return core.Node{}, err
	}
	return node, nil
}

func (s *AgentService) ClaimTask(ctx context.Context, nodeID, agentToken string) (core.Task, core.TaskRun, bool, error) {
	node, err := s.authenticateNode(ctx, nodeID, agentToken)
	if err != nil {
		return core.Task{}, core.TaskRun{}, false, err
	}
	if node.NodeType != core.NodeTypeEdge {
		return core.Task{}, core.TaskRun{}, false, apperr.Forbidden("only edge nodes can claim tasks")
	}
	task, run, ok, err := s.store.ClaimTaskForNode(ctx, nodeID)
	if err != nil || !ok {
		return task, run, ok, err
	}
	if core.IsTaskTerminal(task.Status) {
		return core.Task{}, core.TaskRun{}, false, nil
	}
	now := time.Now().UTC()
	task.Status = core.TaskStatusRunning
	task.UpdatedAt = now
	run.Status = core.TaskStatusRunning
	if run.StartTime.IsZero() {
		run.StartTime = now
	}
	if err := s.store.UpdateTask(ctx, task); err != nil {
		return core.Task{}, core.TaskRun{}, false, err
	}
	if err := s.store.UpsertTaskRun(ctx, run); err != nil {
		return core.Task{}, core.TaskRun{}, false, err
	}
	_ = s.store.AppendTaskLog(ctx, core.TaskLog{
		ID:         newID("log"),
		TaskID:     task.ID,
		RunID:      run.ID,
		LogContent: fmt.Sprintf("edge agent %s claimed task", node.Name),
		CreatedAt:  now,
	})
	return task, run, true, nil
}

func (s *AgentService) AppendTaskLog(ctx context.Context, nodeID, agentToken, taskID, runID, content string) error {
	if _, err := s.authenticateNode(ctx, nodeID, agentToken); err != nil {
		return err
	}
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task.AssignedNode != nodeID {
		return apperr.Forbidden("task not assigned to this agent")
	}
	return s.store.AppendTaskLog(ctx, core.TaskLog{
		ID:         newID("log"),
		TaskID:     taskID,
		RunID:      runID,
		LogContent: content,
		CreatedAt:  time.Now().UTC(),
	})
}

func (s *AgentService) CompleteTask(ctx context.Context, input AgentTaskResultInput) (core.Task, error) {
	node, err := s.authenticateNode(ctx, input.NodeID, input.AgentToken)
	if err != nil {
		return core.Task{}, err
	}
	task, err := s.store.GetTask(ctx, input.TaskID)
	if err != nil {
		return core.Task{}, err
	}
	if task.AssignedNode != node.ID {
		return core.Task{}, apperr.Forbidden("task not assigned to this agent")
	}
	run, err := s.store.GetTaskRunByTaskID(ctx, input.TaskID)
	if err != nil {
		return core.Task{}, err
	}
	if input.RunID != "" && run.ID != input.RunID {
		return core.Task{}, apperr.Conflict("run id mismatch")
	}
	if core.IsTaskTerminal(task.Status) && run.EndTime != nil {
		return task, nil
	}

	for _, line := range input.Logs {
		if strings.TrimSpace(line) == "" {
			continue
		}
		_ = s.store.AppendTaskLog(ctx, core.TaskLog{
			ID:         newID("log"),
			TaskID:     task.ID,
			RunID:      run.ID,
			LogContent: line,
			CreatedAt:  time.Now().UTC(),
		})
	}

	now := time.Now().UTC()
	run.EndTime = &now
	run.ErrorMessage = input.ErrorMessage
	task.UpdatedAt = now

	if task.Status == core.TaskStatusCanceled {
		run.Status = core.TaskStatusCanceled
		_ = s.store.AppendTaskLog(ctx, core.TaskLog{
			ID:         newID("log"),
			TaskID:     task.ID,
			RunID:      run.ID,
			LogContent: "agent reported completion after task was canceled; keeping canceled state",
			CreatedAt:  now,
		})
	} else {
		switch input.Status {
		case core.TaskStatusSucceeded:
			run.Status = core.TaskStatusSucceeded
			task.Status = core.TaskStatusSucceeded
		case core.TaskStatusFailed:
			run.Status = core.TaskStatusFailed
			task.Status = core.TaskStatusFailed
		default:
			return core.Task{}, apperr.Validation("status must be succeeded or failed")
		}
		task.Result = input.Result
	}

	if err := s.store.UpsertTaskRun(ctx, run); err != nil {
		return core.Task{}, err
	}
	if err := s.store.UpdateTask(ctx, task); err != nil {
		return core.Task{}, err
	}
	if err := releaseNodeResources(ctx, s.store, node, task); err != nil {
		return core.Task{}, err
	}
	return task, nil
}

func (s *AgentService) authenticateNode(ctx context.Context, nodeID, token string) (core.Node, error) {
	node, err := s.store.GetNode(ctx, nodeID)
	if err != nil {
		return core.Node{}, err
	}
	if token == "" || node.AgentToken != token {
		return core.Node{}, apperr.Unauthorized("invalid agent token")
	}
	return node, nil
}

func newSecret() string {
	buf := make([]byte, 18)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
