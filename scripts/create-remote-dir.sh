#!/bin/bash
#
# Create /opt/boat-finder directory on remote server
# Run this on the REMOTE server with sudo
#

set -e

INSTALL_DIR="/opt/boat-finder"
OWNER="james"

echo "Creating $INSTALL_DIR..."
sudo mkdir -p "$INSTALL_DIR"/{bin,logs,data,db/migrations}
sudo chown -R "$OWNER:$OWNER" "$INSTALL_DIR"
sudo chmod -R 755 "$INSTALL_DIR"

echo "Directory created and permissions set:"
ls -ld "$INSTALL_DIR"
