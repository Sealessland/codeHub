# CodeAgent Hub Application

## Scenario

The project is scoped as an internal AI coding task control plane:

1. A user submits a coding task from a web console or internal tool.
2. The backend selects one coding agent runtime such as Codex CLI or OpenCode.
3. A sandbox runner executes the agent inside an isolated workspace.
4. The platform collects diff output, test results, review summaries, and audit records.

## Why This Scenario Fits

This scenario directly uses the existing project strengths:

- PostgreSQL for task state and run records
- RabbitMQ for reliable asynchronous task dispatch
- Redis for scheduler locks and delayed retry
- gRPC/HTTP for runner communication
- AES for encrypted credentials such as API keys and Git tokens
- MongoDB audit hooks for execution trace and compliance history

## Task Example

See:

- [examples/codeagent-task.json](/home/sealessland/backend/examples/codeagent-task.json)
- [scripts/demo/codeagent_hub_stub.sh](/home/sealessland/backend/scripts/demo/codeagent_hub_stub.sh)

The current demo runtime simulates a coding agent CLI and emits structured JSON with:

- changed file summary
- test result
- review result

