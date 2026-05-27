#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RUN_DIR="${ROOT_DIR}/.run"

stop_pid_file() {
  local pid_file="$1"
  local name="$2"
  if [[ ! -f "${pid_file}" ]]; then
    echo "${name} not running"
    return
  fi
  local pid
  pid="$(cat "${pid_file}")"
  if kill -0 "${pid}" 2>/dev/null; then
    kill "${pid}"
    echo "stopped ${name} pid ${pid}"
  else
    echo "${name} pid ${pid} already exited"
  fi
  rm -f "${pid_file}"
}

stop_pid_file "${RUN_DIR}/edge-agent.pid" "edge-agent"
stop_pid_file "${RUN_DIR}/api-server.pid" "api-server"

