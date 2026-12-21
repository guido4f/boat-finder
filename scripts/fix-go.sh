#!/bin/bash
#
# Install/select a Go toolchain new enough to build this project.
#
# The system Go is 1.18, which refuses to parse the "go 1.25.x" directive in
# go.mod, so "make build" dies before it compiles anything. This picks up a
# suitable toolchain if one is already on the machine, downloads one into
# ~/sdk if not, and links it into ~/.local/bin so plain "go" and "make" work.
#
# Usage:
#   ./scripts/fix-go.sh              # install whatever go.mod requires
#   GO_VERSION=1.25.6 ./scripts/fix-go.sh   # pin an exact version
#

set -euo pipefail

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

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SDK_DIR="${GO_SDK_DIR:-$HOME/sdk}"
BIN_DIR="${GO_BIN_DIR:-$HOME/.local/bin}"

# --- what does this project need? -------------------------------------------

REQUIRED="$(awk '$1 == "go" { print $2; exit }' "$PROJECT_DIR/go.mod")"
if [ -z "$REQUIRED" ]; then
    log_error "No 'go' directive found in $PROJECT_DIR/go.mod"
    exit 1
fi
log_info "go.mod requires Go $REQUIRED"

# version_ge A B -> true if A >= B
version_ge() {
    [ "$1" = "$2" ] || [ "$1" = "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -1)" ]
}

# print the bare version ("1.25.6") reported by a go binary
go_version_of() {
    "$1" version 2>/dev/null | awk '{ print $3 }' | sed 's/^go//'
}

# --- is a usable toolchain already here? ------------------------------------

find_usable_go() {
    local candidates=() candidate version
    candidates+=("$BIN_DIR/go")
    if command -v go >/dev/null 2>&1; then
        candidates+=("$(command -v go)")
    fi
    for candidate in "$SDK_DIR"/go*/bin/go; do
        [ -x "$candidate" ] && candidates+=("$candidate")
    done

    for candidate in ${candidates[@]+"${candidates[@]}"}; do
        [ -x "$candidate" ] || continue
        version="$(go_version_of "$candidate")"
        [ -n "$version" ] || continue
        if version_ge "$version" "$REQUIRED"; then
            echo "$candidate"
            return 0
        fi
    done
    return 1
}

GO_BIN=""
if GO_BIN="$(find_usable_go)"; then
    log_info "Found usable toolchain: $GO_BIN ($(go_version_of "$GO_BIN"))"
fi

# --- otherwise download one --------------------------------------------------

if [ -z "$GO_BIN" ]; then
    case "$(uname -s)" in
        Linux)  GOOS_NAME="linux" ;;
        Darwin) GOOS_NAME="darwin" ;;
        *)      log_error "Unsupported OS: $(uname -s)"; exit 1 ;;
    esac

    case "$(uname -m)" in
        x86_64|amd64)   GOARCH_NAME="amd64" ;;
        aarch64|arm64)  GOARCH_NAME="arm64" ;;
        *)              log_error "Unsupported architecture: $(uname -m)"; exit 1 ;;
    esac

    # Prefer an explicit pin, else the newest stable release that satisfies
    # go.mod, else go.mod's own version.
    VERSION="${GO_VERSION:-}"
    if [ -z "$VERSION" ] && command -v python3 >/dev/null 2>&1; then
        VERSION="$(curl -fsSL 'https://go.dev/dl/?mode=json' 2>/dev/null | python3 -c '
import json, sys
try:
    releases = json.load(sys.stdin)
except Exception:
    sys.exit(0)

def key(v):
    return tuple(int(p) for p in (v.split("go")[-1].split(".") + ["0", "0"])[:3] if p.isdigit())

required = key("go" + sys.argv[1])
best = ""
for release in releases:
    if not release.get("stable"):
        continue
    version = release.get("version", "")
    try:
        if key(version) >= required and (not best or key(version) > key(best)):
            best = version
    except ValueError:
        continue
print(best.lstrip("go"))
' "$REQUIRED" || true)"
    fi
    VERSION="${VERSION:-$REQUIRED}"

    ARCHIVE="go${VERSION}.${GOOS_NAME}-${GOARCH_NAME}.tar.gz"
    URL="https://dl.google.com/go/${ARCHIVE}"

    log_info "Installing Go ${VERSION} (${GOOS_NAME}-${GOARCH_NAME}) into ${SDK_DIR}/go${VERSION}"

    TMP_DIR="$(mktemp -d)"
    trap 'rm -rf "$TMP_DIR"' EXIT

    # Checksum first, so a truncated or tampered archive never gets unpacked.
    SHA="$(curl -fsSL "${URL}.sha256" || true)"
    if [ -z "$SHA" ]; then
        log_error "Could not fetch checksum for ${ARCHIVE} - is ${VERSION} a real release?"
        exit 1
    fi

    log_info "Downloading ${URL}"
    curl -fL --progress-bar -o "$TMP_DIR/$ARCHIVE" "$URL"

    log_info "Verifying checksum"
    echo "${SHA}  ${TMP_DIR}/${ARCHIVE}" | sha256sum -c - >/dev/null

    tar -C "$TMP_DIR" -xzf "$TMP_DIR/$ARCHIVE"
    mkdir -p "$SDK_DIR"
    rm -rf "${SDK_DIR}/go${VERSION}"
    mv "$TMP_DIR/go" "${SDK_DIR}/go${VERSION}"

    GO_BIN="${SDK_DIR}/go${VERSION}/bin/go"
    log_info "Installed $(go_version_of "$GO_BIN")"
fi

# --- put it on PATH ----------------------------------------------------------

if [ "$GO_BIN" != "$BIN_DIR/go" ]; then
    mkdir -p "$BIN_DIR"
    ln -sfn "$GO_BIN" "$BIN_DIR/go"
    ln -sfn "$(dirname "$GO_BIN")/gofmt" "$BIN_DIR/gofmt"
    log_info "Linked $BIN_DIR/go -> $GO_BIN"
fi

hash -r 2>/dev/null || true
RESOLVED="$(command -v go || true)"
if [ "$RESOLVED" != "$BIN_DIR/go" ]; then
    log_warn "'go' still resolves to ${RESOLVED:-nothing} - $BIN_DIR is not first on your PATH"
    log_warn "Add this to ~/.bashrc:"
    echo "    export PATH=\"$BIN_DIR:\$PATH\""
fi

# --- prove it works ----------------------------------------------------------

log_info "Go version: $("$BIN_DIR/go" version)"
log_info "Building $PROJECT_DIR ..."
if (cd "$PROJECT_DIR" && "$BIN_DIR/go" build ./...); then
    log_info "Build OK - 'make build' and 'make deploy' will now work"
else
    log_error "Build failed - the toolchain is fine, so this is a code or module problem"
    exit 1
fi
