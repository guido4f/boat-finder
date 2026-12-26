# Deployment System - Summary

> **Historical.** Written when Boat Finder was deployed to a separate server over SSH.
> Its commands no longer apply; see [DEPLOYMENT.md](DEPLOYMENT.md).

## ✅ Created Files

### Makefile
- **Location:** `Makefile`
- **Purpose:** Main deployment and management interface
- **Key Targets:**
  - `make full-deploy` - Complete deployment (one command!)
  - `make deploy` - Deploy code changes
  - `make run-remote` - Run scraper on remote
  - `make logs` - View remote logs
  - `make status` - Check scraper status
  - `make query-remote ARGS="..."` - Query boats remotely

### Scripts (in scripts/ directory)

1. **run.sh**
   - Runs the boat-finder scraper
   - Modes: `-once` (single run) or continuous (background)
   - Handles PID file and process management
   - Logging to `logs/scraper.log`

2. **install-db.sh**
   - Installs PostgreSQL on Ubuntu/Debian
   - Requires sudo
   - Starts and enables PostgreSQL service

3. **setup-db.sh**
   - Creates `boat_finder` database and user
   - Sets up permissions
   - Requires sudo

4. **install-liquibase.sh**
   - Installs Liquibase 4.29.2
   - Extracts to `~/liquibase`
   - No sudo required

5. **stop.sh**
   - Stops running boat-finder processes
   - Cleans up PID files
   - Handles both PID file and orphaned processes

6. **install-service.sh** (Optional)
   - Creates systemd service and timer
   - Runs scraper daily at 6 AM
   - Requires sudo

### Documentation

1. **DEPLOYMENT.md** - Complete deployment guide
2. **QUICKSTART.md** - Quick reference for common tasks
3. **DEPLOYMENT_SUMMARY.md** - This file

## 🚀 Quick Start

### First Time Deployment

```bash
# One command to deploy everything:
make full-deploy
```

This will:
1. ✅ Build Linux binaries
2. ✅ Deploy to `/opt/boat-finder` on 192.168.1.20
3. ✅ Install PostgreSQL
4. ✅ Install Liquibase
5. ✅ Create database and user
6. ✅ Run migrations

### Run the Scraper

```bash
make run-remote
```

### Check Status

```bash
make status
make logs
make db-count
```

## 📁 Remote Directory Structure

```
/opt/boat-finder/
├── bin/
│   ├── boat-finder          # Scraper binary
│   └── boat-query           # Query tool
├── db/
│   ├── changelog.xml
│   └── migrations/
│       └── 001_create_listings_table.xml
├── logs/
│   └── scraper.log
├── config.json
├── liquibase.properties
├── run.sh
├── stop.sh
├── install-db.sh
├── setup-db.sh
├── install-liquibase.sh
├── install-service.sh
└── boat-finder.pid          # (when running)
```

## 🔧 Common Tasks

### Deploy Code Changes

```bash
make deploy
```

### Update and Restart

```bash
make deploy && make stop && make run-remote
```

### Query Boats

```bash
make query-remote ARGS="-manufacturer Moody -max-price 60000"
```

### Database Shell

```bash
make db-shell
```

### View Logs

```bash
make logs                    # Last 100 lines
ssh james@192.168.1.20 "tail -f /opt/boat-finder/logs/scraper.log"  # Live
```

## 🤖 Automation Options

### Option 1: Cron Job

```bash
ssh james@192.168.1.20
crontab -e
# Add:
0 6 * * * cd /opt/boat-finder && ./run.sh -once >> logs/cron.log 2>&1
```

### Option 2: Systemd Service (Recommended)

```bash
ssh james@192.168.1.20
cd /opt/boat-finder
sudo ./install-service.sh
```

Then manage with:
```bash
systemctl status boat-finder.timer
systemctl start boat-finder.service    # Run now
journalctl -u boat-finder.service -f   # View logs
```

## 📊 Monitoring

### Check Database

```bash
make db-count                # Show counts
make db-shell                # SQL console
```

### Query Recent Listings

```bash
make query-remote ARGS="-manufacturer Moody -limit 10"
```

### System Status

```bash
make status                  # Process status
ssh james@192.168.1.20 "systemctl status postgresql"  # Database status
```

## 🔄 Update Workflow

When you make code changes:

```bash
# Quick update (code only)
make deploy

# Full update (with database changes)
make deploy
make migrate-remote
make stop
make run-remote
```

## 🆘 Troubleshooting

### Can't Connect to Remote

```bash
ssh james@192.168.1.20   # Test SSH
```

### Scraper Not Starting

```bash
make logs                # Check logs
make status              # Check process
ssh james@192.168.1.20 "cd /opt/boat-finder && ./run.sh -once"  # Run manually
```

### Database Issues

```bash
make db-count            # Test connection
ssh james@192.168.1.20 "sudo systemctl status postgresql"  # Check service
```

### Permission Issues

```bash
ssh james@192.168.1.20 "chmod +x /opt/boat-finder/*.sh /opt/boat-finder/bin/*"
```

## 📝 Configuration

### Database Connection

Edit `liquibase.properties`:
```properties
url=jdbc:postgresql://localhost:5432/boat_finder
username=boat_finder
password=boat_finder_pass
```

### Scraper Settings

Edit `config.json`:
```json
{
  "database": {
    "conn_string": "host=localhost port=5432 user=boat_finder password=boat_finder_pass dbname=boat_finder sslmode=disable"
  },
  "scraper": {
    "enabled_sites": ["apolloduck"],
    "rate_limit": 20
  }
}
```

## 🎯 Next Steps

1. **Deploy:** `make full-deploy`
2. **Test:** `make run-remote`
3. **Query:** `make query-remote ARGS="-manufacturer Moody"`
4. **Automate:** Set up cron or systemd timer
5. **Monitor:** Check logs daily

## 📚 Documentation

- **QUICKSTART.md** - Quick reference
- **DEPLOYMENT.md** - Detailed deployment guide
- **README.md** - Application documentation
- **QUERY_EXAMPLES.md** - SQL query examples

## 🔐 Security Notes

- Default password: `boat_finder_pass` (change in production!)
- Update credentials in `liquibase.properties`, `config.json`, and scripts
- Consider firewall rules for PostgreSQL port
- Use SSH keys for remote access
