package scraper

import (
	"math"
	"net/url"
	"testing"

	"boat-finder/internal/models"
)

func TestPopulateListingLength(t *testing.T) {
	cases := []struct {
		name, title, desc string
		wantFt            float64 // 0 means no length expected
	}{
		{"labelled metres", "Hallberg-Rassy 36", "LOA 11.2m. Sloop.", 36.75},
		{"chain before LOA", "Hallberg-Rassy 36", "Delta anchor with 8m chain. LOA 11.2m. Sloop.", 36.75},
		{"tender ignored", "Westerly Oceanlord 41", "Sloop. Includes 10ft tender and outboard.", 0},
		{"tender ignored, real length kept", "Westerly Oceanlord", "41ft sloop. Includes 10ft tender.", 41},
		{"chain length label is not the boat", "Moody 38", "Chain length 30m. Length overall: 11.6m", 38.06},
		{"air draft ignored", "Bavaria 38", "Air draft 16m. Sloop", 0},
		{"feet and inches", "Moody 376", "LOA 37' 6\"", 37.5},
		{"labelled beats larger figure", "Moody 38", "Lying on a 15m pontoon. LOA: 11.6m", 38.06},
		{"length in title preferred", "Beneteau Oceanis 40 (12m)", "Mast 17m above water, 50ft of rode", 39.37},
		{"decimal not split", "Day boat 5.69 m", "", 18.67},
		{"implausible ignored", "Sail boat", "Within 500m of the marina, 3m beam", 0},
		{"lwl not taken as length", "Moody 38", "Length on waterline 9.8m. 38ft sloop.", 38},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := &models.Listing{Title: c.title, Description: c.desc}
			PopulateListingLength(l)
			if c.wantFt == 0 {
				if l.LengthFt != nil {
					t.Fatalf("got %.2fft, want no length", *l.LengthFt)
				}
				return
			}
			if l.LengthFt == nil {
				t.Fatalf("got no length, want %.2fft", c.wantFt)
			}
			if math.Abs(*l.LengthFt-c.wantFt) > 0.05 {
				t.Fatalf("got %.2fft, want %.2fft", *l.LengthFt, c.wantFt)
			}
		})
	}
}

func TestExtractBrokerPrice(t *testing.T) {
	cases := []struct {
		name, text string
		want       float64
		currency   string
	}{
		{"plain", "Moody 38, £124,950 inc VAT", 124950, "GBP"},
		{"was/now", "Was £139,950 now £124,950", 124950, "GBP"},
		{"reduced from/to", "Reduced from £139,950 to £124,950", 124950, "GBP"},
		{"was first, no now marker", "Was £139,950. Price £124,950", 124950, "GBP"},
		{"finance figure skipped", "Finance from £400 a month. £95,000", 95000, "GBP"},
		{"euro", "Asking €110.000", 110000, "EUR"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			price, currency := extractBrokerPrice(c.text)
			if price == nil {
				t.Fatalf("got no price, want %.0f", c.want)
			}
			if *price != c.want || currency != c.currency {
				t.Fatalf("got %.0f %s, want %.0f %s", *price, currency, c.want, c.currency)
			}
		})
	}
}

func TestBrokerListingMatchesSailCriteria(t *testing.T) {
	criteria := &models.SearchCriteria{BoatType: "sail", MinLengthFt: 35, MaxPrice: 130000}
	cases := []struct {
		name, title, desc string
		want              bool
	}{
		{"shaft drive and outboard tender", "Moody 38", "38ft bermudan sloop. Volvo 40hp shaft drive. Avon dinghy with 2.5hp outboard. Hardtop over the cockpit.", true},
		{"price reduced into budget", "Bavaria 38 Cruiser", "Was £139,950 now £124,950. 38ft sloop.", true},
		{"10ft tender", "Westerly Oceanlord 41", "Sloop. Includes 10ft tender.", true},
		{"genuinely too short", "Hunter 27", "27ft sloop, £20,000", false},
		{"genuinely over budget", "Hallberg-Rassy 42", "42ft cutter rig. £245,000", false},
		{"motor boat", "Princess 42", "42ft flybridge motor yacht, twin diesel. £120,000", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := listingFromBrokerText("test", "https://example.com/boats/1", c.title, c.desc)
			if got := l.Matches(criteria); got != c.want {
				t.Fatalf("Matches = %v, want %v (type=%q)", got, c.want, l.BoatType())
			}
		})
	}
}

func TestIsClosedSale(t *testing.T) {
	for text, want := range map[string]bool{
		"Moody 38 for sale - SOLD":         true,
		"Withdrawn from sale":              true,
		"Moody 38 for sale, unsold so far": false,
		"New soldered wiring loom":         false,
		"Moody 38 for sale":                false,
	} {
		if got := isClosedSale(text); got != want {
			t.Errorf("isClosedSale(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestRightboatPaginationIsFollowed(t *testing.T) {
	var index brokerSource
	for _, s := range additionalBrokerSources {
		if s.ID == "rightboat" {
			index = s
		}
	}
	idx, _ := url.Parse(index.IndexURL)
	page2, _ := url.Parse("https://www.rightboat.com/search?boat_type=sail&order=created_at_desc&page=2")
	if !isIndexPageURL(page2, idx) {
		t.Fatalf("page 2 of %s not recognised as pagination", index.IndexURL)
	}
	otherSort, _ := url.Parse("https://www.rightboat.com/search?boat_type=sail&order=price_asc&page=2")
	if isIndexPageURL(otherSort, idx) {
		t.Fatalf("a different sort order was treated as pagination")
	}
	if !isListingURL("https://www.rightboat.com/boats-for-sale/hanse/418/rb723742", index.IndexURL, index.BaseURL) {
		t.Fatalf("listing URL rejected")
	}
}

func TestParseStatedLength(t *testing.T) {
	for in, want := range map[string]float64{
		" 3.07m":  10.07,
		" 16.46m": 54.0,
		"24' 5\"": 24.42,
		"141.7m":  464.9,
		"36 ft":   36,
		"11,2 m":  36.75,
	} {
		got, ok := parseStatedLength(in)
		if !ok || math.Abs(got-want) > 0.05 {
			t.Errorf("parseStatedLength(%q) = %.2f, %v; want %.2f", in, got, ok, want)
		}
	}
}
