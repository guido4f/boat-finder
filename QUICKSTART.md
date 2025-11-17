# Boat Finder - Quick Start Guide

## Initial Deployment (One Time)

```bash
# From your local development machine
make full-deploy
```

This will install everything on `james@192.168.1.20:/opt/boat-finder`

## Daily Usage

### Run Scraper Once

```bash
make run-remote
```

### Check Results

```bash
# View database stats
make db-count

# Query boats
make query-remote ARGS="-manufacturer Moody -max-price 60000"

# View logs
make logs
```

## Common Commands

```bash
make help          # Show all commands
make deploy        # Deploy code changes
make status        # Check if scraper is running
make stop          # Stop the scraper
make logs          # View logs
make db-shell      # Open database console
```

## Setup Cron Job (Run Daily at 6 AM)

SSH to the server:

```bash
ssh james@192.168.1.20
crontab -e
```

Add this line:

```
0 6 * * * cd /opt/boat-finder && ./run.sh -once >> logs/cron.log 2>&1
```

## Query Examples

```bash
# Moody boats in UK under £60k
make query-remote ARGS="-manufacturer Moody -country UK -max-price 60000"

# Boats with shallow draft
make query-remote ARGS="-max-draft 1.5"

# Search by keel type
make query-remote ARGS="-keel-type scheel"

# Full-text search
make query-remote ARGS="-search 'bluewater cruising'"
```

## Troubleshooting

**Problem: Scraper not running**
```bash
make status
make logs
```

**Problem: Database connection failed**
```bash
make db-count
```

**Problem: Need to restart**
```bash
make stop
make run-remote
```

## File Locations on Remote Server

- Binaries: `/opt/boat-finder/bin/`
- Logs: `/opt/boat-finder/logs/scraper.log`
- Config: `/opt/boat-finder/config.json`
- Database: PostgreSQL on localhost:5432

## Full Documentation

- [DEPLOYMENT.md](DEPLOYMENT.md) - Complete deployment guide
- [README.md](README.md) - Application documentation
- [QUERY_EXAMPLES.md](QUERY_EXAMPLES.md) - SQL query examples
