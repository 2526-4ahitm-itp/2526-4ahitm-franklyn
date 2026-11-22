#!/usr/bin/env bash
set -euo pipefail

target="${1:?usage: $0 <user@host>}"
remote_dir="${REMOTE_DIR:-franklyn}"
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

ssh "$target" "mkdir -p '$remote_dir'"
scp "$script_dir/compose.yaml" "$script_dir/Caddyfile" "$target:$remote_dir/"

ssh "$target" bash -s -- "$remote_dir" <<'REMOTE'
set -euo pipefail
cd "$1"
if [[ ! -f .env ]]; then
	echo "$1/.env is missing; create it from .env.example" >&2
	exit 1
fi
docker compose pull
docker compose up -d --remove-orphans
docker compose ps
REMOTE
