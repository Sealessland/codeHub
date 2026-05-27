package service

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/store/memory"
)

type fakeSchedulerState struct {
	mu         sync.Mutex
	retryCount map[string]int
	retryAt    map[string]time.Time
}

func newFakeSchedulerState() *fakeSchedulerState {
	return &fakeSchedulerState{
		retryCount: make(map[string]int),
		retryAt:    make(map[string]time.Time),
	}
}

func (f *fakeSchedulerState) AcquireScheduleLock(context.Context, string, time.Duration) (string, bool, error) {
	return "lock", true, nil
}

func (f *fakeSchedulerState) ReleaseScheduleLock(context.Context, string, string) error {
	return nil
}

func (f *fakeSchedulerState) AcquireNodeLock(context.Context, string, time.Duration) (string, bool, error) {
	return "node-lock", true, nil
}

func (f *fakeSchedulerState) ReleaseNodeLock(context.Context, string, string) error {
	return nil
}

func (f *fakeSchedulerState) AcquireRetryPollerLock(context.Context, time.Duration) (string, bool, error) {
	return "poll-lock", true, nil
}

func (f *fakeSchedulerState) ReleaseRetryPollerLock(context.Context, string) error {
	return nil
}

func (f *fakeSchedulerState) IncrementRetry(_ context.Context, taskID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retryCount[taskID]++
	return f.retryCount[taskID], nil
}

func (f *fakeSchedulerState) ClearRetryState(_ context.Context, taskID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.retryCount, taskID)
	delete(f.retryAt, taskID)
	return nil
}

func (f *fakeSchedulerState) ScheduleRetry(_ context.Context, taskID string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retryAt[taskID] = at
	return nil
}

func (f *fakeSchedulerState) ListReadyRetries(_ context.Context, _ int, until time.Time) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for taskID, at := range f.retryAt {
		if !at.After(until) {
			ids = append(ids, taskID)
		}
	}
	return ids, nil
}

func (f *fakeSchedulerState) RemoveRetry(_ context.Context, taskID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.retryAt, taskID)
	return nil
}

func TestSchedulerNoEligibleNodeTransitionsToWaiting(t *testing.T) {
	store := memory.NewStore()
	state := newFakeSchedulerState()
	cfg := config.Config{
		RetryBaseDelay:          10 * time.Millisecond,
		RetryMaxDelay:           100 * time.Millisecond,
		TaskExecutionDuration:   20 * time.Millisecond,
		NodeMonitorInterval:     time.Second,
		HeartbeatUnhealthyAfter: time.Second,
		HeartbeatOfflineAfter:   2 * time.Second,
	}
	scheduler := NewScheduler(store, cfg, state)
	taskService := NewTaskService(store, scheduler, "")
	workspaceService := NewWorkspaceService(store)

	ctx := context.Background()
	workspace, err := workspaceService.Create(ctx, "usr_demo", "demo")
	if err != nil {
		t.Fatalf("Create workspace error = %v", err)
	}

	task, err := taskService.Create(ctx, CreateTaskInput{
		WorkspaceID:   workspace.ID,
		TaskName:      "edge-job",
		TargetPolicy:  core.TargetEdge,
		Resource:      core.ResourceRequest{CPU: 1, MemoryMB: 64},
		Runtime:       core.RuntimeSpec{Type: "shell", Command: "echo ok"},
		RequiredTags:  map[string]string{"camera": "true"},
		CreatedBy:     "usr_demo",
		SecurityLevel: "medium",
	})
	if err != nil {
		t.Fatalf("Create task error = %v", err)
	}

	if err := scheduler.ScheduleTask(ctx, task.ID); err != nil {
		t.Fatalf("ScheduleTask error = %v", err)
	}

	stored, _, err := taskService.Get(ctx, task.ID)
	if err != nil {
		t.Fatalf("Get task error = %v", err)
	}
	if stored.Status != core.TaskStatusWaiting {
		t.Fatalf("task status = %s, want %s", stored.Status, core.TaskStatusWaiting)
	}
	if stored.Result == "" {
		t.Fatal("expected waiting result message")
	}
	if _, ok := state.retryAt[task.ID]; !ok {
		t.Fatal("expected retry schedule to be recorded")
	}
}

func TestAgentServiceCompleteTaskIsIdempotent(t *testing.T) {
	store := memory.NewStore()
	agentService := NewAgentService(store, "bootstrap")
	taskService := NewTaskService(store, &noopDispatcher{}, "")
	workspaceService := NewWorkspaceService(store)

	ctx := context.Background()
	workspace, err := workspaceService.Create(ctx, "usr_demo", "demo")
	if err != nil {
		t.Fatalf("Create workspace error = %v", err)
	}
	node, token, err := agentService.Register(ctx, AgentRegisterInput{
		BootstrapToken: "bootstrap",
		Name:           "edge-a",
		Region:         "cn",
		Tags:           map[string]string{"camera": "true"},
		CPUQuota:       4,
		MemoryQuotaMB:  8192,
		SecurityLevel:  "high",
	})
	if err != nil {
		t.Fatalf("Register agent error = %v", err)
	}
	task, err := taskService.Create(ctx, CreateTaskInput{
		WorkspaceID:   workspace.ID,
		TaskName:      "edge-job",
		TargetPolicy:  core.TargetEdge,
		Resource:      core.ResourceRequest{CPU: 1, MemoryMB: 64},
		Runtime:       core.RuntimeSpec{Type: "shell", Command: "echo ok"},
		RequiredTags:  map[string]string{"camera": "true"},
		CreatedBy:     "usr_demo",
		SecurityLevel: "medium",
	})
	if err != nil {
		t.Fatalf("Create task error = %v", err)
	}

	task.AssignedNode = node.ID
	task.Status = core.TaskStatusRunning
	task.UpdatedAt = time.Now().UTC()
	if err := store.UpdateTask(ctx, task); err != nil {
		t.Fatalf("UpdateTask error = %v", err)
	}
	run := core.TaskRun{
		ID:        "run_1",
		TaskID:    task.ID,
		NodeID:    node.ID,
		Status:    core.TaskStatusRunning,
		StartTime: time.Now().UTC(),
	}
	if err := store.UpsertTaskRun(ctx, run); err != nil {
		t.Fatalf("UpsertTaskRun error = %v", err)
	}

	first, err := agentService.CompleteTask(ctx, AgentTaskResultInput{
		NodeID:     node.ID,
		AgentToken: token,
		TaskID:     task.ID,
		RunID:      run.ID,
		Status:     core.TaskStatusSucceeded,
		Result:     "done",
		Logs:       []string{"finished"},
	})
	if err != nil {
		t.Fatalf("first CompleteTask error = %v", err)
	}
	logsAfterFirst, err := taskService.Logs(ctx, task.ID)
	if err != nil {
		t.Fatalf("Logs after first complete error = %v", err)
	}
	second, err := agentService.CompleteTask(ctx, AgentTaskResultInput{
		NodeID:     node.ID,
		AgentToken: token,
		TaskID:     task.ID,
		RunID:      run.ID,
		Status:     core.TaskStatusSucceeded,
		Result:     "done",
		Logs:       []string{"finished-again"},
	})
	if err != nil {
		t.Fatalf("second CompleteTask error = %v", err)
	}
	if first.Status != core.TaskStatusSucceeded || second.Status != core.TaskStatusSucceeded {
		t.Fatalf("unexpected statuses: first=%s second=%s", first.Status, second.Status)
	}
	logs, err := taskService.Logs(ctx, task.ID)
	if err != nil {
		t.Fatalf("Logs error = %v", err)
	}
	if len(logs) != len(logsAfterFirst) {
		t.Fatalf("log count changed after idempotent complete: before=%d after=%d", len(logsAfterFirst), len(logs))
	}
}

type noopDispatcher struct{}

func (n *noopDispatcher) Enqueue(string) error { return nil }
func (n *noopDispatcher) Cancel(string) error  { return nil }

func TestTaskServiceCreateUsesOutboxStoreWithoutDispatcher(t *testing.T) {
	store := newFakeOutboxStore()
	dispatcher := &countingDispatcher{}
	service := NewTaskService(store, dispatcher, "")

	_, err := service.Create(context.Background(), CreateTaskInput{
		WorkspaceID:   "ws_1",
		TaskName:      "demo-task",
		TargetPolicy:  core.TargetEdge,
		Resource:      core.ResourceRequest{CPU: 1, MemoryMB: 64},
		Runtime:       core.RuntimeSpec{Type: "shell", Command: "echo ok"},
		CreatedBy:     "usr_1",
		SecurityLevel: "medium",
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if store.createTaskCalls != 0 {
		t.Fatalf("CreateTask store path was called %d times, want 0", store.createTaskCalls)
	}
	if store.createTaskWithOutboxCalls != 1 {
		t.Fatalf("CreateTaskWithLogsAndOutbox calls = %d, want 1", store.createTaskWithOutboxCalls)
	}
	if dispatcher.enqueueCalls != 0 {
		t.Fatalf("dispatcher enqueue calls = %d, want 0", dispatcher.enqueueCalls)
	}
}

func TestTaskServiceCancelUsesTransactionalOutboxPath(t *testing.T) {
	store := newFakeOutboxStore()
	dispatcher := &countingDispatcher{}
	service := NewTaskService(store, dispatcher, "")
	store.task = core.Task{
		ID:           "task_1",
		WorkspaceID:  "ws_1",
		TaskName:     "demo",
		TargetPolicy: core.TargetEdge,
		Status:       core.TaskStatusRunning,
		AssignedNode: "node_1",
		TaskSpec: core.TaskSpec{
			Resource: core.ResourceRequest{CPU: 1, MemoryMB: 64},
		},
	}
	store.node = core.Node{
		ID:            "node_1",
		Name:          "edge",
		NodeType:      core.NodeTypeEdge,
		Status:        core.NodeStatusBusy,
		CPUQuota:      4,
		CPUUsed:       1,
		MemoryQuotaMB: 1024,
		MemoryUsedMB:  64,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	_, err := service.Cancel(context.Background(), "task_1")
	if err != nil {
		t.Fatalf("Cancel error = %v", err)
	}
	if store.updateTaskNodeWithOutboxCalls != 1 {
		t.Fatalf("UpdateTaskNodeWithLogsAndOutbox calls = %d, want 1", store.updateTaskNodeWithOutboxCalls)
	}
	if dispatcher.cancelCalls != 0 {
		t.Fatalf("dispatcher cancel calls = %d, want 0", dispatcher.cancelCalls)
	}
}

type countingDispatcher struct {
	enqueueCalls int
	cancelCalls  int
}

func (d *countingDispatcher) Enqueue(string) error {
	d.enqueueCalls++
	return nil
}

func (d *countingDispatcher) Cancel(string) error {
	d.cancelCalls++
	return nil
}

type fakeOutboxStore struct {
	task                          core.Task
	node                          core.Node
	createTaskCalls               int
	createTaskWithOutboxCalls     int
	updateTaskWithOutboxCalls     int
	updateTaskNodeWithOutboxCalls int
}

func newFakeOutboxStore() *fakeOutboxStore {
	return &fakeOutboxStore{}
}

func (f *fakeOutboxStore) CreateUser(context.Context, core.User) error { panic("not used") }
func (f *fakeOutboxStore) GetUserByUsername(context.Context, string) (core.User, error) {
	panic("not used")
}
func (f *fakeOutboxStore) GetUserByID(context.Context, string) (core.User, error) { panic("not used") }
func (f *fakeOutboxStore) CreateWorkspace(context.Context, core.Workspace, core.WorkspaceMember) error {
	panic("not used")
}
func (f *fakeOutboxStore) ListWorkspacesByUser(context.Context, string) ([]core.Workspace, error) {
	panic("not used")
}
func (f *fakeOutboxStore) UserInWorkspace(context.Context, string, string) (bool, error) {
	panic("not used")
}
func (f *fakeOutboxStore) GetWorkspace(context.Context, string) (core.Workspace, error) {
	panic("not used")
}
func (f *fakeOutboxStore) CreateNode(context.Context, core.Node) error            { panic("not used") }
func (f *fakeOutboxStore) UpdateNode(context.Context, core.Node) error            { panic("not used") }
func (f *fakeOutboxStore) GetNode(_ context.Context, _ string) (core.Node, error) { return f.node, nil }
func (f *fakeOutboxStore) ListNodes(context.Context) ([]core.Node, error)         { panic("not used") }
func (f *fakeOutboxStore) CreateTask(_ context.Context, _ core.Task) error {
	f.createTaskCalls++
	return nil
}
func (f *fakeOutboxStore) UpdateTask(context.Context, core.Task) error { panic("not used") }
func (f *fakeOutboxStore) GetTask(_ context.Context, _ string) (core.Task, error) {
	return f.task, nil
}
func (f *fakeOutboxStore) ListTasksByWorkspace(context.Context, string) ([]core.Task, error) {
	panic("not used")
}
func (f *fakeOutboxStore) EnqueueTaskForNode(context.Context, string, string) error {
	panic("not used")
}
func (f *fakeOutboxStore) ClaimTaskForNode(context.Context, string) (core.Task, core.TaskRun, bool, error) {
	panic("not used")
}
func (f *fakeOutboxStore) UpsertTaskRun(context.Context, core.TaskRun) error { panic("not used") }
func (f *fakeOutboxStore) GetTaskRunByTaskID(context.Context, string) (core.TaskRun, error) {
	panic("not used")
}
func (f *fakeOutboxStore) AppendTaskLog(context.Context, core.TaskLog) error { panic("not used") }
func (f *fakeOutboxStore) ListTaskLogs(context.Context, string) ([]core.TaskLog, error) {
	return nil, nil
}
func (f *fakeOutboxStore) UpsertCodeAgentSession(context.Context, core.CodeAgentSession) error {
	return nil
}
func (f *fakeOutboxStore) ListCodeAgentSessionsByTask(context.Context, string) ([]core.CodeAgentSession, error) {
	return nil, nil
}
func (f *fakeOutboxStore) CreateTaskWithLogsAndOutbox(_ context.Context, task core.Task, logs []core.TaskLog, events []core.OutboxEvent) error {
	f.createTaskWithOutboxCalls++
	if len(logs) != 1 || len(events) != 1 {
		return apperr.Internal("unexpected create outbox payload")
	}
	var payload map[string]string
	if err := json.Unmarshal(events[0].Payload, &payload); err != nil {
		return err
	}
	if payload["task_id"] != task.ID {
		return apperr.Internal("unexpected task id in outbox payload")
	}
	return nil
}
func (f *fakeOutboxStore) UpdateTaskWithLogsAndOutbox(_ context.Context, _ core.Task, _ []core.TaskLog, _ []core.OutboxEvent) error {
	f.updateTaskWithOutboxCalls++
	return nil
}
func (f *fakeOutboxStore) UpdateTaskNodeWithLogsAndOutbox(_ context.Context, _ core.Task, node core.Node, logs []core.TaskLog, events []core.OutboxEvent) error {
	f.updateTaskNodeWithOutboxCalls++
	if node.CPUUsed != 0 || node.MemoryUsedMB != 0 {
		return apperr.Internal("expected released node resources")
	}
	if node.Status != core.NodeStatusOnline {
		return apperr.Internal("expected node online after cancel")
	}
	if len(logs) != 1 || len(events) != 1 {
		return apperr.Internal("unexpected cancel outbox payload")
	}
	return nil
}
