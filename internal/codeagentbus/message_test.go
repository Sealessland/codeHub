package codeagentbus

import (
	"testing"
	"time"
)

func TestValidateAcceptsKnownRoleEvent(t *testing.T) {
	err := Validate(Event{
		TaskID:    "task_1",
		Role:      RoleExecutor,
		EventType: EventStarted,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("Validate error = %v", err)
	}
}

func TestValidateRejectsUnknownRole(t *testing.T) {
	err := Validate(Event{
		TaskID:    "task_1",
		Role:      "writer",
		EventType: EventStarted,
		CreatedAt: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("expected validation error for unknown role")
	}
}

func TestValidateRejectsInvalidRoleEventPair(t *testing.T) {
	err := Validate(Event{
		TaskID:    "task_1",
		Role:      RoleTester,
		EventType: EventRequested,
		CreatedAt: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("expected validation error for invalid role/event pair")
	}
}
