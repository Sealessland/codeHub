package codeagentbus

import (
	"context"
	"fmt"
	"sort"
	"time"
)

const (
	RolePlanner  = "planner"
	RoleExecutor = "executor"
	RoleTester   = "tester"
	RoleReviewer = "reviewer"
)

const (
	EventRequested = "requested"
	EventStarted   = "started"
	EventCompleted = "completed"
	EventFailed    = "failed"
)

var allowedRoleEvents = map[string]map[string]bool{
	RolePlanner: {
		EventRequested: true,
		EventCompleted: true,
		EventFailed:    true,
	},
	RoleExecutor: {
		EventStarted:   true,
		EventCompleted: true,
		EventFailed:    true,
	},
	RoleTester: {
		EventStarted:   true,
		EventCompleted: true,
		EventFailed:    true,
	},
	RoleReviewer: {
		EventStarted:   true,
		EventCompleted: true,
		EventFailed:    true,
	},
}

type Event struct {
	TaskID    string                 `json:"task_id"`
	RunID     string                 `json:"run_id,omitempty"`
	Role      string                 `json:"role"`
	EventType string                 `json:"event_type"`
	AgentType string                 `json:"agent_type,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
	Payload   map[string]interface{} `json:"payload,omitempty"`
}

type Publisher interface {
	Publish(context.Context, Event) error
	Close() error
}

type NoopPublisher struct{}

func (NoopPublisher) Publish(context.Context, Event) error { return nil }
func (NoopPublisher) Close() error                         { return nil }

func Validate(event Event) error {
	if event.TaskID == "" {
		return fmt.Errorf("task_id is required")
	}
	if event.Role == "" {
		return fmt.Errorf("role is required")
	}
	if event.EventType == "" {
		return fmt.Errorf("event_type is required")
	}
	events, ok := allowedRoleEvents[event.Role]
	if !ok {
		return fmt.Errorf("unknown role %q", event.Role)
	}
	if !events[event.EventType] {
		return fmt.Errorf("event_type %q is not allowed for role %q", event.EventType, event.Role)
	}
	if event.CreatedAt.IsZero() {
		return fmt.Errorf("created_at is required")
	}
	return nil
}

func AllowedEventsForRole(role string) ([]string, error) {
	events, ok := allowedRoleEvents[role]
	if !ok {
		return nil, fmt.Errorf("unknown role %q", role)
	}
	result := make([]string, 0, len(events))
	for eventType := range events {
		result = append(result, eventType)
	}
	sort.Strings(result)
	return result, nil
}
