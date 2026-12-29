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
api=$! robot=
trap 'kill $api $robot 2>/dev/null || true; ./scripts/dev-db.sh stop >/dev/null 2>&1 || true' EXIT
curl -s -o /dev/null --retry 20 --retry-delay 1 --retry-all-errors http://localhost:8080/
# Adversaire pour le duel du parcours. Sans Node, le duel est sauté et le reste est joué.
if command -v node >/dev/null; then
  node scripts/robot.mjs http://localhost:8080 1 > .local/robot.log 2>&1 &
  robot=$!
  export TEST_RUNNER_KIZUNA_ROBOT=1
fi

cd ios
rm -rf shots && mkdir shots
xcodegen generate
device=$(xcrun simctl list devices available -j | python3 -c "import json,sys; print(next(d['udid'] for r,l in json.load(sys.stdin)['devices'].items() if 'iOS' in r for d in l if d['name'].startswith('iPhone')))")
# macOS n'a pas de commande timeout : perl arrête la commande au bout de N secondes (code 142).
limit() { perl -e 'alarm shift; exec @ARGV or die "$!\n"' "$@"; }
echo "Simulateur : $(xcrun simctl list devices | grep "$device" | head -1)"
limit 300 xcrun simctl bootstatus "$device" -b | tail -2 || echo "Le simulateur n'a pas fini de démarrer."
echo "Simulateur prêt après ${SECONDS}s"

# Signature locale (« - ») : sans elle, le trousseau refuse d'enregistrer la session.
options=(-project Kizuna.xcodeproj -scheme Journey -destination "id=$device" CODE_SIGN_IDENTITY=-)
code=0
limit 600 xcodebuild build-for-testing "${options[@]}" > journey-build.log 2>&1 || code=$?
echo "===== Compilation du parcours (code $code, ${SECONDS}s) ====="
if [ "$code" != 0 ]; then
  grep -E "error:" journey-build.log | sort -u | head -40 || true
  tail -25 journey-build.log | cut -c1-300
  exit "$code"
fi
TEST_RUNNER_KIZUNA_SHOTS="$ROOT/ios/shots" limit 900 xcodebuild test-without-building "${options[@]}" \
  -test-timeouts-enabled YES -maximum-test-execution-time-allowance 720 > journey.log 2>&1 || code=$?
echo "===== Bilan du parcours (code $code, ${SECONDS}s) ====="
grep -E "error:|Introuvable|Saisie |Test Case .* (passed|failed)|non écrite|\*\* " journey.log | sort -u | cut -c1-400 | head -40 || true
if [ "$code" != 0 ]; then
  echo "--- fin du journal"; tail -45 journey.log | cut -c1-300
  echo "--- serveur"; tail -10 "$ROOT/.local/api.log" | cut -c1-250
  echo "--- robot"; tail -10 "$ROOT/.local/robot.log" 2>/dev/null | cut -c1-250 || true
  xcrun simctl io "$device" screenshot shots/simulateur-a-la-fin.png >/dev/null 2>&1 || true
fi
ls shots
exit "$code"
