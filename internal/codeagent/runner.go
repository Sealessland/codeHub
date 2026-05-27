package codeagent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/codeagentbus"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/observability/metrics"
)

type Result struct {
	AgentType   string        `json:"agent_type"`
	RepoSource  string        `json:"repo_source"`
	Workspace   string        `json:"workspace"`
	RepoDir     string        `json:"repo_dir"`
	Instruction string        `json:"instruction,omitempty"`
	DiffStat    string        `json:"diff_stat,omitempty"`
	Diff        string        `json:"diff,omitempty"`
	Context     ContextBundle `json:"context"`
	Test        struct {
		Command string `json:"command,omitempty"`
		Status  string `json:"status"`
		Output  string `json:"output,omitempty"`
	} `json:"test"`
	Review struct {
		Required bool   `json:"required"`
		Status   string `json:"status"`
		Summary  string `json:"summary,omitempty"`
	} `json:"review"`
}

type ContextBundle struct {
	Instruction    string   `json:"instruction,omitempty"`
	RepoSource     string   `json:"repo_source,omitempty"`
	Workspace      string   `json:"workspace,omitempty"`
	RepoDir        string   `json:"repo_dir,omitempty"`
	ChangedFiles   []string `json:"changed_files,omitempty"`
	DiffStat       string   `json:"diff_stat,omitempty"`
	Diff           string   `json:"diff,omitempty"`
	TestCommand    string   `json:"test_command,omitempty"`
	TestStatus     string   `json:"test_status,omitempty"`
	TestOutput     string   `json:"test_output,omitempty"`
	ReviewRequired bool     `json:"review_required,omitempty"`
}

func Run(ctx context.Context, cfg config.AgentConfig, task core.Task, bus codeagentbus.Publisher) (string, []string, string, string) {
	if bus == nil {
		bus = codeagentbus.NoopPublisher{}
	}
	result, logs, err := RunExecutorPhase(ctx, cfg, task, bus)
	if err != nil {
		return "", logs, err.Error(), core.TaskStatusFailed
	}
	if !cfg.KeepWorkspace && result.Workspace != "" {
		defer os.RemoveAll(result.Workspace)
	}
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleTester, codeagentbus.EventStarted, map[string]interface{}{
		"context": bundleToMap(result.Context),
	}))
	result = RunTesterPhase(ctx, result)
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleTester, codeagentbus.EventCompleted, map[string]interface{}{
		"status":  result.Test.Status,
		"command": result.Test.Command,
		"context": bundleToMap(result.Context),
	}))
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleReviewer, codeagentbus.EventStarted, map[string]interface{}{
		"context": bundleToMap(result.Context),
	}))
	result = RunReviewerPhase(ctx, result)
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleReviewer, codeagentbus.EventCompleted, map[string]interface{}{
		"status":  result.Review.Status,
		"summary": result.Review.Summary,
		"context": bundleToMap(result.Context),
	}))
	resultJSON, err := summaryJSON(result)
	if err != nil {
		_ = bus.Publish(ctx, newEvent(task, codeagentbus.RolePlanner, codeagentbus.EventFailed, map[string]interface{}{
			"error": err.Error(),
		}))
		return "", append(logs, "failed to encode result: "+err.Error()), err.Error(), core.TaskStatusFailed
	}
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RolePlanner, codeagentbus.EventCompleted, map[string]interface{}{
		"final_status": core.TaskStatusSucceeded,
		"context":      bundleToMap(result.Context),
	}))
	return resultJSON, logs, "", core.TaskStatusSucceeded
}

func newEvent(task core.Task, role, eventType string, payload map[string]interface{}) codeagentbus.Event {
	metrics.IncAgentBusPublish(role, eventType)
	return codeagentbus.Event{
		TaskID:    task.ID,
		Role:      role,
		EventType: eventType,
		AgentType: task.TaskSpec.AgentType,
		CreatedAt: time.Now().UTC(),
		Payload:   payload,
	}
}

func prepareWorkspace(cfg config.AgentConfig, task core.Task) (string, string, []string, error) {
	if cfg.SandboxRoot == "" {
		return "", "", nil, fmt.Errorf("agent sandbox root is not configured")
	}
	workspace, err := os.MkdirTemp(cfg.SandboxRoot, "codeagent-*")
	if err != nil {
		return "", "", nil, err
	}
	repoDir := filepath.Join(workspace, "repo")
	logs := []string{"workspace: " + workspace}
	source := strings.TrimSpace(task.TaskSpec.RepoURL)
	if source == "" {
		if err := os.MkdirAll(repoDir, 0o755); err != nil {
			return "", "", logs, err
		}
		return workspace, repoDir, logs, nil
	}

	if strings.HasPrefix(source, "file://") {
		localPath := strings.TrimPrefix(source, "file://")
		info, err := os.Stat(localPath)
		if err != nil {
			return "", "", logs, err
		}
		if info.IsDir() {
			if _, err := os.Stat(filepath.Join(localPath, ".git")); err == nil {
				if output, err := runCommand(context.Background(), "", "git", "clone", localPath, repoDir); err != nil {
					return "", "", append(logs, output...), err
				} else {
					logs = append(logs, output...)
				}
			} else {
				if err := copyDir(localPath, repoDir); err != nil {
					return "", "", logs, err
				}
				initLogs, err := initializeGitRepo(repoDir)
				logs = append(logs, initLogs...)
				if err != nil {
					return "", "", logs, err
				}
			}
		}
	} else {
		output, err := runCommand(context.Background(), "", "git", "clone", source, repoDir)
		logs = append(logs, output...)
		if err != nil {
			return "", "", logs, err
		}
	}
	if branch := strings.TrimSpace(task.TaskSpec.BaseBranch); branch != "" {
		output, err := runCommand(context.Background(), repoDir, "git", "checkout", branch)
		logs = append(logs, output...)
		if err != nil {
			return "", "", logs, err
		}
	}
	return workspace, repoDir, logs, nil
}

func RunExecutorPhase(ctx context.Context, cfg config.AgentConfig, task core.Task, bus codeagentbus.Publisher) (Result, []string, error) {
	if bus == nil {
		bus = codeagentbus.NoopPublisher{}
	}
	workspace, repoDir, logs, err := prepareWorkspace(cfg, task)
	if err != nil {
		_ = bus.Publish(ctx, newEvent(task, codeagentbus.RolePlanner, codeagentbus.EventFailed, map[string]interface{}{
			"error": err.Error(),
		}))
		return Result{}, logs, err
	}
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RolePlanner, codeagentbus.EventRequested, map[string]interface{}{
		"instruction": task.TaskSpec.Instruction,
		"repo_url":    task.TaskSpec.RepoURL,
	}))
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleExecutor, codeagentbus.EventStarted, map[string]interface{}{
		"agent_type": task.TaskSpec.AgentType,
		"repo_dir":   repoDir,
	}))
	commandLogs, err := runAgentCommand(ctx, repoDir, task)
	logs = append(logs, commandLogs...)
	if err != nil {
		_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleExecutor, codeagentbus.EventFailed, map[string]interface{}{
			"error": err.Error(),
		}))
		return Result{}, logs, err
	}
	result, err := collectExecutorResult(ctx, repoDir, workspace, task)
	if err != nil {
		_ = bus.Publish(ctx, newEvent(task, codeagentbus.RolePlanner, codeagentbus.EventFailed, map[string]interface{}{
			"error": err.Error(),
		}))
		return Result{}, logs, err
	}
	_ = bus.Publish(ctx, newEvent(task, codeagentbus.RoleExecutor, codeagentbus.EventCompleted, map[string]interface{}{
		"context": bundleToMap(result.Context),
	}))
	return result, logs, nil
}

func initializeGitRepo(repoDir string) ([]string, error) {
	var logs []string
	for _, args := range [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "codeagent@example.local"},
		{"git", "config", "user.name", "CodeAgent Hub"},
		{"git", "add", "."},
		{"git", "commit", "-m", "initial import"},
	} {
		output, err := runCommand(context.Background(), repoDir, args[0], args[1:]...)
		logs = append(logs, output...)
		if err != nil {
			return logs, err
		}
	}
	return logs, nil
}

func runAgentCommand(ctx context.Context, repoDir string, task core.Task) ([]string, error) {
	command, err := resolveAgentCommand(task.TaskSpec.AgentType, task.TaskSpec.Runtime.Command)
	if err != nil {
		return nil, err
	}
	env := os.Environ()
	env = append(env, "CODEAGENT_REPO_DIR="+repoDir)
	env = append(env, "CODEAGENT_INSTRUCTION="+task.TaskSpec.Instruction)
	env = append(env, "CODEAGENT_TEST_COMMAND="+task.TaskSpec.TestCommand)
	if strings.EqualFold(task.TaskSpec.AgentType, "openshell") || strings.EqualFold(task.TaskSpec.AgentType, "openshell-codex") {
		env = append(env, "CODEAGENT_AGENT_TYPE=codex")
	}
	if envValue("AGENT_SANDBOX_BACKEND", env) == "openshell" {
		return runOpenShellCommand(ctx, envValue("AGENT_OPENSHELL_BIN", env), repoDir, env, command)
	}
	output, err := runCommandEnv(ctx, repoDir, env, "bash", "-lc", command)
	return output, err
}

func runOpenShellCommand(ctx context.Context, openshellBin, repoDir string, env []string, command string) ([]string, error) {
	if strings.TrimSpace(openshellBin) == "" {
		openshellBin = "openshell"
	}
	wrapped := fmt.Sprintf("cd %q && %s", repoDir, command)
	return runCommandEnv(ctx, "", env, openshellBin, "sandbox", "create", "--", "bash", "-lc", wrapped)
}

func collectExecutorResult(ctx context.Context, repoDir, workspace string, task core.Task) (Result, error) {
	result := Result{
		AgentType:   task.TaskSpec.AgentType,
		RepoSource:  task.TaskSpec.RepoURL,
		Workspace:   workspace,
		RepoDir:     repoDir,
		Instruction: task.TaskSpec.Instruction,
		Context: ContextBundle{
			Instruction:    task.TaskSpec.Instruction,
			RepoSource:     task.TaskSpec.RepoURL,
			Workspace:      workspace,
			RepoDir:        repoDir,
			TestCommand:    task.TaskSpec.TestCommand,
			ReviewRequired: task.TaskSpec.ReviewRequired,
		},
	}
	diffStat, err := runCommand(ctx, repoDir, "git", "diff", "--stat")
	if err != nil {
		return result, err
	}
	result.DiffStat = strings.TrimSpace(strings.Join(diffStat, "\n"))
	result.Context.DiffStat = result.DiffStat
	diff, err := runCommand(ctx, repoDir, "git", "diff", "--", ".")
	if err != nil {
		return result, err
	}
	result.Diff = strings.TrimSpace(strings.Join(diff, "\n"))
	result.Context.Diff = result.Diff
	changedFiles, err := runCommand(ctx, repoDir, "git", "diff", "--name-only")
	if err == nil {
		result.Context.ChangedFiles = changedFiles
	}

	result.Test.Command = task.TaskSpec.TestCommand
	result.Review.Required = task.TaskSpec.ReviewRequired
	return result, nil
}

func RunTesterPhase(ctx context.Context, result Result) Result {
	if result.Context.TestCommand == "" {
		result.Test.Status = "skipped"
		result.Context.TestStatus = result.Test.Status
		return result
	}
	result.Test.Command = result.Context.TestCommand
	output, err := runCommand(ctx, result.RepoDir, "bash", "-lc", result.Context.TestCommand)
	result.Test.Output = strings.TrimSpace(strings.Join(output, "\n"))
	if err != nil {
		result.Test.Status = "failed"
	} else {
		result.Test.Status = "passed"
	}
	result.Context.TestStatus = result.Test.Status
	result.Context.TestOutput = result.Test.Output
	return result
}

func RunReviewerPhase(ctx context.Context, result Result) Result {
	result.Review.Required = result.Context.ReviewRequired
	if !result.Review.Required {
		result.Review.Status = "skipped"
		return result
	}
	if result.Context.TestStatus == "failed" {
		result.Review.Status = "changes_requested"
		result.Review.Summary = "tests failed"
		return result
	}
	output, err := runCommand(ctx, result.RepoDir, "git", "diff", "--check")
	if err != nil {
		result.Review.Status = "changes_requested"
		result.Review.Summary = strings.TrimSpace(strings.Join(output, "\n"))
		return result
	}
	result.Review.Status = "approved"
	result.Review.Summary = "no blocking issues found"
	return result
}

func runCommand(ctx context.Context, dir, name string, args ...string) ([]string, error) {
	return runCommandEnv(ctx, dir, os.Environ(), name, args...)
}

func runCommandEnv(ctx context.Context, dir string, env []string, name string, args ...string) ([]string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	lines := mergeOutput(stdout.String(), stderr.String())
	if err != nil {
		return lines, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return lines, nil
}

func mergeOutput(parts ...string) []string {
	var lines []string
	for _, part := range parts {
		for _, line := range strings.Split(strings.TrimSpace(part), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	return lines
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		return copyFile(path, target, info.Mode())
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func envValue(key string, env []string) string {
	prefix := key + "="
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			return strings.TrimPrefix(item, prefix)
		}
	}
	return ""
}
