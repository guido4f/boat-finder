# Boat Finder - Deployment Complete ✓

> **Historical.** Written when Boat Finder was deployed to a separate server over SSH.
> Its commands no longer apply; see [DEPLOYMENT.md](DEPLOYMENT.md).

The boat-finder application has been successfully deployed to `james@192.168.1.20:/opt/boat-finder`.

## Deployment Summary

### What Was Deployed

1. **Application Binaries**
   - `boat-finder` - Main scraper application
   - `boat-query` - Database query tool
   - Location: `/opt/boat-finder/bin/`

2. **Database**
   - PostgreSQL 14+ installed and configured
   - Database: `boat_finder`
   - User: `boat_finder`
   - Password: `boat_finder_pass`
   - Migrations: Applied via Liquibase

3. **Playwright Browser Automation**
   - Chromium browser installed
   - Driver version: 1.52.0
   - Location: `~/.cache/ms-playwright-go/` and `~/.cache/ms-playwright/`

4. **Scripts**
   - `run.sh` - Start/stop scraper
   - `stop.sh` - Stop scraper
   - Database setup and installation scripts

## Verification

The deployment was verified with a successful test run:
- ✓ Playwright browser launched successfully
- ✓ Scraped 14 active listings from ApolloDuck
- ✓ All listings saved to database
- ✓ Database connection working
- ✓ No errors reported

## Usage

### Run Scraper Once

From local machine:
```bash
make run-remote
```

Or SSH to server:
```bash
ssh james@192.168.1.20
cd /opt/boat-finder
./run.sh -once
```

### Run Scraper Continuously

SSH to server and run in background:
```bash
ssh james@192.168.1.20
cd /opt/boat-finder
./run.sh  # Runs every 24 hours by default
```

To run every 12 hours:
```bash
./run.sh -interval 12h
```

### View Logs

From local machine:
```bash
make logs
```

Or SSH to server:
```bash
ssh james@192.168.1.20
tail -f /opt/boat-finder/logs/scraper.log
```

### Check Status

```bash
make status
```

### Stop Scraper

```bash
make stop
```

Or:
```bash
ssh james@192.168.1.20
cd /opt/boat-finder
./stop.sh
```

### Query Database

From local machine:
```bash
# View count of listings
make db-count

# Connect to database
make db-shell
```

## Makefile Commands Reference

| Command | Description |
|---------|-------------|
| `make build` | Build binaries for Linux |
| `make deploy` | Deploy files to remote server |
| `make full-deploy` | Complete deployment (build + deploy + install + setup + migrate) |
| `make install-remote` | Install PostgreSQL and Liquibase on remote |
| `make setup-db` | Create database and user |
| `make migrate-remote` | Run database migrations |
| `make install-playwright-local` | Install Playwright locally (one-time) |
| `make install-playwright` | Deploy Playwright to remote server |
| `make run-remote` | Run scraper once |
| `make logs` | View remote logs |
| `make status` | Check if scraper is running |
| `make stop` | Stop the scraper |
| `make db-count` | Show listing counts |
| `make db-shell` | Connect to PostgreSQL |
| `make help` | Show all available commands |

## Configuration Files

### config.json
Located at `/opt/boat-finder/config.json`

Controls:
- Search criteria (models, keel types, price range, etc.)
- Scraper settings (rate limits, timeouts)
- Database connection details

### liquibase.properties
Located at `/opt/boat-finder/liquibase.properties`

Database migration configuration.

## Maintenance

### Update Application

To deploy code changes:
```bash
make deploy
```

### Update Playwright

If Playwright needs to be updated:
```bash
# On dev machine
make install-playwright-local

# Deploy to server
make install-playwright
```

### Database Migrations

To add new migrations:
1. Create new migration file in `db/migrations/`
2. Update `db/changelog.xml`
3. Run `make deploy migrate-remote`

## Troubleshooting

### Scraper Not Finding Browsers

If you get "please install the driver" error:
```bash
make install-playwright
```

### Database Connection Issues

Check if PostgreSQL is running:
```bash
ssh james@192.168.1.20 "sudo systemctl status postgresql"
```

Verify database exists:
```bash
make db-shell
```

### View Detailed Logs

```bash
ssh james@192.168.1.20
tail -100 /opt/boat-finder/logs/scraper.log
```

## Next Steps

1. **Setup Cron Job** - To run scraper automatically:
   ```bash
   ssh james@192.168.1.20
   crontab -e
   # Add: 0 */24 * * * cd /opt/boat-finder && ./run.sh -once
   ```

2. **Setup Systemd Service** - For automatic startup:
   ```bash
   ssh james@192.168.1.20
   cd /opt/boat-finder
   sudo ./install-service.sh
   ```

3. **Monitoring** - Consider adding:
   - Email notifications for new listings
   - Slack/Discord webhooks
   - Dashboard for viewing listings

## Support

For issues or questions:
- Check logs: `make logs`
- View documentation: `DEPLOYMENT.md`, `README.md`
- Check database: `make db-shell`
