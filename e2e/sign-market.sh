#!/usr/bin/env bash
# Create an isolated local market and retain its packages, index and public key.
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "$0")/.." && pwd)
DOVETAIL=$(cd -- "${DOVETAIL_DIR:-$ROOT/../precinct-dovetail}" && pwd)
if [[ $# != 1 || -e $1 ]]; then
  echo "Usage: $0 <new-local-market-directory>" >&2
  exit 2
fi
mkdir -p -- "$1"
SITE=$(cd -- "$1" && pwd)
STAGING=$(mktemp -d)
trap 'rm -rf -- "$STAGING"' EXIT

(cd "$DOVETAIL" && go build -o "$STAGING/dovetail" ./registry/cli)
DT="$STAGING/dovetail"
"$DT" keygen "$STAGING/test" >/dev/null
cp "$STAGING/test.pub" "$SITE/test.pub"
"$ROOT/build.sh" "$STAGING/cli"
for package in "$STAGING/cli"/*-cli; do
  "$DT" pack "$package" -o "$STAGING/packages"
done
archives=("$STAGING/packages/"*.tgz)
if [[ -n ${DAILY_TGZ:-} ]]; then
  cp -- "$DAILY_TGZ" "$STAGING/packages/"
  archives+=("$STAGING/packages/$(basename -- "$DAILY_TGZ")")
fi
"$DT" publish "${archives[@]}" -dir "$SITE" -key "$STAGING/test.key"
"$DT" verify "$SITE" -pub "$SITE/test.pub"

# Stage the market UI without modifying even an already-built Dovetail tree.
cp -R "$DOVETAIL/plugins/alcove/dovetail" "$STAGING/market"
rm -rf -- "$STAGING/market/bin"
version=$(node -p 'require(process.argv[1]).version' "$STAGING/market/package.json")
mkdir "$STAGING/market/bin"
build_market() {
  (cd "$DOVETAIL" && CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "$3" ./plugins/alcove/dovetail/sidecar)
}
build_market windows amd64 "$STAGING/market/bin/dovetail-sidecar.exe"
build_market darwin arm64 "$STAGING/market-arm64"
build_market darwin amd64 "$STAGING/market-amd64"
(cd "$DOVETAIL" && go run ./tools/machofat -o "$STAGING/market/bin/dovetail-sidecar-darwin" \
  "$STAGING/market-arm64" "$STAGING/market-amd64")
"$DT" pack "$STAGING/market" -o "$SITE/market"
"$DT" sign "$SITE/market/"*.tgz -key "$STAGING/test.key"
printf '\nLocal market: %s\n' "$SITE"
