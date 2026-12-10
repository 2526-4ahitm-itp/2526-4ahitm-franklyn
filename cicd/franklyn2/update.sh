#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

# caddy and postgres only update through deploy.sh
docker compose pull --quiet server proctor hugo
docker compose up -d --remove-orphans --quiet-pull
docker image prune -f >/dev/null
