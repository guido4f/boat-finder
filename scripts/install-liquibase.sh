#!/bin/bash
#
# Install Liquibase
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

LIQUIBASE_VERSION="4.29.2"
LIQUIBASE_DIR="$HOME/liquibase"

log_info "Installing Liquibase $LIQUIBASE_VERSION..."

# Check if Liquibase is already installed
if [ -f "$LIQUIBASE_DIR/liquibase" ]; then
    log_warn "Liquibase is already installed at $LIQUIBASE_DIR"
    INSTALLED_VERSION=$("$LIQUIBASE_DIR/liquibase" --version | grep -oP 'Liquibase Version: \K[0-9.]+' | head -1)
    log_info "Installed version: $INSTALLED_VERSION"

    if [ "$INSTALLED_VERSION" = "$LIQUIBASE_VERSION" ]; then
        log_info "Correct version already installed. Skipping."
        exit 0
    fi

    read -p "Do you want to reinstall? (y/N) " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        log_info "Keeping existing installation"
        exit 0
    fi

    log_info "Removing old installation..."
    rm -rf "$LIQUIBASE_DIR"
fi

# Create directory
mkdir -p "$LIQUIBASE_DIR"

# Download Liquibase
log_info "Downloading Liquibase $LIQUIBASE_VERSION..."
cd /tmp
wget -q --show-progress "https://github.com/liquibase/liquibase/releases/download/v${LIQUIBASE_VERSION}/liquibase-${LIQUIBASE_VERSION}.tar.gz"

# Extract
log_info "Extracting..."
tar -xzf "liquibase-${LIQUIBASE_VERSION}.tar.gz" -C "$LIQUIBASE_DIR"

# Cleanup
rm "liquibase-${LIQUIBASE_VERSION}.tar.gz"

# Make executable
chmod +x "$LIQUIBASE_DIR/liquibase"

# Verify installation
if [ -f "$LIQUIBASE_DIR/liquibase" ]; then
    log_info "Liquibase installed successfully!"
    "$LIQUIBASE_DIR/liquibase" --version | head -1
    echo ""
    log_info "Liquibase location: $LIQUIBASE_DIR/liquibase"
else
    log_error "Liquibase installation failed"
    exit 1
fi
