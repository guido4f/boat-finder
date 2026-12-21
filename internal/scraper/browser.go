package scraper

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"boat-finder/internal/config"

	"github.com/PuerkitoBio/goquery"
	"github.com/playwright-community/playwright-go"
)

// BrowserScraper provides browser-based scraping functionality for JavaScript-heavy sites
type BrowserScraper struct {
	name          string
	baseURL       string
	config        *config.ScraperConfig
	pw            *playwright.Playwright
	browser       playwright.Browser
	rateLimiter   *time.Ticker
	mutex         sync.Mutex
	isInitialized bool
}

// NewBrowserScraper creates a new browser-based scraper
func NewBrowserScraper(name, baseURL string, cfg *config.ScraperConfig) *BrowserScraper {
	// Calculate rate limit delay
	delayMs := (60.0 / float64(cfg.RateLimit)) * 1000
	delay := time.Duration(delayMs) * time.Millisecond

	return &BrowserScraper{
		name:          name,
		baseURL:       baseURL,
		config:        cfg,
		rateLimiter:   time.NewTicker(delay),
		isInitialized: false,
	}
}

// Name returns the scraper name
func (bs *BrowserScraper) Name() string {
	return bs.name
}

// BaseURL returns the base URL
func (bs *BrowserScraper) BaseURL() string {
	return bs.baseURL
}

// Initialize starts the browser instance
func (bs *BrowserScraper) Initialize() error {
	bs.mutex.Lock()
	defer bs.mutex.Unlock()

	if bs.isInitialized {
		return nil
	}

	// Initialize Playwright
	pw, err := playwright.Run()
	if err != nil {
		return fmt.Errorf("failed to start playwright: %w", err)
	}
	bs.pw = pw

	// Launch browser with anti-detection settings
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
		Args: []string{
			"--no-sandbox",
			"--disable-setuid-sandbox",
			"--disable-dev-shm-usage",
			"--disable-blink-features=AutomationControlled",
			"--disable-features=IsolateOrigins,site-per-process",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-infobars",
			"--window-size=1920,1080",
		},
	})
	if err != nil {
		bs.pw.Stop()
		return fmt.Errorf("failed to launch browser: %w", err)
	}
	bs.browser = browser
	bs.isInitialized = true

	log.Printf("%s: Browser initialized", bs.name)
	return nil
}

// Close shuts down the browser instance
func (bs *BrowserScraper) Close() error {
	bs.mutex.Lock()
	defer bs.mutex.Unlock()

	if !bs.isInitialized {
		return nil
	}

	var errs []error
	if bs.browser != nil {
		if err := bs.browser.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close browser: %w", err))
		}
	}
	if bs.pw != nil {
		if err := bs.pw.Stop(); err != nil {
			errs = append(errs, fmt.Errorf("failed to stop playwright: %w", err))
		}
	}
	bs.rateLimiter.Stop()
	bs.isInitialized = false

	if len(errs) > 0 {
		return fmt.Errorf("errors during close: %v", errs)
	}
	return nil
}

// FetchPage fetches a page using the browser, waits for JavaScript to execute, and returns the HTML as goquery document
func (bs *BrowserScraper) FetchPage(ctx context.Context, url string) (*goquery.Document, error) {
	// Ensure browser is initialized
	if !bs.isInitialized {
		if err := bs.Initialize(); err != nil {
			return nil, err
		}
	}

	// Wait for rate limiter
	select {
	case <-bs.rateLimiter.C:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Create new page with realistic settings
	page, err := bs.browser.NewPage(playwright.BrowserNewPageOptions{
		UserAgent: playwright.String("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
		Viewport: &playwright.Size{
			Width:  1920,
			Height: 1080,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create page: %w", err)
	}
	defer page.Close()

	// Set realistic timeout
	page.SetDefaultTimeout(float64(bs.config.Timeout * 1000))

	// Add extra HTTP headers to look more like a real browser
	page.SetExtraHTTPHeaders(map[string]string{
		"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8",
		"Accept-Language":           "en-US,en;q=0.9",
		"Accept-Encoding":           "gzip, deflate, br",
		"DNT":                       "1",
		"Connection":                "keep-alive",
		"Upgrade-Insecure-Requests": "1",
	})

	// Mask automation - remove webdriver property
	page.AddInitScript(playwright.Script{
		Content: playwright.String(`
			Object.defineProperty(navigator, 'webdriver', {
				get: () => undefined
			});
			window.chrome = {
				runtime: {}
			};
		`),
	})

	// Navigate to URL with extended timeout for slow sites
	log.Printf("%s: navigating to %s with browser", bs.name, url)

	// Try with domcontentloaded first (faster), fall back to networkidle if needed
	gotoOptions := playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(float64(bs.config.Timeout * 1000)),
	}

	if _, err := page.Goto(url, gotoOptions); err != nil {
		return nil, fmt.Errorf("failed to navigate to %s: %w", url, err)
	}

	// Wait for network to be idle (but don't fail if it times out)
	page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{
		State:   playwright.LoadStateNetworkidle,
		Timeout: playwright.Float(10000), // 10 second timeout for network idle
	})

	// Wait a bit more for dynamic content to load
	time.Sleep(3 * time.Second)

	// Get the HTML content
	content, err := page.Content()
	if err != nil {
		return nil, fmt.Errorf("failed to get page content: %w", err)
	}

	// Check for Cloudflare challenge
	if strings.Contains(content, "challenge-platform") ||
		strings.Contains(content, "cf-chl-widget") ||
		strings.Contains(content, "Waiting for") && strings.Contains(content, "to respond") {
		log.Printf("%s: Cloudflare challenge detected, waiting...", bs.name)

		// Wait longer for Cloudflare to complete
		time.Sleep(10 * time.Second)

		// Try to wait for challenge to complete
		page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{
			State:   playwright.LoadStateNetworkidle,
			Timeout: playwright.Float(30000), // 30 seconds for Cloudflare
		})

		// Get content again
		content, err = page.Content()
		if err != nil {
			return nil, fmt.Errorf("failed to get page content after Cloudflare: %w", err)
		}

		// Check if still showing challenge
		if strings.Contains(content, "challenge-platform") {
			log.Printf("%s: WARNING - Cloudflare challenge did not complete", bs.name)
			// Continue anyway - might have partial content
		} else {
			log.Printf("%s: Cloudflare challenge passed", bs.name)
		}
	}

	// Parse HTML with goquery
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	return doc, nil
}

// Stop stops the rate limiter and closes the browser
func (bs *BrowserScraper) Stop() {
	bs.Close()
}
