#!/usr/bin/env bash
# Compile les tests d'intégration une fois, puis les exécute en deux lots parallèles.
set -uo pipefail
cd "$(dirname "$0")/../backend"
export TEST_DATABASE_URL="${TEST_DATABASE_URL:-postgres://kizuna@127.0.0.1:55432/kizuna}"
export TEST_REDIS_URL="${TEST_REDIS_URL:-redis://127.0.0.1:56379/0}"
[ "${SKIP_BUILD:-}" = 1 ] || go test -c -o bin/apitest.exe ./internal/apitest || exit 1
cd internal/apitest
A='Test(Ranked|Repeated|Abandon|ServerOutage|Invite|DuelAcross|Concurrent|Live|Registration|Login)'
../../bin/apitest.exe -test.v -test.parallel 4 -test.timeout 100s -test.run "$A" > ../../bin/a.log 2>&1 & pa=$!
../../bin/apitest.exe -test.v -test.parallel 4 -test.timeout 100s -test.skip "$A" > ../../bin/b.log 2>&1 & pb=$!
wait $pa; ra=$?; wait $pb; rb=$?
grep -hE '^(--- |FAIL|panic|ok)|_test.go:|level=ERROR' ../../bin/a.log ../../bin/b.log
echo "lot A : $ra, lot B : $rb"; [ $ra = 0 ] && [ $rb = 0 ]
