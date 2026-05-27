# Deployment

## Current Deployment Shape

The repository now supports three runtime shapes:

- lightweight `memory + in-process scheduler`
- integrated `postgres + rabbitmq + redis + separate scheduler`
- full `CodeAgent Hub` demo stack with `rocketmq`, `mongo`, `agent-gateway`, and role workers

The full deployable topology is:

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

This stack is suitable for:

- local integration
- demo environments
- fresh-server deployment rehearsal

It is deployable now for demo and internal integration use. It is not yet production-complete because dead-letter policy, stronger approval gates, richer role-worker execution, and deeper security hardening are still incomplete.

## Build

```bash
make prepare
make build
make compose-config
```

## Local Demo Process Management

```bash
make demo-up
./scripts/dev/status.sh
make demo-down
```

Logs are written to:

- `.run/api-server.log`
- `.run/edge-agent.log`

## Integrated Compose Stack

```bash
make compose-config
make compose-up
make compose-down
```

Current compose topology:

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

Queue and transport boundaries:

- `RabbitMQ`
  - primary task dispatch
  - `api-server -> scheduler`
- `RocketMQ`
  - planner / executor / tester / reviewer collaboration events
- runner access to control plane
  - HTTP by default
  - optional gRPC via `agent-gateway`

`redis` is part of the scheduler path:

- distributed task locks
- retry poller coordination
- delayed retry queue

The API server also runs an outbox relay so task creation and cancellation can be committed to PostgreSQL before asynchronous delivery to RabbitMQ.

## Environment Files

Examples are provided under:

- `deployments/env/api-server.env.example`
- `deployments/env/scheduler.env.example`
- `deployments/env/edge-agent.env.example`
- `deployments/env/agent-gateway.env.example`
- `deployments/env/codeagent-role-worker.env.example`

For server deployment, copy them to:

- `deployments/env/api-server.env`
- `deployments/env/scheduler.env`
- `deployments/env/edge-agent.env`
- `deployments/env/agent-gateway.env`
- `deployments/env/codeagent-role-worker.env`

Then replace at least:

- `JWT_SECRET`
- `TASK_SECRET_KEY`
- `AGENT_BOOTSTRAP_TOKEN`
- `API_BASE_URL`
- `DATABASE_URL`
- `REDIS_URL`
- `RABBITMQ_URL`
- `ROCKETMQ_NAMESERVERS`
- `MONGO_URI`

## Systemd

Templates are provided:

- `deployments/systemd/genie-api-server.service`
- `deployments/systemd/genie-scheduler.service`
- `deployments/systemd/genie-edge-agent.service`
- `deployments/systemd/genie-agent-gateway.service`
- `deployments/systemd/genie-codeagent-role-worker.service`

Assumed layout:

```text
/opt/codeagent-hub/
  bin/
    api-server
    scheduler
    agent-gateway
    codeagent-role-worker
    edge-agent
  deployments/
    env/
      api-server.env
      scheduler.env
      agent-gateway.env
      codeagent-role-worker.env
      edge-agent.env
```

For role workers, run one unit per role with different environment files or environment overrides:

- `CODEAGENT_ROLE=planner`
- `CODEAGENT_ROLE=tester`
- `CODEAGENT_ROLE=reviewer`

## Server Checklist

1. Start PostgreSQL.
2. Start Redis.
3. Start RabbitMQ.
4. Start RocketMQ nameserver and broker.
5. Start MongoDB.
6. Run `migrate`.
7. Start `api-server`.
8. Start `scheduler`.
9. Start `agent-gateway` if you need gRPC runner access.
10. Start `edge-agent`.
11. Start role workers for `planner`, `tester`, and `reviewer`.
12. Verify `GET /healthz`.
13. Verify `GET /metrics`.
14. Verify agent registration in logs.
15. Submit one coding task and confirm status reaches `succeeded`.
16. Confirm `code_agent_sessions` rows are created for planner/executor/tester/reviewer stage events.
