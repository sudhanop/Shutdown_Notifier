#!/usr/bin/env bash
# Test helper for EB Shutdown Notifier (v3)
set -Eeuo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "[test] go vet ./..."
go vet ./...

echo "[test] go build ./..."
go build ./...

echo "[test] All Go checks passed."
