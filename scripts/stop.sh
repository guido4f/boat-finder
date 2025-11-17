#!/bin/bash
#
# Stop the Boat Finder scraper
#

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASE_DIR="$(dirname "$SCRIPT_DIR")"
PID_FILE="$BASE_DIR/boat-finder.pid"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if PID file exists
if [ ! -f "$PID_FILE" ]; then
    log_warn "PID file not found. Checking for running processes..."

    # Try to find running boat-finder processes
    PIDS=$(pgrep -f "boat-finder" || true)

    if [ -z "$PIDS" ]; then
        log_info "No boat-finder processes found"
        exit 0
    fi

    log_info "Found running processes: $PIDS"
    echo "$PIDS" | while read PID; do
        log_info "Killing process $PID..."
        kill "$PID" 2>/dev/null || true
    done

    log_info "All boat-finder processes stopped"
    exit 0
fi

# Read PID from file
PID=$(cat "$PID_FILE")

# Check if process is running
if ! ps -p "$PID" > /dev/null 2>&1; then
    log_warn "Process $PID is not running (stale PID file)"
    rm -f "$PID_FILE"
    exit 0
fi

# Stop the process
log_info "Stopping boat-finder (PID: $PID)..."
kill "$PID"

# Wait for process to stop (with timeout)
TIMEOUT=10
COUNTER=0

while ps -p "$PID" > /dev/null 2>&1 && [ $COUNTER -lt $TIMEOUT ]; do
    sleep 1
    COUNTER=$((COUNTER + 1))
done

# Check if process stopped
if ps -p "$PID" > /dev/null 2>&1; then
    log_warn "Process did not stop gracefully. Forcing..."
    kill -9 "$PID" 2>/dev/null || true
    sleep 1
fi

# Remove PID file
rm -f "$PID_FILE"

log_info "Boat-finder stopped successfully"
