package codeagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"genie-edgecloud-platform/internal/codeagentbus"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
)

func TestRunWithLocalDirectorySource(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("WriteFile error = %v", err)
	}

	cfg := config.AgentConfig{
		SandboxRoot:    t.TempDir(),
		KeepWorkspace:  false,
		CommandTimeout: 5_000_000_000,
	}
	task := core.Task{
		ID: "task_1",
		TaskSpec: core.TaskSpec{
			TaskType:       "coding_agent_job",
			AgentType:      "mock",
			RepoURL:        "file://" + src,
			Instruction:    "append note",
			TestCommand:    "test -f README.md",
			ReviewRequired: true,
			Runtime: core.RuntimeSpec{
				Type:    "shell",
				Command: "printf '\nupdated\n' >> \"$CODEAGENT_REPO_DIR/README.md\"",
			},
		},
	}
	resultJSON, logs, errMessage, status := Run(context.Background(), cfg, task, codeagentbus.NoopPublisher{})
	if status != core.TaskStatusSucceeded {
		t.Fatalf("status = %s, err = %s, logs = %v", status, errMessage, logs)
	}
	var result Result
	if err := json.Unmarshal([]byte(resultJSON), &result); err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}
	if result.Test.Status != "passed" {
		t.Fatalf("test status = %s, want passed", result.Test.Status)
	}
	if result.Review.Status != "approved" {
		t.Fatalf("review status = %s, want approved", result.Review.Status)
	}
	if len(result.Context.ChangedFiles) == 0 {
		t.Fatal("expected changed files in context bundle")
	}
	if result.Context.DiffStat == "" || result.Context.Diff == "" {
		t.Fatal("expected diff context to be populated")
	}
	if result.Diff == "" {
		t.Fatal("expected non-empty diff")
	}
}
