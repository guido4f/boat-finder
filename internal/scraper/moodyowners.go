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

// MoodyOwnersScraper scrapes Moody Owners forum
type MoodyOwnersScraper struct {
	*BaseScraper
}

// NewMoodyOwnersScraper creates a new Moody Owners scraper
func NewMoodyOwnersScraper(cfg *config.ScraperConfig) *MoodyOwnersScraper {
	return &MoodyOwnersScraper{
		BaseScraper: NewBaseScraper("MoodyOwners", "https://www.moodyowners.info", cfg),
	}
}

// Scrape implements the Scraper interface
func (mo *MoodyOwnersScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	// Moody Owners forum has a boats-for-sale section
	searchURL := "https://www.moodyowners.info/forums/boats-for-sale-boats-wanted/"
	log.Printf("MoodyOwners: fetching %s", searchURL)

	doc, err := mo.FetchPage(ctx, searchURL)
	if err != nil {
		return nil, err
	}

	var listings []*models.Listing

	// Parse all forum topics/posts on the page
	// MoodyOwners uses div.structItem for each topic
	doc.Find("div.structItem, div[class*='structItem']").Each(func(i int, s *goquery.Selection) {
		listing := mo.parseListingCard(s)
		if listing != nil {
			log.Printf("MoodyOwners: parsed topic - Title: '%s', URL: '%s'", listing.Title, listing.URL)
			if mo.isForSale(s) && !mo.isSold(s) {
				listings = append(listings, listing)
				log.Printf("MoodyOwners: ✓ added listing")
			} else {
				log.Printf("MoodyOwners: skipped (not for sale or sold)")
			}
		}
	})

	if len(listings) == 0 {
		log.Printf("MoodyOwners: WARNING - found 0 listings matching criteria")
		// Debug: show what we found
		allTopics := doc.Find("div.structItem, div[class*='structItem']")
		log.Printf("MoodyOwners: found %d total topics on page", allTopics.Length())
	} else {
		log.Printf("MoodyOwners: found %d listings matching criteria", len(listings))
	}
	return listings, nil
}

// isForSale checks if a topic is a for-sale listing (not wanted/looking-for)
func (mo *MoodyOwnersScraper) isForSale(s *goquery.Selection) bool {
	text := strings.ToLower(s.Text())
	title := strings.ToLower(s.Find("a.topic-title, a.topictitle, .topic-link, h3, h4").Text())

	// Exclude "wanted" or "looking for" posts
	excludeTerms := []string{"wanted", "looking for", "wtb", "want to buy", "seeking"}
	for _, term := range excludeTerms {
		if strings.Contains(title, term) || strings.Contains(text, term) {
			return false
		}
	}

	// Check for "for sale" indicators
	forSaleTerms := []string{"for sale", "fs", "sale", "selling"}
	for _, term := range forSaleTerms {
		if strings.Contains(title, term) || strings.Contains(text, term) {
			return true
		}
	}

	// If no clear indicators, assume it might be for sale
	return true
}

// isSold checks if a listing is marked as SOLD
func (mo *MoodyOwnersScraper) isSold(s *goquery.Selection) bool {
	text := strings.ToLower(s.Text())
	title := strings.ToLower(s.Find("a.topic-title, a.topictitle, .topic-link, h3, h4").Text())

	// Check for "SOLD" markers
	if strings.Contains(text, "sold") || strings.Contains(title, "sold") {
		return true
	}

	// Check for sold class or attribute
	if class, exists := s.Attr("class"); exists {
		if strings.Contains(strings.ToLower(class), "sold") || strings.Contains(strings.ToLower(class), "closed") {
			return true
		}
	}

	return false
}

// parseListingCard parses a forum topic/post as a listing
func (mo *MoodyOwnersScraper) parseListingCard(s *goquery.Selection) *models.Listing {
	listing := &models.Listing{
		Source: "moodyowners",
	}

	// Extract URL - XenForo forums use <a> tags with href to /threads/
	if link, exists := s.Find("a[href*='/threads/'], a[data-tp-primary]").First().Attr("href"); exists {
		if strings.HasPrefix(link, "/") {
			listing.URL = mo.baseURL + link
		} else if strings.HasPrefix(link, "http") {
			listing.URL = link
		} else {
			listing.URL = mo.baseURL + "/" + link
		}

		// Extract thread ID from URL pattern: /threads/title.12345/
		re := regexp.MustCompile(`/threads/[^/]+\.(\d+)`)
		if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
			listing.ListingID = matches[1]
		} else {
			// Try alternative patterns
			re = regexp.MustCompile(`[?&]t=(\d+)`)
			if matches := re.FindStringSubmatch(listing.URL); len(matches) > 1 {
				listing.ListingID = matches[1]
			} else {
				// Use hash of URL if no ID found
				listing.ListingID = fmt.Sprintf("%x", listing.URL)
			}
		}
	}

	// If no URL found, skip this listing
	if listing.URL == "" {
		return nil
	}

	// Extract title - XenForo uses <a> tags with data-tp-primary or links to /threads/
	listing.Title = strings.TrimSpace(s.Find("a[href*='/threads/'], a[data-tp-primary]").First().Text())

	// If no title found, try other selectors
	if listing.Title == "" {
		listing.Title = strings.TrimSpace(s.Find("a").First().Text())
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

	// Extract price from title or content
	// Forum posts often have price in title like "£45,000" or "45k"
	priceRe := regexp.MustCompile(`(?i)[£$€]\s*[\d,]+(?:,\d{3})*(?:\.\d{2})?|[\d,]+k`)
	if priceMatch := priceRe.FindString(listing.Title); priceMatch != "" {
		listing.Price, listing.Currency = extractPrice(priceMatch)
	}

	// Get post content/preview for additional details
	listing.Description = strings.TrimSpace(s.Find(".topic-excerpt, .post-content, .content, p").First().Text())

	// If no description from excerpt, try to get from the title and content area
	if listing.Description == "" {
		listing.Description = strings.TrimSpace(s.Text())
	}

	// Extract keel and draft info from description and title
	listing.KeelType = extractKeelType(listing.Description + " " + listing.Title)
	extractDraftToListing(listing.Description, listing)

	// Extract location if mentioned
	// Forum posts sometimes mention location in format like "Located in Portsmouth" or "UK - South Coast"
	locationRe := regexp.MustCompile(`(?i)(?:located?|based|moored|berthed)\s+(?:in|at)\s+([A-Z][a-z]+(?:\s+[A-Z][a-z]+)*)`)
	if locMatch := locationRe.FindStringSubmatch(listing.Description + " " + listing.Title); len(locMatch) > 1 {
		listing.Location = strings.TrimSpace(locMatch[1])
	}

	// Try to extract from title pattern: "Title - Location"
	if listing.Location == "" {
		titleLocationRe := regexp.MustCompile(`-\s+([A-Z][a-zA-Z\s,]+(?:Scotland|England|Wales|Ireland|UK|United Kingdom))`)
		if matches := titleLocationRe.FindStringSubmatch(listing.Title); len(matches) > 1 {
			listing.Location = strings.TrimSpace(matches[1])
		}
	}

	// Extract country
	if strings.Contains(strings.ToLower(listing.Location), "scotland") ||
	   strings.Contains(strings.ToLower(listing.Location), "england") ||
	   strings.Contains(strings.ToLower(listing.Location), "wales") ||
	   strings.Contains(strings.ToLower(listing.Location), "uk") {
		listing.Country = "United Kingdom"
	}

	// Extract author as broker/seller
	listing.Broker = strings.TrimSpace(s.Find(".topic-author, .author, .username, .poster").Text())

	return listing
}

// matchesCriteria checks if a listing matches the search criteria
func (mo *MoodyOwnersScraper) matchesCriteria(listing *models.Listing, criteria *models.SearchCriteria) bool {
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
