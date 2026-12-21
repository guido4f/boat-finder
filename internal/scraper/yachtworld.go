package scraper

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"boat-finder/internal/config"
	"boat-finder/internal/models"

	"github.com/PuerkitoBio/goquery"
)

// YachtWorldScraper scrapes YachtWorld
type YachtWorldScraper struct {
	*BrowserScraper
}

// NewYachtWorldScraper creates a new YachtWorld scraper
func NewYachtWorldScraper(cfg *config.ScraperConfig) *YachtWorldScraper {
	return &YachtWorldScraper{
		BrowserScraper: NewBrowserScraper("YachtWorld", "https://www.yachtworld.com", cfg),
	}
}

// Scrape implements the Scraper interface
func (yw *YachtWorldScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	var allListings []*models.Listing

	modelsToSearch := criteria.Models
	if len(modelsToSearch) == 0 {
		modelsToSearch = []string{""}
	}
	for _, model := range modelsToSearch {
		listings, err := yw.scrapeModel(ctx, model, criteria)
		if err != nil {
			log.Printf("YachtWorld: error scraping %s: %v", model, err)
			continue
		}
		allListings = append(allListings, listings...)
	}

	return allListings, nil
}

// scrapeModel scrapes listings for a specific model
func (yw *YachtWorldScraper) scrapeModel(ctx context.Context, model string, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Build search URL
	searchURL := yw.buildSearchURL(model)
	log.Printf("YachtWorld: fetching %s", searchURL)

	doc, err := yw.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse search results - try multiple selector patterns for YachtWorld
	// YachtWorld may use various class names or data attributes
	// NOTE: YachtWorld likely uses JavaScript to load listings, which may result in no boats found
	selectors := []string{
		"div.search-result",
		"article.boat-listing",
		"div.listing-card",
		"div[class*='SearchResult']",
		"div[class*='search-result']",
		"div[class*='boat-card']",
		"div[class*='BoatCard']",
		"article[class*='boat']",
		"div[data-test*='boat']",
		"div[data-test*='search-result']",
	}

	foundCount := 0
	for _, selector := range selectors {
		selection := doc.Find(selector)
		if selection.Length() > 0 {
			log.Printf("YachtWorld: found %d elements with selector '%s'", selection.Length(), selector)
			foundCount += selection.Length()

			selection.Each(func(i int, s *goquery.Selection) {
				listing := yw.parseListingCard(s)
				if listing == nil {
					log.Printf("YachtWorld: parseListingCard returned nil for element %d", i)
					return
				}

				log.Printf("YachtWorld: parsed listing - Title: '%s', URL: '%s', Model: '%s'", listing.Title, listing.URL, listing.Model)

				listings = append(listings, listing)
			})

			// If we found listings with this selector, don't try others
			if len(listings) > 0 {
				break
			}
		}
	}

	if foundCount == 0 {
		log.Printf("YachtWorld: WARNING - no listing elements found on page")
		// Try to find any links to boats to debug
		boatLinks := doc.Find("a[href*='/boat']")
		log.Printf("YachtWorld: found %d links containing '/boat'", boatLinks.Length())
	}

	// Check for pagination and scrape additional pages if needed
	// YachtWorld typically shows pagination at the bottom
	paginationLinks := doc.Find("a.pagination-link, a.next-page, nav.pagination a")
	if paginationLinks.Length() > 0 {
		log.Printf("YachtWorld: found pagination, but limiting to first page for now")
	}

	return listings, nil
}

// buildSearchURL builds the search URL for a given model
func (yw *YachtWorldScraper) buildSearchURL(model string) string {
	// YachtWorld search URL format: /boats-for-sale/condition-used/make-{make}/model-{model}/
	baseURL := "https://www.yachtworld.com/boats-for-sale/condition-used/"
	if strings.TrimSpace(model) == "" {
		return baseURL
	}

	// Clean model name for URL
	modelClean := strings.ToLower(strings.ReplaceAll(model, " ", "-"))

	// Extract make from model if possible (e.g., "Moody 376" -> make: "moody", model: "376")
	// For now, we'll try to parse the first word as the make
	parts := strings.Fields(model)
	var make, modelNum string
	if len(parts) >= 2 {
		make = strings.ToLower(parts[0])
		modelNum = strings.ToLower(strings.Join(parts[1:], "-"))
	} else {
		// If we can't parse, use the whole thing as the model
		make = ""
		modelNum = modelClean
	}

	if make != "" {
		return fmt.Sprintf("%smake-%s/model-%s/", baseURL, make, modelNum)
	}
	return fmt.Sprintf("%smodel-%s/", baseURL, modelNum)
}

// parseListingCard parses a listing card from the search results
func (yw *YachtWorldScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "yachtworld",
	}

	// Extract URL - try multiple link selectors
	linkSelectors := []string{
		"a.listing-link",
		"a[href*='/boats/']",
		"a[href*='/boat/']",
		"a[class*='BoatCard']",
		"a[class*='boat-card']",
		"a",
	}

	for _, linkSel := range linkSelectors {
		if link, exists := s.Find(linkSel).First().Attr("href"); exists && strings.Contains(link, "boat") {
			if strings.HasPrefix(link, "/") {
				listing.URL = yw.BaseURL() + link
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
		".boat-title", ".listing-title",
		"[class*='title']", "[class*='Title']",
		"a[href*='/boat']",
	}

	for _, titleSel := range titleSelectors {
		title := strings.TrimSpace(s.Find(titleSel).First().Text())
		if title != "" {
			listing.Title = title
			break
		}
	}

	// If still no title, get text from first link
	if listing.Title == "" {
		listing.Title = strings.TrimSpace(s.Find("a").First().Text())
	}

	// Extract model
	listing.Model = extractModel(listing.Title)

	// Extract year
	yearText := s.Find(".boat-year, .year, span[class*='year']").Text()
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
	priceText := s.Find(".boat-price, .price, span[class*='price']").Text()
	listing.Price, listing.Currency = extractPrice(priceText)

	// Extract location
	listing.Location = strings.TrimSpace(s.Find(".boat-location, .location, span[class*='location']").Text())

	// Extract description (may contain draft/keel info)
	listing.Description = strings.TrimSpace(s.Find(".boat-description, .description, .specs").Text())

	// Try to fetch detail page for more info (draft, keel type, etc.)
	// For now, we'll extract from description
	listing.KeelType = extractKeelType(listing.Description)
	extractDraftToListing(listing.Description, listing)

	// Extract broker/contact if available
	listing.Broker = strings.TrimSpace(s.Find(".broker-name, .dealer-name").Text())

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (yw *YachtWorldScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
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

// Helper functions

func extractModel(title string) string {
	// Try to extract model from title
	// Usually in format: "Year Make Model"
	parts := strings.Fields(title)
	if len(parts) >= 2 {
		// Skip first part if it's a year
		start := 0
		if _, err := strconv.Atoi(parts[0]); err == nil {
			start = 1
		}
		if start < len(parts) {
			return strings.Join(parts[start:], " ")
		}
	}
	return title
}

// extractManufacturer extracts the manufacturer/make from the title
func extractManufacturer(title string) string {
	// Common boat manufacturers
	manufacturers := []string{
		"Moody", "Southerly", "Westerly", "Hallberg-Rassy", "Najad", "Oyster",
		"Bavaria", "Beneteau", "Jeanneau", "Hunter", "Catalina", "Island Packet",
		"Tayana", "Pacific Seacraft", "Hylas", "Swan", "X-Yachts", "Hanse",
		"Dufour", "Lagoon", "Fountaine Pajot", "Privilege", "Amel",
	}

	titleLower := strings.ToLower(title)
	for _, mfr := range manufacturers {
		if strings.Contains(titleLower, strings.ToLower(mfr)) {
			return mfr
		}
	}

	// Fallback: try first word after year (if present)
	parts := strings.Fields(title)
	if len(parts) >= 2 {
		start := 0
		if _, err := strconv.Atoi(parts[0]); err == nil {
			start = 1
		}
		if start < len(parts) {
			return parts[start]
		}
	}

	return ""
}

// extractModelName extracts just the model name (without manufacturer)
func extractModelName(title, manufacturer string) string {
	if manufacturer == "" {
		return extractModel(title)
	}

	// Remove year if present
	title = regexp.MustCompile(`^\d{4}\s+`).ReplaceAllString(title, "")

	// Remove manufacturer
	title = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(manufacturer)+`\s+`).ReplaceAllString(title, "")

	return strings.TrimSpace(title)
}

// extractCountry extracts the country from a location string
func extractCountry(location string) string {
	locationLower := strings.ToLower(location)

	// Common country indicators
	countries := map[string]string{
		"uk":             "United Kingdom",
		"united kingdom": "United Kingdom",
		"england":        "United Kingdom",
		"scotland":       "United Kingdom",
		"wales":          "United Kingdom",
		"greece":         "Greece",
		"spain":          "Spain",
		"france":         "France",
		"italy":          "Italy",
		"portugal":       "Portugal",
		"netherlands":    "Netherlands",
		"germany":        "Germany",
		"croatia":        "Croatia",
		"turkey":         "Turkey",
		"usa":            "United States",
		"us":             "United States",
		"united states":  "United States",
		"canada":         "Canada",
		"australia":      "Australia",
		"new zealand":    "New Zealand",
		"thailand":       "Thailand",
		"malaysia":       "Malaysia",
		"caribbean":      "Caribbean",
	}

	for key, country := range countries {
		if strings.Contains(locationLower, key) {
			return country
		}
	}

	// If location ends with a capitalized word, might be country
	parts := strings.Split(location, ",")
	if len(parts) > 0 {
		lastPart := strings.TrimSpace(parts[len(parts)-1])
		if lastPart != "" && len(lastPart) > 2 {
			return lastPart
		}
	}

	return ""
}

var dotThousandsRE = regexp.MustCompile(`^\d{1,3}(?:\.\d{3})+$`)

func extractPrice(priceText string) (*float64, string) {
	priceText = strings.TrimSpace(priceText)
	if priceText == "" {
		return nil, ""
	}

	// Detect currency
	currency := "GBP"
	if strings.Contains(priceText, "€") || strings.Contains(priceText, "EUR") {
		currency = "EUR"
	} else if strings.Contains(priceText, "$") || strings.Contains(priceText, "USD") {
		currency = "USD"
	} else if strings.Contains(priceText, "£") {
		currency = "GBP"
	}

	// Clean price - remove everything except digits, comma, and period
	re := regexp.MustCompile(`[^\d,.]`)
	price := re.ReplaceAllString(priceText, "")
	price = strings.TrimSpace(price)

	// European listings group thousands with dots: "110.000" is 110,000,
	// not 110.
	if dotThousandsRE.MatchString(price) {
		price = strings.ReplaceAll(price, ".", "")
	}

	// Remove commas (thousands separator)
	price = strings.ReplaceAll(price, ",", "")

	if price == "" {
		return nil, currency
	}

	// Parse to float64
	priceFloat, err := strconv.ParseFloat(price, 64)
	if err != nil {
		return nil, currency
	}

	return &priceFloat, currency
}

func extractKeelType(text string) string {
	text = strings.ToLower(text)
	keelTypes := []string{"scheel keel", "scheel", "fin keel", "bilge keel", "wing keel", "shallow draft"}

	for _, keelType := range keelTypes {
		if strings.Contains(text, keelType) {
			return keelType
		}
	}

	return ""
}

func extractDraft(text string) string {
	// Look for draft patterns like "1.2m", "4ft", "1.5 m", etc.
	re := regexp.MustCompile(`(?i)draft[:\s]+(\d+\.?\d*)\s*(m|ft|meters?|feet)`)
	if matches := re.FindStringSubmatch(text); len(matches) > 1 {
		return matches[1] + matches[2]
	}

	return ""
}

// extractDraftToListing extracts draft from text and sets the appropriate field (DraftM or DraftFt)
func extractDraftToListing(text string, listing *models.Listing) {
	draftStr := extractDraft(text)
	if draftStr == "" {
		return
	}

	re := regexp.MustCompile(`(\d+\.?\d*)\s*(m|ft|meters?|feet)?`)
	matches := re.FindStringSubmatch(strings.ToLower(draftStr))

	if len(matches) < 2 {
		return
	}

	value, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return
	}

	// Determine unit
	unit := ""
	if len(matches) > 2 {
		unit = matches[2]
	}

	// Set the appropriate field
	if strings.Contains(unit, "ft") || strings.Contains(unit, "feet") {
		listing.DraftFt = &value
		// Also calculate meters
		meters := value * 0.3048
		listing.DraftM = &meters
	} else {
		// Default to meters
		listing.DraftM = &value
		// Also calculate feet
		feet := value / 0.3048
		listing.DraftFt = &feet
	}
}

func parseDraft(draftStr string) float64 {
	// Parse draft string to meters
	re := regexp.MustCompile(`(\d+\.?\d*)\s*(m|ft|meters?|feet)?`)
	matches := re.FindStringSubmatch(strings.ToLower(draftStr))

	if len(matches) < 2 {
		return 0
	}

	value, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return 0
	}

	// Convert feet to meters if needed
	if len(matches) > 2 && (matches[2] == "ft" || strings.HasPrefix(matches[2], "feet")) {
		value = value * 0.3048
	}

	return value
}
