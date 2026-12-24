#!/bin/sh
# Container entrypoint: prepare the persistent data directory, then drop
# privileges to the unprivileged "notifier" user.
set -e

DATA_DIR="${DATA_DIR:-/app/data}"
mkdir -p "$DATA_DIR"

# First boot: seed the writable data/config.json from the image's config.json.
if [ ! -f "$DATA_DIR/config.json" ] && [ -f /app/config.json ]; then
    cp /app/config.json "$DATA_DIR/config.json"
fi

# Make sure the data directory (named volume or bind mount) is writable.
chown -R notifier:notifier "$DATA_DIR" 2>/dev/null || true

exec su-exec notifier /usr/local/bin/eb-notifier "$@"
