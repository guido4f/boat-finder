# Boat Finder - Deployment Guide

Boat Finder is built and run on the same machine. The checkout holds the source;
the live install is `/opt/boat-finder`, which the daily cron job runs. Deploying
means building here and installing there. Nothing goes over SSH.

## Updating

```bash
make test
make deploy   # build, migrate, install
make check    # confirm the installed version
```

`make deploy` assembles `build/bundle` and runs `scripts/install-bundle.sh`. It
needs no sudo. The installer:

1. stops without changing anything if a scrape is running or the bundle is damaged
2. applies database migrations; if they fail, the old binaries stay live
3. keeps the outgoing binaries in `bin/previous/`, then swaps in the new ones

It never touches `config.json`, logs, data or the cron job. The next cron run
picks up the new binary.

- `make rollback` - return to the previous binaries (migrations are not reversed)
- `make deploy MIGRATE=0` - deploy without running migrations
- `make bundle` - build and assemble without installing
- `make deploy APP_DIR=/some/dir MIGRATE=0` - install somewhere else, e.g. to try it out

## Configuration

`/opt/boat-finder/config.json` is the only live configuration and holds the SMTP
password. Edit it in place, taking a backup first. Before enabling a new source,
run a seed (see README.md) so its back catalogue is not emailed.

## Running and monitoring

| Command | Description |
|---------|-------------|
| `make run` | Scrape once now. Emails any new matches |
| `make status` | Show whether a scrape is running, including one started by cron |
| `make stop` | Stop a running scrape |
| `make logs` | Last 100 log lines |
| `make digest` | Email every available matching boat (`ARGS="-since 72h"` to limit) |
| `make query ARGS="..."` | Query listings, e.g. `ARGS="-manufacturer Moody -max-price 60000"` |
| `make probe URL=...` | Report how a page can be scraped |
| `make db-count` / `make db-shell` | Listing counts / SQL shell |

To follow a run live: `tail -f /opt/boat-finder/logs/scraper.log`

## Search website

`make install-web` runs `boat-web` as a systemd user service on port 8090, starting
at boot: http://192.168.1.20:8090/. `make deploy` and `make rollback` restart it.

- `make web-logs` - status and recent log
- `make install-web WEB_ADDR=0.0.0.0:9000` - use another port
- `systemctl --user disable --now boat-finder-web` - turn it off

It has no login, so anyone on the local network can use it. Do not forward the port
from the router. It connects to the database read-only, and re-reads the listings at
most once a minute.

Boats not seen for 14 days are hidden unless "Include old adverts" is ticked, because
sites that are no longer scraped never report theirs as gone.

Prices in euros and dollars are filtered and sorted using approximate rates set in
`cmd/web/search.go`.

## Draft lookup

Most sites give a boat's draft only on its own page. After the email is sent, each run
opens up to 300 such pages per site, those matching the search criteria first, and
each page only once. To work through the backlog sooner, without scraping or emailing:

```bash
cd /opt/boat-finder && ./bin/boat-finder -config config.json -drafts 300
```

## Schedule

The user crontab (`crontab -e`) runs a scrape daily at 11:00:

```
0 11 * * * cd /opt/boat-finder && ./bin/boat-finder -once -config config.json >> logs/cron.log 2>&1
```

`scripts/install-service.sh` sets up a systemd timer instead (daily at 06:00). Use
one or the other: with both, every site is scraped twice a day.

## Setting up a new machine

Needs `make` and Go (`scripts/fix-go.sh` installs a suitable version).

```bash
make full-deploy
```

This runs the following in order, and each can be run separately:

1. `make create-dir` - create `/opt/boat-finder` (sudo)
2. `make install-deps` - install PostgreSQL (sudo) and Liquibase
3. `make setup-db` - create the database and user (sudo). If the database already
   exists it offers to drop it; answer N to keep your data
4. `make install-playwright` - install the browser driver and Chromium
5. `make deploy`
6. `make install-web` - start the search website

Then create `/opt/boat-finder/config.json` from `config.example.json`, try
`make run`, and add the cron line above.

## Backup

```bash
PGPASSWORD=boat_finder_pass pg_dump -U boat_finder -h localhost boat_finder > backup-$(date +%Y%m%d).sql
```

## Troubleshooting

- `make check` shows the installed version, database, browser and cron state
- Database: `systemctl status postgresql`, then `make db-count`
- "please install the driver": `make install-playwright`
