#!/usr/bin/env bash
set -euo pipefail

image_path="${1:-unknown}"

cat <<EOF
{"scene":"store_shelf_inspection","image":"${image_path}","score":0.98,"findings":[{"label":"shelf","status":"ok"},{"label":"price_tag","status":"ok"}]}
EOF

