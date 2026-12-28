#!/usr/bin/env bash
# Sauvegarde PostgreSQL vérifiée. À lancer chaque jour par cron ; garde 14 jours.
#   restauration : gunzip -c <fichier> | docker compose exec -T db psql -U kizuna -d kizuna_restauree
set -euo pipefail
cd "$(dirname "$0")"
out="${BACKUP_DIR:-./backups}"; mkdir -p "$out"; umask 077
file="$out/kizuna-$(date -u +%Y%m%dT%H%M%SZ).sql.gz"
docker compose exec -T db pg_dump -U kizuna kizuna | gzip > "$file.part"
gzip -t "$file.part"
# Un dump complet se termine par cette ligne : un fichier tronqué ne remplace pas une bonne sauvegarde.
gunzip -c "$file.part" | tail -n 5 | grep -q "PostgreSQL database dump complete"
mv "$file.part" "$file"
find "$out" -name 'kizuna-*.sql.gz' -mtime +14 -delete
echo "$file"
