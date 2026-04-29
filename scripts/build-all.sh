#!/usr/bin/env bash
# Build MasterHttpRelayVPN for all three desktop platforms.
#
# Requirements on the build host:
#   - Go 1.22+
#   - Node 18+ and npm (for `npm run build` in frontend/)
#   - Wails CLI: go install github.com/wailsapp/wails/v2/cmd/wails@latest
#
# Cross-compilation notes:
#   - Wails uses CGO for the native webview, so true cross-compile across
#     OSes is awkward. The reliable path is to run this script on each
#     target OS (or in a matrix CI). For Windows, this works on Linux via
#     Docker images with mingw, but Mac/Linux must be built natively.
set -euo pipefail

cd "$(dirname "$0")/.."

VERSION="${VERSION:-$(git describe --tags --always 2>/dev/null || echo dev)}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

LDFLAGS="-s -w \
  -X github.com/masterking32/mhrvpn-desktop/internal/version.Version=${VERSION} \
  -X github.com/masterking32/mhrvpn-desktop/internal/version.Commit=${COMMIT} \
  -X github.com/masterking32/mhrvpn-desktop/internal/version.Date=${DATE}"

OS_NAME="$(uname -s)"
case "${OS_NAME}" in
  Linux*)   PLATFORM="linux/amd64"  ;;
  Darwin*)  PLATFORM="darwin/universal" ;;
  MINGW*|MSYS*|CYGWIN*) PLATFORM="windows/amd64" ;;
  *) echo "Unknown OS: ${OS_NAME}"; exit 1 ;;
esac

echo "==> Building for ${PLATFORM} (version=${VERSION})"

# Frontend
pushd frontend >/dev/null
if [ ! -d node_modules ]; then
  echo "==> Installing frontend deps"
  npm install
fi
echo "==> Building frontend"
npm run build
popd >/dev/null

# Backend (via Wails)
# On modern Linux (Ubuntu 24.04+, Fedora 40+) the default webkit2gtk-4.0
# is gone and we need to opt into the 4.1 API via a build tag.
TAGS_FLAG=""
if [ "${OS_NAME}" = "Linux" ]; then
  if pkg-config --exists webkit2gtk-4.1 2>/dev/null; then
    TAGS_FLAG="-tags webkit2_41"
  fi
fi

echo "==> Running wails build"
wails build \
  -platform "${PLATFORM}" \
  ${TAGS_FLAG} \
  -clean \
  -ldflags "${LDFLAGS}"

echo
echo "==> Done"
echo "Output: build/bin/"
ls -lh build/bin/ 2>/dev/null || true
