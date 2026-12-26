#!/usr/bin/env bash
# Report what is installed and whether it is ready to run. Changes nothing.
set -uo pipefail

app=${APP_DIR:-/opt/boat-finder}

echo "Host:       $(hostname) ($(uname -sm))"
echo "Install:    $app"
echo "Installed:  $("$app/bin/boat-finder" -version 2>/dev/null || echo none)"
echo "Previous:   $("$app/bin/previous/boat-finder" -version 2>/dev/null || echo none)"
echo "Writable:   $(test -w "$app" && echo yes || echo no)"
echo "Config:     $(test -f "$app/config.json" && echo present || echo missing)"
echo "Liquibase:  $(test -x ~/liquibase/liquibase && echo present || echo missing)"
echo "Browsers:   $(ls ~/.cache/ms-playwright 2>/dev/null | tr '\n' ' ')"
echo "PostgreSQL: $(pg_isready -h localhost 2>&1)"
echo "Running:    $(pgrep -x boat-finder >/dev/null && echo yes || echo no)"
echo "Website:    $(systemctl --user is-active boat-finder-web 2>/dev/null)"
echo "Cron:       $(crontab -l 2>/dev/null | grep -v '^#' | grep boat-finder || echo none)"
