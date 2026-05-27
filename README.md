# CodeAgent Hub

CodeAgent Hub is an internal AI coding task control plane. It accepts coding jobs, dispatches them to Codex CLI / OpenCode style runners, executes tasks in isolated environments, and collects diff-style results, tests, reviews, logs, and audit records.

The current repository already demonstrates:

1. User registration and login with JWT.
2. Workspace-based task isolation.
3. PostgreSQL-backed task state, run records, and code agent session records.
4. RabbitMQ-backed asynchronous task dispatch.
5. Redis-backed scheduler locks and delayed retry.
6. RocketMQ-backed planner / executor / tester / reviewer collaboration events.
7. Native runner registration, heartbeat, task claim, and result callback.
8. HTTP and optional gRPC runner communication paths.
9. Outbox-based reliable event delivery after DB commit.
10. AES-GCM task secret encryption and MongoDB-backed audit hooks.

## Application

This project is scoped to one concrete scenario:

- an internal engineering platform submits coding tasks
- the backend selects a coding agent runtime such as Codex CLI or OpenCode
- a runner executes the task in an isolated workspace
- the system collects result JSON, test output, review summary, audit events, and RocketMQ collaboration events

See:

- [docs/application-codeagent-hub.md](/home/sealessland/backend/docs/application-codeagent-hub.md)
- [examples/codeagent-task.json](/home/sealessland/backend/examples/codeagent-task.json)
- [scripts/demo/codeagent_hub_stub.sh](/home/sealessland/backend/scripts/demo/codeagent_hub_stub.sh)
- [docs/jd-codeagent-hub.md](/home/sealessland/backend/docs/jd-codeagent-hub.md)

## Project Layout

```text
cmd/api-server/               HTTP API entrypoint
cmd/scheduler/                RabbitMQ-backed scheduling worker
cmd/migrate/                  SQL migration entrypoint
cmd/edge-agent/               local runner process
cmd/agent-gateway/            optional gRPC runner gateway
cmd/codeagent-role-worker/    RocketMQ collaboration worker
internal/app/                 service wiring
internal/service/             business logic and scheduling
internal/codeagent/           coding task execution pipeline
internal/codeagentbus/        planner/executor/tester/reviewer contracts
internal/store/postgres/      PostgreSQL repositories
internal/queue/rabbitmq/      primary task dispatcher and consumer
internal/queue/rocketmq/      multi-agent collaboration event bus
internal/cache/               Redis scheduler state
internal/outbox/              reliable outbox relay
internal/security/            TLS, AES, RSA utilities
internal/audit/               audit abstraction and Mongo implementation
api/proto/                    gRPC protocol definitions
examples/                     scenario examples
docs/                         design and deployment docs
skills/                       project-specific skill
```

## Run

Basic local mode:

```bash
make run-api
```

Runner:

```bash
AGENT_TRANSPORT=http \
AGENT_BOOTSTRAP_TOKEN=bootstrap-dev-token \
API_BASE_URL=http://127.0.0.1:18080 \
make run-agent
```

Integrated stack:

```bash
make compose-config
make compose-up
```

## Coding Task Example

```bash
curl -s http://127.0.0.1:8080/api/v1/tasks \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "workspace_id":"'$WORKSPACE_ID'",
    "name":"fix-login-timeout",
    "task_type":"coding_agent_job",
    "agent_type":"codex",
    "repo_url":"https://github.com/acme/backend-demo.git",
    "base_branch":"main",
    "workdir":"/workspace/backend-demo",
    "instruction":"Fix login timeout handling and add regression test.",
    "test_command":"go test ./...",
    "review_required":true,
    "target_policy":"edge",
    "priority":5,
    "security_level":"high",
    "required_tags":{"docker":"true","git":"true"},
    "resource":{"cpu":2,"memory_mb":2048},
    "runtime":{"type":"shell","command":"bash ./scripts/demo/codeagent_hub_stub.sh https://github.com/acme/backend-demo.git codex"},
    "secret_env":{"OPENAI_API_KEY":"replace-me","GITHUB_TOKEN":"replace-me"}
  }'
```

## Runtime Modes

- `memory + in-process scheduler`
- `postgres + rabbitmq + redis + separate scheduler`
- `postgres + rabbitmq + redis + rocketmq + mongo + role workers`

## Direct Deployment Topology

The repository now ships deployment assets for:

- `postgres`
- `redis`
- `rabbitmq`
- `rocketmq-namesrv`
- `rocketmq-broker`
- `mongo`
- `migrate`
- `api-server`
- `scheduler`
- `agent-gateway`
- `codeagent-planner-worker`
- `codeagent-tester-worker`
- `codeagent-reviewer-worker`
- `edge-agent`

Service responsibilities:

- `api-server`
  - HTTP API
  - outbox relay
  - audit hooks
- `scheduler`
  - RabbitMQ task consumption
  - Redis-backed retry and locks
- `agent-gateway`
  - optional gRPC endpoint for runner access
- `edge-agent`
  - HTTP or gRPC runner
  - isolated coding task execution
- `codeagent-*` workers
  - RocketMQ collaboration event consumers
  - session projection and role-stage observability

Primary task dispatch stays on RabbitMQ.

Planner / executor / tester / reviewer collaboration events stay on RocketMQ.

Runner access to the control plane stays on HTTP or optional gRPC.

## Agent-Native Split

The agent-native role boundaries are enforced in code and documented for future agents:

- `planner`
  - normalize objective
  - request and summarize
  - must not modify repo contents
- `executor`
  - only role allowed to modify repository files
- `tester`
  - runs verification against executor output
  - must not silently rewrite code
- `reviewer`
  - consumes the injected `ContextBundle`
  - should avoid repeated repo scanning when context is already available

See:

- [docs/agent-native-architecture.md](/home/sealessland/backend/docs/agent-native-architecture.md)
- [skills/codeagent-hub/codeagent-hub/SKILL.md](/home/sealessland/backend/skills/codeagent-hub/codeagent-hub/SKILL.md)

## Security

- JWT authentication
- PBKDF2 password hashing
- AES-GCM encryption for task secret values
- TLS / mTLS configuration for HTTP and gRPC channels
- MongoDB audit logging hooks
- RocketMQ collaboration event bus for planner / executor / tester / reviewer coordination

## Quality Checks

```bash
gofmt -w .
go test ./...
go build -buildvcs=false ./...
docker compose -f deployments/docker-compose.yaml config
```
