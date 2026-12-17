#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

if ! command -v go >/dev/null 2>&1; then
  echo "Go toolchain not found. Install Go 1.22+ then re-run." >&2
  exit 1
fi

if command -v npm >/dev/null 2>&1; then
  (
    cd web
    [[ -d node_modules ]] || npm install
    npm run build
  )
else
  echo "npm not found; embedding existing internal/webui/dist" >&2
fi

mkdir -p bin
version="${BMCTOOL_VERSION:-0.0.0-dev}"
go build -ldflags "-X github.com/bmctool/bmctool/internal/app.Version=${version}" -o bin/bmctool ./cmd/bmctool
echo "Built bin/bmctool (${version})"
