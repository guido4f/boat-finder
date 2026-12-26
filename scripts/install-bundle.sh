#!/usr/bin/env bash
# Installs the bundle assembled by 'make bundle'; normally run by 'make deploy'.
# Needs no sudo: the install directory belongs to the deploying user.
#
#   install-bundle.sh             install or upgrade
#   install-bundle.sh --rollback  swap back to the previously installed binaries
#
# config.json, logs, data, cron and any extra files are never touched.
set -euo pipefail

app=${APP_DIR:-/opt/boat-finder}
liquibase=${LIQUIBASE:-$HOME/liquibase/liquibase}
binaries=(boat-finder boat-query boat-web)

fail() { echo "ERROR: $*" >&2; exit 1; }

if [[ ! -d $app || ! -w $app ]]; then
  fail "$app is missing or not writable. Create it first with 'make create-dir'."
fi

# A scrape in progress would be reading the schema we may be about to change.
if pgrep -x boat-finder >/dev/null; then
  fail 'boat-finder is running; try again when the scrape has finished. Nothing was changed.'
fi

# The website keeps running its old binary until restarted. Only the live
# install has the service, so match on its path.
restart_web() {
  if systemctl --user cat boat-finder-web 2>/dev/null | grep -qF "ExecStart=$app/bin/boat-web "; then
    systemctl --user restart boat-finder-web && echo 'Restarted the website.' ||
      echo 'WARNING: could not restart the website; see make web-logs.'
  fi
}

# Install by rename, so no half-copied binary is ever at the live path.
swap_in() { # source name
  install -m 755 "$1" "$app/bin/$2.new"
  mv -f "$app/bin/$2.new" "$app/bin/$2"
}

if [[ ${1:-} == --rollback ]]; then
  [[ -f $app/bin/previous/boat-finder ]] || fail 'No previous version to roll back to.'
  for name in "${binaries[@]}"; do
    # A binary added by the latest deploy has no earlier version; leave it.
    [[ -f $app/bin/previous/$name ]] || continue
    cp -p "$app/bin/$name" "$app/bin/previous/$name.swap"
    swap_in "$app/bin/previous/$name" "$name"
    mv -f "$app/bin/previous/$name.swap" "$app/bin/previous/$name"
  done
  echo "Rolled back. Now live: $("$app/bin/boat-finder" -version)"
  echo 'Database migrations are not reversed by a rollback.'
  restart_web
  exit 0
fi

bundle=$(cd -- "$(dirname -- "$0")/.." && pwd)
(cd "$bundle" && sha256sum --quiet -c SHA256SUMS) || fail 'Bundle is damaged. Nothing was changed.'
"$bundle/bin/boat-finder" -version >/dev/null || fail 'The new binary does not run here. Nothing was changed.'

mkdir -p "$app"/{bin/previous,logs,data,db/migrations}

install -m 644 "$bundle/db/changelog.xml" "$app/db/changelog.xml"
install -m 644 "$bundle"/db/migrations/*.xml "$app/db/migrations/"
# Holds the database password, which may have been changed in the live copy.
[[ -f $app/liquibase.properties ]] ||
  install -m 600 "$bundle/liquibase.properties" "$app/liquibase.properties"

# Migrate before swapping binaries: if this fails, the old version stays live.
if [[ ${MIGRATE:-1} != 1 ]]; then
  echo 'Skipping migrations (MIGRATE=0).'
elif [[ -x $liquibase ]]; then
  echo 'Applying database migrations...'
  (cd "$app" && "$liquibase" --defaults-file=liquibase.properties update) ||
    fail 'Migration failed. The old binaries are still in place.'
else
  fail "Liquibase not found at $liquibase. Run 'make install-deps', or deploy with MIGRATE=0."
fi

for name in "${binaries[@]}"; do
  # Redeploying an identical build must not overwrite the real previous version.
  if [[ -f $app/bin/$name ]] && ! cmp -s "$app/bin/$name" "$bundle/bin/$name"; then
    cp -p "$app/bin/$name" "$app/bin/previous/$name"
  fi
  swap_in "$bundle/bin/$name" "$name"
done
for script in "$bundle"/scripts/*.sh; do
  install -m 755 "$script" "$app/$(basename "$script")"
done

echo "Installed $("$app/bin/boat-finder" -version) in $app"
restart_web
[[ -f $app/config.json ]] || echo "WARNING: no $app/config.json yet; create it before running (see config.example.json)."
