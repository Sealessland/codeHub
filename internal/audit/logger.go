package audit

import (
	"context"
	"time"
)

type Event struct {
	Action       string                 `bson:"action" json:"action"`
	ActorID      string                 `bson:"actor_id,omitempty" json:"actor_id,omitempty"`
	ActorName    string                 `bson:"actor_name,omitempty" json:"actor_name,omitempty"`
	ResourceType string                 `bson:"resource_type,omitempty" json:"resource_type,omitempty"`
	ResourceID   string                 `bson:"resource_id,omitempty" json:"resource_id,omitempty"`
	Metadata     map[string]interface{} `bson:"metadata,omitempty" json:"metadata,omitempty"`
	CreatedAt    time.Time              `bson:"created_at" json:"created_at"`
}

type Logger interface {
	Log(context.Context, Event) error
}

type NoopLogger struct{}

func (NoopLogger) Log(context.Context, Event) error { return nil }
