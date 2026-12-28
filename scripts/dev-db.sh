#!/usr/bin/env bash
# Lance un cluster PostgreSQL et un Redis locaux, isolés dans .local/ (jamais l'instance système).
# Usage : scripts/dev-db.sh start|stop|status
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PGBIN="${PGBIN:-/c/PostgreSQL/pgsql/bin}"
DATA="$ROOT/.local/pg"
PGPORT="${KIZUNA_PGPORT:-55432}"
RPORT="${KIZUNA_REDIS_PORT:-56379}"
case "${1:-start}" in
  start)
    mkdir -p "$ROOT/.local"
    [ -f "$DATA/PG_VERSION" ] || "$PGBIN/initdb" -D "$DATA" -U kizuna -A trust -E UTF8 --no-locale >/dev/null
    "$PGBIN/pg_ctl" -D "$DATA" status >/dev/null 2>&1 || \
      "$PGBIN/pg_ctl" -D "$DATA" -o "-p $PGPORT -c listen_addresses=127.0.0.1 -c max_connections=200" -l "$ROOT/.local/pg.log" -w start >/dev/null
    "$PGBIN/psql" -h 127.0.0.1 -p "$PGPORT" -U kizuna -d postgres -tAc "select 1 from pg_database where datname='kizuna'" | grep -q 1 || \
      "$PGBIN/createdb" -h 127.0.0.1 -p "$PGPORT" -U kizuna kizuna
    if command -v redis-server >/dev/null && ! redis-cli -p "$RPORT" ping >/dev/null 2>&1; then
      (cd "$ROOT/.local" && nohup redis-server --port "$RPORT" --bind 127.0.0.1 --save "" --appendonly no >redis.log 2>&1 &)
    fi
    echo "postgres://kizuna@127.0.0.1:$PGPORT/kizuna  redis://127.0.0.1:$RPORT/0" ;;
  stop)
    "$PGBIN/pg_ctl" -D "$DATA" -m fast stop || true
    redis-cli -p "$RPORT" shutdown nosave 2>/dev/null || true ;;
  status)
    "$PGBIN/pg_ctl" -D "$DATA" status || true
    redis-cli -p "$RPORT" ping || true ;;
esac
