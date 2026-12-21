package scraper

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// theyachtmarket_sail_index.html is page 1 of the sailing-boat index as
// rendered in the browser on the server on 2026-11-07.
func TestTYMCards(t *testing.T) {
	doc := loadFixture(t, "theyachtmarket_sail_index.html")
	cards := doc.Find(tymCards)
	if cards.Length() < 50 {
		t.Fatalf("found %d cards, want a full page", cards.Length())
	}
	byID := make(map[string]bool)
	var hr352 *struct{ title, broker, country string }
	cards.Each(func(_ int, card *goquery.Selection) {
		l := parseTYMCard(card)
		if l == nil {
			t.Errorf("card %s not parsed", card.AttrOr("id", "?"))
			return
		}
		if byID[l.ListingID] {
			t.Errorf("%s collected twice", l.ListingID)
		}
		byID[l.ListingID] = true
		if strings.Contains(l.URL, "?") || !strings.HasPrefix(l.URL, tymBaseURL+"/en/boats-for-sale/") {
			t.Errorf("%s: bad URL %s", l.ListingID, l.URL)
		}
		if l.ListingID != "3319969" {
			return
		}
		// Listed at €54,500; the card's first figure is the pound price.
		if l.Price == nil || *l.Price != 45486 || l.Currency != "GBP" || l.Year != 1979 ||
			l.LengthFt == nil || *l.LengthFt < 34.5 || *l.LengthFt > 34.7 {
			t.Errorf("Hallberg Rassy 352: got %+v", l)
		}
		hr352 = &struct{ title, broker, country string }{l.Title, l.Broker, l.Location}
	})
	if hr352 == nil {
		t.Fatal("Hallberg Rassy 352 (3319969) not found")
	}
	if hr352.title != "Hallberg Rassy 352" || hr352.broker != "Schepenkring" || hr352.country != "Netherlands" {
		t.Errorf("Hallberg Rassy 352: got %+v", *hr352)
	}
	if !tymLinksToPage(doc, 2) || tymLinksToPage(doc, 4) {
		t.Error("pager: want a link to page 2 and none to page 4 from page 1")
	}
}

// The crawl walks ?page=N until the pager stops, and treats a page of no
// cards before then as a failure rather than the end.
func TestTYMCrawl(t *testing.T) {
	page := func(ids []string, next int) *goquery.Document {
		var b strings.Builder
		for _, id := range ids {
			b.WriteString(`<div class="row result" id="id` + id + `"><a class="boat-name" href="/en/boats-for-sale/x/y/id` + id + `/">X ` + id + `</a></div>`)
		}
		if next > 0 {
			b.WriteString(`<a href="?page=` + itoa(next) + `">next</a>`)
		}
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(b.String()))
		return doc
	}
	pages := map[string]*goquery.Document{
		tymSailIndex.url:             page([]string{"1", "2"}, 2),
		tymSailIndex.url + "?page=2": page([]string{"2", "3"}, 3),
		tymSailIndex.url + "?page=3": page([]string{"4"}, 0),
	}
	fetch := func(_ context.Context, u string) (*goquery.Document, error) { return pages[u], nil }
	s := &TheYachtMarketScraper{}
	listings, err := s.crawl(context.Background(), fetch, tymSailIndex, map[string]bool{})
	if err != nil || len(listings) != 4 {
		t.Fatalf("got %d listings, err %v; want 4 and no error", len(listings), err)
	}
	if listings[0].TypeHint != "sail" {
		t.Errorf("TypeHint %q, want sail", listings[0].TypeHint)
	}

	pages[tymSailIndex.url+"?page=3"] = page(nil, 0) // a challenge page
	listings, err = s.crawl(context.Background(), fetch, tymSailIndex, map[string]bool{})
	if err == nil || len(listings) != 3 {
		t.Fatalf("got %d listings, err %v; want 3 and an error", len(listings), err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// robots.txt rules are path prefixes and must be matched against the path.
func TestRobotsPath(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.theyachtmarket.com/clientframe/director.aspx?guid=x": "/clientframe/director.aspx?guid=x",
		"https://www.networkyachtbrokers.com/results/?country=GB":         "/results/?country=GB",
		"https://example.com": "/",
	} {
		if got := robotsPath(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
