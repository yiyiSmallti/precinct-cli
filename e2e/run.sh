#!/usr/bin/env bash
# The end-to-end suite writes signed packages and Markdown reports to a new directory.
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "$0")/.." && pwd)
ALCOVE=$(cd -- "${ALCOVE_DIR:-$ROOT/../precinct-alcove-integrations}" && pwd)
DOVETAIL=$(cd -- "${DOVETAIL_DIR:-$ROOT/../precinct-dovetail-im}" && pwd)
: "${ALCOVE_E2E_NODE:?Set the path to Node}"
: "${ALCOVE_E2E_DSH:?Set the path to dsh lib/bin.js}"

if [[ $# != 1 || -e $1 ]]; then
  echo "Usage: $0 <new-output-directory>" >&2
  exit 2
fi
mkdir -p -- "$1"
OUT=$(cd -- "$1" && pwd)
"$DOVETAIL/e2e/build-daily-im-fixture.sh" "$OUT/daily"
daily=("$OUT/daily/"*.tgz)
fixture=("$OUT/daily/test-fixture/"*.tgz)
if [[ ${#daily[@]} != 1 || ! -f ${daily[0]} || ${#fixture[@]} != 1 || ! -f ${fixture[0]} ]]; then
  echo "Expected one production Daily package and a separate fixture" >&2
  exit 1
fi
DAILY_TGZ="${daily[0]}" DOVETAIL_DIR="$DOVETAIL" "$ROOT/e2e/sign-market.sh" "$OUT/market"
mkdir "$OUT/reports"
testResult=0
export ALCOVE_E2E_REPORT_DIR="$OUT/reports"
(
  cd "$ALCOVE"
  DOVETAIL_DIR="$DOVETAIL" ALCOVE_CLI_E2E_SOURCE="$ROOT" ALCOVE_CLI_E2E_SITE="$OUT/market" \
  DOVETAIL_DAILY_TGZ="${daily[0]}" DOVETAIL_DAILY_IM_FIXTURE_TGZ="${fixture[0]}" \
  go test -tags e2e ./e2e -run '^Test(ManagedCLIIntegrations|DailyIMIntegrations|DailyMore)$' -v -count=1 -timeout 20m
) 2>&1 | tee "$OUT/reports/go-test.log" || testResult=$?
(
  cd "$ALCOVE"
  DOVETAIL_E2E_MANAGED_FEISHU=1 DOVETAIL_DAILY_TGZ="${daily[0]}"   go test -tags e2e ./e2e -run '^TestDailyMore$' -v -count=1 -timeout 10m
) 2>&1 | tee -a "$OUT/reports/go-test.log" || testResult=$?
exit "$testResult"
