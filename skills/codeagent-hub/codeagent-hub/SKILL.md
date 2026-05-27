---
name: codeagent-hub
description: Use this skill when working on the CodeAgent Hub project in this repository. It applies to changes involving coding-task orchestration, planner/executor/tester/reviewer role boundaries, RabbitMQ task dispatch, RocketMQ collaboration events, code context bundle generation, audit trails, outbox reliability, and end-to-end coding task verification.
---

# CodeAgent Hub

## Overview

CodeAgent Hub is an internal AI coding task control plane. Its purpose is to accept coding jobs, dispatch them reliably, run coding agents in isolated workspaces, collect diffs and test results, and preserve a predictable multi-agent workflow.

## Core Rules

- Treat the project as a **coding-task platform**, not a generic task runner.
- Keep **edge/runner communication** on HTTP or optional gRPC. Do not introduce RocketMQ between runner and control plane.
- Use **RabbitMQ** for primary task dispatch.
- Use **RocketMQ** only for collaboration events between `planner`, `executor`, `tester`, and `reviewer`.
- Preserve the agent-native role boundaries documented in:
  - [docs/agent-native-architecture.md](../../../docs/agent-native-architecture.md)
- Prefer extending the existing context bundle instead of making reviewer/tester re-read repository state.

## Workflow

1. Check the application framing:
   - [README.md](../../../README.md)
   - [docs/application-codeagent-hub.md](../../../docs/application-codeagent-hub.md)
2. Check role constraints:
   - [docs/agent-native-architecture.md](../../../docs/agent-native-architecture.md)
3. If changing task semantics, inspect:
   - [internal/core/models.go](../../../internal/core/models.go)
   - [internal/service/task.go](../../../internal/service/task.go)
4. If changing execution flow, inspect:
   - [internal/codeagent/runner.go](../../../internal/codeagent/runner.go)
   - [internal/edgeagent/runner.go](../../../internal/edgeagent/runner.go)
5. If changing coordination or reliability, inspect:
   - [internal/queue/rabbitmq](../../../internal/queue/rabbitmq)
   - [internal/queue/rocketmq](../../../internal/queue/rocketmq)
   - [internal/outbox](../../../internal/outbox)
   - [internal/cache/redisscheduler](../../../internal/cache/redisscheduler)
6. If changing persistence, inspect:
   - [internal/store/postgres](../../../internal/store/postgres)
   - [migrations/0001_init.sql](../../../migrations/0001_init.sql)
7. Run validation:
   - `env GOCACHE=/tmp/go-build-cache GOTMPDIR=/tmp/go-tmp go test ./...`
   - `env GOCACHE=/tmp/go-build-cache GOTMPDIR=/tmp/go-tmp go build -buildvcs=false ./...`

## Agent-Native Constraints

- `planner`
  - may normalize, request, and summarize
  - must not edit repo contents directly
- `executor`
  - is the only role allowed to mutate repository files
- `tester`
  - consumes executor output and runs verification
  - must not silently rewrite code
- `reviewer`
  - consumes the injected `ContextBundle`
  - must not repeat expensive repo scanning when the context bundle already contains diff/test context

The code-level role/event contract lives in:
- [internal/codeagentbus/message.go](../../../internal/codeagentbus/message.go)

## Project-Specific Expectations

- Prefer adding behavior through:
  - `TaskSpec`
  - `ContextBundle`
  - `CodeAgentSession`
  instead of scattering provider-specific fields through unrelated structs.
- When handling provider differences such as Codex/OpenCode/Claude/OpenShell:
  - keep normalized fields stable
  - place provider-specific detail in `raw_state`, `summary`, or `provider_session_id`
- If you add a new provider or sandbox backend, also update:
  - `.env.example`
  - `README.md`
  - `docs/api.md`

## References

- [docs/api.md](../../../docs/api.md)
- [docs/application-codeagent-hub.md](../../../docs/application-codeagent-hub.md)
- [docs/agent-native-architecture.md](../../../docs/agent-native-architecture.md)
- [docs/jd-codeagent-hub.md](../../../docs/jd-codeagent-hub.md)
- [examples/codeagent-task.json](../../../examples/codeagent-task.json)

