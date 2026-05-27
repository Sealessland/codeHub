package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
)

type Store struct {
	mu                sync.RWMutex
	users             map[string]core.User
	usersByUsername   map[string]string
	workspaces        map[string]core.Workspace
	workspaceMembers  map[string]map[string]core.WorkspaceMember
	nodes             map[string]core.Node
	tasks             map[string]core.Task
	taskRuns          map[string]core.TaskRun
	taskLogs          map[string][]core.TaskLog
	codeAgentSessions map[string][]core.CodeAgentSession
	nodeTaskQueues    map[string][]string
}

func NewStore() *Store {
	return &Store{
		users:             make(map[string]core.User),
		usersByUsername:   make(map[string]string),
		workspaces:        make(map[string]core.Workspace),
		workspaceMembers:  make(map[string]map[string]core.WorkspaceMember),
		nodes:             make(map[string]core.Node),
		tasks:             make(map[string]core.Task),
		taskRuns:          make(map[string]core.TaskRun),
		taskLogs:          make(map[string][]core.TaskLog),
		codeAgentSessions: make(map[string][]core.CodeAgentSession),
		nodeTaskQueues:    make(map[string][]string),
	}
}

func (s *Store) CreateUser(_ context.Context, user core.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.usersByUsername[user.Username]; exists {
		return apperr.Conflict("username already exists")
	}
	s.users[user.ID] = user
	s.usersByUsername[user.Username] = user.ID
	return nil
}

func (s *Store) GetUserByUsername(_ context.Context, username string) (core.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.usersByUsername[username]
	if !ok {
		return core.User{}, apperr.NotFound("user not found")
	}
	return s.users[id], nil
}

func (s *Store) GetUserByID(_ context.Context, id string) (core.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[id]
	if !ok {
		return core.User{}, apperr.NotFound("user not found")
	}
	return user, nil
}

func (s *Store) CreateWorkspace(_ context.Context, workspace core.Workspace, member core.WorkspaceMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaces[workspace.ID] = workspace
	if s.workspaceMembers[workspace.ID] == nil {
		s.workspaceMembers[workspace.ID] = make(map[string]core.WorkspaceMember)
	}
	s.workspaceMembers[workspace.ID][member.UserID] = member
	return nil
}

func (s *Store) ListWorkspacesByUser(_ context.Context, userID string) ([]core.Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var items []core.Workspace
	for workspaceID, members := range s.workspaceMembers {
		if _, ok := members[userID]; ok {
			items = append(items, s.workspaces[workspaceID])
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	return items, nil
}

func (s *Store) UserInWorkspace(_ context.Context, workspaceID, userID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	members, ok := s.workspaceMembers[workspaceID]
	if !ok {
		return false, apperr.NotFound("workspace not found")
	}
	_, exists := members[userID]
	return exists, nil
}

func (s *Store) GetWorkspace(_ context.Context, workspaceID string) (core.Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	workspace, ok := s.workspaces[workspaceID]
	if !ok {
		return core.Workspace{}, apperr.NotFound("workspace not found")
	}
	return workspace, nil
}

func (s *Store) CreateNode(_ context.Context, node core.Node) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes[node.ID] = cloneNode(node)
	return nil
}

func (s *Store) UpdateNode(_ context.Context, node core.Node) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.nodes[node.ID]; !ok {
		return apperr.NotFound("node not found")
	}
	s.nodes[node.ID] = cloneNode(node)
	return nil
}

func (s *Store) GetNode(_ context.Context, nodeID string) (core.Node, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	node, ok := s.nodes[nodeID]
	if !ok {
		return core.Node{}, apperr.NotFound("node not found")
	}
	return cloneNode(node), nil
}

func (s *Store) ListNodes(_ context.Context) ([]core.Node, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]core.Node, 0, len(s.nodes))
	for _, node := range s.nodes {
		items = append(items, cloneNode(node))
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	return items, nil
}

func (s *Store) CreateTask(_ context.Context, task core.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[task.ID] = cloneTask(task)
	return nil
}

func (s *Store) UpdateTask(_ context.Context, task core.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[task.ID]; !ok {
		return apperr.NotFound("task not found")
	}
	s.tasks[task.ID] = cloneTask(task)
	return nil
}

func (s *Store) GetTask(_ context.Context, taskID string) (core.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[taskID]
	if !ok {
		return core.Task{}, apperr.NotFound("task not found")
	}
	return cloneTask(task), nil
}

func (s *Store) ListTasksByWorkspace(_ context.Context, workspaceID string) ([]core.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var items []core.Task
	for _, task := range s.tasks {
		if task.WorkspaceID == workspaceID {
			items = append(items, cloneTask(task))
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	return items, nil
}

func (s *Store) EnqueueTaskForNode(_ context.Context, nodeID, taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.nodes[nodeID]; !ok {
		return apperr.NotFound("node not found")
	}
	s.nodeTaskQueues[nodeID] = append(s.nodeTaskQueues[nodeID], taskID)
	return nil
}

func (s *Store) ClaimTaskForNode(_ context.Context, nodeID string) (core.Task, core.TaskRun, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	queue := s.nodeTaskQueues[nodeID]
	for len(queue) > 0 {
		taskID := queue[0]
		queue = queue[1:]
		task, ok := s.tasks[taskID]
		if !ok {
			continue
		}
		if task.AssignedNode != nodeID {
			continue
		}
		if task.Status == core.TaskStatusCanceled {
			continue
		}
		run, ok := s.taskRuns[taskID]
		if !ok {
			continue
		}
		s.nodeTaskQueues[nodeID] = queue
		return cloneTask(task), run, true, nil
	}
	s.nodeTaskQueues[nodeID] = queue
	return core.Task{}, core.TaskRun{}, false, nil
}

func (s *Store) UpsertTaskRun(_ context.Context, run core.TaskRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taskRuns[run.TaskID] = run
	return nil
}

func (s *Store) GetTaskRunByTaskID(_ context.Context, taskID string) (core.TaskRun, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.taskRuns[taskID]
	if !ok {
		return core.TaskRun{}, apperr.NotFound("task run not found")
	}
	return run, nil
}

func (s *Store) AppendTaskLog(_ context.Context, log core.TaskLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taskLogs[log.TaskID] = append(s.taskLogs[log.TaskID], log)
	return nil
}

func (s *Store) ListTaskLogs(_ context.Context, taskID string) ([]core.TaskLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	logs := s.taskLogs[taskID]
	items := make([]core.TaskLog, len(logs))
	copy(items, logs)
	return items, nil
}

func (s *Store) UpsertCodeAgentSession(_ context.Context, session core.CodeAgentSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessions := s.codeAgentSessions[session.TaskID]
	for i := range sessions {
		if sessions[i].ID == session.ID {
			sessions[i] = session
			s.codeAgentSessions[session.TaskID] = sessions
			return nil
		}
	}
	s.codeAgentSessions[session.TaskID] = append(s.codeAgentSessions[session.TaskID], session)
	return nil
}

func (s *Store) ListCodeAgentSessionsByTask(_ context.Context, taskID string) ([]core.CodeAgentSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sessions := s.codeAgentSessions[taskID]
	items := make([]core.CodeAgentSession, len(sessions))
	copy(items, sessions)
	return items, nil
}

func cloneTask(task core.Task) core.Task {
	task.TaskSpec.RequiredTags = cloneMap(task.TaskSpec.RequiredTags)
	return task
}

func cloneNode(node core.Node) core.Node {
	node.Tags = cloneMap(node.Tags)
	return node
}

func cloneMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	target := make(map[string]string, len(source))
	for key, value := range source {
		target[key] = value
	}
	return target
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
