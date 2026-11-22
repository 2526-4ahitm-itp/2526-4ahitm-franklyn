#!/usr/bin/env bash
set -euo pipefail

usage() {
	cat <<EOF >&2
Usage: $0 <user@host>

Environment:
  JUMP_HOST         SSH jump host (e.g. it220231@leotux.htl-leonding.ac.at)
  FRANKLYN_VERSION  Image tag to deploy (e.g. 0.9.8); written to the remote .env
  REMOTE_DIR        Stack directory on the host (default: franklyn)
EOF
	exit 1
}

[[ $# -eq 1 ]] || usage
target="$1"
remote_dir="${REMOTE_DIR:-franklyn}"
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

ssh_opts=()
if [[ -n "${JUMP_HOST:-}" ]]; then
	ssh_opts=(-J "$JUMP_HOST")
fi

ssh "${ssh_opts[@]}" "$target" "mkdir -p '$remote_dir'"
scp "${ssh_opts[@]}" "$script_dir/compose.yaml" "$script_dir/Caddyfile" "$target:$remote_dir/"

ssh "${ssh_opts[@]}" "$target" bash -s -- "$remote_dir" "${FRANKLYN_VERSION:-}" <<'REMOTE'
set -euo pipefail
cd "$1"
if [[ ! -f .env ]]; then
	echo "$1/.env is missing; create it from .env.example" >&2
	exit 1
fi
if [[ -n "${2:-}" ]]; then
	sed -i "s/^FRANKLYN_VERSION=.*/FRANKLYN_VERSION=$2/" .env
fi
grep '^FRANKLYN_VERSION=' .env
docker compose pull
docker compose up -d --remove-orphans
docker compose ps
REMOTE
