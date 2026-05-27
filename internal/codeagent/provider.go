package codeagent

import (
	"fmt"
	"strings"
)

func defaultAgentCommand(agentType string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(agentType)) {
	case "codex":
		return `env CODEX_HOME=/tmp/codex-home HOME=/tmp TMPDIR=/tmp/codex-tmp codex exec --ignore-user-config --ephemeral --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox "$CODEAGENT_INSTRUCTION"`, true
	case "opencode":
		return `opencode run "$CODEAGENT_INSTRUCTION" --dir "$CODEAGENT_REPO_DIR" --format json`, true
	case "claude":
		return `claude -p "$CODEAGENT_INSTRUCTION" --add-dir "$CODEAGENT_REPO_DIR" --dangerously-skip-permissions`, true
	case "openshell", "openshell-codex":
		return `env CODEX_HOME=/tmp/codex-home HOME=/tmp TMPDIR=/tmp/codex-tmp codex exec --ignore-user-config --ephemeral --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox "$CODEAGENT_INSTRUCTION"`, true
	default:
		return "", false
	}
}

func resolveAgentCommand(agentType, runtimeCommand string) (string, error) {
	if text := strings.TrimSpace(runtimeCommand); text != "" {
		return text, nil
	}
	if command, ok := defaultAgentCommand(agentType); ok {
		return command, nil
	}
	return "", fmt.Errorf("runtime command is empty and no default command exists for agent_type=%q", agentType)
}

