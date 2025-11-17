package scraper

import (
	"context"
	"log"
	"regexp"
	"strconv"
	"strings"

	"boat-finder/internal/config"
	"boat-finder/internal/models"

	"github.com/PuerkitoBio/goquery"
)

// SoutherlyBrokerageScraper scrapes Southerly Brokerage
type SoutherlyBrokerageScraper struct {
	*BaseScraper
}

// NewSoutherlyBrokerageScraper creates a new Southerly Brokerage scraper
func NewSoutherlyBrokerageScraper(cfg *config.ScraperConfig) *SoutherlyBrokerageScraper {
	return &SoutherlyBrokerageScraper{
		BaseScraper: NewBaseScraper("SoutherlyBrokerage", "https://www.southerlybrokerage.com", cfg),
	}
}

// Scrape implements the Scraper interface
func (sb *SoutherlyBrokerageScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Southerly Brokerage has a single page with all yachts
	searchURL := "https://www.southerlybrokerage.com/yachts-for-sale"
	log.Printf("SoutherlyBrokerage: fetching %s", searchURL)

	doc, err := sb.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse all listings on the page
	doc.Find("div.yacht-listing, div.boat-listing, article.yacht, div.listing-card, tr.yacht-row").Each(func(i int, s *goquery.Selection) {
		listing := sb.parseListingCard(s)
		if listing != nil && !sb.isSold(s) {
			listings = append(listings, listing)
		}
	})

	log.Printf("SoutherlyBrokerage: found %d listings matching criteria", len(listings))
	return listings, nil
}

// isSold checks if a listing is marked as SOLD
func (sb *SoutherlyBrokerageScraper) isSold(s *goquery.Selection) bool {
	text := strings.ToLower(s.Text())

	// Check for "SOLD" in various places
	if strings.Contains(text, "sold") {
		return true
	}

	// Check for sold class or attribute
	if class, exists := s.Attr("class"); exists {
		if strings.Contains(strings.ToLower(class), "sold") {
			return true
		}
	}

	// Check for sold badge/tag
	soldBadge := s.Find(".sold, .status-sold, .badge-sold, span:contains('SOLD'), div:contains('SOLD')").Text()
	if strings.Contains(strings.ToLower(soldBadge), "sold") {
		return true
	}

	return false
}

// parseListingCard parses a listing card from the page
func (sb *SoutherlyBrokerageScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "southerlybrokerage",
	}

	// Extract URL
	if link, exists := s.Find("a.yacht-link, a.boat-link, a[href*='/yacht/'], a[href*='/boat/']").Attr("href"); exists {
		if strings.HasPrefix(link, "/") {
			listing.URL = sb.baseURL + link
		} else {
			listing.URL = link
		}

		// Extract listing ID from URL
		re := regexp.MustCompile(`/(yacht|boat)/(\d+)`)
		if matches := re.FindStringSubmatch(listing.URL); len(matches) > 2 {
			listing.ListingID = matches[2]
		}
	}

	// Extract title
	listing.Title = strings.TrimSpace(s.Find("h3, h4, .yacht-title, .boat-title, .listing-title, .title").Text())

	// Extract model
	listing.Model = extractModel(listing.Title)

	// Extract year
	yearText := s.Find(".year, .yacht-year, span[class*='year']").Text()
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
	priceText := s.Find(".price, .yacht-price, span[class*='price']").Text()
	listing.Price, listing.Currency = extractPrice(priceText)

	// Extract location
	listing.Location = strings.TrimSpace(s.Find(".location, .yacht-location, span[class*='location']").Text())

	// Extract description
	listing.Description = strings.TrimSpace(s.Find(".description, .yacht-description, .details, .specs").Text())

	// Extract keel and draft info
	listing.KeelType = extractKeelType(listing.Description + " " + listing.Title)
	extractDraftToListing(listing.Description, listing)

	// Extract broker
	listing.Broker = strings.TrimSpace(s.Find(".broker, .agent, .contact-name").Text())

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (sb *SoutherlyBrokerageScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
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
