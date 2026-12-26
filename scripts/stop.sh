#!/usr/bin/env bash
# Stop any running scrape, however it was started (cron, run.sh or by hand).
set -euo pipefail

app=${APP_DIR:-/opt/boat-finder}

# Match the exact process name. Matching the full command line (pgrep -f) would
# also hit shells and editors that merely have a boat-finder path open.
running() { pgrep -x -u "$(id -u)" boat-finder; }

if ! pids=$(running); then
  echo 'Scraper is not running.'
  rm -f "$app/boat-finder.pid"
  exit 0
fi

echo "Stopping boat-finder (PID: ${pids//$'\n'/ })..."
kill $pids 2>/dev/null || true
for _ in {1..10}; do
  running >/dev/null || break
  sleep 1
done
if pids=$(running); then
  echo 'Did not stop within 10 seconds; forcing.'
  kill -9 $pids 2>/dev/null || true
fi

rm -f "$app/boat-finder.pid"
echo 'Stopped.'
