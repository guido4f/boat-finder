package scraper

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"boat-finder/internal/config"
	"boat-finder/internal/models"
)

// ApolloDuckScraper scrapes Apollo Duck
type ApolloDuckScraper struct {
	*BrowserScraper
}

// NewApolloDuckScraper creates a new Apollo Duck scraper
func NewApolloDuckScraper(cfg *config.ScraperConfig) *ApolloDuckScraper {
	return &ApolloDuckScraper{
		BrowserScraper: NewBrowserScraper("ApolloDuck", "https://www.apolloduck.com", cfg),
	}
}

// Scrape implements the Scraper interface
func (ad *ApolloDuckScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	var allListings []*models.Listing

	// Search for each model variant
	for _, model := range criteria.Models {
		listings, err := ad.scrapeModel(ctx, model, criteria)
		if err != nil {
			log.Printf("ApolloDuck: error scraping %s: %v", model, err)
			continue
		}
		allListings = append(allListings, listings...)
	}

	return allListings, nil
}

// scrapeModel scrapes listings for a specific model
func (ad *ApolloDuckScraper) scrapeModel(ctx context.Context, model string, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Build search URL
	searchURL := ad.buildSearchURL(model)
	log.Printf("ApolloDuck: fetching %s", searchURL)

	doc, err := ad.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse search results - ApolloDuck uses _FeatureAdPanel class
	selectors := []string{
		"div._FeatureAdPanel",
		"div.galleryPanels div._FeatureAdPanel",
	}

	foundCount := 0
	for _, selector := range selectors {
		selection := doc.Find(selector)
		if selection.Length() > 0 {
			log.Printf("ApolloDuck: found %d elements with selector '%s'", selection.Length(), selector)
			foundCount += selection.Length()

			selection.Each(func(i int, s *goquery.Selection) {
				listing := ad.parseListingCard(s)
				if listing == nil {
					log.Printf("ApolloDuck: parseListingCard returned nil for element %d", i)
					return
				}

				log.Printf("ApolloDuck: parsed listing - Title: '%s', URL: '%s'", listing.Title, listing.URL)

				// Store all listings without filtering - filtering will be done via queries later
				listings = append(listings, listing)
			})

			if len(listings) > 0 {
				break
			}
		}
	}

	if foundCount == 0 {
		log.Printf("ApolloDuck: WARNING - no listing elements found on page")
		boatLinks := doc.Find("a[href*='/boat']")
		log.Printf("ApolloDuck: found %d links containing '/boat'", boatLinks.Length())
	}

	return listings, nil
}

// buildSearchURL builds the search URL for a given model
func (ad *ApolloDuckScraper) buildSearchURL(model string) string {
	// Apollo Duck search URL format: https://www.apolloduck.com/boats/{make}/{model}
	// Example: https://www.apolloduck.com/boats/moody/37
	baseURL := "https://www.apolloduck.com/boats/"

	// Parse model into make and model
	parts := strings.Fields(model)
	if len(parts) >= 2 {
		make := strings.ToLower(parts[0])
		modelPart := strings.ToLower(strings.Join(parts[1:], "-"))

		return fmt.Sprintf("%s%s/%s", baseURL, make, modelPart)
	}

	// Fallback to just using the model as-is
	modelClean := strings.ToLower(strings.ReplaceAll(model, " ", "-"))
	return fmt.Sprintf("%s%s", baseURL, modelClean)
}

// parseListingCard parses a listing card from the search results
func (ad *ApolloDuckScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "apolloduck",
	}

	// Extract URL - try multiple selectors
	linkSelectors := []string{
		"a.boat-link",
		"a.listing-link",
		"a[href*='/boat/']",
		"a[href*='/boat-']",
		"a[href*='boat']",
		"a",
	}

	for _, linkSel := range linkSelectors {
		if link, exists := s.Find(linkSel).First().Attr("href"); exists && strings.Contains(link, "boat") {
			if strings.HasPrefix(link, "/") {
				listing.URL = ad.BaseURL() + link
			} else if strings.HasPrefix(link, "http") {
				listing.URL = link
			} else {
				continue
			}

			// Extract listing ID from URL (format: /boat/.../123456)
			re := regexp.MustCompile(`/boat/[^/]+/(\d+)`)
			if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
				listing.ListingID = matches[1]
			} else {
				// Fallback: use the full URL as a unique ID
				listing.ListingID = listing.URL
			}
			break
		}
	}

	// If no URL found, skip this listing
	if listing.URL == "" {
		return nil
	}

	// Extract title - ApolloDuck uses ._FeatureTitle class
	listing.Title = strings.TrimSpace(s.Find("a._FeatureTitle").Text())
	if listing.Title == "" {
		// Fallback to first link
		listing.Title = strings.TrimSpace(s.Find("a").First().Text())
	}

	// Extract manufacturer and model
	listing.Manufacturer = extractManufacturer(listing.Title)
	listing.Model = extractModelName(listing.Title, listing.Manufacturer)

	// Extract year - try from spec table or title
	yearText := s.Find("._PanelSpecData").First().Text()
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

	// Extract price - ApolloDuck uses ._FeaturePrice or ._PanelSpecData
	priceText := s.Find("span._FeaturePrice").Text()
	if priceText == "" {
		// Try from spec table
		s.Find("._PanelSpecLabel").Each(func(i int, label *goquery.Selection) {
			if strings.Contains(strings.ToLower(label.Text()), "price") {
				priceText = label.Next().Text()
			}
		})
	}
	listing.Price, listing.Currency = extractPrice(priceText)

	// Extract location - from spec table
	s.Find("._PanelSpecLabel").Each(func(i int, label *goquery.Selection) {
		if strings.Contains(strings.ToLower(label.Text()), "location") {
			listing.Location = strings.TrimSpace(label.Next().Text())
			// Extract country from location
			listing.Country = extractCountry(listing.Location)
		}
	})

	// Extract description - ApolloDuck uses ._PanelDescription
	listing.Description = strings.TrimSpace(s.Find("._PanelDescription").Text())

	// Extract keel and draft info
	listing.KeelType = extractKeelType(listing.Description + " " + listing.Title)
	extractDraftToListing(listing.Description, listing)

	// Broker info not readily available in ApolloDuck listings
	listing.Broker = ""

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (ad *ApolloDuckScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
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

	// Check keel type - only if keel types are specified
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
