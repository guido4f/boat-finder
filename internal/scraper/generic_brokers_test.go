package scraper

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"boat-finder/internal/config"
	"boat-finder/internal/models"

	"github.com/PuerkitoBio/goquery"
)

func brokerSourceByID(t *testing.T, id string) brokerSource {
	t.Helper()
	for _, s := range additionalBrokerSources {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no broker source %q", id)
	return brokerSource{}
}

// collectIndex runs the link walk over one index page with no criteria, so no
// detail pages are fetched.
func collectIndex(t *testing.T, id, page string) map[string]*models.Listing {
	t.Helper()
	source := brokerSourceByID(t, id)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	indexURL, _ := url.Parse(source.IndexURL)
	run := &brokerRun{scraper: NewGenericBrokerScraper(&config.ScraperConfig{}, source), indexURL: indexURL, seen: make(map[string]bool)}
	byURL := make(map[string]*models.Listing)
	for _, l := range run.collect(context.Background(), doc, source.IndexURL) {
		byURL[l.URL] = l
	}
	return byURL
}

func checkBrokerListing(t *testing.T, got map[string]*models.Listing, link, title string, price float64, currency string, year int) {
	t.Helper()
	l, ok := got[link]
	if !ok {
		t.Fatalf("%s not collected; got %d listings", link, len(got))
	}
	if l.Title != title {
		t.Errorf("%s: title %q, want %q", link, l.Title, title)
	}
	if l.Price == nil || *l.Price != price || l.Currency != currency {
		t.Errorf("%s: price %v %s, want %.0f %s", link, l.Price, l.Currency, price, currency)
	}
	if l.Year != year {
		t.Errorf("%s: year %d, want %d", link, l.Year, year)
	}
}

// RBS Marine wraps each whole card in its link. Climbing from the link to find
// the card used to reach the grid, giving every boat the first card's price.
func TestWholeCardLinksKeepTheirOwnDetails_RBSMarine(t *testing.T) {
	card := func(slug, badge, name, price, year, length string) string {
		return `<div class="boat col-lg-3"><div class="morebox"><a href="/boat-sales/boats-for-sale/` + slug + `">
			<div class="imgplaceholder"><img src="x.jpg" alt=""></div>
			<div class="titlebox"><div class="badge">` + badge + `</div>
			<h3 class="smallpipe"><b>` + name + `</b></h3>
			<h3>Price: <b>` + price + `</b></h3><h4>Year: <b>` + year + `</b></h4>
			<h4>Length: <b>` + length + `</b></h4><h4>Location: <b>Chichester</b></h4></div></a></div></div>`
	}
	page := `<html><body><div class="row">` +
		card("hunter-19-3319001", "", "Hunter 19", "£4,995", "2023", "5.80m") +
		card("bavaria-40-cruiser-3319544", "Under offer", "Bavaria 40 Cruiser", "£89,995", "2008", "12.35m") +
		card("rodman-1170-3319528", "", "Rodman 1170", "£114,995", "2006", "11.51m") +
		`</div></body></html>`
	got := collectIndex(t, "rbsmarine", page)
	checkBrokerListing(t, got, "https://www.rbsmarine.com/boat-sales/boats-for-sale/bavaria-40-cruiser-3319544", "Bavaria 40 Cruiser", 89995, "GBP", 2008)
	checkBrokerListing(t, got, "https://www.rbsmarine.com/boat-sales/boats-for-sale/rodman-1170-3319528", "Rodman 1170", 114995, "GBP", 2006)
}

func TestWholeCardLinksKeepTheirOwnDetails_ClipperMarine(t *testing.T) {
	card := func(slug, name, price string) string {
		return `<div class="item column half"><a href="https://www.clippermarine.co.uk/boats-for-sale~boat-feed-detail~` + slug + `">
			<div class="item-mar"><div class="featured-image"><div class="bfs-listing-title">New arrival</div><img src="x.jpg"></div>
			<div class="bfs-top-text"><h3>` + name + `</h3><span class="bfs-location">Southampton</span>
			<div class="bfs-price">` + price + ` <span> inc VAT</span></div></div></div>
			<div class="items-sec"><p><b>Length:</b> 13.99 m</p><p><b>Engines:</b> 1</p></div></a></div>`
	}
	page := `<html><body><div class="grid">` +
		card("2022-Quicksilver-505~6100", "2022 Quicksilver 505", "£41,950") +
		card("2013-Bavaria-Vision-46~6019", "2013 Bavaria Vision 46", "£185,000") +
		card("2017-Axopar-37-Sun-Top~6014", "2017 Axopar 37 Sun Top", "€129,000") +
		`</div></body></html>`
	got := collectIndex(t, "clippermarine", page)
	checkBrokerListing(t, got, "https://www.clippermarine.co.uk/boats-for-sale~boat-feed-detail~2013-Bavaria-Vision-46~6019", "2013 Bavaria Vision 46", 185000, "GBP", 2013)
	checkBrokerListing(t, got, "https://www.clippermarine.co.uk/boats-for-sale~boat-feed-detail~2017-Axopar-37-Sun-Top~6014", "2017 Axopar 37 Sun Top", 129000, "EUR", 2017)
}

// A plain title link inside a card still picks up the card's details.
func TestTitleLinkStillReadsItsCard(t *testing.T) {
	page := `<html><body><ul>
		<li><a href="/boats/2011-bavaria-cruiser-36/">2011 Bavaria Cruiser 36</a><p>£63,950 Tax paid, lying Hamble</p></li>
		<li><a href="/boats/2007-hanse-400/">2007 Hanse 400</a><p>£94,995 Tax paid</p></li>
	</ul></body></html>`
	got := collectIndex(t, "parkeradams", page)
	checkBrokerListing(t, got, "https://www.parker-adams.co.uk/boats/2011-bavaria-cruiser-36/", "2011 Bavaria Cruiser 36", 63950, "GBP", 2011)
	checkBrokerListing(t, got, "https://www.parker-adams.co.uk/boats/2007-hanse-400/", "2007 Hanse 400", 94995, "GBP", 2007)
}

// Boatpoint numbers its index pages /p2, /p3. Unrecognised, they were saved as
// boats and the pages after them never crawled.
func TestBoatpointPagination(t *testing.T) {
	source := brokerSourceByID(t, "boatpoint")
	idx, _ := url.Parse(source.IndexURL)
	page2, _ := url.Parse("https://www.boatpoint.co.uk/brokerage/boats-for-sale/p2")
	if !isIndexPageURL(page2, idx) {
		t.Fatalf("%s not recognised as a page of %s", page2, source.IndexURL)
	}
	run := &brokerRun{scraper: NewGenericBrokerScraper(&config.ScraperConfig{}, source), indexURL: idx}
	if run.isListing(page2.String()) {
		t.Fatalf("page 2 treated as a listing")
	}
	if !run.isListing("https://www.boatpoint.co.uk/boats/sealine-f34-818962") {
		t.Fatalf("listing URL rejected")
	}
	// A boat whose slug happens to start with p and a number is not a page.
	other, _ := url.Parse("https://www.boatpoint.co.uk/brokerage/boats-for-sale/p2-something")
	if isIndexPageURL(other, idx) {
		t.Fatalf("%s treated as pagination", other)
	}
}

// Ancasta's footer links to "Why buy a boat with Ancasta" at a URL ending -a1,
// which has the digit a boat's URL has.
func TestSiteFurnitureLinksAreNotBoats(t *testing.T) {
	page := `<html><body><div class="links">
		<a href="https://ancasta.com/selling-a-boat/">Sell your boat</a>
		<a href="https://ancasta.com/why-buy-a-boat-with-ancasta-a1/">Why buy a boat with Ancasta</a>
	</div></body></html>`
	if got := collectIndex(t, "ancasta", page); len(got) != 0 {
		t.Fatalf("collected site pages as boats: %v", got)
	}
}
