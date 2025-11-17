package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/database"
	"boat-finder/internal/geocoding"
	"boat-finder/internal/models"
	"boat-finder/internal/notification"
	"boat-finder/internal/scraper"
)

const version = "1.0.0"

func main() {
	// Parse command line flags
	configPath := flag.String("config", "", "Path to configuration file")
	showVersion := flag.Bool("version", false, "Show version information")
	runOnce := flag.Bool("once", false, "Run once and exit (default: continuous mode)")
	interval := flag.Duration("interval", 1*time.Hour, "Scraping interval in continuous mode")
	flag.Parse()

	if *showVersion {
		fmt.Printf("Boat Finder v%s\n", version)
		os.Exit(0)
	}

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Initialize database
	// Use PostgreSQL connection string if available, otherwise fall back to SQLite path
	dbConnStr := cfg.Database.ConnString
	if dbConnStr == "" {
		dbConnStr = cfg.Database.Path
	}
	db, err := database.New(dbConnStr)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Initialize notifier
	notifier, err := notification.New(&cfg.Notification)
	if err != nil {
		log.Fatalf("Failed to initialize notifier: %v", err)
	}

	// Initialize scraper manager
	scraperMgr := scraper.NewManager(cfg)

	// Set up signal handling for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		notifier.NotifyInfo("Received shutdown signal, stopping...")
		cancel()
	}()

	// Track time of last run for detecting new listings
	lastRunTime := time.Now().Add(-24 * time.Hour) // Look back 24 hours on first run

	if *runOnce {
		// Run once and exit
		notifier.NotifyInfo("Starting single scraping run...")
		if err := runScrape(ctx, scraperMgr, db, notifier, lastRunTime, cfg); err != nil {
			log.Fatalf("Scraping failed: %v", err)
		}
		notifier.NotifySuccess("Scraping completed successfully")
	} else {
		// Continuous mode
		notifier.NotifyInfo(fmt.Sprintf("Starting continuous scraping mode (interval: %v)", *interval))

		ticker := time.NewTicker(*interval)
		defer ticker.Stop()

		// Run immediately on startup
		if err := runScrape(ctx, scraperMgr, db, notifier, lastRunTime, cfg); err != nil {
			notifier.NotifyError("Scraping", err)
		} else {
			lastRunTime = time.Now()
		}

		// Then run on interval
		for {
			select {
			case <-ctx.Done():
				notifier.NotifyInfo("Shutting down...")
				return
			case <-ticker.C:
				notifier.NotifyInfo(fmt.Sprintf("Starting scheduled scrape at %s", time.Now().Format(time.RFC1123)))
				if err := runScrape(ctx, scraperMgr, db, notifier, lastRunTime, cfg); err != nil {
					notifier.NotifyError("Scraping", err)
				} else {
					lastRunTime = time.Now()
				}
			}
		}
	}
}

// runScrape performs a single scraping run
func runScrape(ctx context.Context, scraperMgr *scraper.Manager, db *database.DB, notifier *notification.Notifier, lastRunTime time.Time, cfg *config.Config) error {
	startTime := time.Now()

	notifier.Log("=====================================")
	notifier.Log(fmt.Sprintf("🔍 Starting scrape at %s", startTime.Format(time.RFC1123)))
	notifier.Log("=====================================")

	// Scrape all sites
	listings, err := scraperMgr.ScrapeAll(ctx)
	if err != nil {
		return fmt.Errorf("failed to scrape: %w", err)
	}

	notifier.NotifyInfo(fmt.Sprintf("Found %d total listings across all sites", len(listings)))

	// Initialize geocoder
	geocoder := geocoding.NewGeocoder("BoatFinder/1.0 (boats@fawke.co.uk)")

	// Create search criteria for filtering email notifications
	searchCriteria := &models.SearchCriteria{
		Models:    cfg.Search.Models,
		KeelTypes: cfg.Search.KeelTypes,
		MaxDraft:  cfg.Search.MaxDraft,
		MinYear:   cfg.Search.MinYear,
		MaxYear:   cfg.Search.MaxYear,
	}

	// Save ALL listings to database and track new ones that match criteria for email
	var newListings []*models.Listing
	seenURLs := make(map[string]bool) // Track URLs to avoid duplicates in email
	startOfToday := time.Now().Truncate(24 * time.Hour)

	for _, listing := range listings {
		// Geocode location if available and not already geocoded
		if listing.Location != "" && listing.Latitude == nil {
			lat, lon, distKm, err := geocoder.GeocodeAndCalculateDistance(listing.Location)
			if err != nil {
				log.Printf("Warning: Failed to geocode '%s': %v", listing.Location, err)
			} else {
				listing.Latitude = &lat
				listing.Longitude = &lon
				listing.DistanceKm = &distKm
			}
		}

		// Save ALL listings to database (no filtering)
		if err := db.SaveListing(listing); err != nil {
			notifier.NotifyError(fmt.Sprintf("Saving listing %s", listing.URL), err)
			continue
		}

		// Only include in email if:
		// 1. First seen today (truly new)
		// 2. Not a duplicate URL (deduplicate across sources)
		// 3. Matches search criteria
		if listing.FirstSeen.After(startOfToday) && !seenURLs[listing.URL] && listing.Matches(searchCriteria) {
			newListings = append(newListings, listing)
			seenURLs[listing.URL] = true
		}
	}

	// Get statistics
	stats, err := db.GetStats()
	if err != nil {
		notifier.NotifyError("Getting stats", err)
	}

	// Notify about new listings
	if len(newListings) > 0 {
		notifier.NotifyNewListings(newListings)
	}

	// Display statistics
	duration := time.Since(startTime)
	statsMap := map[string]interface{}{
		"Total Listings Found":    len(listings),
		"New Listings":            len(newListings),
		"Total Active in DB":      stats["total_active"],
		"Duration":                duration.Round(time.Second),
		"Completed At":            time.Now().Format(time.RFC1123),
	}

	// Add per-source stats
	for source, count := range stats {
		if source != "total_active" {
			statsMap[fmt.Sprintf("Active from %s", source)] = count
		}
	}

	notifier.NotifyStats(statsMap)

	return nil
}
