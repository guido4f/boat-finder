package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
	"github.com/PuerkitoBio/goquery"
)

// The fixture is Apollo Duck's /boats/ index as served on 2026-11-02.
func TestApolloDuckCardReadsLength(t *testing.T) {
	f, err := os.Open("testdata/apolloduck_index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}
	ad := &ApolloDuckScraper{BrowserScraper: &BrowserScraper{baseURL: "https://www.apolloduck.com", config: &config.ScraperConfig{}}}
	cards := doc.Find("div._FeatureAdPanel")
	if cards.Length() == 0 {
		t.Fatal("fixture has no listing cards")
	}
	want := map[string]float64{ // title -> feet, as stated on the card
		"YAM 310 TAF": 10.07,
	}
	withLength := 0
	cards.Each(func(_ int, s *goquery.Selection) {
		l := ad.parseListingCard(s)
		if l == nil {
			return
		}
		if l.LengthFt != nil {
			withLength++
			if w, ok := want[l.Title]; ok && (*l.LengthFt < w-0.05 || *l.LengthFt > w+0.05) {
				t.Errorf("%s: got %.2fft, want %.2fft", l.Title, *l.LengthFt, w)
			}
		} else {
			t.Errorf("%s: no length parsed", l.Title)
		}
	})
	if withLength == 0 {
		t.Fatal("no card yielded a length")
	}
}

// The fixture is the Four Winns HD200 listing page as served on 2026-11-02.
func TestApolloDuckDetailLength(t *testing.T) {
	f, err := os.Open("testdata/apolloduck_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}
	feet, ok := ApolloDuckDetailLength(doc)
	if !ok || feet < 20.0 || feet > 20.15 { // 6.12m
		t.Fatalf("got %.2fft, %v; want 20.08ft", feet, ok)
	}
}

func loadFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// apolloduck_removed.html is a withdrawn Moody 376 listing as served on
// 2026-11-02: a 200 page of other Moody 376s.
func TestApolloDuckListingGone(t *testing.T) {
	if ApolloDuckListingGone(loadFixture(t, "apolloduck_detail.html")) {
		t.Error("live listing reported as gone")
	}
	removed := loadFixture(t, "apolloduck_removed.html")
	if !ApolloDuckListingGone(removed) {
		t.Error("removed listing not reported as gone")
	}
	blank, _ := goquery.NewDocumentFromReader(strings.NewReader("<html><body><h1>Service unavailable</h1></body></html>"))
	if ApolloDuckListingGone(blank) {
		t.Error("an error page was taken for a removed listing")
	}
	if _, ok := ApolloDuckDetailLength(removed); ok {
		t.Error("removed listing yielded a length from another boat's card")
	}
}

func newTestApolloDuck() *ApolloDuckScraper {
	return &ApolloDuckScraper{BrowserScraper: &BrowserScraper{baseURL: "https://www.apolloduck.com", config: &config.ScraperConfig{}}}
}

// apolloduck_sail_index.html is the sailing-yacht index at 100 a page as served
// on 2026-11-07. It holds 93 paid, 2 standard and 5 free adverts, one of them
// (576960) listed twice.
func TestApolloDuckReadsEveryCardType(t *testing.T) {
	ad := newTestApolloDuck()
	listings := ad.parseIndexPage(loadFixture(t, "apolloduck_sail_index.html"), map[string]bool{})
	if len(listings) != 99 {
		t.Fatalf("got %d listings, want the 99 distinct boats on 100 cards", len(listings))
	}
	byID := make(map[string]*models.Listing)
	for _, l := range listings {
		byID[l.ListingID] = l
	}
	cases := []struct {
		id, title, currency, broker string
		price                       float64
		year                        int
	}{
		{"843297", "1983 Sabre 34", "USD", "", 27900, 1983},                    // standard advert
		{"843276", "Moody 33 mk1", "GBP", "", 10400, 1978},                     // free advert
		{"840408", "1986 Moody 31 MKII", "GBP", "Clipper Marine", 15995, 1986}, // paid trade advert
	}
	for _, c := range cases {
		l := byID[c.id]
		if l == nil {
			t.Errorf("%s: not collected", c.id)
			continue
		}
		if l.Title != c.title || l.Currency != c.currency || l.Broker != c.broker || l.Year != c.year || l.Price == nil || *l.Price != c.price {
			price := 0.0
			if l.Price != nil {
				price = *l.Price
			}
			t.Errorf("%s: got %q %s%.0f %d broker %q, want %q %s%.0f %d broker %q",
				c.id, l.Title, l.Currency, price, l.Year, l.Broker, c.title, c.currency, c.price, c.year, c.broker)
		}
	}
}

// apolloduck_dealer_liberty.html is Liberty Yachts' dealer page as served on
// 2026-11-07, led by the Moody 346 the old one-page scrape missed.
func TestApolloDuckLibertyMoody346(t *testing.T) {
	listings := newTestApolloDuck().parseIndexPage(loadFixture(t, "apolloduck_dealer_liberty.html"), map[string]bool{})
	for _, l := range listings {
		if l.ListingID != "843244" {
			continue
		}
		if l.Broker != "Liberty Yachts Ltd" || l.Price == nil || *l.Price != 28500 || l.LengthFt == nil || *l.LengthFt < 37.7 || *l.LengthFt > 37.9 {
			t.Fatalf("got %+v", l)
		}
		return
	}
	t.Fatal("Moody 346 843244 not collected")
}

// indexPage builds an index page with one card per id and links to the given
// offsets, as Apollo Duck's pager does.
func indexPage(t *testing.T, ids []int, linkOffsets ...int) *goquery.Document {
	t.Helper()
	var b strings.Builder
	b.WriteString("<html><body>")
	for _, id := range ids {
		fmt.Fprintf(&b, `<div class="_FeatureAdPanel"><a href="/boat/test-boat-for-sale/%d" class="_FeatureTitle">Test boat %d</a></div>`, id, id)
	}
	for _, n := range linkOffsets {
		fmt.Fprintf(&b, `<a href="/boats-for-sale/sailing-yachts?next=%d&amp;sort=0&amp;fx=GBP&amp;limit=10&amp;cid=2">%d</a>`, n, n)
	}
	b.WriteString("</body></html>")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func pageOffset(t *testing.T, raw string) (int, bool) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Query().Has("next") {
		return 0, false
	}
	if u.Query().Get("limit") != "100" || u.Query().Get("cid") != "2" {
		t.Errorf("page URL %s lost the page size or the category", raw)
	}
	n, _ := strconv.Atoi(u.Query().Get("next"))
	return n, true
}

// A three-page index: the crawl follows it to the page that links nowhere new.
func TestApolloDuckCrawlReachesTheEnd(t *testing.T) {
	var fetched []string
	fetch := func(_ context.Context, raw string) (*goquery.Document, error) {
		fetched = append(fetched, raw)
		offset, paged := pageOffset(t, raw)
		switch {
		case !paged: // the bare index URL: ten boats and the site's pager
			return indexPage(t, []int{1, 2, 3}, 10, 20), nil
		case offset == 0:
			return indexPage(t, []int{1, 2, 3, 4}, 100), nil
		case offset == 100:
			return indexPage(t, []int{5, 6}, 0, 200), nil
		case offset == 200:
			return indexPage(t, []int{7}, 0, 100), nil // last page: links back only
		}
		t.Fatalf("unexpected fetch %s", raw)
		return nil, nil
	}
	listings, err := newTestApolloDuck().crawl(context.Background(), fetch, apolloDuckSailIndex, map[string]bool{})
	if err != nil {
		t.Fatalf("complete crawl reported %v", err)
	}
	if len(listings) != 7 || len(fetched) != 4 {
		t.Fatalf("got %d listings from %d fetches, want 7 from 4", len(listings), len(fetched))
	}
}

// A page failing part-way returns the boats so far, with an error, so the
// caller can save them without retiring the rest.
func TestApolloDuckCrawlFailurePartWay(t *testing.T) {
	fetch := func(_ context.Context, raw string) (*goquery.Document, error) {
		offset, paged := pageOffset(t, raw)
		if !paged || offset == 0 {
			return indexPage(t, []int{1, 2}, 100), nil
		}
		return nil, errors.New("HTTP 503")
	}
	listings, err := newTestApolloDuck().crawl(context.Background(), fetch, apolloDuckSailIndex, map[string]bool{})
	if err == nil || len(listings) != 2 {
		t.Fatalf("got %d listings, err %v; want 2 and an error", len(listings), err)
	}
}

// An index that never ends stops at the page limit and says so.
func TestApolloDuckCrawlPageLimit(t *testing.T) {
	fetch := func(_ context.Context, raw string) (*goquery.Document, error) {
		offset, _ := pageOffset(t, raw)
		return indexPage(t, []int{offset + 1}, offset+apolloDuckPageSize), nil
	}
	listings, err := newTestApolloDuck().crawl(context.Background(), fetch, apolloDuckSailIndex, map[string]bool{})
	if err == nil || len(listings) != apolloDuckMaxPages {
		t.Fatalf("got %d listings, err %v; want %d and an error", len(listings), err, apolloDuckMaxPages)
	}
}

// Standard and free adverts carry the price in the title; the boat's name is
// what is left.
func TestApolloDuckTitleCleaning(t *testing.T) {
	for in, want := range map[string]string{
		"For Sale: Moody 33 mk1 - £10,400": "Moody 33 mk1",
		"1983 Sabre 34 - US$27,900":        "1983 Sabre 34",
		"Moody 31 - Mark 2":                "Moody 31 - Mark 2",
		"2014 Renegade 37":                 "2014 Renegade 37",
	} {
		if got := cleanApolloDuckTitle(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
