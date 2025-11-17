package main

import (
	"log"
	"os"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/playwright-community/playwright-go"
)

func main() {
	log.Println("Testing YachtWorld page structure...")

	// Initialize Playwright
	pw, err := playwright.Run()
	if err != nil {
		log.Fatalf("Failed to start playwright: %v", err)
	}
	defer pw.Stop()

	// Launch browser
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		log.Fatalf("Failed to launch browser: %v", err)
	}
	defer browser.Close()

	// Create page
	page, err := browser.NewPage()
	if err != nil {
		log.Fatalf("Failed to create page: %v", err)
	}
	defer page.Close()

	// Navigate to YachtWorld search
	url := "https://www.yachtworld.com/boats-for-sale/condition-used/make-moody/model-376/"
	log.Printf("Navigating to: %s", url)

	if _, err := page.Goto(url, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(30000),
	}); err != nil {
		log.Fatalf("Failed to navigate: %v", err)
	}

	// Wait for page to load
	log.Println("Waiting for JavaScript to render...")
	time.Sleep(5 * time.Second)

	// Get the HTML content
	content, err := page.Content()
	if err != nil {
		log.Fatalf("Failed to get page content: %v", err)
	}

	// Parse with goquery
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(content))
	if err != nil {
		log.Fatalf("Failed to parse HTML: %v", err)
	}

	// Try to find common listing patterns
	log.Println("\n=== Searching for listing patterns ===")

	patterns := []string{
		"article", "div[class*='card']", "div[class*='Card']",
		"div[class*='result']", "div[class*='Result']",
		"div[class*='listing']", "div[class*='Listing']",
		"div[class*='boat']", "div[class*='Boat']",
		"li[class*='search']", "li[class*='result']",
	}

	for _, pattern := range patterns {
		count := doc.Find(pattern).Length()
		if count > 0 && count < 50 { // Reasonable number for listings
			log.Printf("Found %d elements matching '%s'", count, pattern)

			// Show first element's classes
			first := doc.Find(pattern).First()
			if class, exists := first.Attr("class"); exists {
				log.Printf("  First element classes: %s", class)
			}
		}
	}

	// Look for boat links
	log.Println("\n=== Looking for boat detail links ===")
	boatLinks := doc.Find("a[href*='/boats/']")
	log.Printf("Found %d links containing '/boats/'", boatLinks.Length())

	// Show first few
	boatLinks.Each(func(i int, s *goquery.Selection) {
		if i < 5 {
			href, _ := s.Attr("href")
			text := strings.TrimSpace(s.Text())
			log.Printf("  Link %d: %s -> %s", i+1, text, href)
		}
	})

	// Look for price indicators
	log.Println("\n=== Looking for price elements ===")
	priceElements := doc.Find("*:contains('$'), *:contains('€'), *:contains('£')")
	log.Printf("Found %d elements with price symbols (may include navigation)", priceElements.Length())

	// Save HTML to file for inspection
	filename := "/tmp/yachtworld-page.html"
	if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
		log.Printf("Failed to save HTML: %v", err)
	} else {
		log.Printf("\n✓ Saved page HTML to %s for inspection", filename)
	}

	log.Println("\nTest complete!")
}
