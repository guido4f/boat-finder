#!/bin/bash
#
# Install PostgreSQL on Ubuntu/Debian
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

log_info "Installing PostgreSQL..."

# Update package lists
log_info "Updating package lists..."
apt-get update

# Install PostgreSQL
log_info "Installing postgresql and postgresql-contrib..."
apt-get install -y postgresql postgresql-contrib

# Start PostgreSQL service
log_info "Starting PostgreSQL service..."
systemctl start postgresql
systemctl enable postgresql

# Check version
PG_VERSION=$(sudo -u postgres psql --version | awk '{print $3}')
log_info "PostgreSQL $PG_VERSION installed successfully"

# Check status
if systemctl is-active --quiet postgresql; then
    log_info "PostgreSQL service is running"
else
    log_error "PostgreSQL service is not running"
    exit 1
fi

log_info "PostgreSQL installation complete!"
log_info "Next step: Run ./setup-db.sh to create the database and user"
