#!/usr/bin/env bash
# Sur macOS : démarre une base et l'API, puis joue une partie depuis l'application iOS dans le simulateur.
# Exige Xcode, xcodegen, Go et PostgreSQL 17 (brew install xcodegen go postgresql@17).
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="$PWD"
export PGBIN="${PGBIN:-$(brew --prefix postgresql@17)/bin}" LC_ALL="${LC_ALL:-en_US.UTF-8}"
./scripts/dev-db.sh start
(cd backend && go build -o bin/api ./cmd/api)
export DATABASE_URL="postgres://kizuna@127.0.0.1:55432/kizuna"
./backend/bin/api seed
./backend/bin/api serve > .local/api.log 2>&1 &
api=$!
trap 'kill $api 2>/dev/null || true; ./scripts/dev-db.sh stop >/dev/null 2>&1 || true' EXIT
curl -s -o /dev/null --retry 20 --retry-delay 1 --retry-all-errors http://localhost:8080/

cd ios
rm -rf shots && mkdir shots
xcodegen generate
device=$(xcrun simctl list devices available -j | python3 -c "import json,sys; print(next(d['udid'] for r,l in json.load(sys.stdin)['devices'].items() if 'iOS' in r for d in l if d['name'].startswith('iPhone')))")
# Signature locale (« - ») : sans elle, le trousseau refuse d'enregistrer la session.
code=0
TEST_RUNNER_KIZUNA_SHOTS="$ROOT/ios/shots" xcodebuild test -project Kizuna.xcodeproj -scheme Journey \
  -destination "id=$device" CODE_SIGN_IDENTITY=- > journey.log 2>&1 || code=$?
echo "===== Bilan du parcours (code $code) ====="
grep -E "error:|Introuvable|Test Case .* (passed|failed)|non écrite|\*\* " journey.log | sort -u | cut -c1-400 | head -60 || true
if [ "$code" != 0 ]; then echo "--- serveur"; tail -15 "$ROOT/.local/api.log"; fi
ls shots
exit "$code"
