#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 || -z $1 ]]; then
  echo "Usage: $0 <destination> [github|gitlab|feishu|wecom|tmeet|dingtalk ...]" >&2
  exit 2
fi

root=$(cd -- "$(dirname -- "$0")" && pwd)
mkdir -p -- "$1"
dest=$(cd -- "$1" && pwd)
cd "$root"
shift

providers=(github gitlab feishu wecom tmeet dingtalk)
if [[ $# -gt 0 ]]; then
  providers=("$@")
fi
for provider in "${providers[@]}"; do
  case "$provider" in
    github|gitlab|feishu|wecom|tmeet|dingtalk) ;;
    *) echo "Unknown provider: $provider" >&2; exit 2 ;;
  esac
  target="$dest/$provider-cli"
  if [[ -e "$target" || -L "$target" ]]; then
    echo "Package destination already exists: $target" >&2
    exit 1
  fi
done

stage=$(mktemp -d "$dest/.precinct-cli-build.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
go run . validate-releases
node bundle/stage.mjs "$stage" "" "${providers[@]}"

build() {
  CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.providerID=$provider -X main.version=$version" -o "$3" .
}

go build -o "$stage/bundletool" ./internal/bundletool
mkdir "$stage/packages"

for provider in "${providers[@]}"; do
  bin="$stage/$provider-cli/bin"
  version=$(node -p 'require(process.argv[1]).version' "$stage/$provider-cli/package.json")
  archive="precinct-$provider-cli-$version.tgz"
  if [[ -e "$dest/packages/$archive" || -L "$dest/packages/$archive" ]]; then
    echo "Package archive already exists: $dest/packages/$archive" >&2
    exit 1
  fi
  build windows amd64 "$bin/managed-cli.exe"
  build darwin arm64 "$stage/arm64"
  build darwin amd64 "$stage/amd64"
  "$stage/bundletool" universal "$bin/managed-cli-darwin" "$stage/arm64" "$stage/amd64"
  "$stage/bundletool" pack "$stage/packages/$archive" "$stage/$provider-cli"
done

mkdir -p -- "$dest/packages"
for provider in "${providers[@]}"; do
  mv -- "$stage/$provider-cli" "$dest/"
done
mv -- "$stage/packages/"*.tgz "$dest/packages/"
