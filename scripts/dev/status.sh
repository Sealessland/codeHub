#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RUN_DIR="${ROOT_DIR}/.run"

show_status() {
  local pid_file="$1"
  local name="$2"
  if [[ -f "${pid_file}" ]] && kill -0 "$(cat "${pid_file}")" 2>/dev/null; then
    echo "${name}: running pid $(cat "${pid_file}")"
  else
    echo "${name}: stopped"
  fi
}

show_status "${RUN_DIR}/api-server.pid" "api-server"
show_status "${RUN_DIR}/edge-agent.pid" "edge-agent"

echo "logs:"
echo "  .run/api-server.log"
echo "  .run/edge-agent.log"
