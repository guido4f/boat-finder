#!/bin/bash
#
# Install systemd service for Boat Finder (Optional)
# This allows the scraper to run as a system service
# Run with sudo
#

set -e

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

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    log_error "Please run as root (use sudo)"
    exit 1
fi

INSTALL_DIR="/opt/boat-finder"
SERVICE_NAME="boat-finder"
SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
TIMER_FILE="/etc/systemd/system/${SERVICE_NAME}.timer"

log_info "Installing systemd service and timer..."

# Create service file
log_info "Creating service file: $SERVICE_FILE"
cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=Boat Finder Scraper
After=network.target postgresql.service

[Service]
Type=oneshot
User=james
WorkingDirectory=$INSTALL_DIR
ExecStart=$INSTALL_DIR/bin/boat-finder -once -config $INSTALL_DIR/config.json
StandardOutput=append:$INSTALL_DIR/logs/scraper.log
StandardError=append:$INSTALL_DIR/logs/scraper.log

# Resource limits
# The scraper runs a headless Chromium per browser-based site (YachtWorld,
# ApolloDuck, Boats.com), and with concurrent_sites=8 all three run at once.
# That never fit the old 512M cap: the kernel killed the run part way through,
# leaving orphaned Playwright drivers writing into a dead pipe (EPIPE).
# MemoryMax is the current name; MemoryLimit is the deprecated cgroup v1 alias.
MemoryMax=4G
# 400% = four cores. The old 50% was half of ONE core shared across every
# scraper and browser, which throttled runs badly.
CPUQuota=400%

[Install]
WantedBy=multi-user.target
EOF

# Create timer file (runs daily at 6 AM)
log_info "Creating timer file: $TIMER_FILE"
cat > "$TIMER_FILE" <<EOF
[Unit]
Description=Run Boat Finder daily
Requires=${SERVICE_NAME}.service

[Timer]
# Run daily at 6:00 AM
OnCalendar=daily
OnCalendar=*-*-* 06:00:00
Persistent=true

[Install]
WantedBy=timers.target
EOF

# Reload systemd
log_info "Reloading systemd daemon..."
systemctl daemon-reload

# Enable timer (not the service directly)
log_info "Enabling timer..."
systemctl enable "${SERVICE_NAME}.timer"

# Start timer
log_info "Starting timer..."
systemctl start "${SERVICE_NAME}.timer"

# Show status
log_info "Timer status:"
systemctl status "${SERVICE_NAME}.timer" --no-pager

log_info ""
log_info "Service installed successfully!"
log_info ""
log_info "Useful commands:"
log_info "  systemctl status ${SERVICE_NAME}.timer    # Check timer status"
log_info "  systemctl status ${SERVICE_NAME}.service  # Check last run status"
log_info "  systemctl start ${SERVICE_NAME}.service   # Run now manually"
log_info "  journalctl -u ${SERVICE_NAME}.service -f  # View logs"
log_info "  systemctl list-timers                     # List all timers"
log_info ""
log_info "The scraper will run daily at 6:00 AM"
