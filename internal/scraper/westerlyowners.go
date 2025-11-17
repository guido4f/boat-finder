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

// WesterlyOwnersScraper scrapes Westerly Owners
type WesterlyOwnersScraper struct {
	*BaseScraper
}

// NewWesterlyOwnersScraper creates a new Westerly Owners scraper
func NewWesterlyOwnersScraper(cfg *config.ScraperConfig) *WesterlyOwnersScraper {
	return &WesterlyOwnersScraper{
		BaseScraper: NewBaseScraper("WesterlyOwners", "https://westerly-owners.co.uk", cfg),
	}
}

// Scrape implements the Scraper interface
func (wo *WesterlyOwnersScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Westerly Owners has a single page with all boats for sale
	searchURL := "https://westerly-owners.co.uk/boats-for-sale/"
	log.Printf("WesterlyOwners: fetching %s", searchURL)

	doc, err := wo.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse all listings on the page
	// Westerly Owners uses <a> tags with href to /advert/ for each boat
	doc.Find("a[href*='/advert/']").Each(func(i int, s *goquery.Selection) {
		listing := wo.parseListingCard(s)
		if listing != nil {
			log.Printf("WesterlyOwners: parsed listing %d - Title: '%s', URL: '%s'", i, listing.Title, listing.URL)
			if !wo.isSold(s) {
				listings = append(listings, listing)
				log.Printf("WesterlyOwners: ✓ listing %d added", i)
			} else {
				log.Printf("WesterlyOwners: listing %d skipped (sold)", i)
			}
		} else {
			log.Printf("WesterlyOwners: listing %d returned nil from parseListingCard", i)
		}
	})

	if len(listings) == 0 {
		log.Printf("WesterlyOwners: WARNING - found 0 listings matching criteria")
		// Debug: show what we found
		allLinks := doc.Find("a[href*='/advert/']")
		log.Printf("WesterlyOwners: found %d total advert links on page", allLinks.Length())
	} else {
		log.Printf("WesterlyOwners: found %d listings matching criteria", len(listings))
	}
	return listings, nil
}

// isSold checks if a listing is marked as SOLD
func (wo *WesterlyOwnersScraper) isSold(s *goquery.Selection) bool {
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
func (wo *WesterlyOwnersScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "westerlyowners",
	}

	// Extract URL - s is already the <a> element
	if link, exists := s.Attr("href"); exists {
		if strings.HasPrefix(link, "/") {
			listing.URL = wo.baseURL + link
		} else if strings.HasPrefix(link, "http") {
			listing.URL = link
		} else {
			listing.URL = wo.baseURL + "/" + link
		}

		// Extract listing ID from URL if possible
		re := regexp.MustCompile(`/advert/(\d+)`)
		if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
			listing.ListingID = matches[1]
		} else {
			// Use a hash of the URL as ID if no numeric ID found
			listing.ListingID = fmt.Sprintf("%x", listing.URL)
		}
	} else {
		log.Printf("WesterlyOwners parseListingCard: no href attribute found on element")
		return nil
	}

	// Extract title - s is the <a> element, try to get its text
	listing.Title = strings.TrimSpace(s.Text())

	// If title is empty (likely due to JavaScript loading), extract from URL
	if listing.Title == "" && listing.URL != "" {
		// Extract from URL pattern: /advert/boat-name-here/
		re := regexp.MustCompile(`/advert/([^/]+)/?`)
		if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
			// Convert URL slug to title: "westerly-seahawk-34" -> "Westerly Seahawk 34"
			slug := matches[1]
			titleWords := strings.Split(slug, "-")
			for i, word := range titleWords {
				// Capitalize first letter of each word
				if len(word) > 0 {
					titleWords[i] = strings.ToUpper(word[:1]) + word[1:]
				}
			}
			listing.Title = strings.Join(titleWords, " ")
		}
	}

	// If still no title, skip this listing
	if listing.Title == "" || listing.URL == "" {
		return nil
	}

	// Extract model from title
	listing.Model = extractModel(listing.Title)

	// Extract year from title
	re := regexp.MustCompile(`\b(19|20)\d{2}\b`)
	if matches := re.FindStringSubmatch(listing.Title); len(matches) > 0 {
		if year, err := strconv.Atoi(matches[0]); err == nil {
			listing.Year = year
		}
	}

	// Extract price from title if present
	listing.Price, listing.Currency = extractPrice(listing.Title)

	// Use title as description for now
	listing.Description = listing.Title

	// Extract keel and draft info from title
	listing.KeelType = extractKeelType(listing.Title)
	extractDraftToListing(listing.Title, listing)

	// Extract location from title if present
	// Try patterns like "Westerly Seahawk 34 - Location" or "Boat Name (Location)"
	locationRe := regexp.MustCompile(`-\s+([A-Z][a-zA-Z\s,]+(?:Scotland|England|Wales|Ireland|UK|United Kingdom))`)
	if matches := locationRe.FindStringSubmatch(listing.Title); len(matches) > 1 {
		listing.Location = strings.TrimSpace(matches[1])
	}

	// Extract country
	if strings.Contains(strings.ToLower(listing.Location), "scotland") ||
	   strings.Contains(strings.ToLower(listing.Location), "england") ||
	   strings.Contains(strings.ToLower(listing.Location), "wales") ||
	   strings.Contains(strings.ToLower(listing.Location), "uk") {
		listing.Country = "United Kingdom"
	}

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (wo *WesterlyOwnersScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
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
