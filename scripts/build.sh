#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")/.."

APP_NAME=scli
USER_VERSION="${VERSION:-}"
if [ -n "${SCLI_VERSION:-}" ]; then
  VERSION="$SCLI_VERSION"
elif [ -n "$USER_VERSION" ]; then
  VERSION="$USER_VERSION"
elif [ -n "${VERSION_OVERRIDE:-}" ]; then
  VERSION="$VERSION_OVERRIDE"
else
  VERSION=$(tr -d '\r\n[:space:]' < Version | LC_ALL=C sed "1s/^$(printf '\357\273\277')//")
fi
VERSION=$(printf '%s' "$VERSION" | tr -d '\r\n[:space:]' | LC_ALL=C sed "1s/^$(printf '\357\273\277')//; s/^[vV]//")
case "$VERSION" in
  ''|*[[:space:]\"\']*)
    echo "Invalid version '$VERSION'." >&2
    exit 1
    ;;
esac

if ! printf '%s' "$VERSION" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+([0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*))?$'; then
  echo "Invalid version '$VERSION' (expected SemVer 2.0.0)." >&2
  exit 1
fi

REPOSITORY=${SCLI_REPOSITORY_URL:-${SCLI_REPOSITORY:-$(git remote get-url origin 2>/dev/null || true)}}
if [ -n "$REPOSITORY" ]; then
  REPOSITORY=$(printf '%s' "$REPOSITORY" | tr -d '\r\n' | sed 's/^[[:space:]]*//; s/[[:space:]]*$//; s#/*$##; s#\.git$##; s#/*$##')
  case "$REPOSITORY" in
    [Gg][Ii][Tt]@[Gg][Ii][Tt][Hh][Uu][Bb].[Cc][Oo][Mm]:*)
      REPOSITORY="https://github.com/${REPOSITORY#*:}"
      ;;
    [Hh][Tt][Tt][Pp]://[Gg][Ii][Tt][Hh][Uu][Bb].[Cc][Oo][Mm]/*)
      REPOSITORY="https://github.com/${REPOSITORY#[Hh][Tt][Tt][Pp]://[Gg][Ii][Tt][Hh][Uu][Bb].[Cc][Oo][Mm]/}"
      ;;
  esac
else
  REPOSITORY="https://github.com/ngkyann/scli"
fi
case "$REPOSITORY" in
  *[[:space:]\"\']*)
    echo "Invalid repository URL '$REPOSITORY'." >&2
    exit 1
    ;;
esac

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
