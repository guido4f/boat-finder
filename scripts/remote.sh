#!/usr/bin/env bash
# Workstation-side entry point for deployment, used by the Makefile.
set -euo pipefail

target=${REMOTE_USER:-james}@${REMOTE_HOST:-192.168.1.20}
app=${REMOTE_PATH:-/opt/boat-finder}
bundle=${BUNDLE:-dist/boat-finder-linux.tar.gz}
migrate=${MIGRATE:-1}
ssh_args=(-o BatchMode=yes -o ConnectTimeout=10)

# The Makefile sets ON_TARGET=1 when it is already running on the target.
if [[ ${ON_TARGET:-} == 1 ]]; then
  on_target() { bash -c "$1"; }
  copy_to() { cp "$1" "$2"; }
else
  on_target() { ssh "${ssh_args[@]}" "$target" "$1"; }
  copy_to() { scp -q "${ssh_args[@]}" "$1" "$target:$2"; }
fi

[[ $app =~ ^/[a-zA-Z0-9/_.-]+$ ]] || { echo "Unsupported REMOTE_PATH: $app" >&2; exit 1; }
[[ $migrate =~ ^[01]$ ]] || { echo 'MIGRATE must be 0 or 1' >&2; exit 1; }

case "${1:-}" in
  check)
    on_target "APP_DIR='$app' bash -s" <<'REMOTE'
echo "Host:       $(hostname) ($(uname -sm))"
echo "Installed:  $("$APP_DIR/bin/boat-finder" -version 2>/dev/null || echo none)"
echo "Previous:   $("$APP_DIR/bin/previous/boat-finder" -version 2>/dev/null || echo none)"
echo "Writable:   $(test -w "$APP_DIR" && echo yes || echo no)"
echo "Config:     $(test -f "$APP_DIR/config.json" && echo present || echo missing)"
echo "Liquibase:  $(test -x ~/liquibase/liquibase && echo present || echo missing)"
echo "Browsers:   $(ls ~/.cache/ms-playwright 2>/dev/null | tr '\n' ' ')"
echo "PostgreSQL: $(pg_isready -h localhost 2>&1)"
echo "Running:    $(pgrep -x boat-finder >/dev/null && echo yes || echo no)"
echo "Cron:       $(crontab -l 2>/dev/null | grep -v '^#' | grep boat-finder || echo none)"
REMOTE
    ;;
  deploy)
    [[ -f $bundle ]] || { echo "No $bundle; run 'make package' first." >&2; exit 1; }
    arch=$(on_target 'uname -sm')
    [[ $arch == 'Linux x86_64' ]] || { echo "Bundle is for Linux x86_64, but $target is $arch" >&2; exit 1; }
    stage=$(on_target 'mktemp -d /tmp/boat-finder-deploy.XXXXXXXX')
    [[ $stage =~ ^/tmp/boat-finder-deploy\.[a-zA-Z0-9]+$ ]] || { echo 'Unexpected staging path' >&2; exit 1; }
    # Only ever removes the staging directory created just above.
    trap 'on_target "rm -rf -- $stage"' EXIT
    copy_to "$bundle" "$stage/bundle.tar.gz"
    on_target "cd '$stage' && tar -xzf bundle.tar.gz &&
      APP_DIR='$app' MIGRATE='$migrate' bash scripts/install-bundle.sh"
    ;;
  rollback)
    on_target "APP_DIR='$app' bash '$app/install-bundle.sh' --rollback"
    ;;
  *) echo "usage: $0 check|deploy|rollback" >&2; exit 2 ;;
esac
