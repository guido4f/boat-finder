package main

import (
	"fmt"
	"testing"
	"time"

	"boat-finder/internal/models"
)

func TestOnePerBoat(t *testing.T) {
	now := time.Now()
	add := func(id int64, source string, price float64, sent bool) *models.Listing {
		length := 11.0
		l := &models.Listing{ID: id, Source: source, Title: "Moody 36", Year: 1980, LengthM: &length,
			Price: &price, Currency: "GBP", LastSeen: now}
		if sent {
			l.NotifiedAt = &now
		}
		return l
	}
	known := []*models.Listing{
		add(1, "a", 20000, true), add(2, "b", 20000, false), // emailed from site a
		add(3, "a", 30000, false), add(4, "b", 30000, false), // on both, not emailed
		add(5, "a", 40000, false), // on one
	}
	keep, alerted, twins := onePerBoat([]*models.Listing{known[1], known[2], known[3], known[4]}, known)
	got := fmt.Sprint(listingIDs(keep), listingIDs(alerted), listingIDs(twins))
	if got != "[3 5] [2] [4]" {
		t.Errorf("got %s", got)
	}
}
