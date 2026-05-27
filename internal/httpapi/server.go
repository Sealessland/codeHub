package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/audit"
	"genie-edgecloud-platform/internal/auth"
	"genie-edgecloud-platform/internal/config"
	"genie-edgecloud-platform/internal/core"
	"genie-edgecloud-platform/internal/observability/metrics"
	"genie-edgecloud-platform/internal/service"
)

type Server struct {
	cfg              config.Config
	authService      *service.AuthService
	workspaceService *service.WorkspaceService
	nodeService      *service.NodeService
	agentService     *service.AgentService
	taskService      *service.TaskService
	tokenManager     *auth.TokenManager
	auditLogger      audit.Logger
}

type contextKey string

const claimsContextKey contextKey = "claims"

type response struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func NewServer(
	cfg config.Config,
	authService *service.AuthService,
	workspaceService *service.WorkspaceService,
	nodeService *service.NodeService,
	agentService *service.AgentService,
	taskService *service.TaskService,
	tokenManager *auth.TokenManager,
	auditLogger audit.Logger,
) *Server {
	if auditLogger == nil {
		auditLogger = audit.NoopLogger{}
	}
	return &Server{
		cfg:              cfg,
		authService:      authService,
		workspaceService: workspaceService,
		nodeService:      nodeService,
		agentService:     agentService,
		taskService:      taskService,
		tokenManager:     tokenManager,
		auditLogger:      auditLogger,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.Handle("GET /metrics", metrics.Handler())
	mux.HandleFunc("POST /api/v1/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/agent/register", s.handleAgentRegister)

	mux.Handle("POST /api/v1/workspaces", s.authenticated(http.HandlerFunc(s.handleCreateWorkspace)))
	mux.Handle("GET /api/v1/workspaces", s.authenticated(http.HandlerFunc(s.handleListWorkspaces)))
	mux.Handle("POST /api/v1/nodes/register", s.authenticated(http.HandlerFunc(s.handleRegisterNode)))
	mux.Handle("GET /api/v1/nodes", s.authenticated(http.HandlerFunc(s.handleListNodes)))
	mux.Handle("POST /api/v1/nodes/{nodeID}/heartbeat", s.authenticated(http.HandlerFunc(s.handleNodeHeartbeat)))
	mux.Handle("POST /api/v1/tasks", s.authenticated(http.HandlerFunc(s.handleCreateTask)))
	mux.Handle("GET /api/v1/tasks", s.authenticated(http.HandlerFunc(s.handleListTasks)))
	mux.Handle("GET /api/v1/tasks/{taskID}", s.authenticated(http.HandlerFunc(s.handleGetTask)))
	mux.Handle("POST /api/v1/tasks/{taskID}/cancel", s.authenticated(http.HandlerFunc(s.handleCancelTask)))
	mux.Handle("GET /api/v1/tasks/{taskID}/logs", s.authenticated(http.HandlerFunc(s.handleTaskLogs)))
	mux.Handle("POST /api/v1/agent/heartbeat", s.agentAuthenticated(http.HandlerFunc(s.handleAgentHeartbeat)))
	mux.Handle("POST /api/v1/agent/tasks/claim", s.agentAuthenticated(http.HandlerFunc(s.handleAgentClaimTask)))
	mux.Handle("POST /api/v1/agent/tasks/{taskID}/logs", s.agentAuthenticated(http.HandlerFunc(s.handleAgentTaskLog)))
	mux.Handle("POST /api/v1/agent/tasks/{taskID}/complete", s.agentAuthenticated(http.HandlerFunc(s.handleAgentCompleteTask)))

	return s.logging(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "service healthy",
		Data: map[string]string{
			"service": "genie-edgecloud-platform",
			"phase":   "mvp",
		},
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	user, token, err := s.authService.Register(r.Context(), req.Username, req.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response{
		Code:    "ok",
		Message: "user registered",
		Data: authResponse{
			Token: token,
			User:  user,
		},
	})
	_ = s.auditLogger.Log(r.Context(), audit.Event{
		Action:    "user.register",
		ActorID:   user.ID,
		ActorName: user.Username,
		CreatedAt: time.Now().UTC(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	user, token, err := s.authService.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "login successful",
		Data: authResponse{
			Token: token,
			User:  user,
		},
	})
	_ = s.auditLogger.Log(r.Context(), audit.Event{
		Action:    "user.login",
		ActorID:   user.ID,
		ActorName: user.Username,
		CreatedAt: time.Now().UTC(),
	})
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	var req createWorkspaceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	workspace, err := s.workspaceService.Create(r.Context(), claims.UserID, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response{
		Code:    "ok",
		Message: "workspace created",
		Data:    workspace,
	})
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	workspaces, err := s.workspaceService.ListByUser(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "workspace list",
		Data:    workspaces,
	})
}

func (s *Server) handleRegisterNode(w http.ResponseWriter, r *http.Request) {
	var req registerNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	node, err := s.nodeService.Register(r.Context(), service.RegisterNodeInput{
		Name:          req.Name,
		NodeType:      req.NodeType,
		Region:        req.Region,
		Tags:          req.Tags,
		CPUQuota:      req.CPUQuota,
		MemoryQuotaMB: req.MemoryQuotaMB,
		SecurityLevel: req.SecurityLevel,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response{
		Code:    "ok",
		Message: "node registered",
		Data:    node,
	})
}

func (s *Server) handleAgentRegister(w http.ResponseWriter, r *http.Request) {
	var req agentRegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	node, token, err := s.agentService.Register(r.Context(), service.AgentRegisterInput{
		BootstrapToken: req.BootstrapToken,
		Name:           req.Name,
		Region:         req.Region,
		Tags:           req.Tags,
		CPUQuota:       req.CPUQuota,
		MemoryQuotaMB:  req.MemoryQuotaMB,
		SecurityLevel:  req.SecurityLevel,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response{
		Code:    "ok",
		Message: "agent registered",
		Data: agentRegisterResponse{
			Node:       node,
			AgentToken: token,
		},
	})
	_ = s.auditLogger.Log(r.Context(), audit.Event{
		Action:       "agent.register",
		ResourceType: "node",
		ResourceID:   node.ID,
		Metadata: map[string]interface{}{
			"name":      node.Name,
			"node_type": node.NodeType,
		},
		CreatedAt: time.Now().UTC(),
	})
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodeService.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "node list",
		Data:    nodes,
	})
}

func (s *Server) handleNodeHeartbeat(w http.ResponseWriter, r *http.Request) {
	var req heartbeatRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	nodeID := r.PathValue("nodeID")
	node, err := s.nodeService.Heartbeat(r.Context(), nodeID, service.HeartbeatInput{
		CPUUsed:      req.CPUUsed,
		MemoryUsedMB: req.MemoryUsedMB,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "heartbeat accepted",
		Data:    node,
	})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	var req createTaskRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	if err := s.workspaceService.EnsureMembership(r.Context(), req.WorkspaceID, claims.UserID); err != nil {
		writeError(w, err)
		return
	}
	task, err := s.taskService.Create(r.Context(), service.CreateTaskInput{
		WorkspaceID:    req.WorkspaceID,
		TaskName:       req.Name,
		TargetPolicy:   req.TargetPolicy,
		Priority:       req.Priority,
		TaskType:       req.TaskType,
		AgentType:      req.AgentType,
		RepoURL:        req.RepoURL,
		BaseBranch:     req.BaseBranch,
		Workdir:        req.Workdir,
		Instruction:    req.Instruction,
		TestCommand:    req.TestCommand,
		ReviewRequired: req.ReviewRequired,
		ModelName:      req.ModelName,
		InputURI:       req.InputURI,
		Resource:       core.ResourceRequest{CPU: req.Resource.CPU, MemoryMB: req.Resource.MemoryMB},
		Runtime:        core.RuntimeSpec{Type: req.Runtime.Type, Image: req.Runtime.Image, Command: req.Runtime.Command},
		RequiredTags:   req.RequiredTags,
		SecurityLevel:  req.SecurityLevel,
		SecretEnv:      req.SecretEnv,
		CreatedBy:      claims.UserID,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response{
		Code:    "ok",
		Message: "task created",
		Data:    task,
	})
	metrics.IncTaskCreated(task.TaskSpec.TaskType)
	_ = s.auditLogger.Log(r.Context(), audit.Event{
		Action:       "task.create",
		ActorID:      claims.UserID,
		ActorName:    claims.Username,
		ResourceType: "task",
		ResourceID:   task.ID,
		CreatedAt:    time.Now().UTC(),
	})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	workspaceID := r.URL.Query().Get("workspace_id")
	if workspaceID == "" {
		writeError(w, apperr.Validation("workspace_id query is required"))
		return
	}
	if err := s.workspaceService.EnsureMembership(r.Context(), workspaceID, claims.UserID); err != nil {
		writeError(w, err)
		return
	}
	tasks, err := s.taskService.ListByWorkspace(r.Context(), workspaceID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "task list",
		Data:    tasks,
	})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	taskID := r.PathValue("taskID")
	task, run, err := s.taskService.Get(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.workspaceService.EnsureMembership(r.Context(), task.WorkspaceID, claims.UserID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "task detail",
		Data: map[string]interface{}{
			"task": task,
			"run":  run,
		},
	})
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	taskID := r.PathValue("taskID")
	task, run, err := s.taskService.Get(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.workspaceService.EnsureMembership(r.Context(), task.WorkspaceID, claims.UserID); err != nil {
		writeError(w, err)
		return
	}
	_ = run
	updated, err := s.taskService.Cancel(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "task canceled",
		Data:    updated,
	})
	metrics.IncTaskCanceled(updated.TaskSpec.TaskType)
	_ = s.auditLogger.Log(r.Context(), audit.Event{
		Action:       "task.cancel",
		ActorID:      claims.UserID,
		ActorName:    claims.Username,
		ResourceType: "task",
		ResourceID:   updated.ID,
		CreatedAt:    time.Now().UTC(),
	})
}

func (s *Server) handleTaskLogs(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	taskID := r.PathValue("taskID")
	task, _, err := s.taskService.Get(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.workspaceService.EnsureMembership(r.Context(), task.WorkspaceID, claims.UserID); err != nil {
		writeError(w, err)
		return
	}
	logs, err := s.taskService.Logs(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "task logs",
		Data:    logs,
	})
}

func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	nodeID, agentToken, ok := s.agentCredentials(w, r)
	if !ok {
		return
	}
	var req heartbeatRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	node, err := s.agentService.Heartbeat(r.Context(), service.AgentHeartbeatInput{
		NodeID:       nodeID,
		AgentToken:   agentToken,
		CPUUsed:      req.CPUUsed,
		MemoryUsedMB: req.MemoryUsedMB,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "agent heartbeat accepted",
		Data:    node,
	})
	metrics.IncAgentHeartbeat()
}

func (s *Server) handleAgentClaimTask(w http.ResponseWriter, r *http.Request) {
	nodeID, agentToken, ok := s.agentCredentials(w, r)
	if !ok {
		return
	}
	task, run, available, err := s.agentService.ClaimTask(r.Context(), nodeID, agentToken)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "agent claim task",
		Data: map[string]interface{}{
			"available": available,
			"task":      task,
			"run":       run,
		},
	})
	if available {
		metrics.IncAgentClaim(task.TaskSpec.TaskType)
	}
}

func (s *Server) handleAgentTaskLog(w http.ResponseWriter, r *http.Request) {
	nodeID, agentToken, ok := s.agentCredentials(w, r)
	if !ok {
		return
	}
	taskID := r.PathValue("taskID")
	var req agentTaskLogRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	if err := s.agentService.AppendTaskLog(r.Context(), nodeID, agentToken, taskID, req.RunID, req.Content); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "agent task log accepted",
	})
}

func (s *Server) handleAgentCompleteTask(w http.ResponseWriter, r *http.Request) {
	nodeID, agentToken, ok := s.agentCredentials(w, r)
	if !ok {
		return
	}
	taskID := r.PathValue("taskID")
	var req agentCompleteTaskRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, apperr.Validation("invalid json body"))
		return
	}
	task, err := s.agentService.CompleteTask(r.Context(), service.AgentTaskResultInput{
		NodeID:       nodeID,
		AgentToken:   agentToken,
		TaskID:       taskID,
		RunID:        req.RunID,
		Status:       req.Status,
		Result:       req.Result,
		ErrorMessage: req.ErrorMessage,
		Logs:         req.Logs,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response{
		Code:    "ok",
		Message: "agent task completion accepted",
		Data:    task,
	})
	metrics.IncAgentCompletion(task.Status)
	_ = s.auditLogger.Log(r.Context(), audit.Event{
		Action:       "agent.complete_task",
		ResourceType: "task",
		ResourceID:   task.ID,
		Metadata: map[string]interface{}{
			"status": task.Status,
		},
		CreatedAt: time.Now().UTC(),
	})
}

func (s *Server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(w, apperr.Unauthorized("missing bearer token"))
			return
		}
		claims, err := s.tokenManager.Parse(strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))
		if err != nil {
			writeError(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), claimsContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) agentAuthenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nodeID := strings.TrimSpace(r.Header.Get("X-Agent-Node-ID"))
		agentToken := strings.TrimSpace(r.Header.Get("X-Agent-Token"))
		if nodeID == "" || agentToken == "" {
			writeError(w, apperr.Unauthorized("missing agent credentials"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func claimsFromContext(ctx context.Context) core.Claims {
	claims, _ := ctx.Value(claimsContextKey).(core.Claims)
	return claims
}

func (s *Server) agentCredentials(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	nodeID := strings.TrimSpace(r.Header.Get("X-Agent-Node-ID"))
	agentToken := strings.TrimSpace(r.Header.Get("X-Agent-Token"))
	if nodeID == "" || agentToken == "" {
		writeError(w, apperr.Unauthorized("missing agent credentials"))
		return "", "", false
	}
	return nodeID, agentToken, true
}

func decodeJSON(r *http.Request, target interface{}) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, payload response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, apperr.Status(err), response{
		Code:    apperr.Code(err),
		Message: apperr.Message(err),
	})
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type authResponse struct {
	Token string    `json:"token"`
	User  core.User `json:"user"`
}

type createWorkspaceRequest struct {
	Name string `json:"name"`
}

type registerNodeRequest struct {
	Name          string            `json:"name"`
	NodeType      string            `json:"node_type"`
	Region        string            `json:"region"`
	Tags          map[string]string `json:"tags"`
	CPUQuota      int               `json:"cpu_total"`
	MemoryQuotaMB int               `json:"memory_total_mb"`
	SecurityLevel string            `json:"security_level"`
}

type agentRegisterRequest struct {
	BootstrapToken string            `json:"bootstrap_token"`
	Name           string            `json:"name"`
	Region         string            `json:"region"`
	Tags           map[string]string `json:"tags"`
	CPUQuota       int               `json:"cpu_total"`
	MemoryQuotaMB  int               `json:"memory_total_mb"`
	SecurityLevel  string            `json:"security_level"`
}

type agentRegisterResponse struct {
	Node       core.Node `json:"node"`
	AgentToken string    `json:"agent_token"`
}

type heartbeatRequest struct {
	CPUUsed      int `json:"cpu_used"`
	MemoryUsedMB int `json:"memory_used_mb"`
}

type agentTaskLogRequest struct {
	RunID   string `json:"run_id"`
	Content string `json:"content"`
}

type agentCompleteTaskRequest struct {
	RunID        string   `json:"run_id"`
	Status       string   `json:"status"`
	Result       string   `json:"result"`
	ErrorMessage string   `json:"error_message"`
	Logs         []string `json:"logs"`
}

type createTaskRequest struct {
	WorkspaceID    string            `json:"workspace_id"`
	Name           string            `json:"name"`
	TargetPolicy   string            `json:"target_policy"`
	Priority       int               `json:"priority"`
	TaskType       string            `json:"task_type"`
	AgentType      string            `json:"agent_type"`
	RepoURL        string            `json:"repo_url"`
	BaseBranch     string            `json:"base_branch"`
	Workdir        string            `json:"workdir"`
	Instruction    string            `json:"instruction"`
	TestCommand    string            `json:"test_command"`
	ReviewRequired bool              `json:"review_required"`
	ModelName      string            `json:"model_name"`
	InputURI       string            `json:"input_uri"`
	Resource       resourceRequest   `json:"resource"`
	Runtime        runtimeRequest    `json:"runtime"`
	RequiredTags   map[string]string `json:"required_tags"`
	SecurityLevel  string            `json:"security_level"`
	SecretEnv      map[string]string `json:"secret_env"`
}

type resourceRequest struct {
	CPU      int `json:"cpu"`
	MemoryMB int `json:"memory_mb"`
}

type runtimeRequest struct {
	Type    string `json:"type"`
	Image   string `json:"image"`
	Command string `json:"command"`
}
