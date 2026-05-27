# JD Writeup

## Project Name

CodeAgent Hub: Unified AI Coding Agent Dispatch Platform

## One-Line Description

Built a backend control plane that dispatches AI coding tasks to Codex CLI or OpenCode style agents, runs them in isolated environments, collects code diffs and test results, and enforces reliable asynchronous execution.

## Resume Bullets

- Designed and implemented a Golang-based AI coding task platform that accepts coding requests, schedules sandbox execution, and tracks task lifecycle, run records, logs, and audit events.
- Used PostgreSQL for transactional task state, RabbitMQ for reliable asynchronous dispatch, Redis for scheduling locks and delayed retry, and MongoDB audit hooks for execution trace collection.
- Implemented `PostgreSQL + Outbox + RabbitMQ` final-consistency flow to avoid message loss after transaction commit, and added retry, requeue, and idempotent completion handling to improve stability.
- Added HTTP and gRPC agent communication paths so sandbox runners can register, heartbeat, claim tasks, and report results using either protocol.
- Added TLS/mTLS configuration loading and AES-GCM encryption for sensitive task credentials such as agent API keys and repository tokens.
- Built performance and stability regression scripts to evaluate API throughput, task dispatch latency, retry behavior, and end-to-end task completion success rate.

