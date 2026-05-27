package codeagentbus

import (
	"context"
	"fmt"
	"time"

	"genie-edgecloud-platform/internal/core"
)

type SessionStore interface {
	UpsertCodeAgentSession(context.Context, core.CodeAgentSession) error
}

func ProjectEvent(ctx context.Context, store SessionStore, event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	now := time.Now().UTC()
	session := core.CodeAgentSession{
		ID:                sessionID(event),
		TaskID:            event.TaskID,
		RunID:             event.RunID,
		Role:              event.Role,
		Provider:          normalizeProvider(event.AgentType),
		ProviderSessionID: providerSessionID(event),
		Status:            event.EventType,
		CreatedAt:         now,
		UpdatedAt:         now,
		RawState:          cloneMap(event.Payload),
		Summary:           summarize(event),
	}
	if bundle, ok := event.Payload["context"].(map[string]interface{}); ok {
		session.ContextBundle = cloneMap(bundle)
		session.Workspace = stringValue(bundle["workspace"])
		session.RepoDir = stringValue(bundle["repo_dir"])
	}
	switch event.EventType {
	case EventRequested, EventStarted:
		session.StartedAt = &now
	case EventCompleted, EventFailed:
		session.FinishedAt = &now
	}
	return store.UpsertCodeAgentSession(ctx, session)
}

func sessionID(event Event) string {
	if event.RunID != "" {
		return fmt.Sprintf("%s:%s:%s", event.TaskID, event.RunID, event.Role)
	}
	return fmt.Sprintf("%s:%s", event.TaskID, event.Role)
}

func normalizeProvider(agentType string) string {
	if agentType == "" {
		return "unknown"
	}
	return agentType
}

func providerSessionID(event Event) string {
	if id, ok := event.Payload["provider_session_id"].(string); ok {
		return id
	}
	if id, ok := event.Payload["session_id"].(string); ok {
		return id
	}
	return ""
}

func summarize(event Event) map[string]interface{} {
	summary := map[string]interface{}{
		"event_type": event.EventType,
	}
	if status, ok := event.Payload["status"]; ok {
		summary["status"] = status
	}
	if summaryText, ok := event.Payload["summary"]; ok {
		summary["summary"] = summaryText
	}
	if errText, ok := event.Payload["error"]; ok {
		summary["error"] = errText
	}
	return summary
}

func cloneMap(source map[string]interface{}) map[string]interface{} {
	if len(source) == 0 {
		return map[string]interface{}{}
	}
	target := make(map[string]interface{}, len(source))
	for key, value := range source {
		target[key] = value
	}
	return target
}

func stringValue(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}
