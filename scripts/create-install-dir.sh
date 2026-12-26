#!/usr/bin/env bash
# Create the install directory, owned by the current user. Uses sudo only if
# it cannot be created or written to otherwise.
set -euo pipefail

app=${APP_DIR:-/opt/boat-finder}

if ! mkdir -p "$app" 2>/dev/null || [[ ! -w $app ]]; then
  echo "Creating $app..."
  sudo install -d -m 755 -o "$(id -un)" -g "$(id -gn)" "$app"
fi
mkdir -p "$app"/{bin,logs,data,db/migrations}
ls -ld "$app"
