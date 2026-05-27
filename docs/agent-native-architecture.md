# Agent-Native Architecture

## Principle

CodeAgent Hub follows an agent-native split where each agent role owns one narrow stage of work and one narrow class of side effects.

The fixed roles are:

- `planner`
- `executor`
- `tester`
- `reviewer`

These are not advisory labels. They are contract roles used in the RocketMQ event bus and should remain stable.

## Role Boundaries

### Planner

Responsibility:

- accept the coding objective
- normalize task metadata
- decide whether the task should proceed
- summarize the final outcome

Inputs:

- user instruction
- repository source
- selected agent type

Outputs:

- `planner.requested`
- `planner.completed`
- `planner.failed`

Planner must not:

- edit repository files directly
- run tests directly
- publish review decisions on behalf of reviewer

### Executor

Responsibility:

- prepare workspace
- run the coding agent CLI
- produce code changes

Inputs:

- planned instruction
- prepared repository workspace

Outputs:

- `executor.started`
- `executor.completed`
- `executor.failed`

Executor is the only role allowed to modify repository contents.

### Tester

Responsibility:

- run the declared verification command
- report pass/fail and output summary

Inputs:

- repository after executor changes
- `test_command`

Outputs:

- `tester.started`
- `tester.completed`
- `tester.failed`

Tester must not:

- change business logic
- rewrite diffs

### Reviewer

Responsibility:

- inspect diff quality
- detect obvious issues
- return approval or changes-requested summary

Inputs:

- git diff
- diff check output
- test result
- Code Context Bundle produced by executor/tester

Outputs:

- `reviewer.started`
- `reviewer.completed`
- `reviewer.failed`

Reviewer must not:

- silently mutate files
- rerun execution on behalf of executor

## Code Context Bundle

To avoid repeated repository reads and duplicated tool calls, reviewer-facing events carry a normalized Code Context Bundle.

Bundle fields include:

- instruction
- repo source
- workspace and repo directory
- changed file list
- diff stat
- full diff
- test command
- test status
- test output
- review_required flag

This bundle is produced in the code execution pipeline and attached to RocketMQ reviewer/tester events.

That means reviewer consumers can work from already-produced context instead of:

- re-reading the repository
- re-running `git diff`
- re-running test commands

This is the default optimization path for multi-agent operation.

## Event Bus Contract

RocketMQ is used for inter-agent collaboration events, not for primary task dispatch.

Primary dispatch:

- RabbitMQ

Agent collaboration:

- RocketMQ

Allowed role/event pairs are enforced in code:

- see [internal/codeagentbus/message.go](/home/sealessland/backend/internal/codeagentbus/message.go)

## Task Lifecycle

```text
task created
  -> planner.requested
  -> executor.started
  -> executor.completed | executor.failed
  -> tester.completed
  -> reviewer.completed
  -> planner.completed
```

If a stage fails:

- the stage publishes `*.failed`
- the task remains observable through logs, state, and audit records

## Why This Matters

This split keeps the system extensible:

- Codex CLI can act as executor
- OpenCode can act as executor
- a custom lint/test worker can act as tester
- a review-only model can act as reviewer

The backend does not depend on one monolithic “super agent”.
