package dedupe

import (
	"fmt"
	"testing"
	"time"

	"boat-finder/internal/models"
)

func boat(source, title string, year int, metres, price float64, country, description string) *models.Listing {
	l := &models.Listing{Source: source, Title: title, Year: year, Price: &price, Currency: "GBP",
		Country: country, Description: description, LastSeen: time.Now()}
	if metres > 0 {
		l.LengthM = &metres
	}
	return l
}

func TestGroups(t *testing.T) {
	const text = "A lovely example of this well known cruising yacht, kept ashore every winter by her owner"
	base := func() *models.Listing { return boat("a", "J Boats J109", 2003, 10.8, 78000, "United Kingdom", "") }
	stale := boat("b", "J109", 2003, 10.8, 78000, "United Kingdom", "")
	stale.LastSeen = time.Now().Add(-30 * 24 * time.Hour)

	for name, tc := range map[string]struct {
		listings []*models.Listing
		want     string // group sizes
	}{
		"same details":        {[]*models.Listing{base(), boat("b", "2003 J Boats J/109", 2003, 10.75, 78000, "", "")}, "[2]"},
		"three sites":         {[]*models.Listing{base(), boat("b", "J109", 2003, 10.8, 78000, "", ""), boat("c", "J/109", 2003, 10.8, 78000, "", "")}, "[3]"},
		"same site":           {[]*models.Listing{base(), base()}, "[1 1]"},
		"different price":     {[]*models.Listing{base(), boat("b", "J109", 2003, 10.8, 79950, "", "")}, "[1 1]"},
		"different year":      {[]*models.Listing{base(), boat("b", "J109", 2004, 10.8, 78000, "", "")}, "[1 1]"},
		"different model":     {[]*models.Listing{base(), boat("b", "J Boats J105", 2003, 10.8, 78000, "", "")}, "[1 1]"},
		"different variant":   {[]*models.Listing{boat("a", "Bavaria 40 Cruiser", 2008, 12.3, 80000, "", ""), boat("b", "Bavaria 40 Vision", 2008, 12.3, 80000, "", "")}, "[1 1]"},
		"different country":   {[]*models.Listing{base(), boat("b", "J109", 2003, 10.8, 78000, "Greece", "")}, "[1 1]"},
		"different length":    {[]*models.Listing{base(), boat("b", "J109", 2003, 12.1, 78000, "", "")}, "[1 1]"},
		"length not stated":   {[]*models.Listing{base(), boat("b", "J109", 2003, 0, 78000, "", "")}, "[1 1]"},
		"no price":            {[]*models.Listing{boat("a", "J109", 2003, 10.8, 0, "", text), boat("b", "J109", 2003, 10.8, 0, "", text)}, "[1 1]"},
		"not seen lately":     {[]*models.Listing{base(), stale}, "[1 1]"},
		"text settles it":     {[]*models.Listing{boat("a", "Malo 36", 0, 11.4, 105000, "", "For sale: "+text), boat("b", "Malo 36", 1997, 0, 105000, "Spain", text+", and more.")}, "[2]"},
		"text, other model":   {[]*models.Listing{boat("a", "Malo 36", 1997, 0, 105000, "", text), boat("b", "Malo 38", 1997, 0, 105000, "", text)}, "[1 1]"},
		"which of two":        {[]*models.Listing{base(), boat("b", "J109", 2003, 10.8, 78000, "", ""), boat("b", "J109", 2003, 10.8, 78000, "", "")}, "[1 1 1]"},
		"text picks from two": {[]*models.Listing{boat("a", "J109", 2003, 10.8, 78000, "", text), boat("b", "J109", 2003, 10.8, 78000, "", ""), boat("b", "J109", 2003, 10.8, 78000, "", text)}, "[2 1]"},
	} {
		var sizes []int
		for _, g := range Groups(tc.listings) {
			sizes = append(sizes, len(g))
		}
		if got := fmt.Sprint(sizes); got != tc.want {
			t.Errorf("%s: group sizes %s, want %s", name, got, tc.want)
		}
	}
}
