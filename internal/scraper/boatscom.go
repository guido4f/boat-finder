package scraper

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/models"

	"github.com/PuerkitoBio/goquery"
)

// BoatsComScraper scrapes Boats.com
type BoatsComScraper struct {
	*BrowserScraper
}

// NewBoatsComScraper creates a new Boats.com scraper
func NewBoatsComScraper(cfg *config.ScraperConfig) *BoatsComScraper {
	return &BoatsComScraper{
		BrowserScraper: NewBrowserScraper("Boats.com", "https://www.boats.com", cfg),
	}
}

// Scrape implements the Scraper interface
func (bc *BoatsComScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Instead of searching per model, get all recent UK sailboats and filter locally
	// This is more efficient and avoids multiple page loads
	searchURL := bc.buildRecentBoatsURL()
	log.Printf("Boats.com: fetching recent boats from %s", searchURL)

	doc, err := bc.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse search results - try multiple selectors
	selectors := []string{
		"div.boat-card",
		"div.search-result",
		"article.listing",
		"div[class*='BoatCard']",
		"div[class*='boat-card']",
		"div[class*='SearchResult']",
		"div[class*='search-result']",
		"article[class*='boat']",
		"div[data-testid*='boat']",
	}

	foundCount := 0
	for _, selector := range selectors {
		selection := doc.Find(selector)
		if selection.Length() > 0 {
			log.Printf("Boats.com: found %d elements with selector '%s'", selection.Length(), selector)
			foundCount += selection.Length()

			selection.Each(func(i int, s *goquery.Selection) {
				listing := bc.parseListingCard(s)
				if listing == nil {
					log.Printf("Boats.com: parseListingCard returned nil for element %d", i)
					return
				}

				log.Printf("Boats.com: parsed listing - Title: '%s', URL: '%s'", listing.Title, listing.URL)

				listings = append(listings, listing)
			})

			if len(listings) > 0 {
				break
			}
		}
	}

	if foundCount == 0 {
		log.Printf("Boats.com: WARNING - no listing elements found on page")
		boatLinks := doc.Find("a[href*='/boat']")
		log.Printf("Boats.com: found %d links containing '/boat'", boatLinks.Length())
	}

	return listings, nil
}

// scrapeModel scrapes listings for a specific model
func (bc *BoatsComScraper) scrapeModel(ctx context.Context, model string, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Build search URL
	searchURL := bc.buildSearchURL(model)
	log.Printf("Boats.com: fetching %s", searchURL)

	doc, err := bc.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse search results - try multiple selectors
	// Boats.com may use JavaScript to load content dynamically
	selectors := []string{
		"div.boat-card",
		"div.search-result",
		"article.listing",
		"div[class*='BoatCard']",
		"div[class*='boat-card']",
		"div[class*='SearchResult']",
		"div[class*='search-result']",
		"article[class*='boat']",
		"div[data-testid*='boat']",
	}

	foundCount := 0
	for _, selector := range selectors {
		selection := doc.Find(selector)
		if selection.Length() > 0 {
			log.Printf("Boats.com: found %d elements with selector '%s'", selection.Length(), selector)
			foundCount += selection.Length()

			selection.Each(func(i int, s *goquery.Selection) {
				listing := bc.parseListingCard(s)
				if listing == nil {
					log.Printf("Boats.com: parseListingCard returned nil for element %d", i)
					return
				}

				log.Printf("Boats.com: parsed listing - Title: '%s', URL: '%s'", listing.Title, listing.URL)

				listings = append(listings, listing)
			})

			if len(listings) > 0 {
				break
			}
		}
	}

	if foundCount == 0 {
		log.Printf("Boats.com: WARNING - no listing elements found on page")
		boatLinks := doc.Find("a[href*='/boat']")
		log.Printf("Boats.com: found %d links containing '/boat'", boatLinks.Length())
	}

	return listings, nil
}

// buildRecentBoatsURL builds URL for recent UK sailboats
func (bc *BoatsComScraper) buildRecentBoatsURL() string {
	// Get boats from yesterday to today
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	return fmt.Sprintf("https://www.boats.com/boats-for-sale/?condition=used&boat-type=sail&country=united-kingdom&created=%s", yesterday)
}

// buildSearchURL builds the search URL for a given model (legacy, not currently used)
func (bc *BoatsComScraper) buildSearchURL(model string) string {
	// Boats.com search URL format: https://www.boats.com/boats-for-sale/?make=moody&model=346
	baseURL := "https://www.boats.com/boats-for-sale/"

	// Parse model into make and model
	parts := strings.Fields(model)
	if len(parts) >= 2 {
		make := strings.ToLower(parts[0])
		modelPart := strings.ToLower(strings.Join(parts[1:], " "))

		return fmt.Sprintf("%s?make=%s&model=%s", baseURL, make, modelPart)
	}

	// Fallback to keyword search
	modelClean := strings.ReplaceAll(model, " ", "+")
	return fmt.Sprintf("%s?keyword=%s", baseURL, modelClean)
}

// parseListingCard parses a listing card from the search results
func (bc *BoatsComScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "boats.com",
	}

	// Extract URL - try multiple selectors
	linkSelectors := []string{
		"a.boat-link",
		"a.listing-link",
		"a[href*='/boat/']",
		"a[href*='/boats/']",
		"a",
	}

	for _, linkSel := range linkSelectors {
		if link, exists := s.Find(linkSel).First().Attr("href"); exists && strings.Contains(link, "boat") {
			if strings.HasPrefix(link, "/") {
				listing.URL = bc.BaseURL() + link
			} else if strings.HasPrefix(link, "http") {
				listing.URL = link
			} else {
				continue
			}

			// Extract listing ID from URL
			re := regexp.MustCompile(`/(\d+)/?`)
			if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
				listing.ListingID = matches[1]
			}
			break
		}
	}

	// If no URL found, skip this listing
	if listing.URL == "" {
		return nil
	}

	// Extract title - try multiple selectors
	titleSelectors := []string{
		"h3", "h4", "h2",
		".boat-name", ".listing-title",
		"[class*='title']", "[class*='Title']",
	}

	for _, titleSel := range titleSelectors {
		title := strings.TrimSpace(s.Find(titleSel).First().Text())
		if title != "" {
			listing.Title = title
			break
		}
	}

	if listing.Title == "" {
		listing.Title = strings.TrimSpace(s.Find("a").First().Text())
	}

	// Extract model
	listing.Model = extractModel(listing.Title)

	// Extract year
	yearText := s.Find(".boat-year, .year").Text()
	if year, err := strconv.Atoi(strings.TrimSpace(yearText)); err == nil {
		listing.Year = year
	} else {
		// Try to extract year from title
		re := regexp.MustCompile(`\b(19|20)\d{2}\b`)
		if matches := re.FindStringSubmatch(listing.Title); len(matches) > 0 {
			if year, err := strconv.Atoi(matches[0]); err == nil {
				listing.Year = year
			}
		}
	}

	// Extract price
	priceText := s.Find(".boat-price, .price").Text()
	listing.Price, listing.Currency = extractPrice(priceText)

	// Extract location
	listing.Location = strings.TrimSpace(s.Find(".boat-location, .location").Text())

	// Extract description/specs
	listing.Description = strings.TrimSpace(s.Find(".boat-description, .description, .specs").Text())

	// Extract keel and draft info
	listing.KeelType = extractKeelType(listing.Description + " " + listing.Title)
	extractDraftToListing(listing.Description, listing)

	// Extract broker
	listing.Broker = strings.TrimSpace(s.Find(".broker-name, .dealer-name").Text())
	listing.Contact = strings.TrimSpace(s.Find(".contact-info, .phone").Text())

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (bc *BoatsComScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
	// Check model
	modelMatch := false
	for _, model := range criteria.Models {
		if strings.Contains(strings.ToLower(listing.Title), strings.ToLower(model)) ||
			strings.Contains(strings.ToLower(listing.Model), strings.ToLower(model)) {
			modelMatch = true
			break
		}
	}
	if !modelMatch {
		return false
	}

	// Check keel type (only if criteria specified)
	if len(criteria.KeelTypes) > 0 {
		keelMatch := false
		for _, keelType := range criteria.KeelTypes {
			searchIn := strings.ToLower(listing.Description + " " + listing.KeelType + " " + listing.Title)
			if strings.Contains(searchIn, strings.ToLower(keelType)) {
				keelMatch = true
				break
			}
		}
		if !keelMatch {
			return false
		}
	}

	// Check draft if specified
	if listing.DraftM != nil {
		if *listing.DraftM > criteria.MaxDraft {
			return false
		}
	}

	// Check year
	if listing.Year > 0 {
		if criteria.MinYear > 0 && listing.Year < criteria.MinYear {
			return false
		}
		if criteria.MaxYear > 0 && listing.Year > criteria.MaxYear {
			return false
		}
	}

	return true
}
