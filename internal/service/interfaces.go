package service

import (
	"context"

	"genie-edgecloud-platform/internal/core"
)

type Store interface {
	CreateUser(context.Context, core.User) error
	GetUserByUsername(context.Context, string) (core.User, error)
	GetUserByID(context.Context, string) (core.User, error)
	CreateWorkspace(context.Context, core.Workspace, core.WorkspaceMember) error
	ListWorkspacesByUser(context.Context, string) ([]core.Workspace, error)
	UserInWorkspace(context.Context, string, string) (bool, error)
	GetWorkspace(context.Context, string) (core.Workspace, error)
	CreateNode(context.Context, core.Node) error
	UpdateNode(context.Context, core.Node) error
	GetNode(context.Context, string) (core.Node, error)
	ListNodes(context.Context) ([]core.Node, error)
	CreateTask(context.Context, core.Task) error
	UpdateTask(context.Context, core.Task) error
	GetTask(context.Context, string) (core.Task, error)
	ListTasksByWorkspace(context.Context, string) ([]core.Task, error)
	EnqueueTaskForNode(context.Context, string, string) error
	ClaimTaskForNode(context.Context, string) (core.Task, core.TaskRun, bool, error)
	UpsertTaskRun(context.Context, core.TaskRun) error
	GetTaskRunByTaskID(context.Context, string) (core.TaskRun, error)
	AppendTaskLog(context.Context, core.TaskLog) error
	ListTaskLogs(context.Context, string) ([]core.TaskLog, error)
	UpsertCodeAgentSession(context.Context, core.CodeAgentSession) error
	ListCodeAgentSessionsByTask(context.Context, string) ([]core.CodeAgentSession, error)
}

type Dispatcher interface {
	Enqueue(taskID string) error
	Cancel(taskID string) error
}
