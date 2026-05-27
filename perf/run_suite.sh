#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:?BASE_URL is required}"
TOKEN="${TOKEN:?TOKEN is required}"
WORKSPACE_ID="${WORKSPACE_ID:?WORKSPACE_ID is required}"
AGENT_NODE_ID="${AGENT_NODE_ID:?AGENT_NODE_ID is required}"
AGENT_TOKEN="${AGENT_TOKEN:?AGENT_TOKEN is required}"
PGHOST="${PGHOST:-127.0.0.1}"
PGPORT="${PGPORT:-15432}"
PGUSER="${PGUSER:-genie}"
PGPASSWORD="${PGPASSWORD:-genie}"
PGDATABASE="${PGDATABASE:-genie}"
RABBITMQ_API="${RABBITMQ_API:-http://127.0.0.1:15673/api/queues}"
RABBITMQ_USER="${RABBITMQ_USER:-guest}"
RABBITMQ_PASSWORD="${RABBITMQ_PASSWORD:-guest}"
REDIS_HOST="${REDIS_HOST:-127.0.0.1}"
REDIS_PORT="${REDIS_PORT:-16379}"
REDIS_KEY_PREFIX="${REDIS_KEY_PREFIX:-genie}"
RESULT_DIR="${RESULT_DIR:-perf/results/$(date +%Y%m%d-%H%M%S)}"
API_PORT="${API_PORT:-}"
SCHEDULER_PATTERN="${SCHEDULER_PATTERN:-/exe/scheduler}"
AGENT_PATTERN="${AGENT_PATTERN:-/edge-agent$|/exe/edge-agent}"

mkdir -p "${RESULT_DIR}"

echo '{"phase":"warmup"}' > "${RESULT_DIR}/meta.json"

python3 perf/http_bench.py \
  --url "${BASE_URL}/healthz" \
  --method GET \
  --total 50 \
  --concurrency 10 > "${RESULT_DIR}/warmup_healthz.json"

python3 perf/http_bench.py \
  --url "${BASE_URL}/api/v1/agent/heartbeat" \
  --method POST \
  --header "X-Agent-Node-ID: ${AGENT_NODE_ID}" \
  --header "X-Agent-Token: ${AGENT_TOKEN}" \
  --header "Content-Type: application/json" \
  --body '{"cpu_used":1,"memory_used_mb":64}' \
  --total 20 \
  --concurrency 5 > "${RESULT_DIR}/warmup_heartbeat.json"

for round in 1 2 3; do
  python3 perf/http_bench.py \
    --url "${BASE_URL}/healthz" \
    --method GET \
    --total 500 \
    --concurrency 50 > "${RESULT_DIR}/healthz_round${round}.json"
done

for round in 1 2 3; do
  python3 perf/http_bench.py \
    --url "${BASE_URL}/api/v1/agent/heartbeat" \
    --method POST \
    --header "X-Agent-Node-ID: ${AGENT_NODE_ID}" \
    --header "X-Agent-Token: ${AGENT_TOKEN}" \
    --header "Content-Type: application/json" \
    --body '{"cpu_used":1,"memory_used_mb":64}' \
    --total 300 \
    --concurrency 30 > "${RESULT_DIR}/heartbeat_round${round}.json"
done

for round in 1 2 3; do
  python3 perf/task_create_bench.py \
    --base-url "${BASE_URL}" \
    --token "${TOKEN}" \
    --workspace-id "${WORKSPACE_ID}" \
    --total 120 \
    --concurrency 12 > "${RESULT_DIR}/task_create_round${round}.json"
done

for round in 1 2; do
  python3 perf/task_e2e_bench.py \
    --base-url "${BASE_URL}" \
    --token "${TOKEN}" \
    --workspace-id "${WORKSPACE_ID}" \
    --total 20 \
    --concurrency 4 \
    --poll-interval 0.1 \
    --timeout 45 > "${RESULT_DIR}/task_e2e_round${round}.json"
done

env PGPASSWORD="${PGPASSWORD}" psql -h "${PGHOST}" -p "${PGPORT}" -U "${PGUSER}" -d "${PGDATABASE}" -Atc \
"select status,count(*) from tasks group by status order by status;" > "${RESULT_DIR}/pg_task_status.txt"

env PGPASSWORD="${PGPASSWORD}" psql -h "${PGHOST}" -p "${PGPORT}" -U "${PGUSER}" -d "${PGDATABASE}" -Atc \
"select count(*) from task_logs;" > "${RESULT_DIR}/pg_task_logs_count.txt"

curl -su "${RABBITMQ_USER}:${RABBITMQ_PASSWORD}" "${RABBITMQ_API}" > "${RESULT_DIR}/rabbitmq_queues.json"

if command -v redis-cli >/dev/null 2>&1; then
  redis-cli -h "${REDIS_HOST}" -p "${REDIS_PORT}" --raw keys "${REDIS_KEY_PREFIX}:*" > "${RESULT_DIR}/redis_keys.txt" || true
  redis-cli -h "${REDIS_HOST}" -p "${REDIS_PORT}" --raw zcard "${REDIS_KEY_PREFIX}:scheduler:retry" > "${RESULT_DIR}/redis_retry_zcard.txt" || true
fi

if [[ -n "${API_PORT}" ]]; then
  api_pid="$(ss -ltnp "( sport = :${API_PORT} )" 2>/dev/null | sed -n '2p' | sed -E 's/.*pid=([0-9]+).*/\1/' || true)"
else
  api_pid="$(pgrep -f '/exe/api-server' | head -n1 || true)"
fi
scheduler_pid="$(pgrep -f "${SCHEDULER_PATTERN}" | tail -n1 || true)"
agent_pid="$(pgrep -f "${AGENT_PATTERN}" | tail -n1 || true)"

if [[ -n "${api_pid}" ]]; then
  ps -o pid,pcpu,pmem,rss,command -p "${api_pid}" > "${RESULT_DIR}/api_ps.txt" || true
fi
if [[ -n "${scheduler_pid}" ]]; then
  ps -o pid,pcpu,pmem,rss,command -p "${scheduler_pid}" > "${RESULT_DIR}/scheduler_ps.txt" || true
fi
if [[ -n "${agent_pid}" ]]; then
  ps -o pid,pcpu,pmem,rss,command -p "${agent_pid}" > "${RESULT_DIR}/agent_ps.txt" || true
fi

echo "${RESULT_DIR}"
