# Quick Start Guide

## Installation

```bash
cd boat-finder
./setup.sh
```

This will:
- Create necessary directories (data/, logs/)
- Copy example config files
- Install Go dependencies
- Build the application

## First Run

### Test with a single run:

```bash
./boat-finder -once
```

This will scrape all configured sites once and display any Moody boats with scheel keels found.

### Run continuously:

```bash
./boat-finder
```

This will run every hour (by default) and notify you of new listings.

## Configuration

### Quick config via environment variables:

```bash
# Copy example
cp .env.example .env

# Edit .env file
nano .env

# Run with env vars
source .env
./boat-finder -once
```

### Or use JSON config:

```bash
# Copy example
cp config.example.json config.json

# Edit config
nano config.json

# Run with config file
./boat-finder -config config.json -once
```

## Common Use Cases

### Run every 30 minutes:

```bash
./boat-finder -interval 30m
```

### Run with custom search criteria:

Edit `.env` or `config.json` to change:
- `SEARCH_MODELS` - Which boat models to find
- `SEARCH_KEEL_TYPES` - Keel types to match
- `MAX_DRAFT` - Maximum draft in meters
- `MIN_YEAR` / `MAX_YEAR` - Year range

### Schedule with cron (run every hour):

```bash
crontab -e
```

Add:
```
0 * * * * /path/to/boat-finder/boat-finder -once >> /var/log/boat-finder.log 2>&1
```

### Run as systemd service:

See README.md for detailed systemd setup.

## Viewing Results

### Check logs:

```bash
tail -f logs/scraper.log
```

### Query database directly:

```bash
sqlite3 data/listings.db "SELECT title, price, location, url FROM listings WHERE is_active = 1 ORDER BY first_seen DESC LIMIT 10"
```

## Troubleshooting

### No results?

1. Check logs: `cat logs/scraper.log`
2. Verify internet connection
3. Try with verbose mode: `VERBOSE=true ./moody-boat-scraper -once`
4. Check search criteria isn't too restrictive

### Build errors?

```bash
# Clean and rebuild
make clean
make deps
make build
```

### Permission errors?

```bash
# Fix permissions
chmod +x moody-boat-scraper
chmod +x setup.sh
chmod -R u+w data/ logs/
```

## What It Does

1. **Scrapes** YachtWorld, Apollo Duck, boats.com for Moody 376/38 boats
2. **Filters** for scheel keels or shallow draft (< 1.5m)
3. **Tracks** in SQLite database to detect new listings
4. **Notifies** via logs when new boats are found
5. **Respects** robots.txt and rate limits

## Key Features

- ✅ Concurrent scraping (multiple sites in parallel)
- ✅ Rate limiting (default: 20 req/min per site)
- ✅ Respects robots.txt
- ✅ Automatic retries on failures
- ✅ Detailed logging
- ✅ Change detection (new vs. seen listings)
- ✅ Configurable via files or environment variables

## Next Steps

- See [README.md](README.md) for comprehensive documentation
- Customize search criteria in config
- Set up as cron job or systemd service for automation
- Check logs regularly for new boats!

## Support

For issues:
1. Check logs in `logs/scraper.log`
2. Review configuration
3. See README.md troubleshooting section
