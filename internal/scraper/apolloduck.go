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

const (
	// apolloDuckPageSize is how many adverts each index page is asked for. The
	// site's own links ask for ten; it serves a hundred just as readily, which
	// is a tenth of the requests for the same sweep.
	apolloDuckPageSize = 100
	// apolloDuckMaxPages bounds a single index crawl. The sailing-yacht index
	// ran to between 2,000 and 4,000 adverts in November 2026, so this leaves
	// ample room while stopping a site fault from walking on forever.
	apolloDuckMaxPages = 80
	// apolloDuckCards matches every kind of advert card. Paid, standard and
	// free adverts each have their own class; reading only the paid one
	// dropped about one boat in fourteen.
	apolloDuckCards = "div._FeatureAdPanel, div._StandardAdPanel, div._FreeAdPanel"
	// apolloDuckSailIndex is every sailing yacht on the site, newest first.
	apolloDuckSailIndex = "https://www.apolloduck.com/boats-for-sale/sailing-yachts"
	// apolloDuckAllIndex is every advert of every kind, newest first.
	apolloDuckAllIndex = "https://www.apolloduck.com/boats/"
)

// pageFetcher loads one page. The crawl takes it as a parameter so that it can
// be exercised against saved pages.
type pageFetcher func(ctx context.Context, url string) (*goquery.Document, error)

// Scrape walks each index to its end. It used to read only the first page of
// /boats/ - the ten newest adverts of every kind - so a sailing yacht posted a
// few hours before the daily run was never seen at all.
//
// A crawl that stops short still returns what it collected, together with
// ErrIncomplete, so that those boats are saved but the rest of the source is
// not retired on the strength of a partial view.
func (ad *ApolloDuckScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	var starts []string
	if len(criteria.Models) == 0 {
		starts = []string{apolloDuckIndexURL(criteria.BoatType)}
	} else {
		for _, model := range criteria.Models {
			starts = append(starts, ad.buildSearchURL(model))
		}
	}

	seen := make(map[string]bool)
	var all []*models.Listing
	var shortfall error
	for _, start := range starts {
		listings, err := ad.crawl(ctx, ad.FetchPage, start, seen)
		all = append(all, listings...)
		if err != nil {
			log.Printf("ApolloDuck: crawl of %s stopped early: %v", start, err)
			shortfall = err
		}
		if ctx.Err() != nil {
			break
		}
	}
	if shortfall != nil {
		return all, fmt.Errorf("%w: %v", ErrIncomplete, shortfall)
	}
	return all, nil
}

// apolloDuckIndexURL picks the index to sweep when no models are configured.
func apolloDuckIndexURL(boatType string) string {
	if strings.EqualFold(boatType, "sail") {
		return apolloDuckSailIndex
	}
	return apolloDuckAllIndex
}

// crawl reads one index from its first page to its last. It returns an error
// only when it did not reach the end; the listings gathered before that are
// returned either way. Boats already in seen are skipped, so overlapping
// indexes do not report a boat twice.
func (ad *ApolloDuckScraper) crawl(ctx context.Context, fetch pageFetcher, start string, seen map[string]bool) ([]*models.Listing, error) {
	log.Printf("ApolloDuck: fetching %s", start)
	doc, err := fetch(ctx, start)
	if err != nil {
		return nil, err
	}
	listings := ad.parseIndexPage(doc, seen)

	// The first page's own "next" link carries whatever the index needs - a
	// category id, a make id, a dealer id - so it is reused as the template
	// for every later page rather than building page URLs from scratch.
	template, ok := apolloDuckPageTemplate(doc, start)
	if !ok {
		log.Printf("ApolloDuck: %s has a single page, %d boats", start, len(listings))
		return listings, nil
	}

	for page := 0; page < apolloDuckMaxPages; page++ {
		if err := ctx.Err(); err != nil {
			return listings, err
		}
		offset := page * apolloDuckPageSize
		pageURL := apolloDuckPageURL(template, offset)
		doc, err := fetch(ctx, pageURL)
		if err != nil {
			return listings, fmt.Errorf("page %d (%s): %w", page+1, pageURL, err)
		}
		listings = append(listings, ad.parseIndexPage(doc, seen)...)
		if !apolloDuckHasPageAfter(doc, pageURL, offset) {
			log.Printf("ApolloDuck: reached the end of %s after %d pages, %d boats", start, page+1, len(listings))
			return listings, nil
		}
	}
	return listings, fmt.Errorf("stopped at the %d-page limit without reaching the end", apolloDuckMaxPages)
}

// parseIndexPage reads every advert card on an index page.
func (ad *ApolloDuckScraper) parseIndexPage(doc *goquery.Document, seen map[string]bool) []*models.Listing {
	var listings []*models.Listing
	cards := doc.Find(apolloDuckCards)
	cards.Each(func(_ int, s *goquery.Selection) {
		listing := ad.parseListingCard(s)
		if listing == nil || seen[listing.ListingID] {
			return
		}
		seen[listing.ListingID] = true
		listings = append(listings, listing)
	})
	if cards.Length() == 0 {
		log.Printf("ApolloDuck: WARNING - no advert cards on page (%d links containing '/boat')", doc.Find("a[href*='/boat']").Length())
	}
	return listings
}

// apolloDuckPageTemplate finds a pagination link on an index page: one that
// carries a "next" offset.
func apolloDuckPageTemplate(doc *goquery.Document, pageURL string) (*url.URL, bool) {
	var template *url.URL
	doc.Find("a[href*='next=']").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if link := apolloDuckPageLink(a, pageURL); link != nil {
			template = link
			return false
		}
		return true
	})
	return template, template != nil
}

// apolloDuckHasPageAfter reports whether the page links on to an offset beyond
// the one it shows. The last page links back to earlier pages only.
func apolloDuckHasPageAfter(doc *goquery.Document, pageURL string, offset int) bool {
	found := false
	doc.Find("a[href*='next=']").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if link := apolloDuckPageLink(a, pageURL); link != nil {
			if n, err := strconv.Atoi(link.Query().Get("next")); err == nil && n > offset {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// apolloDuckPageLink resolves a link if it is a page of the same index: same
// host and path, with a numeric "next" offset.
func apolloDuckPageLink(a *goquery.Selection, pageURL string) *url.URL {
	href, _ := a.Attr("href")
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	target, err := url.Parse(href)
	if err != nil {
		return nil
	}
	link := base.ResolveReference(target)
	if !strings.EqualFold(link.Host, base.Host) || strings.TrimRight(link.Path, "/") != strings.TrimRight(base.Path, "/") {
		return nil
	}
	if _, err := strconv.Atoi(link.Query().Get("next")); err != nil {
		return nil
	}
	link.Fragment = ""
	return link
}

// apolloDuckPageURL is the template moved to the given offset, at full page
// size.
func apolloDuckPageURL(template *url.URL, offset int) string {
	u := *template
	q := u.Query()
	q.Set("next", strconv.Itoa(offset))
	q.Set("limit", strconv.Itoa(apolloDuckPageSize))
	u.RawQuery = q.Encode()
	return u.String()
}

// buildSearchURL builds the search URL for a given model
func (ad *ApolloDuckScraper) buildSearchURL(model string) string {
	// Apollo Duck search URL format: https://www.apolloduck.com/boats/{make}/{model}
	// Example: https://www.apolloduck.com/boats/moody/37
	baseURL := apolloDuckAllIndex
	if strings.TrimSpace(model) == "" {
		return baseURL
	}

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

	// Extract title. A paid advert's title is the boat's name alone; standard
	// and free adverts put the price in it too, as "For Sale: Moody 33 mk1 -
	// £10,400", which is trimmed off.
	rawTitle := cleanListingText(s.Find("a._FeatureTitle").Text())
	if rawTitle == "" {
		rawTitle = cleanListingText(s.Find("._PanelTitle a").First().Text())
	}
	if rawTitle == "" {
		// Fallback to first link
		rawTitle = cleanListingText(s.Find("a").First().Text())
	}
	listing.Title = cleanApolloDuckTitle(rawTitle)

	// Extract manufacturer and model
	listing.Manufacturer = extractManufacturer(listing.Title)
	listing.Model = extractModelName(listing.Title, listing.Manufacturer)

	// Extract year - from its row in the spec table, else from the title
	s.Find("._PanelSpecLabel").Each(func(_ int, label *goquery.Selection) {
		if strings.Contains(strings.ToLower(label.Text()), "year") {
			if year, err := strconv.Atoi(strings.TrimSpace(label.Next().Text())); err == nil {
				listing.Year = year
			}
		}
	})
	if listing.Year == 0 {
		if m := yearRE.FindString(listing.Title); m != "" {
			listing.Year, _ = strconv.Atoi(m)
		}
	}

	// Extract price - ApolloDuck uses ._FeaturePrice, the spec table, or for
	// a free advert only the title
	priceText := s.Find("span._FeaturePrice").Text()
	if priceText == "" {
		// Try from spec table
		s.Find("._PanelSpecLabel").Each(func(i int, label *goquery.Selection) {
			if strings.Contains(strings.ToLower(label.Text()), "price") {
				priceText = label.Next().Text()
			}
		})
	}
	if strings.TrimSpace(priceText) == "" {
		if m := apolloDuckTitlePriceRE.FindStringSubmatch(rawTitle); m != nil {
			priceText = m[1]
		}
	}
	listing.Price, listing.Currency = extractPrice(priceText)

	// Extract location and length - from spec table. The length was never
	// read, which left nine in ten Apollo Duck boats with no length at all;
	// an unknown length cannot be filtered on, so dinghies, bowriders and
	// narrowboats sailed through a 35ft minimum.
	s.Find("._PanelSpecLabel").Each(func(i int, label *goquery.Selection) {
		labelText := strings.ToLower(label.Text())
		if strings.Contains(labelText, "length") {
			setLDLength(listing, strings.TrimSpace(label.Next().Text()))
		}
		if strings.Contains(labelText, "location") {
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

	// A trade advert carries the broker's logo, named in its alt text; a
	// private advert has none.
	listing.Broker = strings.TrimSpace(s.Find("._PanelDealerLogo img").First().AttrOr("alt", ""))

	return listing
}

var (
	// apolloDuckTitlePriceRE is the price a standard or free advert appends to
	// its title: "1983 Sabre 34 - US$27,900".
	apolloDuckTitlePriceRE = regexp.MustCompile(`\s+-\s+((?:£|€|US\$|\$|[A-Z]{3}\s?)\s*[\d][\d,.]*)\s*$`)
	// apolloDuckForSaleRE is the "For Sale:" a free advert's title opens with.
	apolloDuckForSaleRE = regexp.MustCompile(`(?i)^for sale:\s*`)
)

// cleanApolloDuckTitle reduces an advert title to the boat's name.
func cleanApolloDuckTitle(title string) string {
	title = apolloDuckForSaleRE.ReplaceAllString(title, "")
	return strings.TrimSpace(apolloDuckTitlePriceRE.ReplaceAllString(title, ""))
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

// ApolloDuckDetailLength reads the "Length over all" field from an Apollo Duck
// listing page, returning the boat's length in feet.
func ApolloDuckDetailLength(doc *goquery.Document) (float64, bool) {
	var feet float64
	var found bool
	doc.Find("td.featureSpecLabel").EachWithBreak(func(_ int, label *goquery.Selection) bool {
		if !strings.Contains(strings.ToLower(label.Text()), "length") {
			return true
		}
		feet, found = parseStatedLength(strings.TrimSpace(label.Next().Text()))
		return !found
	})
	return feet, found
}

// ApolloDuckListingGone reports whether an Apollo Duck listing page no longer
// shows the boat. A removed listing is not a 404: the site answers 200 with a
// page of other boats of the same model, which carries their summary cards but
// none of the listing's own spec table.
//
// Both halves are required, so an error or bot-check page - which has neither
// - is never mistaken for a sold boat.
func ApolloDuckListingGone(doc *goquery.Document) bool {
	return doc.Find("td.featureSpecLabel").Length() == 0 &&
		doc.Find("td.PanelSpecLabel").Length() > 0
}
