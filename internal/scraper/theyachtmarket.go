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

const (
	tymBaseURL = "https://www.theyachtmarket.com"
	// tymMaxPages bounds one index crawl. The sailing-boat index ran to 125
	// pages of about sixty boats in November 2026.
	tymMaxPages = 200
)

// tymIndex is one of The Yacht Market's boat-type indexes. These paginate as
// ?page=N on their own path. The site's main search paginates through
// /en/boats-for-sale/search/, which its robots.txt disallows, so the type
// indexes are the only way through the stock.
type tymIndex struct {
	url, boatType string
}

var (
	tymSailIndex  = tymIndex{tymBaseURL + "/en/boats-for-sale/type/sailing-boat/", "sail"}
	tymMotorIndex = tymIndex{tymBaseURL + "/en/boats-for-sale/type/power-boats/", "motor"}
)

// TheYachtMarketScraper reads The Yacht Market's boat-type indexes. The site
// answers plain HTTP with a Cloudflare challenge, so pages are fetched in the
// browser; robots.txt is still checked before every fetch. Its broker iframes
// (/clientframe/, which is how brokers such as Liberty Yachts show their stock
// on their own sites) are disallowed and never fetched.
type TheYachtMarketScraper struct {
	*BrowserScraper
	robots *BaseScraper // robots.txt checks only; the browser does the fetching
}

func NewTheYachtMarketScraper(cfg *config.ScraperConfig) *TheYachtMarketScraper {
	return &TheYachtMarketScraper{
		BrowserScraper: NewBrowserScraper("TheYachtMarket", tymBaseURL, cfg),
		robots:         NewBaseScraper("TheYachtMarket", tymBaseURL, cfg),
	}
}

// Stop shuts down the browser and the robots checker's rate limiter.
func (s *TheYachtMarketScraper) Stop() {
	s.BrowserScraper.Stop()
	s.robots.Stop()
}

// Scrape walks each relevant index to its end. As with Apollo Duck, a crawl
// that stops short returns what it found together with ErrIncomplete.
func (s *TheYachtMarketScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	var indexes []tymIndex
	switch strings.ToLower(criteria.BoatType) {
	case "sail":
		indexes = []tymIndex{tymSailIndex}
	case "motor":
		indexes = []tymIndex{tymMotorIndex}
	default:
		indexes = []tymIndex{tymSailIndex, tymMotorIndex}
	}

	seen := make(map[string]bool)
	var all []*models.Listing
	var shortfall error
	for _, index := range indexes {
		listings, err := s.crawl(ctx, s.fetch, index, seen)
		all = append(all, listings...)
		if err != nil {
			log.Printf("TheYachtMarket: crawl of %s stopped early: %v", index.url, err)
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

func (s *TheYachtMarketScraper) fetch(ctx context.Context, pageURL string) (*goquery.Document, error) {
	if err := s.robots.checkRobots(pageURL); err != nil {
		return nil, err
	}
	return s.BrowserScraper.FetchPage(ctx, pageURL)
}

// crawl reads an index page by page until a page no longer links to the next.
// A page with no boat cards before then is a challenge page or a changed
// layout, never the end of the stock, so it stops the crawl as incomplete.
func (s *TheYachtMarketScraper) crawl(ctx context.Context, fetch pageFetcher, index tymIndex, seen map[string]bool) ([]*models.Listing, error) {
	var listings []*models.Listing
	for page := 1; page <= tymMaxPages; page++ {
		if err := ctx.Err(); err != nil {
			return listings, err
		}
		pageURL := index.url
		if page > 1 {
			pageURL += "?page=" + strconv.Itoa(page)
		}
		doc, err := fetch(ctx, pageURL)
		if err != nil {
			return listings, fmt.Errorf("page %d (%s): %w", page, pageURL, err)
		}
		cards := doc.Find(tymCards)
		if cards.Length() == 0 {
			return listings, fmt.Errorf("page %d (%s) has no boat cards: challenged, or the layout changed", page, pageURL)
		}
		cards.Each(func(_ int, card *goquery.Selection) {
			listing := parseTYMCard(card)
			if listing == nil || seen[listing.ListingID] {
				return
			}
			seen[listing.ListingID] = true
			listing.TypeHint = index.boatType
			listings = append(listings, listing)
		})
		if !tymLinksToPage(doc, page+1) {
			log.Printf("TheYachtMarket: reached the end of %s after %d pages, %d boats", index.url, page, len(listings))
			return listings, nil
		}
	}
	return listings, fmt.Errorf("stopped at the %d-page limit without reaching the end", tymMaxPages)
}

// tymCards matches one boat's result card: <div class="row result" id="id3319969">.
const tymCards = "div.result[id^='id']"

var tymIDRE = regexp.MustCompile(`/(?:id)?(\d{5,})/`)

// parseTYMCard reads a result card. Everything needed to judge a boat against
// the search is on the card, so no detail page is fetched.
func parseTYMCard(card *goquery.Selection) *models.Listing {
	link := card.Find("a.boat-name").First()
	href, ok := link.Attr("href")
	if !ok {
		return nil
	}
	// The card's own id is "id3319969". The link usually ends /id3319969/ too,
	// but a boat without a make and model has the short form /3319937/.
	id := strings.TrimPrefix(card.AttrOr("id", ""), "id")
	if _, err := strconv.Atoi(id); err != nil {
		m := tymIDRE.FindStringSubmatch(href)
		if m == nil {
			return nil
		}
		id = m[1]
	}
	u, err := url.Parse(href)
	if err != nil {
		return nil
	}
	base, _ := url.Parse(tymBaseURL)
	resolved := base.ResolveReference(&url.URL{Path: u.Path})

	listing := &models.Listing{
		Source: "theyachtmarket",
		// The bare id, as stored by earlier versions of this scraper, so
		// existing rows are updated rather than duplicated.
		ListingID: id,
		URL:       resolved.String(),
		Title:     cleanListingText(link.Text()),
		Location:  cleanListingText(card.Find(".location").First().Text()),
		Broker:    cleanListingText(card.Find("a.broker").First().Text()),
	}
	listing.Manufacturer = extractManufacturer(listing.Title)
	listing.Model = extractModel(listing.Title)
	listing.Country = extractCountry(listing.Location)

	// The first figure is the price in pounds; a boat listed in another
	// currency follows it with "Listed price €54,500 EUR".
	listing.Price, listing.Currency = extractPrice(card.Find(".pricing span").First().Text())

	// "2008 | 17.70m | Diesel | Sail"
	overview := cleanListingText(card.Find(".overview").First().Text())
	for _, field := range strings.Split(overview, "|") {
		field = strings.TrimSpace(field)
		if listing.Year == 0 && yearRE.MatchString(field) && len(field) == 4 {
			listing.Year, _ = strconv.Atoi(field)
		} else if listing.LengthFt == nil {
			setLDLength(listing, field)
		}
	}
	listing.Description = strings.TrimSpace(overview + " " + cleanListingText(card.Find(".pricing").First().Text()))
	return listing
}

// tymLinksToPage reports whether the page's pager links to page n.
func tymLinksToPage(doc *goquery.Document, n int) bool {
	want := strconv.Itoa(n)
	found := false
	doc.Find("a[href*='page=']").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		u, err := url.Parse(href)
		if err == nil && u.Query().Get("page") == want && !strings.Contains(u.Path, "/search/") {
			found = true
			return false
		}
		return true
	})
	return found
}
