package scraper

import (
	"context"
	"errors"
	"log"
	"net/url"
	"strings"
	"sync"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
)

// DraftSources are the sites that state a draft on the boat's own page but not
// on the index pages a scrape reads. Owners' forums are left out: a thread
// discusses other boats too.
var DraftSources = []string{
	"abya", "apolloduck", "ancasta", "boatpoint", "clippermarine", "inspirationmarine",
	"networkyachtbrokers", "parkeradams", "yachtsnet",
}

// maxLookupFailures is how many pages in a row may fail before a site is left
// alone until the next run.
const maxLookupFailures = 5

// LookupDrafts opens each boat's own page to find its draft, setting it on the
// listing. Sites are read side by side, each at the configured rate limit.
// checked is called, one call at a time, for every page that was read or is
// gone, whether or not it gave a draft; pages that failed for other reasons are
// left to be tried again.
func LookupDrafts(ctx context.Context, cfg *config.ScraperConfig, listings []*models.Listing, checked func(*models.Listing)) {
	allowed := make(map[string]bool)
	for _, source := range DraftSources {
		allowed[source] = true
	}
	bySource := make(map[string][]*models.Listing)
	for _, l := range listings {
		if allowed[l.Source] && l.DraftM == nil {
			bySource[l.Source] = append(bySource[l.Source], l)
		}
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	for source, batch := range bySource {
		first, err := url.Parse(batch[0].URL)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			fetcher := NewBaseScraper(source, first.Scheme+"://"+first.Host, cfg)
			defer fetcher.Stop()
			found, failures := 0, 0
			for _, l := range batch {
				// robots.txt was read for this host, so stay on it.
				if u, err := url.Parse(l.URL); err != nil || u.Host != first.Host {
					continue
				}
				doc, err := fetcher.FetchPage(ctx, l.URL)
				if ctx.Err() != nil {
					break
				}
				if err != nil && !pageGone(err) {
					log.Printf("Draft lookup: %s: %v", source, err)
					if failures++; failures >= maxLookupFailures {
						log.Printf("Draft lookup: %s: giving up for this run after %d failures in a row", source, failures)
						break
					}
					continue
				}
				failures = 0
				if err == nil {
					extractDraftToListing(spacedPageText(doc), l)
				}
				if l.DraftM != nil {
					found++
				}
				mu.Lock()
				checked(l)
				mu.Unlock()
			}
			log.Printf("Draft lookup: %s: found %d drafts for %d boats", source, found, len(batch))
		}()
	}
	wg.Wait()
}

func pageGone(err error) bool {
	return errors.Is(err, errDisallowed) || strings.Contains(err.Error(), "HTTP 404") || strings.Contains(err.Error(), "HTTP 410")
}
