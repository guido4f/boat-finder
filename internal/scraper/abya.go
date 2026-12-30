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
	abyaBaseURL = "https://abya.co.uk"
	// abyaMaxPages bounds one crawl. The sailing index ran to 155 pages of
	// twelve boats in December 2026, and the whole index to 335.
	abyaMaxPages = 500
)

var abyaBoatRE = regexp.MustCompile(`^/boat-for-sale/(\d+)/`)

// ABYAScraper reads the boat search of the Association of Brokers and Yacht
// Agents, which pools the stock of its member brokers.
type ABYAScraper struct {
	*BaseScraper
}

func NewABYAScraper(cfg *config.ScraperConfig) *ABYAScraper {
	return &ABYAScraper{BaseScraper: NewBaseScraper("ABYA", abyaBaseURL, cfg)}
}

func abyaPageURL(boatType string, page int) string {
	q := url.Values{"page": {strconv.Itoa(page)}, "currency": {"gbp"}, "lengthunit": {"feet"}}
	switch strings.ToLower(boatType) {
	case "sail":
		q.Set("sailpower", "sail")
	case "motor":
		q.Set("sailpower", "power")
	}
	return abyaBaseURL + "/boat-search/?" + q.Encode()
}

// Scrape walks the index to its end. As with Apollo Duck, a crawl that stops
// short returns what it found together with ErrIncomplete.
func (s *ABYAScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	return s.crawl(ctx, s.FetchPage, criteria.BoatType)
}

func (s *ABYAScraper) crawl(ctx context.Context, fetch pageFetcher, boatType string) ([]*models.Listing, error) {
	seen := make(map[string]bool)
	var listings []*models.Listing
	for page := 1; page <= abyaMaxPages; page++ {
		doc, err := fetch(ctx, abyaPageURL(boatType, page))
		if err != nil {
			if len(listings) == 0 {
				return nil, err
			}
			return listings, fmt.Errorf("%w: page %d: %v", ErrIncomplete, page, err)
		}
		cards := doc.Find("div.boat-search-results")
		if cards.Length() == 0 {
			// Past the end, or no longer a page this can read. Either way the
			// last page is recognised below, so this was not expected.
			return listings, fmt.Errorf("%w: page %d has no boats", ErrIncomplete, page)
		}
		cards.Each(func(_ int, card *goquery.Selection) {
			if l := parseABYACard(card); l != nil && !seen[l.ListingID] {
				seen[l.ListingID] = true
				listings = append(listings, l)
			}
		})
		if page >= abyaLastPage(doc) {
			log.Printf("ABYA: reached the end after %d pages, %d boats", page, len(listings))
			return listings, nil
		}
	}
	return listings, fmt.Errorf("%w: stopped at the %d-page limit", ErrIncomplete, abyaMaxPages)
}

// abyaLastPage is the highest page the pager offers. On the last page it only
// offers earlier ones.
func abyaLastPage(doc *goquery.Document) int {
	last := 0
	doc.Find("a[data-page]").Each(func(_ int, a *goquery.Selection) {
		if n, err := strconv.Atoi(a.AttrOr("data-page", "")); err == nil && n > last {
			last = n
		}
	})
	return last
}

func parseABYACard(card *goquery.Selection) *models.Listing {
	link := card.Find("h4 a[href]").First()
	id := abyaBoatRE.FindStringSubmatch(link.AttrOr("href", ""))
	if id == nil {
		return nil
	}
	title := cleanListingText(link.Text())
	l := &models.Listing{
		Source:       "abya",
		ListingID:    id[1],
		URL:          abyaBaseURL + "/boat-for-sale/" + id[1] + "/",
		Title:        title,
		Manufacturer: extractManufacturer(title),
		// Only the country is given. Leaving Location empty keeps it from being
		// geocoded into a distance to the middle of that country.
		Country:     cleanListingText(card.Find("h6").First().Text()),
		Description: cleanListingText(card.Find("p").First().Text()),
	}
	l.Model = extractModelName(title, l.Manufacturer)

	// Each figure is an <i> with its label in the <span> beside it.
	sold := false
	card.Find("li.spec__item").Each(func(_ int, item *goquery.Selection) {
		value := cleanListingText(item.Find("i").Text())
		switch strings.ToLower(cleanListingText(item.Find("span").Text())) {
		case "year":
			if year, err := strconv.Atoi(value); err == nil && year > 1800 {
				l.Year = year
			}
		case "metres":
			setLDLength(l, value+" m")
		case "feet":
			setLDLength(l, value+" ft")
		case "boat":
			switch strings.ToLower(value) {
			case "sail":
				l.TypeHint = "sail"
			case "power":
				l.TypeHint = "motor"
			case "sold":
				sold = true
			}
		}
	})
	if sold || strings.HasPrefix(l.Description, "This boat has been sold") {
		return nil
	}

	card.Find("span > span").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		price, currency := extractPrice(cleanListingText(s.Text()))
		if price != nil && *price >= minBrokerPrice {
			l.Price, l.Currency = price, currency
		}
		return l.Price == nil
	})
	l.KeelType = extractKeelType(l.Description + " " + l.Title)
	extractDraftToListing(l.Description, l)
	return l
}
