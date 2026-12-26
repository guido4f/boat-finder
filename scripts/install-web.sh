#!/usr/bin/env bash
# Run the search website as a service of the current user, starting at boot.
# Needs no sudo, provided lingering is on for the user (it is checked below).
set -euo pipefail

app=${APP_DIR:-/opt/boat-finder}
addr=${WEB_ADDR:-0.0.0.0:8090}
unit=$HOME/.config/systemd/user/boat-finder-web.service

[[ -x $app/bin/boat-web ]] || { echo "No $app/bin/boat-web; run 'make deploy' first." >&2; exit 1; }

mkdir -p "$(dirname "$unit")"
cat > "$unit" <<UNIT
[Unit]
Description=Boat Finder search website
# Keep retrying: at boot, PostgreSQL may not be up yet.
StartLimitIntervalSec=0

[Service]
ExecStart=$app/bin/boat-web -config $app/config.json -addr $addr
Restart=always
RestartSec=5
NoNewPrivileges=true

[Install]
WantedBy=default.target
UNIT

systemctl --user daemon-reload
systemctl --user enable --quiet boat-finder-web
systemctl --user restart boat-finder-web

if [[ $(loginctl show-user "$(id -un)" -p Linger --value) != yes ]]; then
  echo 'NOTE: it will only run while you are logged in. To change that: sudo loginctl enable-linger'
fi
echo "Website: http://$(hostname -I | cut -d' ' -f1):${addr##*:}/"
