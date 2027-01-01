#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")/.."

APP_NAME=scli
VERSION=$(tr -d '\r\n' < Version)
[ -n "${SCLI_VERSION:-}" ] && VERSION="$SCLI_VERSION"
[ -n "${VERSION_OVERRIDE:-}" ] && [ -z "${SCLI_VERSION:-}" ] && VERSION="$VERSION_OVERRIDE"

REPOSITORY=${SCLI_REPOSITORY_URL:-${SCLI_REPOSITORY:-$(git remote get-url origin 2>/dev/null || true)}}
if [ -n "$REPOSITORY" ]; then
  REPOSITORY=$(printf '%s' "$REPOSITORY" | sed -E 's#^git@github\.com:#https://github\.com/#; s#^http://github\.com/#https://github\.com/#; s#\.git$##; s#/$##')
else
  REPOSITORY="https://github.com/ngkyann/scli"
fi

go mod verify
go test ./...

mkdir -p dist
cp public.toml dist/

for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  os=${target%/*}
  arch=${target#*/}
  ext=
  [ "$os" = windows ] && ext=.exe
  echo "Building $os/$arch ($VERSION)"
  GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.appVersion=$VERSION -X main.appRepository=$REPOSITORY" \
    -o "dist/${APP_NAME}-${os}-${arch}${ext}" .
done

echo "Release assets written to dist/"
