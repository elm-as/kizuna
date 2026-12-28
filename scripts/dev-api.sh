#!/usr/bin/env bash
# Démarre l'API locale sur :8080 avec la base et le Redis de scripts/dev-db.sh.
set -euo pipefail
cd "$(dirname "$0")/../backend"
export DATABASE_URL="${DATABASE_URL:-postgres://kizuna@127.0.0.1:55432/kizuna}" REDIS_URL="${REDIS_URL:-redis://127.0.0.1:56379/0}" KIZUNA_ADMIN_DIR="${KIZUNA_ADMIN_DIR:-../admin}"
go build -o bin/api.exe ./cmd/api
exec ./bin/api.exe serve
