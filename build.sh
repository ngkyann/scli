#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")"

APP_NAME=scli
VERSION=$(tr -d '\r\n' < Version)
REPOSITORY=${SCLI_REPOSITORY:-$(git remote get-url origin 2>/dev/null || true)}
REPOSITORY=$(printf '%s' "$REPOSITORY" | sed -E 's#^https?://github.com/##; s#^git@github.com:##; s#\.git$##; s#/$##')
[ -z "$REPOSITORY" ] && REPOSITORY="unknown"

if [ -n "${VERSION_OVERRIDE:-}" ]; then VERSION="$VERSION_OVERRIDE"; fi

go mod tidy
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