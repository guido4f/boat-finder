// Command backfill-apolloduck-lengths is a one-off repair. The Apollo Duck
// scraper used to ignore the length on its listing cards, so most Apollo Duck
// rows have no length and pass any minimum-length search. This reads each
// active listing's own page and stores the length it states.
//
// A listing whose page no longer shows the boat is marked inactive: the regular
// scraper only sees Apollo Duck's latest adverts, so it never retires the rest.
// That is reversible - a boat seen again by a scrape is reactivated. Nothing is
// emailed, so it is safe to stop and re-run (use -missing-only to resume).
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"boat-finder/internal/config"
	"boat-finder/internal/database"
	"boat-finder/internal/scraper"
)

func main() {
	configPath := flag.String("config", "config.json", "Path to configuration file")
	missingOnly := flag.Bool("missing-only", false, "Only fetch listings that have no length yet")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("loading config: %v", err)
	}
	db, err := database.New(cfg.Database.ConnString)
	if err != nil {
		log.Fatalf("opening database: %v", err)
	}
	defer db.Close()

	query := "SELECT id, url FROM listings WHERE source = 'apolloduck' AND is_active = true"
	if *missingOnly {
		query += " AND length_ft IS NULL"
	}
	rows, err := db.Query(query + " ORDER BY id")
	if err != nil {
		log.Fatalf("listing rows: %v", err)
	}
	type row struct {
		id  int64
		url string
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.url); err != nil {
			log.Fatalf("scanning row: %v", err)
		}
		todo = append(todo, r)
	}
	rows.Close()
	log.Printf("%d Apollo Duck listings to check", len(todo))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Plain HTTP is enough: listing pages are server rendered.
	fetcher := scraper.NewBaseScraper("ApolloDuck", "https://www.apolloduck.com", &cfg.Scraper)
	defer fetcher.Stop()

	updated, noLength, gone, failed := 0, 0, 0, 0
	for i, r := range todo {
		if ctx.Err() != nil {
			log.Printf("stopped early")
			break
		}
		if i > 0 && i%100 == 0 {
			log.Printf("progress: %d/%d checked, %d updated, %d gone, %d without a length, %d failed", i, len(todo), updated, gone, noLength, failed)
		}
		doc, err := fetcher.FetchPage(ctx, r.url)
		if err != nil {
			failed++
			log.Printf("%s: %v", r.url, err)
			continue
		}
		if scraper.ApolloDuckListingGone(doc) {
			if err := db.MarkInactiveByID(r.id); err != nil {
				failed++
				log.Printf("%s: retiring: %v", r.url, err)
			} else {
				gone++
			}
			continue
		}
		feet, ok := scraper.ApolloDuckDetailLength(doc)
		if !ok {
			noLength++
			continue
		}
		if err := db.SetLength(r.id, feet, feet/3.280839895); err != nil {
			failed++
			log.Printf("%s: saving length: %v", r.url, err)
			continue
		}
		updated++
	}
	log.Printf("done: %d checked, %d updated, %d gone (retired), %d without a length, %d failed", len(todo), updated, gone, noLength, failed)
}
