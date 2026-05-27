#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RUN_DIR="${ROOT_DIR}/.run"
API_PID_FILE="${RUN_DIR}/api-server.pid"
AGENT_PID_FILE="${RUN_DIR}/edge-agent.pid"
API_LOG_FILE="${RUN_DIR}/api-server.log"
AGENT_LOG_FILE="${RUN_DIR}/edge-agent.log"

mkdir -p "${RUN_DIR}" /tmp/go-build-cache /tmp/go-tmp

if [[ -f "${API_PID_FILE}" ]] && kill -0 "$(cat "${API_PID_FILE}")" 2>/dev/null; then
  echo "api-server already running with pid $(cat "${API_PID_FILE}")"
else
  (
    cd "${ROOT_DIR}"
    export GOCACHE=/tmp/go-build-cache
    export GOTMPDIR=/tmp/go-tmp
    export HTTP_ADDR="${HTTP_ADDR:-127.0.0.1:18080}"
    export AGENT_BOOTSTRAP_TOKEN="${AGENT_BOOTSTRAP_TOKEN:-bootstrap-dev-token}"
    nohup go run -buildvcs=false ./cmd/api-server >"${API_LOG_FILE}" 2>&1 &
    echo $! >"${API_PID_FILE}"
  )
  echo "started api-server pid $(cat "${API_PID_FILE}")"
fi

sleep 1

if [[ -f "${AGENT_PID_FILE}" ]] && kill -0 "$(cat "${AGENT_PID_FILE}")" 2>/dev/null; then
  echo "edge-agent already running with pid $(cat "${AGENT_PID_FILE}")"
else
  (
    cd "${ROOT_DIR}"
    export GOCACHE=/tmp/go-build-cache
    export GOTMPDIR=/tmp/go-tmp
    export API_BASE_URL="${API_BASE_URL:-http://127.0.0.1:18080}"
    export AGENT_BOOTSTRAP_TOKEN="${AGENT_BOOTSTRAP_TOKEN:-bootstrap-dev-token}"
    export AGENT_NAME="${AGENT_NAME:-edge-demo-1}"
    export AGENT_REGION="${AGENT_REGION:-local}"
    export AGENT_TAGS="${AGENT_TAGS:-camera=true}"
    nohup go run -buildvcs=false ./cmd/edge-agent >"${AGENT_LOG_FILE}" 2>&1 &
    echo $! >"${AGENT_PID_FILE}"
  )
  echo "started edge-agent pid $(cat "${AGENT_PID_FILE}")"
fi

echo "api log:   ${API_LOG_FILE}"
echo "agent log: ${AGENT_LOG_FILE}"

