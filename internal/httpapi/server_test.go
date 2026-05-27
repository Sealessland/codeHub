package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"genie-edgecloud-platform/internal/auth"
	"genie-edgecloud-platform/internal/codeagent"
	"genie-edgecloud-platform/internal/codeagentbus"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/service"
	"genie-edgecloud-platform/internal/store/memory"
)

func TestServerTaskFlow(t *testing.T) {
	cfg := config.Config{
		AgentBootstrapToken:     "bootstrap-token",
		JWTSecret:               "test-secret",
		TokenTTL:                time.Hour,
		TaskExecutionDuration:   20 * time.Millisecond,
		NodeMonitorInterval:     time.Second,
		HeartbeatUnhealthyAfter: time.Second,
		HeartbeatOfflineAfter:   2 * time.Second,
	}
	store := memory.NewStore()
	cfg.TaskSecretKey = "test-secret-key"
	tokenManager := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	scheduler := service.NewScheduler(store, cfg, nil)
	authService := service.NewAuthService(store, tokenManager)
	workspaceService := service.NewWorkspaceService(store)
	nodeService := service.NewNodeService(store)
	agentService := service.NewAgentService(store, cfg.AgentBootstrapToken)
	taskService := service.NewTaskService(store, scheduler, cfg.TaskSecretKey)
	server := NewServer(cfg, authService, workspaceService, nodeService, agentService, taskService, tokenManager, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go scheduler.Run(ctx)

	registerResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/register", "", map[string]string{
		"username": "alice",
		"password": "super-secret-password",
	})
	if registerResp.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want %d", registerResp.Code, http.StatusCreated)
	}
	var registerBody struct {
		Data struct {
			Token string `json:"token"`
			User  core.User
		} `json:"data"`
	}
	decodeBody(t, registerResp, &registerBody)
	token := registerBody.Data.Token

	workspaceResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/workspaces", token, map[string]string{
		"name": "demo-space",
	})
	if workspaceResp.Code != http.StatusCreated {
		t.Fatalf("create workspace status = %d, want %d", workspaceResp.Code, http.StatusCreated)
	}
	var workspaceBody struct {
		Data core.Workspace `json:"data"`
	}
	decodeBody(t, workspaceResp, &workspaceBody)

	agentResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/agent/register", "", map[string]interface{}{
		"bootstrap_token": "bootstrap-token",
		"name":            "edge-demo-1",
		"region":          "cn-sz",
		"cpu_total":       4,
		"memory_total_mb": 8192,
		"security_level":  "high",
		"tags": map[string]string{
			"camera": "true",
		},
	})
	if agentResp.Code != http.StatusCreated {
		t.Fatalf("register agent status = %d, want %d", agentResp.Code, http.StatusCreated)
	}
	var agentBody struct {
		Data struct {
			Node       core.Node `json:"node"`
			AgentToken string    `json:"agent_token"`
		} `json:"data"`
	}
	decodeBody(t, agentResp, &agentBody)

	taskResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/tasks", token, map[string]interface{}{
		"workspace_id":   workspaceBody.Data.ID,
		"name":           "image-inference-job",
		"target_policy":  "edge",
		"priority":       5,
		"security_level": "medium",
		"required_tags": map[string]string{
			"camera": "true",
		},
		"resource": map[string]int{
			"cpu":       1,
			"memory_mb": 512,
		},
		"runtime": map[string]string{
			"type":    "shell",
			"command": "echo hello genie",
		},
	})
	if taskResp.Code != http.StatusCreated {
		t.Fatalf("create task status = %d, want %d", taskResp.Code, http.StatusCreated)
	}
	var taskBody struct {
		Data core.Task `json:"data"`
	}
	decodeBody(t, taskResp, &taskBody)

	var claimed struct {
		Data struct {
			Available bool         `json:"available"`
			Task      core.Task    `json:"task"`
			Run       core.TaskRun `json:"run"`
		} `json:"data"`
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		claimResp := doAgentJSONRequest(
			t,
			server.Routes(),
			http.MethodPost,
			"/api/v1/agent/tasks/claim",
			agentBody.Data.Node.ID,
			agentBody.Data.AgentToken,
			map[string]string{},
		)
		if claimResp.Code != http.StatusOK {
			t.Fatalf("claim task status = %d, want %d", claimResp.Code, http.StatusOK)
		}
		decodeBody(t, claimResp, &claimed)
		if claimed.Data.Available {
			completeResp := doAgentJSONRequest(
				t,
				server.Routes(),
				http.MethodPost,
				"/api/v1/agent/tasks/"+claimed.Data.Task.ID+"/complete",
				agentBody.Data.Node.ID,
				agentBody.Data.AgentToken,
				map[string]interface{}{
					"run_id": claimed.Data.Run.ID,
					"status": core.TaskStatusSucceeded,
					"result": "task completed by test agent",
					"logs":   []string{"agent executed shell command", "task completed successfully"},
				},
			)
			if completeResp.Code != http.StatusOK {
				t.Fatalf("complete task status = %d, want %d", completeResp.Code, http.StatusOK)
			}
		}
		getTaskResp := doJSONRequest(t, server.Routes(), http.MethodGet, "/api/v1/tasks/"+taskBody.Data.ID, token, nil)
		if getTaskResp.Code != http.StatusOK {
			t.Fatalf("get task status = %d, want %d", getTaskResp.Code, http.StatusOK)
		}
		var getTaskBody struct {
			Data struct {
				Task core.Task    `json:"task"`
				Run  core.TaskRun `json:"run"`
			} `json:"data"`
		}
		decodeBody(t, getTaskResp, &getTaskBody)
		if getTaskBody.Data.Task.Status == core.TaskStatusSucceeded {
			if getTaskBody.Data.Task.AssignedNode == "" {
				t.Fatal("expected assigned node in task detail")
			}
			logResp := doJSONRequest(t, server.Routes(), http.MethodGet, "/api/v1/tasks/"+taskBody.Data.ID+"/logs", token, nil)
			if logResp.Code != http.StatusOK {
				t.Fatalf("task logs status = %d, want %d", logResp.Code, http.StatusOK)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("task did not reach succeeded state before timeout")
}

func TestServerCodeAgentTaskAndMetrics(t *testing.T) {
	cfg := config.Config{
		AgentBootstrapToken:     "bootstrap-token",
		JWTSecret:               "test-secret",
		TaskSecretKey:           "task-secret-key",
		TokenTTL:                time.Hour,
		TaskExecutionDuration:   20 * time.Millisecond,
		NodeMonitorInterval:     time.Second,
		HeartbeatUnhealthyAfter: time.Second,
		HeartbeatOfflineAfter:   2 * time.Second,
	}
	store := memory.NewStore()
	tokenManager := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	scheduler := service.NewScheduler(store, cfg, nil)
	authService := service.NewAuthService(store, tokenManager)
	workspaceService := service.NewWorkspaceService(store)
	nodeService := service.NewNodeService(store)
	agentService := service.NewAgentService(store, cfg.AgentBootstrapToken)
	taskService := service.NewTaskService(store, scheduler, cfg.TaskSecretKey)
	server := NewServer(cfg, authService, workspaceService, nodeService, agentService, taskService, tokenManager, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go scheduler.Run(ctx)

	registerResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/register", "", map[string]string{
		"username": "bob",
		"password": "super-secret-password",
	})
	var registerBody struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	decodeBody(t, registerResp, &registerBody)
	token := registerBody.Data.Token

	workspaceResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/workspaces", token, map[string]string{
		"name": "code-jobs",
	})
	var workspaceBody struct {
		Data core.Workspace `json:"data"`
	}
	decodeBody(t, workspaceResp, &workspaceBody)

	tempRepo := t.TempDir()
	if err := os.WriteFile(filepath.Join(tempRepo, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("WriteFile error = %v", err)
	}
	agentResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/agent/register", "", map[string]interface{}{
		"bootstrap_token": "bootstrap-token",
		"name":            "runner-1",
		"region":          "local",
		"cpu_total":       4,
		"memory_total_mb": 8192,
		"security_level":  "high",
		"tags": map[string]string{
			"docker": "true",
			"git":    "true",
		},
	})
	var agentBody struct {
		Data struct {
			Node       core.Node `json:"node"`
			AgentToken string    `json:"agent_token"`
		} `json:"data"`
	}
	decodeBody(t, agentResp, &agentBody)

	taskResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/tasks", token, map[string]interface{}{
		"workspace_id":    workspaceBody.Data.ID,
		"name":            "update-readme",
		"task_type":       "coding_agent_job",
		"agent_type":      "codex",
		"repo_url":        "file://" + tempRepo,
		"base_branch":     "",
		"workdir":         "/workspace/repo",
		"instruction":     "append a line to README",
		"test_command":    "test -f README.md",
		"review_required": true,
		"target_policy":   "edge",
		"priority":        5,
		"security_level":  "high",
		"required_tags": map[string]string{
			"docker": "true",
			"git":    "true",
		},
		"resource": map[string]int{
			"cpu":       1,
			"memory_mb": 128,
		},
		"runtime": map[string]string{
			"type":    "shell",
			"command": "printf '\nupdated\n' >> \"$CODEAGENT_REPO_DIR/README.md\"",
		},
		"secret_env": map[string]string{
			"OPENAI_API_KEY": "secret",
		},
	})
	if taskResp.Code != http.StatusCreated {
		t.Fatalf("create code task status = %d, want %d", taskResp.Code, http.StatusCreated)
	}
	var taskBody struct {
		Data core.Task `json:"data"`
	}
	decodeBody(t, taskResp, &taskBody)
	if taskBody.Data.TaskSpec.SecretEnvEncrypted["OPENAI_API_KEY"] == "" {
		t.Fatal("expected encrypted secret env")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		claimResp := doAgentJSONRequest(
			t,
			server.Routes(),
			http.MethodPost,
			"/api/v1/agent/tasks/claim",
			agentBody.Data.Node.ID,
			agentBody.Data.AgentToken,
			map[string]string{},
		)
		var claimed struct {
			Data struct {
				Available bool         `json:"available"`
				Task      core.Task    `json:"task"`
				Run       core.TaskRun `json:"run"`
			} `json:"data"`
		}
		decodeBody(t, claimResp, &claimed)
		if claimed.Data.Available {
			completeResp := doAgentJSONRequest(
				t,
				server.Routes(),
				http.MethodPost,
				"/api/v1/agent/tasks/"+claimed.Data.Task.ID+"/complete",
				agentBody.Data.Node.ID,
				agentBody.Data.AgentToken,
				map[string]interface{}{
					"run_id": claimed.Data.Run.ID,
					"status": core.TaskStatusSucceeded,
					"result": "{\"diff_summary\":{\"files_changed\":1}}",
					"logs":   []string{"runner completed code task"},
				},
			)
			if completeResp.Code != http.StatusOK {
				t.Fatalf("complete code task status = %d, want %d", completeResp.Code, http.StatusOK)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	getTaskResp := doJSONRequest(t, server.Routes(), http.MethodGet, "/api/v1/tasks/"+taskBody.Data.ID, token, nil)
	var getTaskBody struct {
		Data struct {
			Task core.Task `json:"task"`
		} `json:"data"`
	}
	decodeBody(t, getTaskResp, &getTaskBody)
	if getTaskBody.Data.Task.Status != core.TaskStatusSucceeded {
		t.Fatalf("task status = %s, want succeeded", getTaskBody.Data.Task.Status)
	}

	metricsResp := doJSONRequest(t, server.Routes(), http.MethodGet, "/metrics", "", nil)
	body := metricsResp.Body.String()
	if !bytes.Contains([]byte(body), []byte("codeagenthub_tasks_created_total")) {
		t.Fatal("expected metrics output")
	}
}

func TestServerRealCodeAgentBuildFlow(t *testing.T) {
	cfg := config.Config{
		AgentBootstrapToken:     "bootstrap-token",
		JWTSecret:               "test-secret",
		TaskSecretKey:           "task-secret-key",
		TokenTTL:                time.Hour,
		TaskExecutionDuration:   20 * time.Millisecond,
		NodeMonitorInterval:     time.Second,
		HeartbeatUnhealthyAfter: time.Second,
		HeartbeatOfflineAfter:   2 * time.Second,
	}
	store := memory.NewStore()
	tokenManager := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	scheduler := service.NewScheduler(store, cfg, nil)
	authService := service.NewAuthService(store, tokenManager)
	workspaceService := service.NewWorkspaceService(store)
	nodeService := service.NewNodeService(store)
	agentService := service.NewAgentService(store, cfg.AgentBootstrapToken)
	taskService := service.NewTaskService(store, scheduler, cfg.TaskSecretKey)
	server := NewServer(cfg, authService, workspaceService, nodeService, agentService, taskService, tokenManager, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go scheduler.Run(ctx)

	registerResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/register", "", map[string]string{
		"username": "carol",
		"password": "super-secret-password",
	})
	var registerBody struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	decodeBody(t, registerResp, &registerBody)
	token := registerBody.Data.Token

	workspaceResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/workspaces", token, map[string]string{
		"name": "build-jobs",
	})
	var workspaceBody struct {
		Data core.Workspace `json:"data"`
	}
	decodeBody(t, workspaceResp, &workspaceBody)

	tempRepo := t.TempDir()
	writeFile := func(name, content string) {
		if err := os.WriteFile(filepath.Join(tempRepo, name), []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile %s error = %v", name, err)
		}
	}
	writeFile("go.mod", "module sampleapp\n\ngo 1.26\n")
	writeFile("main.go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(Greet(\"Alice\"))\n}\n")
	writeFile("greet.go", "package main\n\nfunc Greet(name string) string {\n\treturn \"TODO\"\n}\n")
	writeFile("greet_test.go", "package main\n\nimport \"testing\"\n\nfunc TestGreet(t *testing.T) {\n\tif got := Greet(\"Alice\"); got != \"Hello, Alice!\" {\n\t\tt.Fatalf(\"unexpected greeting: %s\", got)\n\t}\n}\n")

	agentResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/agent/register", "", map[string]interface{}{
		"bootstrap_token": "bootstrap-token",
		"name":            "runner-real",
		"region":          "local",
		"cpu_total":       4,
		"memory_total_mb": 8192,
		"security_level":  "high",
		"tags": map[string]string{
			"docker": "true",
			"git":    "true",
		},
	})
	var agentBody struct {
		Data struct {
			Node       core.Node `json:"node"`
			AgentToken string    `json:"agent_token"`
		} `json:"data"`
	}
	decodeBody(t, agentResp, &agentBody)

	taskResp := doJSONRequest(t, server.Routes(), http.MethodPost, "/api/v1/tasks", token, map[string]interface{}{
		"workspace_id":    workspaceBody.Data.ID,
		"name":            "fix-greet",
		"task_type":       "coding_agent_job",
		"agent_type":      "shell",
		"repo_url":        "file://" + tempRepo,
		"instruction":     "Fix Greet so that tests pass",
		"test_command":    "go test ./...",
		"review_required": true,
		"target_policy":   "edge",
		"priority":        5,
		"security_level":  "high",
		"required_tags": map[string]string{
			"docker": "true",
			"git":    "true",
		},
		"resource": map[string]int{
			"cpu":       1,
			"memory_mb": 128,
		},
		"runtime": map[string]string{
			"type":    "shell",
			"command": "cat > \"$CODEAGENT_REPO_DIR/greet.go\" <<'EOF'\npackage main\n\nimport \"fmt\"\n\nfunc Greet(name string) string {\n\treturn fmt.Sprintf(\"Hello, %s!\", name)\n}\nEOF\n",
		},
	})
	if taskResp.Code != http.StatusCreated {
		t.Fatalf("create task status = %d, want %d", taskResp.Code, http.StatusCreated)
	}
	var taskBody struct {
		Data core.Task `json:"data"`
	}
	decodeBody(t, taskResp, &taskBody)

	var claimed struct {
		Data struct {
			Available bool         `json:"available"`
			Task      core.Task    `json:"task"`
			Run       core.TaskRun `json:"run"`
		} `json:"data"`
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		claimResp := doAgentJSONRequest(
			t,
			server.Routes(),
			http.MethodPost,
			"/api/v1/agent/tasks/claim",
			agentBody.Data.Node.ID,
			agentBody.Data.AgentToken,
			map[string]string{},
		)
		decodeBody(t, claimResp, &claimed)
		if claimed.Data.Available {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !claimed.Data.Available {
		t.Fatal("expected task to be claimable")
	}

	runCfg := config.AgentConfig{
		SandboxRoot:    t.TempDir(),
		KeepWorkspace:  false,
		CommandTimeout: 30 * time.Second,
	}
	resultJSON, logs, errMessage, status := codeagent.Run(context.Background(), runCfg, claimed.Data.Task, codeagentbus.NoopPublisher{})
	if status != core.TaskStatusSucceeded {
		t.Fatalf("codeagent.Run status = %s err = %s logs = %v", status, errMessage, logs)
	}
	completeResp := doAgentJSONRequest(
		t,
		server.Routes(),
		http.MethodPost,
		"/api/v1/agent/tasks/"+claimed.Data.Task.ID+"/complete",
		agentBody.Data.Node.ID,
		agentBody.Data.AgentToken,
		map[string]interface{}{
			"run_id": claimed.Data.Run.ID,
			"status": status,
			"result": resultJSON,
			"logs":   logs,
		},
	)
	if completeResp.Code != http.StatusOK {
		t.Fatalf("complete task status = %d, want %d", completeResp.Code, http.StatusOK)
	}

	getTaskResp := doJSONRequest(t, server.Routes(), http.MethodGet, "/api/v1/tasks/"+taskBody.Data.ID, token, nil)
	var getTaskBody struct {
		Data struct {
			Task core.Task `json:"task"`
		} `json:"data"`
	}
	decodeBody(t, getTaskResp, &getTaskBody)
	if getTaskBody.Data.Task.Status != core.TaskStatusSucceeded {
		t.Fatalf("task status = %s, want succeeded", getTaskBody.Data.Task.Status)
	}

	var result codeagent.Result
	if err := json.Unmarshal([]byte(getTaskBody.Data.Task.Result), &result); err != nil {
		t.Fatalf("unmarshal task result error = %v", err)
	}
	if result.Test.Status != "passed" {
		t.Fatalf("test status = %s, want passed", result.Test.Status)
	}
	if result.Review.Status != "approved" {
		t.Fatalf("review status = %s, want approved", result.Review.Status)
	}
	if len(result.Context.ChangedFiles) == 0 {
		t.Fatal("expected changed files in result context")
	}
}

func doJSONRequest(t *testing.T, handler http.Handler, method, path, token string, payload interface{}) *httptest.ResponseRecorder {
	t.Helper()
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func doAgentJSONRequest(
	t *testing.T,
	handler http.Handler,
	method, path, nodeID, agentToken string,
	payload interface{},
) *httptest.ResponseRecorder {
	t.Helper()
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("X-Agent-Node-ID", nodeID)
	req.Header.Set("X-Agent-Token", agentToken)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder, target interface{}) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("json.Unmarshal() error = %v; body = %s", err, recorder.Body.String())
	}
}
