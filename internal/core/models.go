package core

import "time"

const (
	RoleOwner  = "owner"
	RoleMember = "member"

	TargetCloud = "cloud"
	TargetEdge  = "edge"
	TargetAuto  = "auto"

	NodeTypeCloud = "cloud"
	NodeTypeEdge  = "edge"

	NodeStatusOnline    = "online"
	NodeStatusBusy      = "busy"
	NodeStatusUnhealthy = "unhealthy"
	NodeStatusOffline   = "offline"

	TaskStatusCreated    = "created"
	TaskStatusPending    = "pending"
	TaskStatusWaiting    = "waiting_resource"
	TaskStatusScheduling = "scheduling"
	TaskStatusRunning    = "running"
	TaskStatusSucceeded  = "succeeded"
	TaskStatusFailed     = "failed"
	TaskStatusCanceled   = "canceled"
	TaskStatusTimeout    = "timeout"
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

type Claims struct {
	UserID    string
	Username  string
	Role      string
	ExpiresAt time.Time
}

type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	OwnerID   string    `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
}

type WorkspaceMember struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

type ResourceRequest struct {
	CPU      int `json:"cpu"`
	MemoryMB int `json:"memory_mb"`
}

type RuntimeSpec struct {
	Type    string `json:"type"`
	Image   string `json:"image,omitempty"`
	Command string `json:"command"`
}

type TaskSpec struct {
	TaskType           string            `json:"task_type,omitempty"`
	AgentType          string            `json:"agent_type,omitempty"`
	RepoURL            string            `json:"repo_url,omitempty"`
	BaseBranch         string            `json:"base_branch,omitempty"`
	Workdir            string            `json:"workdir,omitempty"`
	Instruction        string            `json:"instruction,omitempty"`
	TestCommand        string            `json:"test_command,omitempty"`
	ReviewRequired     bool              `json:"review_required,omitempty"`
	ModelName          string            `json:"model_name,omitempty"`
	InputURI           string            `json:"input_uri,omitempty"`
	Resource           ResourceRequest   `json:"resource"`
	Runtime            RuntimeSpec       `json:"runtime"`
	RequiredTags       map[string]string `json:"required_tags,omitempty"`
	SecurityLevel      string            `json:"security_level"`
	SecretEnvEncrypted map[string]string `json:"secret_env_encrypted,omitempty"`
}

type Task struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspace_id"`
	TaskName     string    `json:"task_name"`
	TaskSpec     TaskSpec  `json:"task_spec"`
	TargetPolicy string    `json:"target_policy"`
	Priority     int       `json:"priority"`
	Status       string    `json:"status"`
	CreatedBy    string    `json:"created_by"`
	AssignedNode string    `json:"assigned_node,omitempty"`
	Result       string    `json:"result,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type TaskRun struct {
	ID           string     `json:"id"`
	TaskID       string     `json:"task_id"`
	NodeID       string     `json:"node_id"`
	Status       string     `json:"status"`
	StartTime    time.Time  `json:"start_time"`
	EndTime      *time.Time `json:"end_time,omitempty"`
	RetryCount   int        `json:"retry_count"`
	ErrorMessage string     `json:"error_message,omitempty"`
}

type TaskLog struct {
	ID         string    `json:"id"`
	TaskID     string    `json:"task_id"`
	RunID      string    `json:"run_id,omitempty"`
	LogContent string    `json:"log_content"`
	CreatedAt  time.Time `json:"created_at"`
}

type Node struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	NodeType      string            `json:"node_type"`
	Region        string            `json:"region"`
	Status        string            `json:"status"`
	Tags          map[string]string `json:"tags"`
	CPUQuota      int               `json:"cpu_total"`
	CPUUsed       int               `json:"cpu_used"`
	MemoryQuotaMB int               `json:"memory_total_mb"`
	MemoryUsedMB  int               `json:"memory_used_mb"`
	LastHeartbeat time.Time         `json:"last_heartbeat"`
	SecurityLevel string            `json:"security_level"`
	AgentToken    string            `json:"-"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

const (
	OutboxEventTaskEnqueue = "task.enqueue"
	OutboxEventTaskCancel  = "task.cancel"
)

type OutboxEvent struct {
	ID           string
	EventType    string
	Payload      []byte
	Attempts     int
	AvailableAt  time.Time
	CreatedAt    time.Time
	ProcessingAt *time.Time
	DispatchedAt *time.Time
	LastError    string
}

type CodeAgentSession struct {
	ID                string                 `json:"id"`
	TaskID            string                 `json:"task_id"`
	RunID             string                 `json:"run_id"`
	Role              string                 `json:"role"`
	Provider          string                 `json:"provider"`
	ProviderSessionID string                 `json:"provider_session_id,omitempty"`
	Status            string                 `json:"status"`
	Workspace         string                 `json:"workspace,omitempty"`
	RepoDir           string                 `json:"repo_dir,omitempty"`
	ContextBundle     map[string]interface{} `json:"context_bundle,omitempty"`
	RawState          map[string]interface{} `json:"raw_state,omitempty"`
	Summary           map[string]interface{} `json:"summary,omitempty"`
	StartedAt         *time.Time             `json:"started_at,omitempty"`
	FinishedAt        *time.Time             `json:"finished_at,omitempty"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}
