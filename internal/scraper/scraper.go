package scraper

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"boat-finder/internal/config"
	"boat-finder/internal/models"
	"boat-finder/pkg/robotstxt"
)

// Scraper interface that all site scrapers must implement
type Scraper interface {
	Name() string
	BaseURL() string
	Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error)
}

// BaseScraper provides common functionality for all scrapers
type BaseScraper struct {
	name       string
	baseURL    string
	config     *config.ScraperConfig
	client     *http.Client
	rateLimiter *time.Ticker
	robotsParser *robotstxt.Parser
	mutex      sync.Mutex
}

// NewBaseScraper creates a new base scraper
func NewBaseScraper(name, baseURL string, cfg *config.ScraperConfig) *BaseScraper {
	// Calculate rate limit delay
	delayMs := (60.0 / float64(cfg.RateLimit)) * 1000
	delay := time.Duration(delayMs) * time.Millisecond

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

	// Check robots.txt if enabled
	if bs.config.RespectRobots {
		robotsData, err := bs.robotsParser.Fetch(bs.baseURL)
		if err != nil {
			log.Printf("Warning: failed to fetch robots.txt for %s: %v", bs.baseURL, err)
		} else if !robotsData.IsAllowed(url) {
			return nil, fmt.Errorf("URL disallowed by robots.txt: %s", url)
		}

		// Respect crawl delay if specified
		if delay := robotsData.GetCrawlDelay(); delay > 0 {
			time.Sleep(delay)
		}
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

// Stop stops the rate limiter
func (bs *BaseScraper) Stop() {
	bs.rateLimiter.Stop()
}

// Manager manages multiple scrapers
type Manager struct {
	scrapers []Scraper
	config   *config.Config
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
		case "moodyowners":
			scraper = NewMoodyOwnersScraper(&cfg.Scraper)
		default:
			log.Printf("Warning: unknown scraper: %s", siteName)
			continue
		}
		manager.scrapers = append(manager.scrapers, scraper)
	}

	return manager
}

// ScrapeAll scrapes all enabled sites concurrently, returning ALL boats (no filtering)
func (m *Manager) ScrapeAll(ctx context.Context) ([]*models.Listing, error) {
	// Pass nil criteria to get ALL boats, not just matching ones
	var criteria *models.SearchCriteria = nil

	var wg sync.WaitGroup
	resultsChan := make(chan []*models.Listing, len(m.scrapers))
	errorsChan := make(chan error, len(m.scrapers))

	// Limit concurrent scrapers
	semaphore := make(chan struct{}, m.config.Scraper.ConcurrentSites)

	for _, scraper := range m.scrapers {
		wg.Add(1)
		go func(s Scraper) {
			defer wg.Done()

			// Acquire semaphore
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			log.Printf("Starting scraper: %s", s.Name())
			listings, err := s.Scrape(ctx, criteria)
			if err != nil {
				log.Printf("Error scraping %s: %v", s.Name(), err)
				errorsChan <- fmt.Errorf("%s: %w", s.Name(), err)
				return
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
