#!/bin/bash
#
# Boat Finder - Run Script
# This script runs the boat finder scraper
#

set -e

# Get the directory where this script is located
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# If script is in /opt/boat-finder, use that as BASE_DIR
# Otherwise assume it's in scripts/ subdirectory
if [ "$(basename "$SCRIPT_DIR")" = "scripts" ]; then
    BASE_DIR="$(dirname "$SCRIPT_DIR")"
else
    BASE_DIR="$SCRIPT_DIR"
fi

# Configuration
BIN_DIR="$BASE_DIR/bin"
LOG_DIR="$BASE_DIR/logs"
CONFIG_FILE="$BASE_DIR/config.json"
BINARY="$BIN_DIR/boat-finder"
LOG_FILE="$LOG_DIR/scraper.log"
PID_FILE="$BASE_DIR/boat-finder.pid"

# Set Playwright environment variable
export PLAYWRIGHT_BROWSERS_PATH="$HOME/.cache/ms-playwright"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Create log directory if it doesn't exist
mkdir -p "$LOG_DIR"

# Function to print colored messages
log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if binary exists
if [ ! -f "$BINARY" ]; then
    log_error "Binary not found: $BINARY"
    log_error "Please run 'make deploy' from your development machine"
    exit 1
fi

# Check if config exists
if [ ! -f "$CONFIG_FILE" ]; then
    log_error "Config file not found: $CONFIG_FILE"
    exit 1
fi

# Parse command line arguments
MODE="continuous"
INTERVAL="24h"

while [[ $# -gt 0 ]]; do
    case $1 in
        -once|--once)
            MODE="once"
            shift
            ;;
        -interval|--interval)
            INTERVAL="$2"
            shift 2
            ;;
        -h|--help)
            echo "Usage: $0 [OPTIONS]"
            echo ""
            echo "Options:"
            echo "  -once, --once           Run scraper once and exit"
            echo "  -interval DURATION      Set interval for continuous mode (default: 24h)"
            echo "  -h, --help              Show this help message"
            echo ""
            echo "Examples:"
            echo "  $0 -once                # Run once"
            echo "  $0 -interval 12h        # Run every 12 hours"
            exit 0
            ;;
        *)
            log_error "Unknown option: $1"
            exit 1
            ;;
    esac
done

# Check if already running
if [ -f "$PID_FILE" ]; then
    OLD_PID=$(cat "$PID_FILE")
    if ps -p "$OLD_PID" > /dev/null 2>&1; then
        log_warn "Scraper is already running (PID: $OLD_PID)"
        log_warn "To stop it, run: kill $OLD_PID"
        exit 1
    else
        log_warn "Removing stale PID file"
        rm -f "$PID_FILE"
    fi
fi

# Run the scraper
log_info "Starting Boat Finder..."
log_info "Mode: $MODE"
log_info "Log file: $LOG_FILE"

if [ "$MODE" = "once" ]; then
    # Run once
    log_info "Running scraper once..."
    "$BINARY" -once -config "$CONFIG_FILE" 2>&1 | tee -a "$LOG_FILE"
    EXIT_CODE=$?

    if [ $EXIT_CODE -eq 0 ]; then
        log_info "Scraper completed successfully"
    else
        log_error "Scraper failed with exit code: $EXIT_CODE"
        exit $EXIT_CODE
    fi
else
    # Run in continuous mode (background)
    log_info "Starting scraper in continuous mode (interval: $INTERVAL)..."

    nohup "$BINARY" -config "$CONFIG_FILE" -interval "$INTERVAL" >> "$LOG_FILE" 2>&1 &
    PID=$!

    echo $PID > "$PID_FILE"
    log_info "Scraper started in background (PID: $PID)"
    log_info "To view logs: tail -f $LOG_FILE"
    log_info "To stop: kill $PID"

    # Wait a moment and check if it's still running
    sleep 2
    if ps -p $PID > /dev/null; then
        log_info "Scraper is running successfully"
    else
        log_error "Scraper failed to start. Check logs: $LOG_FILE"
        rm -f "$PID_FILE"
        exit 1
    fi
fi
