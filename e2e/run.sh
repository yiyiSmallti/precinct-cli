#!/usr/bin/env bash
# Failure modes F1-F7 and reproducible report: e2e/index.mjs.
# Offline: supply cached official CLI archives and an installed Index explicitly.
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "$0")/.." && pwd)
exec "${PRECINCT_CLI_E2E_NODE:-node}" "$ROOT/e2e/index.mjs" "$@"
