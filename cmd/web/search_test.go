package main

import (
	"net/url"
	"testing"
	"time"

	"boat-finder/internal/models"
)

func ptr(n float64) *float64 { return &n }

func testBoats(now time.Time) []*boat {
	var boats []*boat
	for _, l := range []*models.Listing{
		{ID: 1, Title: "Moody 38", TypeHint: "sail", Price: ptr(60000), Currency: "GBP", LengthFt: ptr(38), Year: 1990, Location: "Plymouth  UK", DistanceKm: ptr(150)},
		{ID: 2, Title: "Bavaria 38 Cruiser", TypeHint: "sail", Price: ptr(65000), Currency: "EUR", LengthM: ptr(11.6), Year: 2003, Country: "Greece"},
		{ID: 3, Title: "Princess 45", TypeHint: "motor", Price: ptr(100000), Currency: "GBP", LengthFt: ptr(45), Year: 1998},
		{ID: 4, Title: "Hallberg-Rassy 352", Description: "Built 1938? No, 1985.", Price: ptr(2), Currency: "GBP"},
	} {
		l.FirstSeen = now.Add(-time.Duration(l.ID) * 48 * time.Hour)
		boats = append(boats, newBoat(l))
	}
	return boats
}

func TestSearch(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		query   string
		want    []int64
		omitted int
	}{
		{"", []int64{1, 2, 3, 4}, 0},
		{"name=moody", []int64{1}, 0},
		{"name=38", []int64{1, 2}, 0},
		{"text=38", []int64{1, 2}, 0}, // not the 38 in 1938
		{"name=hallberg-rassy", []int64{4}, 0},
		{"type=sail", []int64{1, 2}, 1},
		{"maxprice=60,000", []int64{1, 2}, 1}, // €65,000 is under £60,000; £2 is not a price
		{"maxprice=60000&unknown=1", []int64{1, 2, 4}, 0},
		{"minlength=38.02", []int64{2, 3}, 1}, // length given only in metres
		{"place=greece", []int64{2}, 0},
		{"maxdistance=200", []int64{1}, 3},
		{"days=3", []int64{1}, 0},
		{"sort=price", []int64{2, 1, 3, 4}, 0},
		{"sort=price-desc", []int64{3, 1, 2, 4}, 0}, // unpriced last either way
		{"maxprice=nonsense&minyear=-5&maxdraft=NaN", []int64{1, 2, 3, 4}, 0},
	} {
		q, err := url.ParseQuery(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		found, omitted := search(testBoats(now), parseFilter(q), now)
		var got []int64
		for _, b := range found {
			got = append(got, b.ID)
		}
		if len(got) != len(tc.want) || omitted != tc.omitted {
			t.Errorf("%q: got %v (%d omitted), want %v (%d omitted)", tc.query, got, omitted, tc.want, tc.omitted)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%q: got %v, want %v", tc.query, got, tc.want)
				break
			}
		}
	}
}

func TestCleanTitle(t *testing.T) {
	if got := cleanTitle("Fairey  Atalanta 26Price: £4,500\nYear: 1963"); got != "Fairey Atalanta 26" {
		t.Errorf("got %q", got)
	}
}

func TestOldAdverts(t *testing.T) {
	now := time.Now()
	boats := testBoats(now)
	for i, b := range boats {
		b.LastSeen = now.AddDate(0, 0, -30-10*i) // scraping itself stopped a month ago
	}
	markOld(boats)
	if found, _ := search(boats, filter{}, now); len(found) != 2 {
		t.Errorf("got %d current boats, want 2", len(found))
	}
	if found, _ := search(boats, filter{Old: true}, now); len(found) != 4 {
		t.Errorf("got %d boats including old, want 4", len(found))
	}
}

func TestGroupBoats(t *testing.T) {
	now := time.Now()
	listing := func(id int64, source string) *models.Listing {
		return &models.Listing{ID: id, Source: source, Title: "Moody 38", Year: 1990, LengthM: ptr(11.6),
			Price: ptr(60000), Currency: "GBP", FirstSeen: now.Add(-time.Duration(id) * 24 * time.Hour), LastSeen: now}
	}
	a, b := listing(1, "abya"), listing(2, "apolloduck")
	a.DraftM = ptr(1.5)
	b.Location, b.DistanceKm = "Plymouth", ptr(150)
	boats := groupBoats([]*boat{newBoat(a), newBoat(b)})
	if len(boats) != 1 || len(boats[0].Adverts) != 2 {
		t.Fatalf("got %d boats, want one with two adverts", len(boats))
	}
	if m := boats[0]; m.ID != 2 || m.DraftM == nil || m.Location != "Plymouth" || !m.FirstSeen.Equal(b.FirstSeen) {
		t.Errorf("merged = %+v", m.Listing)
	}
	if a.Location != "" || b.DraftM != nil {
		t.Error("merging changed the adverts themselves")
	}
	for _, source := range []string{"abya", "apolloduck"} {
		if found, _ := search(boats, filter{Source: source}, now); len(found) != 1 {
			t.Errorf("not found under %s", source)
		}
	}
}
