# Scheduler Design

## Current MVP

The current scheduler is an in-process dispatcher with one buffered channel and one worker loop. It exists to validate the business path before introducing RabbitMQ and distributed locking.

### Flow

1. Task is created with status `pending`.
2. Task ID is enqueued into the scheduler channel.
3. Scheduler moves the task to `scheduling`.
4. Scheduler filters candidate nodes by:
   - node status
   - target policy
   - security level
   - CPU and memory headroom
   - required tags
5. Scheduler scores the remaining nodes and picks the highest-scoring one.
6. Scheduler creates a `task_run`, marks the task `running`, and simulates execution.
7. Scheduler updates the task to `succeeded`, `failed`, or `canceled`.

## Scoring

The current score is intentionally simple:

```text
score =
  available_cpu_ratio * 0.4 +
  available_memory_ratio * 0.4 +
  security_ratio * 0.15 +
  auto_edge_bonus * 0.05
```

This is enough to explain the scheduling story in an interview while keeping the code compact.

## Planned Evolution

1. Replace the in-memory queue with RabbitMQ.
2. Add Redis-based distributed locking to avoid double scheduling.
3. Support retries, timeout reclamation, and dead-letter handling.
4. Track success rate and latency as part of the node score.

