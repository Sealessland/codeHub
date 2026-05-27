# Architecture

## Current Shape

The current repository keeps the control plane in one Go process and supports a native edge agent as a second process:

```text
Client
  -> HTTP API
  -> AuthService / WorkspaceService / NodeService / AgentService / TaskService
  -> In-memory Store
  -> In-process Scheduler

Edge Agent
  -> register / heartbeat / claim / complete over HTTP
  -> local shell runtime
```

This design is intentional. It keeps the project easy to run locally while preserving the domain boundaries required for later service splitting.

## Domain Model

- `User`: authenticated platform user.
- `Workspace`: tenant boundary for tasks and resources.
- `Node`: unified execution target abstraction for both cloud workers and edge agents.
- `Task`: submitted work item with runtime, resources, tags, and security level.
- `TaskRun`: one concrete execution attempt on one node.
- `TaskLog`: append-only execution event stream.

## Scheduler Flow

```text
Task created
  -> status = pending
  -> scheduler queue
  -> filter candidate nodes
  -> score candidates
  -> create task_run
  -> if cloud: mark running and execute in-process
  -> if edge: queue task for one edge node
  -> edge agent claims task
  -> edge agent executes local shell command
  -> edge agent reports logs and final result
```

## Node Health Flow

- Each node stores `last_heartbeat`.
- Background reconciliation marks nodes:
  - `unhealthy` after `HEARTBEAT_UNHEALTHY_AFTER`
  - `offline` after `HEARTBEAT_OFFLINE_AFTER`
- Fresh heartbeats move `offline` and `unhealthy` nodes back to `online`.

## Why This Structure Matters

Even though the current control plane is still a monolith, the code is already separated by business responsibility:

- `internal/auth`: identity primitives
- `internal/service`: business use cases
- `internal/store/memory`: repository adapter
- `internal/httpapi`: delivery layer

That separation makes the next migration straightforward:

1. Replace memory store with PostgreSQL and Redis adapters.
2. Move `Scheduler` into `cmd/scheduler`.
3. Introduce RabbitMQ as the dispatcher implementation.
4. Replace the temporary HTTP agent protocol with gRPC or WebSocket streaming.
