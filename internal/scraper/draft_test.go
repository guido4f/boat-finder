package scraper

import (
	"math"
	"strings"
	"testing"

	"boat-finder/internal/models"
	"github.com/PuerkitoBio/goquery"
)

// The texts are taken from real adverts.
func TestExtractDraft(t *testing.T) {
	for _, tc := range []struct {
		text    string
		lengthM float64
		want    float64 // zero for none
	}{
		{"Beam 3.99 m Draft 1.85 m Power 55 hp", 13.1, 1.85},
		{"Beam: 3.48 m | 11.42 ft Draft: 1.80 m | 5.91 ft Engine", 0, 1.80},
		{"Beam: 17' Maximum draft: 6' 5\" Hull material", 17.9, 1.956},
		{"Beam: 10’ 2” Draft: 5’ 11” Construction: GRP", 9.8, 1.803},
		{"Cabins 2 plus saloon Draught 4' 10\" Berths 4 - 7", 0, 1.473},
		{"Draft 5'4\" (1.61m) Headroom", 0, 1.626},
		{"Length 30ft draught 3ft 6 weight approx.4", 9.1, 1.067},
		{"Draught - 1.62m (5'4\")", 0, 1.62},
		{"DRAFT - - 1.60m (5'2\") DISPLACEMENT", 0, 1.60},
		{"Beam: 7.87 (25ft 9.8in) Draft: 1.30 (4ft 3.1in) Note", 0, 1.298},
		{"Draft: Max: 1.10m Keel: Deep V", 0, 1.10},
		{"a shallow draft of 1.12 meters, ideal", 0, 1.12},
		{"With her shoal draft keel (1.65m)", 0, 1.65},
		{"With her shallow 1.50 m draft, she can explore", 0, 1.50},
		{"features a 1.97-meter draft, providing", 0, 1.97},
		{"Draft (m): 1.85 Beam", 0, 1.85},
		{"Draft (ft): 5.5", 0, 1.676},
		{"Ballast: 1,600 kgMax Draft: 1.78 mConstruction", 0, 1.78},
		{"Min draft 0.9m Max draft 2.1m", 0, 2.1},
		{"Draft: 9m LOA: 13.25m Maximum Draught: 1m", 13.25, 1},
		// Not this boat's draft.
		{"Beam: 3.80 m Draft: -- Air Draft: 17.20 m", 0, 0},
		{"Air draft: 1.9 m", 0, 0},
		{"a reduced air draft of approximately 64 feet", 0, 0},
		{"Beam: 3.59 m Draft: -- Berths 6", 0, 0},
		{"Keel: Draft 6 5 External solid lead", 0, 0},
		{"Draft: 9m", 13.25, 0},
		{"overdraft of 2 m", 0, 0},
	} {
		l := &models.Listing{}
		if tc.lengthM > 0 {
			l.LengthM = &tc.lengthM
		}
		extractDraftToListing(tc.text, l)
		got := 0.0
		if l.DraftM != nil {
			got = *l.DraftM
			if math.Abs(*l.DraftFt*0.3048-got) > 0.001 {
				t.Errorf("%q: feet and metres disagree", tc.text)
			}
		}
		if math.Abs(got-tc.want) > 0.002 {
			t.Errorf("%q: got %.3f, want %.3f", tc.text, got, tc.want)
		}
	}
}

func TestSailingYachtDraftTooSmall(t *testing.T) {
	length := 10.0
	l := &models.Listing{TypeHint: "sail", LengthM: &length}
	extractDraftToListing("Maximum draft: 1'", l)
	if l.DraftM != nil {
		t.Errorf("got %v, want none", *l.DraftM)
	}
}

func TestSpacedPageText(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<body><table><tr><td>Draft</td><td>1.78 m</td></tr><tr><td>Hull</td></tr></table>
		<div class="similar-boats">Draft 2.5 m</div></body>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := spacedPageText(doc); got != "Draft 1.78 m Hull" {
		t.Errorf("got %q", got)
	}
}
