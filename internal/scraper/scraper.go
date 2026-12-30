package scraper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	neturl "net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
	"boat-finder/pkg/robotstxt"
	"github.com/PuerkitoBio/goquery"
)

// ErrIncomplete is returned, wrapped, by a scraper that collected real listings
// but did not reach the end of its source - a page failed, a limit was hit or
// the run was cancelled. The listings it returns alongside are still saved, but
// what it did not see says nothing about what is still for sale.
var ErrIncomplete = errors.New("scrape did not reach the end of the source")

var errDisallowed = errors.New("URL disallowed by robots.txt")

// Scraper interface that all site scrapers must implement
type Scraper interface {
	Name() string
	BaseURL() string
	Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error)
}

// BaseScraper provides common functionality for all scrapers
type BaseScraper struct {
	name         string
	baseURL      string
	config       *config.ScraperConfig
	client       *http.Client
	rateLimiter  *time.Ticker
	robotsParser *robotstxt.Parser
	mutex        sync.Mutex
}

// NewBaseScraper creates a new base scraper
func NewBaseScraper(name, baseURL string, cfg *config.ScraperConfig) *BaseScraper {
	// Calculate rate limit delay
	delayMs := (60.0 / float64(cfg.RateLimit)) * 1000
	delay := time.Duration(delayMs) * time.Millisecond
	if delay <= 0 {
		// A rate limit high enough to round the delay down to zero would panic
		// the ticker. One request per millisecond is effectively unthrottled.
		delay = time.Millisecond
	}

	return &BaseScraper{
		name:    name,
		baseURL: baseURL,
		config:  cfg,
		client: &http.Client{
			Timeout: time.Duration(cfg.Timeout) * time.Second,
		},
		rateLimiter:  time.NewTicker(delay),
		robotsParser: robotstxt.NewParser(cfg.UserAgent),
	}
}

// Name returns the scraper name
func (bs *BaseScraper) Name() string {
	return bs.name
}

// BaseURL returns the base URL
func (bs *BaseScraper) BaseURL() string {
	return bs.baseURL
}

// FetchPage fetches a page with rate limiting and robots.txt respect
func (bs *BaseScraper) FetchPage(ctx context.Context, url string) (*goquery.Document, error) {
	// Wait for rate limiter
	select {
	case <-bs.rateLimiter.C:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if err := bs.checkRobots(url); err != nil {
		return nil, err
	}

	// Fetch with retries
	var lastErr error
	for attempt := 0; attempt < bs.config.MaxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := time.Duration(attempt*attempt) * time.Second
			log.Printf("Retry %d/%d for %s after %v", attempt+1, bs.config.MaxRetries, url, backoff)
			time.Sleep(backoff)
		}

		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			lastErr = err
			continue
		}

		req.Header.Set("User-Agent", bs.config.UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.5")

		resp, err := bs.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, url)
			continue
		}

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		resp.Body.Close()

		if err != nil {
			lastErr = err
			continue
		}

		return doc, nil
	}

	return nil, fmt.Errorf("failed after %d attempts: %w", bs.config.MaxRetries, lastErr)
}

// checkRobots returns an error if robots.txt forbids fetching rawURL, and
// otherwise waits out any crawl delay the site asks for. robots.txt rules are
// path prefixes, so the URL's path is what gets matched: matched as a whole
// URL, "https://..." never begins with "/clientframe/" and nothing was ever
// disallowed.
func (bs *BaseScraper) checkRobots(rawURL string) error {
	if !bs.config.RespectRobots {
		return nil
	}
	robotsData, err := bs.robotsParser.Fetch(bs.baseURL)
	if err != nil {
		log.Printf("Warning: failed to fetch robots.txt for %s: %v", bs.baseURL, err)
		return nil
	}
	if !robotsData.IsAllowed(robotsPath(rawURL)) {
		return fmt.Errorf("%w: %s", errDisallowed, rawURL)
	}
	if delay := robotsData.GetCrawlDelay(); delay > 0 {
		time.Sleep(delay)
	}
	return nil
}

// robotsPath is the part of a URL that robots.txt rules are matched against:
// its path and query.
func robotsPath(rawURL string) string {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return u.RequestURI()
}

// Stop stops the rate limiter
func (bs *BaseScraper) Stop() {
	bs.rateLimiter.Stop()
}

// Manager manages multiple scrapers
type Manager struct {
	scrapers []Scraper
	config   *config.Config

	incompleteMu sync.Mutex
	incomplete   map[string]bool // listing sources the last ScrapeAll saw only part of
}

// IncompleteSources returns the listing sources (as in Listing.Source) whose
// scrape in the last ScrapeAll stopped short of the end. Their listings must
// not be retired for being absent.
func (m *Manager) IncompleteSources() map[string]bool {
	m.incompleteMu.Lock()
	defer m.incompleteMu.Unlock()
	out := make(map[string]bool, len(m.incomplete))
	for source := range m.incomplete {
		out[source] = true
	}
	return out
}

// NewManager creates a new scraper manager
func NewManager(cfg *config.Config) *Manager {
	manager := &Manager{
		config:   cfg,
		scrapers: []Scraper{},
	}

	// Register scrapers based on enabled sites
	for _, siteName := range cfg.Scraper.EnabledSites {
		var scraper Scraper
		switch siteName {
		case "yachtworld":
			scraper = NewYachtWorldScraper(&cfg.Scraper)
		case "apolloduck":
			scraper = NewApolloDuckScraper(&cfg.Scraper)
		case "boats.com":
			scraper = NewBoatsComScraper(&cfg.Scraper)
		case "southerlybrokerage":
			scraper = NewSoutherlyBrokerageScraper(&cfg.Scraper)
		case "westerlyowners":
			scraper = NewWesterlyOwnersScraper(&cfg.Scraper)
		case "networkyachtbrokers":
			scraper = NewNetworkYachtBrokersScraper(&cfg.Scraper)
		case "theyachtmarket":
			// Behind Cloudflare, so it needs the browser - see theyachtmarket.go.
			scraper = NewTheYachtMarketScraper(&cfg.Scraper)
		case "abya":
			scraper = NewABYAScraper(&cfg.Scraper)
		case "moodyowners":
			scraper = NewMoodyOwnersScraper(&cfg.Scraper)
		case "hallbergrassyowners":
			scraper = NewOwnersForumScraper(&cfg.Scraper, "HallbergRassyOwners", "hallbergrassyowners", "https://www.hroa.org.uk", "https://www.hroa.org.uk/home/adverts")
		case "beneteauowners":
			scraper = NewOwnersForumScraper(&cfg.Scraper, "BeneteauOwners", "beneteauowners", "https://www.boauk.org", "https://www.boauk.org/forums/sale-not-used")
		case "hanseowners":
			scraper = NewOwnersForumScraper(&cfg.Scraper, "HanseOwners", "hanseowners", "https://www.myhanse.com", "https://www.myhanse.com/forums.html")
		case "jeanneauowners":
			scraper = NewOwnersForumScraper(&cfg.Scraper, "JeanneauOwners", "jeanneauowners", "https://jeanneau.proboards.com", "https://jeanneau.proboards.com/")
		default:
			for _, source := range additionalBrokerSources {
				if source.ID == siteName {
					scraper = NewGenericBrokerScraper(&cfg.Scraper, source)
					break
				}
			}
			if scraper == nil {
				log.Printf("Warning: unknown scraper: %s", siteName)
				continue
			}
		}
		manager.scrapers = append(manager.scrapers, scraper)
	}

	return manager
}

// Close stops every registered scraper, shutting down any browser instances
// they started. Without this the Playwright node drivers outlive the process
// and die with EPIPE once our end of the pipe is gone.
//
// Playwright's shutdown has no timeout of its own: Browser.Close is a
// synchronous round trip to the node driver, and Playwright.Stop closes the
// driver's stdin and then blocks in cmd.Wait() until the process exits. A
// wedged browser would hang the whole program on its way out, so each stop runs
// concurrently under a deadline and is abandoned if it overruns - we are
// exiting anyway, and the OS will reap whatever is left.
func (m *Manager) Close() {
	const stopTimeout = 10 * time.Second

	var wg sync.WaitGroup
	for _, s := range m.scrapers {
		stoppable, ok := s.(interface{ Stop() })
		if !ok {
			continue
		}

		wg.Add(1)
		go func(name string, st interface{ Stop() }) {
			defer wg.Done()

			done := make(chan struct{})
			go func() {
				defer close(done)
				st.Stop()
			}()

			select {
			case <-done:
			case <-time.After(stopTimeout):
				log.Printf("%s: shutdown did not finish within %v, abandoning it", name, stopTimeout)
			}
		}(s.Name(), stoppable)
	}
	wg.Wait()
}

// ScrapeAll scrapes all enabled sites concurrently, returning ALL boats (no filtering)
func (m *Manager) ScrapeAll(ctx context.Context) ([]*models.Listing, error) {
	criteria := &models.SearchCriteria{
		Models:      m.config.Search.Models,
		BoatType:    m.config.Search.BoatType,
		MinLengthFt: m.config.Search.MinLengthFt,
		MaxPrice:    m.config.Search.MaxPrice,
		KeelTypes:   m.config.Search.KeelTypes,
		MaxDraft:    m.config.Search.MaxDraft,
		MinYear:     m.config.Search.MinYear,
		MaxYear:     m.config.Search.MaxYear,
	}

	m.incompleteMu.Lock()
	m.incomplete = make(map[string]bool)
	m.incompleteMu.Unlock()

	var wg sync.WaitGroup
	resultsChan := make(chan []*models.Listing, len(m.scrapers))
	errorsChan := make(chan error, len(m.scrapers))

	// A full pass takes a long time: every request is rate limited and the
	// broker scrapers fetch a detail page per listing. Report which scrapers
	// are still working so a slow run cannot be mistaken for a hung one.
	var progressMu sync.Mutex
	running := make(map[string]bool)
	finished := 0
	total := len(m.scrapers)

	scraperFinished := func(name string) {
		progressMu.Lock()
		delete(running, name)
		finished++
		done := finished
		remaining := make([]string, 0, len(running))
		for n := range running {
			remaining = append(remaining, n)
		}
		progressMu.Unlock()

		sort.Strings(remaining)
		still := strings.Join(remaining, ", ")
		if still == "" {
			still = "none"
		}
		log.Printf("Progress: %d/%d scrapers finished, still running: %s", done, total, still)
	}

	// Limit concurrent scrapers
	semaphore := make(chan struct{}, m.config.Scraper.ConcurrentSites)

	for _, scraper := range m.scrapers {
		wg.Add(1)
		go func(s Scraper) {
			defer wg.Done()

			// Acquire semaphore
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			progressMu.Lock()
			running[s.Name()] = true
			progressMu.Unlock()
			defer scraperFinished(s.Name())

			log.Printf("Starting scraper: %s", s.Name())
			listings, err := s.Scrape(ctx, criteria)
			if err != nil && !(errors.Is(err, ErrIncomplete) && len(listings) > 0) {
				log.Printf("Error scraping %s: %v", s.Name(), err)
				errorsChan <- fmt.Errorf("%s: %w", s.Name(), err)
				return
			}
			if err != nil {
				// Keep what was collected, but record that it is not the
				// whole source.
				log.Printf("%s returned a partial scrape of %d listings: %v", s.Name(), len(listings), err)
				m.incompleteMu.Lock()
				for _, listing := range listings {
					m.incomplete[listing.Source] = true
				}
				m.incompleteMu.Unlock()
			}

			for _, listing := range listings {
				PopulateListingLength(listing)
			}
			log.Printf("Scraper %s found %d listings", s.Name(), len(listings))
			resultsChan <- listings
		}(scraper)
	}

	// Wait for all scrapers to complete
	go func() {
		wg.Wait()
		close(resultsChan)
		close(errorsChan)
	}()

	// Collect results
	var allListings []*models.Listing
	for listings := range resultsChan {
		allListings = append(allListings, listings...)
	}

	// Collect errors (non-blocking)
	var errors []error
	for err := range errorsChan {
		errors = append(errors, err)
	}

	if len(errors) > 0 && len(allListings) == 0 {
		return nil, fmt.Errorf("all scrapers failed: %v", errors)
	}

	return allListings, nil
}
