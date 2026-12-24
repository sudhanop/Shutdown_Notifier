#!/usr/bin/env bash
# Build helper for EB Shutdown Notifier (v3 Full Stack)
set -Eeuo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

BIN="${ROOT_DIR}/eb-notifier"
UI_DIR="${ROOT_DIR}/ui/dist"
VERSION="${VERSION:-3.0.0}"
BUILD_TS="${BUILD_TS:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

usage() {
    echo "Usage: $0 [ui|go|all|docker|clean]"
    echo "  ui      Build React UI (Vite)"
    echo "  go      Build Go binary"
    echo "  all     Build UI + Go binary (default)"
    echo "  docker  Build Docker image"
    echo "  clean   Remove built binary & UI dist"
    exit 1
}

case "${1:-all}" in
    ui)
        echo "[build] Building React UI..."
        (cd "${ROOT_DIR}/ui" && npm ci --quiet && npm run build)
        echo "[build] UI done: ${UI_DIR}"
        ;;
    go)
        echo "[build] Building Go backend..."
        CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
            -ldflags="-s -w -X main.version=${VERSION} -X main.buildTime=${BUILD_TS}" \
            -o "${BIN}" ./cmd/server
        echo "[build] Go done: ${BIN}"
        ;;
    all)
        "$0" ui
        "$0" go
        ;;
    docker)
        echo "[build] Building Docker image..."
        docker build -t eb-notifier:latest .
        echo "[build] Done: eb-notifier:latest"
        ;;
    clean)
        rm -f "${BIN}"
        rm -rf "${UI_DIR}"
        echo "[build] Cleaned."
        ;;
    *) usage ;;
esac
