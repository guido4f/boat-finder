package scraper

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strings"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
	"github.com/PuerkitoBio/goquery"
)

// brokerSource describes a publicly accessible brokerage listings index.
// The shared parser deliberately works from rendered page text and links so it
// can cover brokers with different page templates without site-specific code.
type brokerSource struct {
	ID, Name, BaseURL, IndexURL string
}

var additionalBrokerSources = []brokerSource{
	{"vividbluemarine", "Vivid Blue Marine", "https://www.vividbluemarine.com", "https://www.vividbluemarine.com/boats-for-sale"},
	{"clarkeandcarter", "Clarke & Carter", "https://www.clarkeandcarter.co.uk", "https://www.clarkeandcarter.co.uk/boats-for-sale/"},
	{"parkeradams", "Parker Adams", "https://www.parker-adams.co.uk", "https://www.parker-adams.co.uk/yachts-for-sale/"},
	{"clippermarine", "Clipper Marine", "https://www.clippermarine.co.uk", "https://www.clippermarine.co.uk/used-boats/"},
	{"plymouthyachtsales", "Plymouth Yacht Sales", "https://plymouthyachtsales.com", "https://plymouthyachtsales.com/"},
	{"peterkeatsboats", "Peter Keats Boats", "https://peterkeatsboats.co.uk", "https://peterkeatsboats.co.uk/boats-1"},
	{"boatshed", "Boatshed", "https://boatshed.boatshed.com", "https://boatshed.boatshed.com/boats-for-sale/"},
	{"itchenorbrokerage", "Itchenor Brokerage", "https://www.itchenorbrokerage.com", "https://www.itchenorbrokerage.com/for-sale/"},
	{"ancasta", "Ancasta", "https://ancasta.com", "https://ancasta.com/yachts-for-sale/"},
	{"harbouryachts", "Harbour Yachts", "https://www.harbouryachts.co.uk", "https://www.harbouryachts.co.uk/"},
	{"yachtsnet", "Yachtsnet", "https://www.yachtsnet.co.uk", "https://www.yachtsnet.co.uk/"},
	{"boatpoint", "Boatpoint", "https://www.boatpoint.co.uk", "https://www.boatpoint.co.uk/brokerage/boats-for-sale"},
	// Rightboat's unfiltered index runs to over a thousand pages of every hull
	// type in no useful order, so the page cap saw a sliver of it. Sail only,
	// newest first, puts every recent boat inside the cap.
	{"rightboat", "Rightboat", "https://www.rightboat.com", "https://www.rightboat.com/search?boat_type=sail&order=created_at_desc"},
	{"rbsmarine", "RBS Marine", "https://www.rbsmarine.com", "https://www.rbsmarine.com/boat-sales/boats-for-sale"},
	{"davidmorrisboats", "David Morris Boats", "https://davidmorrisboats.co.uk", "https://davidmorrisboats.co.uk/"},
	{"seakers", "Seakers", "https://www.seakers.co.uk", "https://www.seakers.co.uk/"},
	{"berthon", "Berthon", "https://www.berthoninternational.com", "https://www.berthoninternational.com/"},
	{"burtonwaters", "Burton Waters", "https://www.burtonwaters.co.uk", "https://www.burtonwaters.co.uk/boats/"},
	{"inspirationmarine", "Inspiration Marine", "https://www.inspirationmarine.co.uk", "https://www.inspirationmarine.co.uk/boats-for-sale"},
	{"watersideboatsales", "Waterside Boat Sales", "https://www.watersideboatsales.com", "https://www.watersideboatsales.com/boats-for-sale/"},
}

const (
	// maxIndexPages bounds a paginated crawl. Brokers publish anything from a
	// single page to hundreds, and this reaches the end of a regional broker's
	// stock without walking a national aggregator indefinitely.
	maxIndexPages = 25
	// maxDetailFetches bounds the per-boat requests, which dominate a run's
	// time. Beyond this a boat is still reported, on index data alone.
	maxDetailFetches = 400
)

// GenericBrokerScraper collects boat links from broker indexes and parses the
// surrounding listing text. It is intended for conventional server-rendered
// listing pages; sites that require an API or browser can later get a dedicated
// adapter without changing the scraper manager.
type GenericBrokerScraper struct {
	*BaseScraper
	source brokerSource
}

func NewGenericBrokerScraper(cfg *config.ScraperConfig, source brokerSource) *GenericBrokerScraper {
	return &GenericBrokerScraper{BaseScraper: NewBaseScraper(source.Name, source.BaseURL, cfg), source: source}
}

// Scrape walks a broker's index, following the pagination links the site
// publishes. Fetching only the first page loses everything a broker has put
// behind "page 2", which on a sixteen-page index is the great majority of the
// stock.
func (s *GenericBrokerScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	indexURL, err := url.Parse(s.source.IndexURL)
	if err != nil {
		return nil, err
	}
	run := &brokerRun{scraper: s, criteria: criteria, indexURL: indexURL, seen: make(map[string]bool)}
	visited := make(map[string]bool)
	queue := []string{s.source.IndexURL}
	var listings []*models.Listing
	for len(queue) > 0 && len(visited) < maxIndexPages {
		page := queue[0]
		queue = queue[1:]
		if visited[page] {
			continue
		}
		visited[page] = true
		doc, fetchErr := s.FetchPage(ctx, page)
		if fetchErr != nil {
			// The first page failing means the source itself is unreachable. A
			// later page failing still leaves the boats already collected, so
			// it is reported and the crawl carries on.
			if len(visited) == 1 {
				return nil, fetchErr
			}
			log.Printf("%s: skipping index page %s: %v", s.Name(), page, fetchErr)
			continue
		}
		listings = append(listings, run.collect(ctx, doc, page)...)
		for _, next := range indexPageLinks(doc, page, indexURL) {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	if len(visited) > 1 {
		log.Printf("%s: scanned %d index pages", s.Name(), len(visited))
	}
	return listings, nil
}

// brokerRun carries one source's crawl state: which listings have been
// collected so far, across all of its index pages, and how many detail
// requests have been spent.
type brokerRun struct {
	scraper           *GenericBrokerScraper
	criteria          *models.SearchCriteria
	indexURL          *url.URL
	seen              map[string]bool
	detailFetches     int
	detailLimitLogged bool
}

// collect reads one index page. Structured items are taken first and the link
// walk fills in the rest: an index whose cards are images carries no anchor
// text for the walk to recognise, so on those sites the ld+json is the only
// description of what is on the page.
func (r *brokerRun) collect(ctx context.Context, doc *goquery.Document, pageURL string) []*models.Listing {
	var listings []*models.Listing
	products := make(map[string]ldProduct)
	for _, product := range jsonLDProducts(doc) {
		link := r.absolute(pageURL, product.URL)
		if link == "" || !r.isListing(link) {
			continue
		}
		if _, duplicate := products[link]; duplicate {
			continue
		}
		products[link] = product
		if r.seen[link] {
			continue
		}
		r.seen[link] = true
		listing := listingFromBrokerText(r.scraper.source.ID, link, product.Name, product.Description)
		applyLDProduct(listing, product)
		if collected := r.finish(ctx, listing); collected != nil {
			listings = append(listings, collected)
		}
	}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, ok := a.Attr("href")
		if !ok {
			return
		}
		title := cleanListingText(a.Text())
		if !isBoatListingLink(title, href) {
			return
		}
		link := r.absolute(pageURL, href)
		if link == "" || r.seen[link] || !r.isListing(link) {
			return
		}
		r.seen[link] = true
		// A link that wraps the whole card has the price, year and location
		// in its text along with the name; the card's heading is the name.
		if heading := cleanListingText(a.Find("h1, h2, h3, h4").First().Text()); heading != "" {
			title = heading
		}
		// Climb from the link to the element holding this boat's details, but
		// never into one that holds another boat as well: that is the grid,
		// and the first price and year in it belong to the first boat on the
		// page, which every listing would then be given.
		card := a
		for i := 0; i < 5; i++ {
			text := pageText(card)
			if len(text) >= len(title)+16 || card.Parent().Length() == 0 || r.holdsOtherListing(card.Parent(), pageURL, link) {
				break
			}
			card = card.Parent()
		}
		text := pageText(card)
		if text == "" || len(text) > 5000 {
			text = title
		}
		listing := listingFromBrokerText(r.scraper.source.ID, link, title, text)
		if product, found := products[link]; found {
			applyLDProduct(listing, product)
		}
		if collected := r.finish(ctx, listing); collected != nil {
			listings = append(listings, collected)
		}
	})
	return listings
}

// finish fills in what the index page left out and applies the criteria.
func (r *brokerRun) finish(ctx context.Context, listing *models.Listing) *models.Listing {
	PopulateListingLength(listing)
	if r.needsDetail(listing) {
		r.detailFetches++
		// Each of these is a separate rate-limited request, so this is the
		// slow part of a run by a wide margin. Log it, otherwise the scraper
		// looks frozen while it works through a large index.
		log.Printf("%s: fetching detail page %d (%s)", r.scraper.Name(), r.detailFetches, listing.URL)
		if detail, err := r.scraper.FetchPage(ctx, listing.URL); err == nil {
			detailText := pageText(detail.Find("body"))
			if len(detailText) > len(listing.Description) {
				listing.Description = detailText
			}
			if heading := cleanListingText(detail.Find("h1").First().Text()); heading != "" && isBadgeTitle(listing.Title) {
				listing.Title = heading
			}
			mergeBrokerFields(listing, detailText)
			// Last, so that the site's own figures win over anything inferred
			// from the text around them.
			if product, found := bestLDProduct(jsonLDProducts(detail), listing.URL); found {
				applyLDProduct(listing, product)
			}
		} else {
			log.Printf("%s: detail page %s: %v", r.scraper.Name(), listing.URL, err)
		}
	}
	if !listing.Matches(r.criteria) {
		return nil
	}
	return listing
}

// needsDetail reports whether a detail page could still add anything. A boat
// already priced out of range is not fetched: its detail page cannot bring the
// price back under budget, and on a large index every boat skipped is a
// rate-limited request saved.
func (r *brokerRun) needsDetail(listing *models.Listing) bool {
	if r.criteria == nil || r.criteria.MinLengthFt <= 0 {
		return false
	}
	if listing.LengthFt != nil && listing.Price != nil {
		return false
	}
	if r.overBudget(listing) {
		return false
	}
	if r.detailFetches >= maxDetailFetches {
		if !r.detailLimitLogged {
			r.detailLimitLogged = true
			log.Printf("%s: reached the limit of %d detail pages, later boats keep index data only", r.scraper.Name(), maxDetailFetches)
		}
		return false
	}
	return true
}

func (r *brokerRun) overBudget(listing *models.Listing) bool {
	return r.criteria.MaxPrice > 0 && listing.Price != nil &&
		strings.Contains(strings.ToUpper(listing.Currency), "GBP") &&
		*listing.Price > float64(r.criteria.MaxPrice)
}

// absolute resolves a link against the page it was found on, which for a
// relative link on page two of an index is not the same as the site root.
func (r *brokerRun) absolute(pageURL, href string) string {
	if href == "" {
		return ""
	}
	target, err := url.Parse(href)
	if err != nil {
		return ""
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		if base, err = url.Parse(r.scraper.source.BaseURL); err != nil {
			return ""
		}
	}
	resolved := base.ResolveReference(target)
	resolved.Fragment = ""
	return resolved.String()
}

// holdsOtherListing reports whether sel contains a link to a boat other than
// link.
func (r *brokerRun) holdsOtherListing(sel *goquery.Selection, pageURL, link string) bool {
	found := false
	sel.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		other := r.absolute(pageURL, href)
		if other != "" && other != link && r.isListing(other) {
			found = true
		}
		return !found
	})
	return found
}

func (r *brokerRun) isListing(link string) bool {
	if !isListingURL(link, r.scraper.source.IndexURL, r.scraper.source.BaseURL) {
		return false
	}
	parsed, err := url.Parse(link)
	if err != nil {
		return false
	}
	// Page two of the index has a number in its path like a boat does, so
	// without this it is collected, parsed and saved as a listing of its own.
	return !isIndexPageURL(parsed, r.indexURL)
}

var (
	boatLinkNoise = regexp.MustCompile(`(?i)(contact|about|privacy|cookie|login|register|finance|insurance|news|blog|sell-your|why-buy|brokerage-services|search|filter|sort|next|previous)`)
	listingIDPart = regexp.MustCompile(`[^a-zA-Z0-9]+`)
	yearRE        = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	markedPriceRE = regexp.MustCompile(`(?i)(?:£|\bGBP\b|€|\bEUR\b|\$|\bUSD\b)\s*[\d][\d,.]*(?:\s*(?:inc\.?\s*VAT|ex\.?\s*VAT))?`)
	pathDigitRE   = regexp.MustCompile(`\d`)
	// Files a broker links to alongside its boats. A listing form or a brochure
	// has a number in its path like a boat does, and is otherwise fetched and
	// parsed as one.
	nonPageRE = regexp.MustCompile(`(?i)\.(pdf|jpe?g|png|gif|webp|svg|zip|docx?|xlsx?|pptx?|csv|mp[34]|mov|css|js|json|xml|rss|ico)$`)
	// Page numbers come as /2/, /page/2/ or /p2 (Boatpoint).
	pageNumberRE = regexp.MustCompile(`^(?:page/|p)?(\d{1,4})$`)
	// Anchor text is sometimes a badge or call to action rather than the boat's
	// name, in which case the detail page heading is the better title.
	badgeTitleRE = regexp.MustCompile(`(?i)^(new|new listing|sold|under offer|for sale|reduced|view details?|more info|read more|details)$`)
	// pageQueryKeys are the parameter names that mean "a further page of these
	// same results", as opposed to a different search.
	pageQueryKeys = map[string]bool{"page": true, "paged": true, "p": true, "pg": true}
)

// minBrokerPrice is the lowest figure worth believing as a boat price. Broker
// pages are littered with smaller marked amounts - finance from £40 a month,
// mooring fees, deposits - and the first match in the page text is otherwise
// taken as the asking price.
const minBrokerPrice = 1000

// indexPageLinks returns the links on an index page that lead to further pages
// of the same index. Only links the site itself publishes are followed, and
// only in the shapes that are unambiguously pagination - /boats-for-sale/2/,
// /boats-for-sale/p2 and ?page=2 - because a page URL we invent can land on a path the site's
// robots.txt disallows, and a link carrying a filter or sort parameter is a
// different search rather than more of this one.
func indexPageLinks(doc *goquery.Document, pageURL string, index *url.URL) []string {
	current, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	var pages []string
	seen := make(map[string]bool)
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, ok := a.Attr("href")
		if !ok {
			return
		}
		target, parseErr := url.Parse(href)
		if parseErr != nil {
			return
		}
		candidate := current.ResolveReference(target)
		candidate.Fragment = ""
		link := candidate.String()
		if seen[link] || !isIndexPageURL(candidate, index) {
			return
		}
		seen[link] = true
		pages = append(pages, link)
	})
	return pages
}

// isIndexPageURL reports whether a URL is a numbered page of the given index.
func isIndexPageURL(candidate, index *url.URL) bool {
	if candidate == nil || index == nil || !strings.EqualFold(candidate.Host, index.Host) {
		return false
	}
	indexPath := strings.TrimRight(index.Path, "/")
	candidatePath := strings.TrimRight(candidate.Path, "/")
	if candidatePath == indexPath {
		// Same path, so pagination can only be in the query string, and
		// exactly one page parameter has to account for the difference.
		numbered := 0
		for key, values := range candidate.Query() {
			switch {
			case pageQueryKeys[strings.ToLower(key)] && len(values) == 1 && pageNumberRE.MatchString(values[0]):
				numbered++
			case index.Query().Get(key) == candidate.Query().Get(key):
				// A parameter the index itself carries, so this is still the
				// same search.
			default:
				return false
			}
		}
		return numbered == 1
	}
	// A path-style page sits directly below the index, as /boats-for-sale/2/.
	// An index that is the site root is excluded: every top-level path would
	// otherwise look like a page of it.
	if indexPath == "" || candidate.RawQuery != index.RawQuery {
		return false
	}
	rest := strings.TrimPrefix(candidatePath, indexPath+"/")
	return rest != candidatePath && pageNumberRE.MatchString(rest)
}

func isBoatListingLink(title, href string) bool {
	text := strings.ToLower(title + " " + href)
	if title == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(text, "mailto:") || strings.HasPrefix(text, "tel:") || boatLinkNoise.MatchString(text) {
		return false
	}
	return strings.Contains(text, "boat") || strings.Contains(text, "yacht") || strings.Contains(text, "sail") || strings.Contains(text, "motor") || strings.Contains(text, "listing") || strings.Contains(text, "stock") || (len(title) > 12 && (strings.Contains(text, "for-sale") || strings.Contains(text, "boats/")))
}

func listingFromBrokerText(source, link, title, text string) *models.Listing {
	l := &models.Listing{Source: source, URL: link, ListingID: listingIDPart.ReplaceAllString(link, "-"), Title: title, Description: text}
	l.Model = extractModel(title)
	l.Manufacturer = extractManufacturer(title)
	l.Price, l.Currency = extractBrokerPrice(text)
	if m := yearRE.FindString(text); m != "" {
		fmt.Sscanf(m, "%d", &l.Year)
	}
	PopulateListingLength(l)
	extractDraftToListing(text, l)
	return l
}

func mergeBrokerFields(l *models.Listing, text string) {
	if l.Price == nil {
		l.Price, l.Currency = extractBrokerPrice(text)
	}
	if l.Year == 0 {
		if m := yearRE.FindString(text); m != "" {
			fmt.Sscanf(m, "%d", &l.Year)
		}
	}
	if l.LengthFt == nil && l.LengthM == nil {
		l.Description += " " + text
		PopulateListingLength(l)
	}
	if l.DraftM == nil {
		extractDraftToListing(text, l)
	}
}

// extractBrokerPrice picks the asking price out of listing text. A reduced
// boat is advertised as "Was £139,950 now £124,950" or "Reduced from £139,950
// to £124,950", and the first figure on the page is then the old price: taken
// as asking, it rejects exactly the boats that have just come into budget. So a
// figure introduced as the current price wins, a figure introduced as a past
// price is passed over, and otherwise the first plausible figure stands.
func extractBrokerPrice(text string) (*float64, string) {
	var fallback *float64
	var fallbackCurrency string
	for _, loc := range markedPriceRE.FindAllStringIndex(text, -1) {
		price, currency := extractPrice(text[loc[0]:loc[1]])
		if price == nil || *price < minBrokerPrice {
			continue
		}
		before := text[max(0, loc[0]-priceContextWindow):loc[0]]
		if currentPriceRE.MatchString(before) {
			return price, currency
		}
		if previousPriceRE.MatchString(before) {
			continue
		}
		if fallback == nil {
			fallback, fallbackCurrency = price, currency
		}
	}
	return fallback, fallbackCurrency
}

// priceContextWindow is how much text before a price is read for words that
// say which price it is.
const priceContextWindow = 24

var (
	// Words that end immediately before a figure that is the current price.
	currentPriceRE = regexp.MustCompile(`(?i)\b(?:now|reduced to|to|asking(?: price)?|price now|new price|offers (?:over|around|in excess of))\s*:?\s*$`)
	// Words that end immediately before a figure that is a superseded price.
	previousPriceRE = regexp.MustCompile(`(?i)\b(?:was|previously|reduced from|from|originally|old price)\s*:?\s*$`)
)

func cleanListingText(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// pageText returns a selection's visible text with scripts, styles and site
// furniture removed. Taken raw, a page's text begins with inline JavaScript and
// tag manager snippets, so descriptions fill up with markup and every field
// ends up parsed out of the wrong part of the page - a price from a finance
// widget, a year from the copyright line.
func pageText(sel *goquery.Selection) string {
	clone := sel.Clone()
	clone.Find("script, style, noscript, iframe, nav, header, footer, form").Remove()
	// Panels of other boats - "similar boats", "related listings" - put a
	// sistership's length, price and hull type into this boat's
	// text, where they are read as its own.
	clone.Find(`[class*="similar"], [class*="related"], [id*="similar"], [id*="related"]`).Remove()
	return cleanListingText(clone.Text())
}

// isListingURL rejects the index and category pages that sit alongside real
// listings in a broker's navigation. A boat's URL carries a number - a stock
// number or the model's size - where a category is words only:
// /used/sail/dragonfly/25/51323/ is a boat, /new-boats/beneteau-sail/oceanis/
// is a browse page.
func isListingURL(absolute, indexURL, baseURL string) bool {
	trimmed := strings.TrimRight(absolute, "/")
	if trimmed == "" || trimmed == strings.TrimRight(indexURL, "/") || trimmed == strings.TrimRight(baseURL, "/") {
		return false
	}
	u, err := url.Parse(absolute)
	if err != nil {
		return false
	}
	if nonPageRE.MatchString(u.Path) {
		return false
	}
	return pathDigitRE.MatchString(u.Path)
}

func isBadgeTitle(title string) bool {
	return title == "" || badgeTitleRE.MatchString(strings.TrimSpace(title))
}
