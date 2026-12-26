# Boat Finder - Deployment Guide

This guide covers deploying the Boat Finder application to a remote server (192.168.1.20).

## Prerequisites

- SSH access to the remote server (`james@192.168.1.20`)
- `make` installed on your local machine
- Go 1.21+ installed locally (for building)

## Quick Start - Full Deployment

To deploy everything from scratch:

```bash
# First, install Playwright locally (one-time setup)
make install-playwright-local

# Then deploy everything
make full-deploy

# Finally, install Playwright on remote server
make install-playwright
```

The full deployment will:
1. Build Linux binaries
2. Deploy files to `/opt/boat-finder`
3. Install PostgreSQL on remote server
4. Install Liquibase on remote server
5. Setup the database
6. Run migrations

**Note:** Playwright installation is a separate step because it requires copying browser binaries from your local cache to the remote server.

## Step-by-Step Deployment

### 1. Build and Deploy Files

```bash
make deploy
```

This builds static Linux binaries, packs them with the migrations and scripts into
`dist/boat-finder-linux.tar.gz`, copies that to the server and runs
`scripts/install-bundle.sh` there. The installer needs no sudo. It:

1. stops without changing anything if a scrape is running or the bundle is damaged
2. applies database migrations; if they fail, the old binaries stay live
3. keeps the outgoing binaries in `bin/previous/`, then swaps in the new ones

It never touches `config.json`, logs, data or the cron job.

Related commands:

- `make package` - build the bundle without connecting to the server
- `make check-remote` - show the installed version and server readiness
- `make rollback-remote` - return to the previous binaries (migrations are not reversed)
- `make deploy MIGRATE=0` - deploy without running migrations

These commands also work from a checkout on the server itself: the Makefile sees
that it is on the target and runs them directly instead of over SSH.

### 2. Install PostgreSQL (First Time Only)

```bash
make install-remote
```

This installs PostgreSQL and Liquibase on the remote server.

**Note:** You'll be prompted for sudo password on the remote server.

### 3. Setup Database (First Time Only)

```bash
make setup-db
```

This creates the `boat_finder` database and user.

### 4. Run Migrations

```bash
make migrate-remote
```

This applies the database schema using Liquibase.

### 5. Install Playwright (First Time Only)

Playwright is required for browser-based scraping. The installation is a two-step process:

**Step 1:** Install Playwright drivers locally (one-time setup on your dev machine):

```bash
make install-playwright-local
```

This downloads the Playwright browser binaries to your local `~/.cache/ms-playwright` and `~/.cache/ms-playwright-go` directories.

**Step 2:** Deploy Playwright to remote server:

```bash
make install-playwright
```

This copies the Playwright drivers from your local cache to the remote server. This step should be run:
- After first deployment
- When updating Playwright versions
- If Playwright browsers get corrupted on remote server

**Note:** The remote server does not need Node.js or Go installed - the browsers and driver are pre-compiled and copied from your development machine.

## Running the Scraper

### Run Once

```bash
make run-remote
```

Or SSH to the server and run:

```bash
cd /opt/boat-finder
./run.sh -once
```

### Run Continuously (Background)

SSH to the server:

```bash
ssh james@192.168.1.20
cd /opt/boat-finder
./run.sh
```

This will start the scraper in the background, running every 24 hours.

### Run with Custom Interval

```bash
./run.sh -interval 12h  # Run every 12 hours
```

## Monitoring

### Check Status

```bash
make status
```

### View Logs

```bash
make logs
```

Or view live logs:

```bash
ssh james@192.168.1.20 "tail -f /opt/boat-finder/logs/scraper.log"
```

### Stop the Scraper

```bash
make stop
```

## Querying Data

### From Local Machine

```bash
# Query Moody boats in UK under £60k
make query-remote ARGS="-manufacturer Moody -country 'United Kingdom' -max-price 60000"

# Query boats by keel type
make query-remote ARGS="-keel-type scheel -limit 20"

# Full-text search
make query-remote ARGS="-search 'bluewater cruising' -limit 10"
```

### Connect to Database

```bash
make db-shell
```

### Check Database Stats

```bash
make db-count
```

## Directory Structure on Remote Server

```
/opt/boat-finder/
├── bin/
│   ├── boat-finder      # Main scraper binary
│   └── boat-query       # Query tool binary
├── db/
│   ├── changelog.xml    # Liquibase changelog
│   └── migrations/      # Migration files
│       └── 001_create_listings_table.xml
├── logs/
│   └── scraper.log      # Application logs
├── config.json          # Configuration
├── liquibase.properties # Liquibase config
├── run.sh               # Run script
├── stop.sh              # Stop script
├── install-db.sh        # PostgreSQL installation script
├── setup-db.sh          # Database setup script
├── install-liquibase.sh # Liquibase installation script
└── boat-finder.pid      # PID file (when running)
```

## Automation - Cron Job

To run the scraper daily, SSH to the remote server and add a cron job:

```bash
crontab -e
```

Add this line to run daily at 6 AM:

```
0 6 * * * cd /opt/boat-finder && ./run.sh -once >> logs/cron.log 2>&1
```

## Makefile Commands Reference

### Deployment Commands

- `make help` - Show all available commands
- `make build` - Build Linux binaries locally
- `make build-local` - Build binaries for local machine
- `make package` - Build the deployment bundle
- `make deploy` - Package and deploy to remote server
- `make check-remote` - Show installed version and readiness
- `make rollback-remote` - Return to the previous binaries
- `make full-deploy` - Complete deployment (build, deploy, install, setup, migrate)

### Remote Management

- `make install-remote` - Install PostgreSQL and Liquibase on remote
- `make setup-db` - Setup database on remote
- `make migrate-remote` - Run database migrations on remote
- `make run-remote` - Run scraper once on remote
- `make status` - Check scraper status
- `make stop` - Stop the scraper
- `make logs` - View last 100 log lines

### Database Commands

- `make db-shell` - Connect to PostgreSQL on remote
- `make db-count` - Show listing counts
- `make query-remote ARGS="..."` - Run query tool with arguments

### Local Development

- `make clean` - Clean build artifacts
- `make test` - Run tests locally

## Updating the Application

```bash
make deploy        # package, push, migrate, install
make check-remote  # confirm the installed version
```

The daily cron job picks up the new binary on its next run. Use `make run-remote`
to run it straight away.

## Troubleshooting

### Can't connect to remote server

Check SSH connectivity:
```bash
ssh james@192.168.1.20
```

### Database connection issues

1. Check PostgreSQL is running:
```bash
ssh james@192.168.1.20 "sudo systemctl status postgresql"
```

2. Test database connection:
```bash
make db-count
```

### Scraper not starting

1. Check logs:
```bash
make logs
```

2. Try running manually:
```bash
ssh james@192.168.1.20
cd /opt/boat-finder
./run.sh -once
```

### Permission issues

Make sure scripts are executable:
```bash
ssh james@192.168.1.20 "chmod +x /opt/boat-finder/*.sh /opt/boat-finder/bin/*"
```

## Database Backup

Create a backup:

```bash
ssh james@192.168.1.20 "PGPASSWORD=boat_finder_pass pg_dump -U boat_finder -h localhost boat_finder > /opt/boat-finder/backup-\$(date +%Y%m%d).sql"
```

Restore from backup:

```bash
ssh james@192.168.1.20 "PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost boat_finder < /opt/boat-finder/backup-YYYYMMDD.sql"
```

## Configuration Changes

To update configuration:

The server's `config.json` is the source of truth and `make deploy` leaves it alone.
Edit it there, or run `make deploy-config` to overwrite it with your local copy.

## Security Notes

- The database password is `boat_finder_pass` (change in production!)
- Update `liquibase.properties` and scripts if you change credentials
- Consider setting up SSL for PostgreSQL in production
- Use firewall rules to restrict database access

## Support

For issues or questions:
1. Check logs: `make logs`
2. Check status: `make status`
3. Review database: `make db-shell`
4. Check the application README.md and QUERY_EXAMPLES.md
