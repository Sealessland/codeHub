package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/observability/metrics"
)

type Scheduler struct {
	store Store
	cfg   config.Config
	state SchedulerState
	queue chan string

	mu      sync.Mutex
	running map[string]context.CancelFunc
}

func NewScheduler(store Store, cfg config.Config, state SchedulerState) *Scheduler {
	return &Scheduler{
		store:   store,
		cfg:     cfg,
		state:   state,
		queue:   make(chan string, 256),
		running: make(map[string]context.CancelFunc),
	}
}

func (s *Scheduler) Run(ctx context.Context) {
	go s.RunDispatchLoop(ctx)
	go s.RunNodeMonitor(ctx)
	go s.RunRetryPoller(ctx, s)
	<-ctx.Done()
}

func (s *Scheduler) Enqueue(taskID string) error {
	select {
	case s.queue <- taskID:
	default:
		go func() { s.queue <- taskID }()
	}
	return nil
}

func (s *Scheduler) Cancel(taskID string) error {
	s.mu.Lock()
	cancel, ok := s.running[taskID]
	s.mu.Unlock()
	if ok {
		cancel()
	}
	return nil
}

func (s *Scheduler) RunDispatchLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case taskID := <-s.queue:
			_ = s.ScheduleTask(ctx, taskID)
		}
	}
}

func (s *Scheduler) ScheduleTask(ctx context.Context, taskID string) error {
	var lockToken string
	if s.state != nil {
		token, ok, err := s.state.AcquireScheduleLock(ctx, taskID, s.cfg.ScheduleLockTTL)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		lockToken = token
		defer func() {
			_ = s.state.ReleaseScheduleLock(context.Background(), taskID, lockToken)
		}()
	}

	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		if apperr.Code(err) == "not_found" {
			return nil
		}
		return err
	}
	if core.IsTaskTerminal(task.Status) {
		if s.state != nil {
			_ = s.state.ClearRetryState(ctx, taskID)
		}
		return nil
	}
	if task.Status != core.TaskStatusPending && task.Status != core.TaskStatusWaiting {
		return nil
	}
	task.Status = core.TaskStatusScheduling
	task.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateTask(ctx, task); err != nil {
		return err
	}
	if err := s.appendTaskLog(ctx, task.ID, "", "scheduler picked task from queue"); err != nil {
		return err
	}

	node, ok := s.selectNode(ctx, task)
	if !ok {
		if err := s.handleNoEligibleNodes(ctx, task); err != nil {
			return err
		}
		return nil
	}

	run := core.TaskRun{
		ID:     newID("run"),
		TaskID: task.ID,
		NodeID: node.ID,
		Status: core.TaskStatusScheduling,
	}
	task.AssignedNode = node.ID
	task.UpdatedAt = time.Now().UTC()
	if s.state != nil {
		_ = s.state.ClearRetryState(ctx, task.ID)
	}
	nodeLockToken, ok, err := s.acquireNodeLock(ctx, node.ID)
	if err != nil {
		return err
	}
	if !ok {
		return s.handleNoEligibleNodes(ctx, task)
	}
	defer func() {
		if s.state != nil {
			_ = s.state.ReleaseNodeLock(context.Background(), node.ID, nodeLockToken)
		}
	}()
	lockedNode, err := s.store.GetNode(ctx, node.ID)
	if err != nil {
		return err
	}
	if !nodeCanRunTask(lockedNode, task) {
		return s.handleNoEligibleNodes(ctx, task)
	}
	node = lockedNode
	if err := s.store.UpsertTaskRun(ctx, run); err != nil {
		return err
	}
	if err := reserveNodeResources(ctx, s.store, node, task); err != nil {
		return err
	}

	if node.NodeType == core.NodeTypeEdge {
		task.Status = core.TaskStatusScheduling
		if err := s.store.UpdateTask(ctx, task); err != nil {
			return err
		}
		if err := s.store.EnqueueTaskForNode(ctx, node.ID, task.ID); err != nil {
			return err
		}
		if err := s.appendTaskLog(ctx, task.ID, run.ID, fmt.Sprintf("task queued for edge node %s", node.Name)); err != nil {
			return err
		}
		return nil
	}

	task.Status = core.TaskStatusRunning
	run.Status = core.TaskStatusRunning
	run.StartTime = time.Now().UTC()
	if err := s.store.UpsertTaskRun(ctx, run); err != nil {
		return err
	}
	if err := s.store.UpdateTask(ctx, task); err != nil {
		return err
	}
	if err := s.appendTaskLog(ctx, task.ID, run.ID, fmt.Sprintf("task dispatched to cloud node %s", node.Name)); err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.running[task.ID] = cancel
	s.mu.Unlock()
	go s.executeTask(runCtx, task, run, node)
	return nil
}

func (s *Scheduler) RunRetryPoller(ctx context.Context, dispatcher Dispatcher) {
	if s.state == nil || dispatcher == nil {
		return
	}
	ticker := time.NewTicker(s.cfg.RetryPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			token, ok, err := s.state.AcquireRetryPollerLock(ctx, s.cfg.RetryPollLockTTL)
			if err != nil || !ok {
				continue
			}
			ids, err := s.state.ListReadyRetries(ctx, s.cfg.RetryBatchSize, time.Now().UTC())
			_ = s.state.ReleaseRetryPollerLock(context.Background(), token)
			if err != nil {
				continue
			}
			for _, taskID := range ids {
				task, err := s.store.GetTask(ctx, taskID)
				if err != nil {
					continue
				}
				if core.IsTaskTerminal(task.Status) {
					_ = s.state.ClearRetryState(ctx, taskID)
					continue
				}
				task.Status = core.TaskStatusPending
				task.Result = ""
				task.UpdatedAt = time.Now().UTC()
				if err := s.store.UpdateTask(ctx, task); err != nil {
					continue
				}
				if err := s.appendTaskLog(ctx, task.ID, "", "retry scheduler re-queued task"); err != nil {
					continue
				}
				if err := dispatcher.Enqueue(taskID); err != nil {
					continue
				}
				_ = s.state.RemoveRetry(ctx, taskID)
			}
		}
	}
}

func (s *Scheduler) executeTask(ctx context.Context, task core.Task, run core.TaskRun, node core.Node) {
	defer func() {
		s.mu.Lock()
		delete(s.running, task.ID)
		s.mu.Unlock()
	}()

	select {
	case <-ctx.Done():
		now := time.Now().UTC()
		run.Status = core.TaskStatusCanceled
		run.EndTime = &now
		_ = s.store.UpsertTaskRun(context.Background(), run)
		task.Status = core.TaskStatusCanceled
		task.UpdatedAt = now
		task.Result = "task canceled"
		_ = s.store.UpdateTask(context.Background(), task)
		_ = s.appendTaskLog(context.Background(), task.ID, run.ID, "task execution canceled before completion")
		_ = releaseNodeResources(context.Background(), s.store, node, task)
		return
	case <-time.After(s.cfg.TaskExecutionDuration):
	}

	now := time.Now().UTC()
	if strings.Contains(strings.ToLower(task.TaskSpec.Runtime.Command), "fail") {
		run.Status = core.TaskStatusFailed
		run.ErrorMessage = "simulated command failure"
		task.Status = core.TaskStatusFailed
		task.Result = "simulated command failure"
		_ = s.appendTaskLog(context.Background(), task.ID, run.ID, "task failed: simulated command failure")
	} else {
		run.Status = core.TaskStatusSucceeded
		task.Status = core.TaskStatusSucceeded
		task.Result = fmt.Sprintf("task completed on node %s", node.Name)
		_ = s.appendTaskLog(context.Background(), task.ID, run.ID, "task completed successfully")
	}
	run.EndTime = &now
	task.UpdatedAt = now
	_ = s.store.UpsertTaskRun(context.Background(), run)
	_ = s.store.UpdateTask(context.Background(), task)
	_ = releaseNodeResources(context.Background(), s.store, node, task)
}

func (s *Scheduler) selectNode(ctx context.Context, task core.Task) (core.Node, bool) {
	nodes, err := s.store.ListNodes(ctx)
	if err != nil {
		return core.Node{}, false
	}

	var candidates []core.Node
	for _, node := range nodes {
		if node.Status != core.NodeStatusOnline && node.Status != core.NodeStatusBusy {
			continue
		}
		if task.TargetPolicy == core.TargetCloud && node.NodeType != core.NodeTypeCloud {
			continue
		}
		if task.TargetPolicy == core.TargetEdge && node.NodeType != core.NodeTypeEdge {
			continue
		}
		if core.SecurityRank(node.SecurityLevel) < core.SecurityRank(task.TaskSpec.SecurityLevel) {
			continue
		}
		if node.CPUQuota-node.CPUUsed < task.TaskSpec.Resource.CPU {
			continue
		}
		if node.MemoryQuotaMB-node.MemoryUsedMB < task.TaskSpec.Resource.MemoryMB {
			continue
		}
		if !matchesTags(node.Tags, task.TaskSpec.RequiredTags) {
			continue
		}
		candidates = append(candidates, node)
	}

	if len(candidates) == 0 {
		return core.Node{}, false
	}

	sort.Slice(candidates, func(i, j int) bool {
		return scoreNode(candidates[i], task) > scoreNode(candidates[j], task)
	})
	return candidates[0], true
}

func matchesTags(nodeTags, required map[string]string) bool {
	for key, value := range required {
		if nodeTags[key] != value {
			return false
		}
	}
	return true
}

func scoreNode(node core.Node, task core.Task) float64 {
	availableCPU := float64(node.CPUQuota-node.CPUUsed) / float64(node.CPUQuota)
	availableMem := float64(node.MemoryQuotaMB-node.MemoryUsedMB) / float64(node.MemoryQuotaMB)
	security := float64(core.SecurityRank(node.SecurityLevel)) / 3.0
	typeBonus := 0.0
	if task.TargetPolicy == core.TargetAuto && node.NodeType == core.NodeTypeEdge {
		typeBonus = 0.05
	}
	return availableCPU*0.4 + availableMem*0.4 + security*0.15 + typeBonus
}

func nodeCanRunTask(node core.Node, task core.Task) bool {
	if node.Status != core.NodeStatusOnline && node.Status != core.NodeStatusBusy {
		return false
	}
	if core.SecurityRank(node.SecurityLevel) < core.SecurityRank(task.TaskSpec.SecurityLevel) {
		return false
	}
	if node.CPUQuota-node.CPUUsed < task.TaskSpec.Resource.CPU {
		return false
	}
	if node.MemoryQuotaMB-node.MemoryUsedMB < task.TaskSpec.Resource.MemoryMB {
		return false
	}
	return matchesTags(node.Tags, task.TaskSpec.RequiredTags)
}

func (s *Scheduler) retryDelay(attempt int) time.Duration {
	if attempt <= 1 {
		return s.cfg.RetryBaseDelay
	}
	delay := s.cfg.RetryBaseDelay
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= s.cfg.RetryMaxDelay {
			return s.cfg.RetryMaxDelay
		}
	}
	if delay > s.cfg.RetryMaxDelay {
		return s.cfg.RetryMaxDelay
	}
	return delay
}

func (s *Scheduler) handleNoEligibleNodes(ctx context.Context, task core.Task) error {
	if s.state != nil {
		attempt, err := s.state.IncrementRetry(ctx, task.ID)
		if err == nil {
			if s.cfg.MaxScheduleRetries > 0 && attempt > s.cfg.MaxScheduleRetries {
				task.Status = core.TaskStatusFailed
				task.UpdatedAt = time.Now().UTC()
				task.Result = "max scheduling retries exceeded"
				if err := s.store.UpdateTask(ctx, task); err != nil {
					return err
				}
				_ = s.state.ClearRetryState(ctx, task.ID)
				return s.appendTaskLog(ctx, task.ID, "", fmt.Sprintf("scheduler exceeded max retries (%d)", attempt-1))
			}
			delay := s.retryDelay(attempt)
			task.Status = core.TaskStatusWaiting
			task.UpdatedAt = time.Now().UTC()
			task.Result = fmt.Sprintf("waiting for eligible node, retry in %s", delay)
			metrics.IncSchedulerRetry(task.TaskSpec.TaskType)
			metrics.IncSchedulerWaiting(task.TaskSpec.TaskType)
			if err := s.store.UpdateTask(ctx, task); err != nil {
				return err
			}
			if err := s.appendTaskLog(ctx, task.ID, "", fmt.Sprintf("scheduler found no eligible nodes, retry scheduled in %s (attempt=%d)", delay, attempt)); err != nil {
				return err
			}
			return s.state.ScheduleRetry(ctx, task.ID, time.Now().UTC().Add(delay))
		}
	}
	task.Status = core.TaskStatusFailed
	task.UpdatedAt = time.Now().UTC()
	task.Result = "no eligible nodes"
	if err := s.store.UpdateTask(ctx, task); err != nil {
		return err
	}
	return s.appendTaskLog(ctx, task.ID, "", "scheduler found no eligible nodes")
}

func (s *Scheduler) acquireNodeLock(ctx context.Context, nodeID string) (string, bool, error) {
	if s.state == nil {
		return "", true, nil
	}
	return s.state.AcquireNodeLock(ctx, nodeID, s.cfg.ScheduleLockTTL)
}

func (s *Scheduler) RunNodeMonitor(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.NodeMonitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.reconcileNodeStatus(ctx)
		}
	}
}

func (s *Scheduler) reconcileNodeStatus(ctx context.Context) {
	nodes, err := s.store.ListNodes(ctx)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	for _, node := range nodes {
		elapsed := now.Sub(node.LastHeartbeat)
		status := node.Status
		switch {
		case elapsed >= s.cfg.HeartbeatOfflineAfter:
			status = core.NodeStatusOffline
		case elapsed >= s.cfg.HeartbeatUnhealthyAfter && node.Status != core.NodeStatusBusy:
			status = core.NodeStatusUnhealthy
		case elapsed < s.cfg.HeartbeatUnhealthyAfter && node.Status != core.NodeStatusBusy:
			status = core.NodeStatusOnline
		}
		if status != node.Status {
			node.Status = status
			node.UpdatedAt = now
			_ = s.store.UpdateNode(ctx, node)
		}
	}
}

func (s *Scheduler) appendTaskLog(ctx context.Context, taskID, runID, content string) error {
	return s.store.AppendTaskLog(ctx, core.TaskLog{
		ID:         newID("log"),
		TaskID:     taskID,
		RunID:      runID,
		LogContent: content,
		CreatedAt:  time.Now().UTC(),
	})
}
