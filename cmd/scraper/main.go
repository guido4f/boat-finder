package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/database"
	"boat-finder/internal/dedupe"
	"boat-finder/internal/geocoding"
	"boat-finder/internal/models"
	"boat-finder/internal/notification"
	"boat-finder/internal/scraper"
)

// version is stamped with the git commit by the Makefile.
var version = "dev"

func main() {
	os.Exit(run())
}

// run holds the real entry point so that deferred cleanup — in particular
// closing the browser scrapers — still happens on every exit path.
func run() int {
	// Parse command line flags
	configPath := flag.String("config", "", "Path to configuration file")
	showVersion := flag.Bool("version", false, "Show version information")
	runOnce := flag.Bool("once", false, "Run once and exit (default: continuous mode)")
	interval := flag.Duration("interval", 1*time.Hour, "Scraping interval in continuous mode")
	digest := flag.Bool("digest", false, "Email a digest of every boat currently available that matches the search criteria, then exit")
	since := flag.Duration("since", 0, "With -digest, only include boats first seen within this window (e.g. 72h)")
	seed := flag.Bool("seed", false, "Run once, saving every boat and marking the matches as already notified without emailing them. For the first run after a source starts returning its whole back catalogue.")
	drafts := flag.Int("drafts", 0, "Look up missing drafts on the boats' own pages, up to this many per site, then exit. Neither scrapes nor emails.")
	try := flag.String("try", "", "Scrape this one site and write what it finds to stdout as JSON, then exit. Saves nothing and sends no email.")
	flag.Parse()

	if *showVersion {
		fmt.Printf("Boat Finder v%s\n", version)
		return 0
	}

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Printf("Failed to load configuration: %v", err)
		return 1
	}

	if *try != "" {
		return runTry(cfg, *try)
	}

	// Initialize database
	// Use PostgreSQL connection string if available, otherwise fall back to SQLite path
	dbConnStr := cfg.Database.ConnString
	if dbConnStr == "" {
		dbConnStr = cfg.Database.Path
	}
	db, err := database.New(dbConnStr)
	if err != nil {
		log.Printf("Failed to initialize database: %v", err)
		return 1
	}
	defer db.Close()

	// Initialize notifier
	notifier, err := notification.New(&cfg.Notification)
	if err != nil {
		log.Printf("Failed to initialize notifier: %v", err)
		return 1
	}

	// Initialize scraper manager
	scraperMgr := scraper.NewManager(cfg)
	defer scraperMgr.Close()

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

	// A digest reads what is already in the database; it never scrapes, so it is
	// cheap and safe to re-run.
	if *digest {
		return runDigest(db, notifier, cfg, *since)
	}

	if *drafts > 0 {
		lookupDrafts(ctx, db, notifier, cfg, *drafts)
		return 0
	}

	// Track time of last run for detecting new listings
	lastRunTime := time.Now().Add(-24 * time.Hour) // Look back 24 hours on first run

	if *runOnce || *seed {
		// Run once and exit
		notifier.NotifyInfo("Starting single scraping run...")
		if err := runScrape(ctx, scraperMgr, db, notifier, lastRunTime, cfg, *seed); err != nil {
			notifier.NotifyError("Scraping", err)
			return 1
		}
		notifier.NotifySuccess("Scraping completed successfully")
		return 0
	}

	// Continuous mode
	notifier.NotifyInfo(fmt.Sprintf("Starting continuous scraping mode (interval: %v)", *interval))

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	// Run immediately on startup
	if err := runScrape(ctx, scraperMgr, db, notifier, lastRunTime, cfg, false); err != nil {
		notifier.NotifyError("Scraping", err)
	} else {
		lastRunTime = time.Now()
	}

	// Then run on interval
	for {
		select {
		case <-ctx.Done():
			notifier.NotifyInfo("Shutting down...")
			return 0
		case <-ticker.C:
			notifier.NotifyInfo(fmt.Sprintf("Starting scheduled scrape at %s", time.Now().Format(time.RFC1123)))
			if err := runScrape(ctx, scraperMgr, db, notifier, lastRunTime, cfg, false); err != nil {
				notifier.NotifyError("Scraping", err)
			} else {
				lastRunTime = time.Now()
			}
		}
	}
}

// runTry scrapes a single site, enabled or not, without touching the database.
func runTry(cfg *config.Config, site string) int {
	cfg.Scraper.EnabledSites = []string{site}
	mgr := scraper.NewManager(cfg)
	defer mgr.Close()
	listings, err := mgr.ScrapeAll(context.Background())
	if err != nil {
		log.Printf("Scraping %s: %v", site, err)
		return 1
	}
	if mgr.IncompleteSources()[site] {
		log.Printf("%s: the scrape did not reach the end", site)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(listings); err != nil {
		log.Printf("Writing listings: %v", err)
		return 1
	}
	return 0
}

// searchCriteriaFrom builds the search criteria used to decide which boats are
// worth emailing about.
func searchCriteriaFrom(cfg *config.Config) *models.SearchCriteria {
	return &models.SearchCriteria{
		Models:      cfg.Search.Models,
		BoatType:    cfg.Search.BoatType,
		MinLengthFt: cfg.Search.MinLengthFt,
		MaxPrice:    cfg.Search.MaxPrice,
		KeelTypes:   cfg.Search.KeelTypes,
		MaxDraft:    cfg.Search.MaxDraft,
		MinYear:     cfg.Search.MinYear,
		MaxYear:     cfg.Search.MaxYear,
	}
}

// runDigest emails every listing still active in the database that matches the
// search criteria, regardless of when it was first seen. With a non-zero window
// it covers only boats first seen in that period, which is how a missed run is
// caught up without rewriting first_seen.
func runDigest(db *database.DB, notifier *notification.Notifier, cfg *config.Config, window time.Duration) int {
	if window > 0 {
		notifier.NotifyInfo(fmt.Sprintf("Building digest of boats first seen in the last %v...", window))
	} else {
		notifier.NotifyInfo("Building digest of all currently available boats...")
	}

	listings, err := db.GetAllActiveListings()
	if err != nil {
		notifier.NotifyError("Loading active listings", err)
		return 1
	}

	criteria := searchCriteriaFrom(cfg)

	var cutoff time.Time
	if window > 0 {
		cutoff = time.Now().Add(-window)
	}

	var matching []*models.Listing
	seenURLs := make(map[string]bool) // Deduplicate across sources
	for _, listing := range listings {
		if seenURLs[listing.URL] {
			continue
		}
		if !cutoff.IsZero() && listing.FirstSeen.Before(cutoff) {
			continue
		}
		if !listing.Matches(criteria) {
			continue
		}
		seenURLs[listing.URL] = true
		matching = append(matching, listing)
	}

	matching, _, _ = onePerBoat(matching, matching)

	notifier.NotifyInfo(fmt.Sprintf("%d of %d active listings match the search criteria", len(matching), len(listings)))
	notifier.NotifyDigest(matching, window)

	return 0
}

// onePerBoat reduces the listings about to be emailed to one for each boat.
// Known is every active listing. Alerted are those left out because the same
// boat has already been emailed from another site, and twins those left out in
// favour of another listing in fresh.
func onePerBoat(fresh, known []*models.Listing) (keep, alerted, twins []*models.Listing) {
	groupOf := make(map[int64]int)
	alreadySent := make(map[int]bool)
	for n, group := range dedupe.Groups(known) {
		for _, l := range group {
			groupOf[l.ID] = n
			if l.NotifiedAt != nil {
				alreadySent[n] = true
			}
		}
	}
	taken := make(map[int]bool)
	for _, l := range fresh {
		n, ok := groupOf[l.ID]
		switch {
		case ok && l.NotifiedAt == nil && alreadySent[n]:
			alerted = append(alerted, l)
		case ok && taken[n]:
			twins = append(twins, l)
		default:
			keep = append(keep, l)
			taken[n] = taken[n] || ok
		}
	}
	return keep, alerted, twins
}

func listingIDs(listings []*models.Listing) []int64 {
	ids := make([]int64, 0, len(listings))
	for _, l := range listings {
		ids = append(ids, l.ID)
	}
	return ids
}

const (
	// draftsPerRun bounds how many boats' pages a run opens per site to find
	// their draft. At 20 requests a minute this adds up to 15 minutes, after
	// the email has gone, until the backlog is cleared.
	draftsPerRun = 300
	// draftsBeforeEmail bounds the same for the boats about to be emailed.
	draftsBeforeEmail = 50
)

// lookupDrafts reads boats' own pages for drafts the index pages left out,
// taking those that match the search criteria first.
func lookupDrafts(ctx context.Context, db *database.DB, notifier *notification.Notifier, cfg *config.Config, perSite int) {
	missing, err := db.ListingsMissingDraft(scraper.DraftSources, time.Now().Add(-72*time.Hour))
	if err != nil {
		notifier.NotifyError("Finding listings with no draft", err)
		return
	}
	criteria := searchCriteriaFrom(cfg)
	matches := make(map[int64]bool, len(missing))
	for _, l := range missing {
		matches[l.ID] = l.Matches(criteria)
	}
	sort.SliceStable(missing, func(i, j int) bool {
		return matches[missing[i].ID] && !matches[missing[j].ID]
	})
	taken := make(map[string]int)
	var batch []*models.Listing
	for _, l := range missing {
		if taken[l.Source] < perSite {
			taken[l.Source]++
			batch = append(batch, l)
		}
	}
	notifier.NotifyInfo(fmt.Sprintf("Looking up drafts for %d of %d boats without one", len(batch), len(missing)))
	readDrafts(ctx, db, notifier, cfg, batch)
}

func readDrafts(ctx context.Context, db *database.DB, notifier *notification.Notifier, cfg *config.Config, listings []*models.Listing) {
	scraper.LookupDrafts(ctx, &cfg.Scraper, listings, func(l *models.Listing) {
		if err := db.RecordDraftCheck(l.ID, l.DraftFt, l.DraftM); err != nil {
			notifier.NotifyError(fmt.Sprintf("Saving draft for %s", l.URL), err)
		}
	})
}

// minSeenFraction is the share of a source's active listings a run must still
// see before any of that source's listings are retired. A blocked or rate
// limited scrape returns a handful of boats from a site advertising hundreds,
// and retiring the remainder would empty the digest until the site is crawled
// in full again.
const minSeenFraction = 0.5

// shouldRetire decides whether a run saw enough of a source to trust what it
// did not see.
func shouldRetire(seen, active int) bool {
	if seen == 0 {
		// MarkInactive treats an empty set as "retire everything from this
		// source", which is never what a run with no results means.
		return false
	}
	if active <= 0 {
		return true
	}
	return float64(seen) >= minSeenFraction*float64(active)
}

// retireMissingListings marks listings inactive once their source has stopped
// advertising them. Sources that failed outright are absent from seenBySource
// and so are left alone entirely.
func retireMissingListings(db *database.DB, notifier *notification.Notifier, seenBySource map[string][]string) {
	stats, err := db.GetStats()
	if err != nil {
		notifier.NotifyError("Getting stats before retiring listings", err)
		return
	}

	sources := make([]string, 0, len(seenBySource))
	for source := range seenBySource {
		sources = append(sources, source)
	}
	sort.Strings(sources)

	for _, source := range sources {
		seenIDs := seenBySource[source]
		active := stats[source]

		if !shouldRetire(len(seenIDs), active) {
			notifier.NotifyInfo(fmt.Sprintf(
				"Not retiring %s listings: saw %d of %d active, which looks like a partial scrape",
				source, len(seenIDs), active))
			continue
		}

		retired, err := db.MarkInactive(source, seenIDs)
		if err != nil {
			notifier.NotifyError(fmt.Sprintf("Retiring listings for %s", source), err)
			continue
		}
		if retired > 0 {
			notifier.NotifyInfo(fmt.Sprintf("Retired %d %s listing(s) no longer advertised", retired, source))
		}
	}
}

// runScrape performs a single scraping run
//
// With seed set, the boats that would have been emailed are recorded as
// notified instead, so that a source newly crawled in full does not send its
// entire back catalogue in one email.
func runScrape(ctx context.Context, scraperMgr *scraper.Manager, db *database.DB, notifier *notification.Notifier, lastRunTime time.Time, cfg *config.Config, seed bool) error {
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
	searchCriteria := searchCriteriaFrom(cfg)

	// Save ALL listings to database and track the ones still to be emailed
	var newListings []*models.Listing
	seenURLs := make(map[string]bool)         // Track URLs to avoid duplicates in email
	seenBySource := make(map[string][]string) // What each source still advertises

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
		seenBySource[listing.Source] = append(seenBySource[listing.Source], listing.ListingID)

		// Email a boat the first run it matches, not just the day it was first
		// seen: a price that drops into budget, details that fill in later, or
		// an earlier email that failed to send must all still reach the inbox.
		if listing.NotifiedAt == nil && !seenURLs[listing.URL] && listing.Matches(searchCriteria) {
			newListings = append(newListings, listing)
			seenURLs[listing.URL] = true
		}
	}

	// Retire anything the sources have stopped advertising, so that an active
	// listing means a boat that is still for sale. A source whose crawl stopped
	// short is left alone: the boats past where it stopped were not looked at,
	// let alone found missing.
	for source := range scraperMgr.IncompleteSources() {
		if _, ok := seenBySource[source]; ok {
			notifier.NotifyInfo(fmt.Sprintf("Not retiring %s listings: its crawl did not reach the end", source))
			delete(seenBySource, source)
		}
	}
	retireMissingListings(db, notifier, seenBySource)

	// Get statistics
	stats, err := db.GetStats()
	if err != nil {
		notifier.NotifyError("Getting stats", err)
	}

	// A boat on several sites is emailed once. Its other adverts are recorded
	// as notified too, so that they are not emailed if the prices later differ.
	var twins []*models.Listing
	if !seed && len(newListings) > 0 {
		if known, err := db.GetAllActiveListings(); err != nil {
			notifier.NotifyError("Loading listings to find duplicates", err)
		} else {
			var alerted []*models.Listing
			newListings, alerted, twins = onePerBoat(newListings, known)
			if len(alerted)+len(twins) > 0 {
				notifier.NotifyInfo(fmt.Sprintf("Leaving out %d matching listing(s) for boats already emailed and %d listed twice", len(alerted), len(twins)))
			}
			if err := db.MarkNotified(listingIDs(alerted)); err != nil {
				notifier.NotifyError("Recording listings of boats already emailed", err)
			}
		}
	}

	// The email shows the draft, so find it for these boats first.
	if !seed {
		readDrafts(ctx, db, notifier, cfg, newListings[:min(len(newListings), draftsBeforeEmail)])
	}

	// Notify about new listings, and only record them as notified once the
	// email has actually gone out.
	if seed && len(newListings) > 0 {
		notifier.NotifyInfo(fmt.Sprintf("Seeding: marking %d matching listings as notified without emailing them", len(newListings)))
		if err := db.MarkNotified(listingIDs(newListings)); err != nil {
			notifier.NotifyError("Recording seeded listings", err)
		}
	} else if len(newListings) > 0 && notifier.NotifyNewListings(newListings) {
		if err := db.MarkNotified(listingIDs(append(newListings, twins...))); err != nil {
			notifier.NotifyError("Recording notified listings", err)
		}
	}

	lookupDrafts(ctx, db, notifier, cfg, draftsPerRun)

	// Display statistics
	duration := time.Since(startTime)
	statsMap := map[string]interface{}{
		"Total Listings Found": len(listings),
		"New Listings":         len(newListings),
		"Total Active in DB":   stats["total_active"],
		"Duration":             duration.Round(time.Second),
		"Completed At":         time.Now().Format(time.RFC1123),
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
