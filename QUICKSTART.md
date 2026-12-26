# Boat Finder - Quick Start Guide

## Initial Deployment (One Time)

```bash
make full-deploy
```

This will install everything in `/opt/boat-finder` on this machine

## Daily Usage

### Run Scraper Once

```bash
make run
```

### Check Results

```bash
# View database stats
make db-count

# Query boats
make query ARGS="-manufacturer Moody -max-price 60000"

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

## Setup Cron Job (Run Daily at 11 AM)

```bash
crontab -e
```

Add this line:

```
0 11 * * * cd /opt/boat-finder && ./bin/boat-finder -once -config config.json >> logs/cron.log 2>&1
```

## Query Examples

```bash
# Moody boats in UK under £60k
make query ARGS="-manufacturer Moody -country UK -max-price 60000"

# Boats with shallow draft
make query ARGS="-max-draft 1.5"

# Search by keel type
make query ARGS="-keel-type scheel"

# Full-text search
make query ARGS="-search 'bluewater cruising'"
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
make run
```

## File Locations

- Binaries: `/opt/boat-finder/bin/`
- Logs: `/opt/boat-finder/logs/scraper.log`
- Config: `/opt/boat-finder/config.json`
- Database: PostgreSQL on localhost:5432

## Full Documentation

- [DEPLOYMENT.md](DEPLOYMENT.md) - Complete deployment guide
- [README.md](README.md) - Application documentation
- [QUERY_EXAMPLES.md](QUERY_EXAMPLES.md) - SQL query examples
