#!/usr/bin/env bash
set -euo pipefail

repo_url="${1:-unknown-repo}"
agent_type="${2:-codex}"

cat <<EOF
{"scene":"codeagent_hub","agent":"${agent_type}","repo":"${repo_url}","diff_summary":{"files_changed":3,"insertions":28,"deletions":6},"tests":{"status":"passed","command":"go test ./..."},"review":{"status":"approved","summary":"no blocking issues found"}}
EOF

