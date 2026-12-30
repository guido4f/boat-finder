package scraper

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestABYACards(t *testing.T) {
	doc := loadFixture(t, "abya_sail_index.html")
	if got := abyaLastPage(doc); got != 155 {
		t.Errorf("last page = %d, want 155", got)
	}
	l := parseABYACard(doc.Find("div.boat-search-results").First())
	if l == nil {
		t.Fatal("no listing")
	}
	if l.Title != "Elan 37" || l.ListingID != "3349321" || l.URL != "https://abya.co.uk/boat-for-sale/3349321/" ||
		l.Year != 2004 || l.Country != "Greece" || l.TypeHint != "sail" {
		t.Errorf("got %+v", l)
	}
	if l.Price == nil || *l.Price != 59000 || l.Currency != "EUR" {
		t.Errorf("price = %v %s", l.Price, l.Currency)
	}
	if l.LengthM == nil || *l.LengthM < 11.32 || *l.LengthM > 11.34 {
		t.Errorf("length = %v", l.LengthM)
	}
}

func TestABYACrawl(t *testing.T) {
	card := func(id string) string {
		return `<div class="boat-search-results"><h4><a href="/boat-for-sale/` + id + `/?page=1">Moody 38</a></h4></div>`
	}
	sold := strings.Replace(card("9"), "</h4>", "</h4><p>This boat has been sold Why not search our range</p>", 1)
	pages := map[string]string{
		"page=1&": card("1") + sold + card("2") + `<a data-page="2">2</a>`,
		"page=2&": card("2") + card("3") + `<a data-page="1">1</a>`,
	}
	fetch := func(_ context.Context, url string) (*goquery.Document, error) {
		for key, body := range pages {
			if strings.Contains(url, key) {
				return goquery.NewDocumentFromReader(strings.NewReader(body))
			}
		}
		return nil, errors.New("no such page")
	}
	s := &ABYAScraper{}
	listings, err := s.crawl(context.Background(), fetch, "sail")
	if err != nil || len(listings) != 3 {
		t.Errorf("got %d listings, err %v; want 3", len(listings), err)
	}
	delete(pages, "page=2&")
	if listings, err = s.crawl(context.Background(), fetch, "sail"); !errors.Is(err, ErrIncomplete) || len(listings) != 2 {
		t.Errorf("got %d listings, err %v; want 2 and ErrIncomplete", len(listings), err)
	}
}
