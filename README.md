# Boat Finder

A comprehensive boat listing scraper and notification system that monitors multiple sailing boat marketplaces and sends email alerts for boats matching your criteria.

## Features

- **Multi-Source Scraping**: Monitors 7+ boat listing websites
  - YachtWorld
  - Apollo Duck
  - Boats.com
  - Network Yacht Brokers
  - Moody Owners Forum
  - Westerly Owners
  - Southerly Brokerage
  - Hallberg-Rassy Owners Association classifieds
  - Beneteau UK Owners Association sale forum
  - myHanse owner forum
  - Jeanneau owner forum
  - Broker indexes including Vivid Blue Marine, Clarke & Carter, Parker Adams, Clipper Marine, Plymouth Yacht Sales, Peter Keats Boats, Boatshed, Itchenor Brokerage, Ancasta, Harbour Yachts, Yachtsnet, Boatpoint, Rightboat, RBS Marine, David Morris Boats, Seakers, The Yacht Market, Berthon, Burton Waters, Inspiration Marine, and Waterside Boat Sales

- **Smart Filtering**: Search by model, keel type, draft, year, and more
- **Email Notifications**: HTML email alerts with new listings sorted by distance
- **GPS Geocoding**: Automatic location geocoding with distance calculation using free Nominatim API
- **Deduplication**: Eliminates duplicate listings across sources
- **Database Storage**: Stores all boats for historical analysis
- **Rate Limiting**: Respects robots.txt and implements polite scraping
- **Scheduled Execution**: Cron-ready for automated daily checks

## Screenshots

Email notifications include:
- Boat title, year, and price
- Distance from your location (e.g., "14 km from Swanage")
- "View Listing" and "View on Map" buttons
- Location markers and GPS coordinates

## Installation

### Prerequisites

- Go 1.21 or higher
- PostgreSQL 12+ (or SQLite for local development)
- Liquibase (for database migrations)

### Setup

1. Clone the repository:
```bash
git clone https://github.com/guido4f/boat-finder.git
cd boat-finder
```

2. Install dependencies:
```bash
go mod download
```

3. Set up the database:
```bash
# PostgreSQL
createdb boat_finder
createuser boat_finder -P

# Run migrations
liquibase --changeLogFile=db/changelog.xml update
```

4. Configure the application:
```bash
cp config.example.json config.json
# Edit config.json with your settings
```

5. Build the application:
```bash
make build
```

## Configuration

Edit `config.json` to customize:

- **Database**: PostgreSQL connection or SQLite path
- **Search Criteria**: Optional model list, minimum boat length (default 35 ft), maximum price (default £130,000), keel types, draft limits, year range
- **Email**: SMTP settings and recipient
- **Scraping**: Rate limits, enabled sites, user agent

See `config.example.json` for full configuration options.

## Usage

### Run Once

```bash
./build/boat-finder -once -config config.json
```

### Seed Without Emailing

When a source starts returning its whole catalogue instead of only its newest
adverts, the next run would email every matching boat it has never notified.
Run a seed first: it scrapes and saves as normal, but records the matches as
notified instead of emailing them.

```bash
./build/boat-finder -seed -config config.json
```

### Continuous Mode

```bash
./build/boat-finder -config config.json -interval 1h
```

### Search Website

`make install-web` serves a search page for the listings on port 8090. See
[DEPLOYMENT.md](DEPLOYMENT.md#search-website).

### Query Database

```bash
./build/boat-query -config config.json
```

### Cron Setup

Add to crontab for daily execution at 11am:

```bash
0 11 * * * cd /opt/boat-finder && ./bin/boat-finder -once -config config.json >> logs/cron.log 2>&1
```

## Architecture

```
boat-finder/
├── cmd/
│   ├── scraper/       # Main scraper application
│   ├── query/         # Database query tool
│   └── web/           # Search website
├── internal/
│   ├── config/        # Configuration loading
│   ├── database/      # PostgreSQL interface
│   ├── geocoding/     # Nominatim geocoding & distance calculation
│   ├── models/        # Data models
│   ├── notification/  # Email notification system
│   └── scraper/       # Site-specific scrapers
├── db/
│   ├── changelog.xml  # Liquibase changelog
│   └── migrations/    # Database migrations
└── pkg/
    └── robotstxt/     # robots.txt parser
```

## How It Works

1. **Scraping**: Each enabled scraper fetches listings from its source
2. **Geocoding**: Locations are geocoded using free Nominatim API (1 req/sec)
3. **Storage**: ALL boats are stored in the database (no filtering)
4. **Filtering**: Only boats matching criteria are included in emails
5. **Notification**: Email sent with new boats sorted by distance

## Distance Calculation

The system calculates distance from a configurable location (default: Swanage, Dorset) using:
- **Geocoding**: Nominatim (OpenStreetMap) - completely free
- **Distance**: Haversine formula for great-circle distance
- **Display**: Shows distance in km in email notifications

## Email Features

- **Sorted by Distance**: Closest boats appear first
- **Deduplication**: Same boat on multiple sites only appears once
- **New Boats Only**: Only boats first seen today
- **Map Links**: Direct links to Google Maps with coordinates
- **Rich HTML**: Professional formatting with boat details

## Development

### Build

```bash
make build
```

### Deploy

```bash
make deploy   # Build and install into /opt/boat-finder on this machine
make check    # Show the installed version
make run      # Scrape once with the live install
```

See [DEPLOYMENT.md](DEPLOYMENT.md) for details.

### Database Migrations

```bash
# Create new migration
liquibase --changeLogFile=db/changelog.xml generateChangeLog

# Update database
liquibase --changeLogFile=db/changelog.xml update
```

## Contributing

Contributions welcome! Please:
1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Submit a pull request

## License

MIT License - see LICENSE file for details

## Acknowledgments

- Built with Go
- Uses [goquery](https://github.com/PuerkitoBio/goquery) for HTML parsing
- Geocoding via [Nominatim](https://nominatim.openstreetmap.org/)
- Database migrations with [Liquibase](https://www.liquibase.org/)

## Support

For issues or questions, please open a GitHub issue.
