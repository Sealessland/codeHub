# Performance Notes

## Current MVP Constraints

The current version optimizes for clarity and fast local execution, not maximum throughput:

- in-memory repositories
- in-process scheduler
- one binary for all runtime behavior

This is deliberate. It minimizes setup cost while validating the core domain model.

## Optimization Roadmap

### Data Path

- move task metadata to PostgreSQL
- move hot node state to Redis
- add indexes for task lookup and node filtering

### Scheduling Path

- use RabbitMQ to absorb create-task spikes
- use Redis locks to prevent duplicate scheduling
- batch write task logs

### API Path

- add per-user rate limiting
- add pagination for task and log queries
- add pprof profiling and latency histograms

## Target Metrics

- task create API P95 under 100ms
- task status query P95 under 50ms
- heartbeat processing QPS over 1000
- scheduling success rate over 99%

