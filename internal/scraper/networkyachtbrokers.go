package scraper

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"boat-finder/internal/config"
	"boat-finder/internal/models"

	"github.com/PuerkitoBio/goquery"
)

// NetworkYachtBrokersScraper scrapes Network Yacht Brokers
type NetworkYachtBrokersScraper struct {
	*BaseScraper
}

// NewNetworkYachtBrokersScraper creates a new Network Yacht Brokers scraper
func NewNetworkYachtBrokersScraper(cfg *config.ScraperConfig) *NetworkYachtBrokersScraper {
	return &NetworkYachtBrokersScraper{
		BaseScraper: NewBaseScraper("NetworkYachtBrokers", "https://www.networkyachtbrokers.com", cfg),
	}
}

// Scrape implements the Scraper interface
func (nyb *NetworkYachtBrokersScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	var allListings []*models.Listing

	modelsToSearch := criteria.Models
	if len(modelsToSearch) == 0 {
		modelsToSearch = []string{""}
	}
	for _, model := range modelsToSearch {
		listings, err := nyb.scrapeModel(ctx, model, criteria)
		if err != nil {
			log.Printf("NetworkYachtBrokers: error scraping %s: %v", model, err)
			continue
		}
		allListings = append(allListings, listings...)
	}

	return allListings, nil
}

// scrapeModel scrapes listings for a specific model
func (nyb *NetworkYachtBrokersScraper) scrapeModel(ctx context.Context, model string, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Build search URL
	searchURL := nyb.buildSearchURL(model, criteria)
	log.Printf("NetworkYachtBrokers: fetching %s", searchURL)

	doc, err := nyb.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse search results
	// Network Yacht Brokers uses <ul id="ltboats-list"> with <li> for each boat
	doc.Find("#ltboats-list li, ul#ltboats-list li").Each(func(i int, s *goquery.Selection) {
		listing := nyb.parseListingCard(s)
		if listing != nil {
			log.Printf("NetworkYachtBrokers: parsed listing - Title: '%s', URL: '%s'", listing.Title, listing.URL)
			listings = append(listings, listing)
		}
	})

	if listings == nil || len(listings) == 0 {
		log.Printf("NetworkYachtBrokers: WARNING - no listings found on page")
		// Debug: check for list container
		listContainer := doc.Find("#ltboats-list, ul#ltboats-list")
		log.Printf("NetworkYachtBrokers: found %d list containers", listContainer.Length())
		allLi := doc.Find("li")
		log.Printf("NetworkYachtBrokers: found %d total <li> elements on page", allLi.Length())
	}

	// Check for pagination
	paginationLinks := doc.Find("a.next, a.pagination-next, nav.pagination a")
	if paginationLinks.Length() > 0 {
		log.Printf("NetworkYachtBrokers: found pagination, but limiting to first page for now")
	}

	return listings, nil
}

// buildSearchURL builds the search URL for a given model
func (nyb *NetworkYachtBrokersScraper) buildSearchURL(model string, criteria *models.SearchCriteria) string {
	// Network Yacht Brokers search URL format:
	// https://www.networkyachtbrokers.com/results/?mmk=moody+346&type=-1&new_used=-1&lbound_price=0&ubound_price=999999999&lbound_length=0&ubound_length=999999999&lbound_year=&ubound_year=&country=GB&office=-1

	baseURL := "https://www.networkyachtbrokers.com/results/"

	params := url.Values{}

	// Model/make keyword search
	params.Set("mmk", model)

	// Type: -1 = all types
	params.Set("type", "-1")

	// New/Used: -1 = all
	params.Set("new_used", "-1")

	// Price range: use defaults for unlimited
	params.Set("lbound_price", "0")
	params.Set("ubound_price", "999999999")

	// Length range: use defaults for unlimited
	params.Set("lbound_length", "0")
	params.Set("ubound_length", "999999999")

	// Year range: use criteria if specified
	if criteria.MinYear > 0 {
		params.Set("lbound_year", strconv.Itoa(criteria.MinYear))
	} else {
		params.Set("lbound_year", "")
	}

	if criteria.MaxYear > 0 {
		params.Set("ubound_year", strconv.Itoa(criteria.MaxYear))
	} else {
		params.Set("ubound_year", "")
	}

	// Country: GB for Great Britain
	params.Set("country", "GB")

	// Office: -1 = all offices
	params.Set("office", "-1")

	return fmt.Sprintf("%s?%s", baseURL, params.Encode())
}

// parseListingCard parses a listing card from the search results
func (nyb *NetworkYachtBrokersScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "networkyachtbrokers",
	}

	// Extract URL - NYB uses pattern: /boats_for_sale/Manufacturer_Model_Length-ID.html
	if link, exists := s.Find("a[href*='/boats_for_sale/']").First().Attr("href"); exists {
		if strings.HasPrefix(link, "/") {
			listing.URL = nyb.baseURL + link
		} else if strings.HasPrefix(link, "http") {
			listing.URL = link
		} else {
			listing.URL = nyb.baseURL + "/" + link
		}

		// Extract listing ID from URL pattern: /boats_for_sale/...-ID.html
		re := regexp.MustCompile(`-(\d+)\.html`)
		if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
			listing.ListingID = matches[1]
		}
	}

	// If no URL found, skip this listing
	if listing.URL == "" {
		return nil
	}

	// Extract title - NYB shows boat name and year in a <div> after the <a> tag
	// Structure: <li><a>...</a><div>Boat Name Year</div><div>Price Location</div>...</li>
	// Get all text nodes and parse them
	fullText := s.Text()
	lines := strings.Split(fullText, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Title line contains boat manufacturer and often a year (4 digits)
		// Skip known non-title lines
		if line != "" && listing.Title == "" &&
			!strings.Contains(line, "£") && !strings.Contains(line, "€") && !strings.Contains(line, "$") &&
			!strings.Contains(line, "Download") && !strings.Contains(line, "Share") &&
			!strings.Contains(line, "View Boat") && !strings.Contains(line, "New Listing") &&
			!strings.Contains(line, "Sold") && !strings.Contains(line, "Open to Offers") &&
			!strings.Contains(line, "Reduced") && !strings.Contains(line, "Price") &&
			len(line) > 10 && // Title should be reasonably long
			(strings.Contains(strings.ToLower(line), "westerly") ||
				strings.Contains(strings.ToLower(line), "moody") ||
				strings.Contains(strings.ToLower(line), "southerly") ||
				regexp.MustCompile(`\d{2,}`).MatchString(line)) { // Contains model number or year
			listing.Title = line
			break
		}
	}

	// Extract model
	listing.Model = extractModel(listing.Title)

	// Extract year
	yearText := s.Find(".year, .boat-year, span[class*='year']").Text()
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

	// Extract price and location - they're in the same div: "£55,000 Plymouth, United Kingdom"
	s.Find("div").Each(func(i int, div *goquery.Selection) {
		text := strings.TrimSpace(div.Text())
		// Price/location div contains currency symbol and comma
		if text != "" && (strings.Contains(text, "£") || strings.Contains(text, "€") || strings.Contains(text, "$")) {
			listing.Price, listing.Currency = extractPrice(text)

			// Extract location from the same string - it's after the price
			// Format: "£55,000 Plymouth, United Kingdom"
			parts := strings.SplitN(text, " ", 2)
			if len(parts) > 1 {
				listing.Location = strings.TrimSpace(parts[1])
			}
		}
	})

	// Extract description
	listing.Description = strings.TrimSpace(s.Find(".description, .boat-description, .details, .specs, .summary").Text())

	// Extract keel and draft info
	listing.KeelType = extractKeelType(listing.Description + " " + listing.Title)
	extractDraftToListing(listing.Description, listing)

	// Extract broker
	listing.Broker = strings.TrimSpace(s.Find(".broker, .office, .contact-name, .dealer").Text())

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (nyb *NetworkYachtBrokersScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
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
