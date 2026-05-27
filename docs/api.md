# API

## Auth

### `POST /api/v1/register`

```json
{
  "username": "alice",
  "password": "super-secret-password"
}
```

### `POST /api/v1/login`

```json
{
  "username": "alice",
  "password": "super-secret-password"
}
```

## Workspaces

### `POST /api/v1/workspaces`

```json
{
  "name": "team-code-jobs"
}
```

## Coding Tasks

### `POST /api/v1/tasks`

```json
{
  "workspace_id": "ws_xxx",
  "name": "fix-login-timeout",
  "task_type": "coding_agent_job",
  "agent_type": "codex",
  "repo_url": "https://github.com/acme/backend-demo.git",
  "base_branch": "main",
  "workdir": "/workspace/backend-demo",
  "instruction": "Fix login timeout handling and add regression test.",
  "test_command": "go test ./...",
  "review_required": true,
  "target_policy": "edge",
  "priority": 5,
  "security_level": "high",
  "required_tags": {
    "docker": "true",
    "git": "true"
  },
  "resource": {
    "cpu": 2,
    "memory_mb": 2048
  },
  "runtime": {
    "type": "shell",
    "command": "bash ./scripts/demo/codeagent_hub_stub.sh https://github.com/acme/backend-demo.git codex"
  },
  "secret_env": {
    "OPENAI_API_KEY": "replace-me",
    "GITHUB_TOKEN": "replace-me"
  }
}
```

### `GET /api/v1/tasks?workspace_id={workspaceID}`

List coding tasks in one workspace.

### `GET /api/v1/tasks/{taskID}`

Returns:

- task metadata
- latest run metadata

### `POST /api/v1/tasks/{taskID}/cancel`

Cancels a non-terminal task.

### `GET /api/v1/tasks/{taskID}/logs`

Returns append-only execution logs.

## Runner HTTP API

### `POST /api/v1/agent/register`

```json
{
  "bootstrap_token": "bootstrap-dev-token",
  "name": "runner-1",
  "region": "local",
  "cpu_total": 4,
  "memory_total_mb": 8192,
  "security_level": "high",
  "tags": {
    "docker": "true",
    "git": "true"
  }
}
```

### `POST /api/v1/agent/heartbeat`

Headers:

- `X-Agent-Node-ID`
- `X-Agent-Token`

```json
{
  "cpu_used": 1,
  "memory_used_mb": 512
}
```

### `POST /api/v1/agent/tasks/claim`

Headers:

- `X-Agent-Node-ID`
- `X-Agent-Token`

### `POST /api/v1/agent/tasks/{taskID}/complete`

Headers:

- `X-Agent-Node-ID`
- `X-Agent-Token`

```json
{
  "run_id": "run_xxx",
  "status": "succeeded",
  "result": "{\"diff_summary\":{\"files_changed\":3}}",
  "error_message": "",
  "logs": [
    "agent started coding task",
    "tests passed"
  ]
}
```

## Runner gRPC API

Protocol definition:

- [api/proto/agent.proto](/home/sealessland/backend/api/proto/agent.proto)

Service:

- `agent.v1.AgentGateway`

Methods:

- `RegisterAgent`
- `Heartbeat`
- `ClaimTask`
- `AppendTaskLog`
- `CompleteTask`

