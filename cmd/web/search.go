package main

import (
	"cmp"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"boat-finder/internal/dedupe"
	"boat-finder/internal/models"
)

// Rough sterling values, used only so that boats priced in other currencies can
// be filtered and sorted alongside the rest. The advertised price is always
// what is shown.
var toGBP = map[string]float64{"GBP": 1, "EUR": 0.87, "USD": 0.75}

// Below this a "price" is a deposit, a finance teaser or a parsing slip, so the
// boat is treated as having no stated price.
const minPlausiblePrice = 1000

// boat is a listing with the derived values searching needs. Zero means the
// advert does not say.
type boat struct {
	*models.Listing
	Adverts  []*models.Listing // one for each site carrying this boat
	Name     string
	Type     string // "sail", "motor" or ""
	GBP      float64
	Feet     float64
	Old      bool // not seen for a while, so probably sold or withdrawn
	nameText string
	fullText string
	place    string
}

func newBoat(l *models.Listing) *boat {
	b := &boat{Listing: l, Adverts: []*models.Listing{l}, Name: cleanTitle(l.Title), Type: l.BoatType()}
	if b.Name == "" {
		b.Name = "Untitled listing"
	}
	if l.Price != nil && *l.Price >= minPlausiblePrice {
		b.GBP = *l.Price * toGBP[strings.ToUpper(strings.TrimSpace(l.Currency))]
	}
	if l.LengthFt != nil {
		b.Feet = *l.LengthFt
	} else if l.LengthM != nil {
		b.Feet = *l.LengthM / 0.3048
	}
	b.nameText = normalise(b.Name + " " + l.Manufacturer + " " + l.Model)
	b.fullText = b.nameText + normalise(l.KeelType+" "+l.Broker+" "+l.Description)
	b.place = normalise(l.Location + " " + l.Country)
	return b
}

// cleanTitle drops the spec lines some brokers' pages run into the title.
func cleanTitle(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s, _, _ = strings.Cut(s, "Price:")
	return strings.Join(strings.Fields(s), " ")
}

// normalise lower-cases text and reduces it to words, each preceded by a space,
// so that " 38" finds "38ft" but not "1938".
func normalise(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) == 0 {
		return " "
	}
	return " " + strings.Join(words, " ") + " "
}

// hasWords reports whether every word of the query starts a word of the text.
func hasWords(text, query string) bool {
	for _, word := range strings.Fields(normalise(query)) {
		if !strings.Contains(text, " "+word) {
			return false
		}
	}
	return true
}

// oldAfter is how long a boat can go unseen before it is hidden. Sites that are
// no longer scraped never report their boats gone.
const oldAfter = 14 * 24 * time.Hour

// markOld flags boats left behind by the most recent scrape. Measuring from
// that rather than from now keeps the site useful if scraping stops.
func markOld(boats []*boat) {
	var latest time.Time
	for _, b := range boats {
		if b.LastSeen.After(latest) {
			latest = b.LastSeen
		}
	}
	for _, b := range boats {
		b.Old = latest.Sub(b.LastSeen) > oldAfter
	}
}

// groupBoats merges the adverts for one boat into one entry. Old adverts are
// left as they are: Groups does not match them to current ones.
func groupBoats(boats []*boat) []*boat {
	listings := make([]*models.Listing, len(boats))
	byListing := make(map[*models.Listing]*boat, len(boats))
	for i, b := range boats {
		listings[i] = b.Listing
		byListing[b.Listing] = b
	}
	var merged []*boat
	for _, g := range dedupe.Groups(listings) {
		// The fullest advert leads, and the others fill in what it leaves out.
		sort.SliceStable(g, func(i, j int) bool { return detail(g[i]) > detail(g[j]) })
		b := byListing[g[0]]
		if len(g) > 1 {
			b = mergeAdverts(g, byListing)
		}
		merged = append(merged, b)
	}
	return merged
}

func detail(l *models.Listing) int {
	n := 0
	for _, known := range []bool{l.DistanceKm != nil, l.Year > 0, l.LengthM != nil, l.DraftM != nil, l.Location != "", l.Broker != ""} {
		if known {
			n++
		}
	}
	return n
}

func mergeAdverts(g []*models.Listing, byListing map[*models.Listing]*boat) *boat {
	l := *g[0]
	for _, other := range g[1:] {
		if l.Year == 0 {
			l.Year = other.Year
		}
		if l.LengthM == nil && l.LengthFt == nil {
			l.LengthM, l.LengthFt = other.LengthM, other.LengthFt
		}
		if l.DraftM == nil {
			l.DraftM, l.DraftFt = other.DraftM, other.DraftFt
		}
		if l.DistanceKm == nil {
			l.DistanceKm = other.DistanceKm
		}
		l.KeelType = cmp.Or(l.KeelType, other.KeelType)
		l.Location = cmp.Or(l.Location, other.Location)
		l.Country = cmp.Or(l.Country, other.Country)
		l.Broker = cmp.Or(l.Broker, other.Broker)
		if len(other.Description) > len(l.Description) {
			l.Description = other.Description
		}
		if other.FirstSeen.Before(l.FirstSeen) {
			l.FirstSeen = other.FirstSeen
		}
		if other.LastSeen.After(l.LastSeen) {
			l.LastSeen = other.LastSeen
		}
	}
	b := newBoat(&l)
	b.Adverts = g
	for _, other := range g {
		o := byListing[other]
		b.Type = cmp.Or(b.Type, o.Type)
		b.nameText += o.nameText
		b.fullText += o.fullText
		b.place += o.place
	}
	return b
}

func (b *boat) on(source string) bool {
	return slices.ContainsFunc(b.Adverts, func(l *models.Listing) bool { return l.Source == source })
}

type filter struct {
	Name, Text, Place, Type, Source, Sort string
	MinPrice, MaxPrice                    float64
	MinLength, MaxLength                  float64
	MinYear, MaxYear                      float64
	MaxDraft, MaxDistance                 float64
	Days                                  float64
	Old                                   bool // keep boats not seen for a while
	Unknown                               bool // keep boats that do not state a filtered value
}

func parseFilter(q url.Values) filter {
	text := func(key string) string { return strings.TrimSpace(q.Get(key)) }
	number := func(key string) float64 {
		n, err := strconv.ParseFloat(strings.NewReplacer(",", "", "£", "", " ", "").Replace(q.Get(key)), 64)
		if err != nil || !(n > 0 && n < 1e12) {
			return 0
		}
		return n
	}
	return filter{
		Name: text("name"), Text: text("text"), Place: text("place"),
		Type: text("type"), Source: text("source"), Sort: text("sort"),
		MinPrice: number("minprice"), MaxPrice: number("maxprice"),
		MinLength: number("minlength"), MaxLength: number("maxlength"),
		MinYear: number("minyear"), MaxYear: number("maxyear"),
		MaxDraft: number("maxdraft"), MaxDistance: number("maxdistance"),
		Days: number("days"), Unknown: q.Get("unknown") == "1", Old: q.Get("old") == "1",
	}
}

// match returns whether a boat fits, and if it does, whether that is only
// because a value being filtered on is missing from the advert.
func (f filter) match(b *boat, now time.Time) (ok, unsure bool) {
	if b.Old && !f.Old {
		return false, false
	}
	if !hasWords(b.nameText, f.Name) || !hasWords(b.fullText, f.Text) || !hasWords(b.place, f.Place) {
		return false, false
	}
	if f.Source != "" && !b.on(f.Source) {
		return false, false
	}
	if f.Days > 0 && now.Sub(b.FirstSeen).Hours() > f.Days*24 {
		return false, false
	}
	if f.Type != "" {
		if b.Type == "" {
			unsure = true
		} else if b.Type != f.Type {
			return false, false
		}
	}

	ok = true
	within := func(value, low, high float64) {
		switch {
		case low == 0 && high == 0:
		case value <= 0:
			unsure = true
		case value < low || (high > 0 && value > high):
			ok = false
		}
	}
	within(b.GBP, f.MinPrice, f.MaxPrice)
	within(b.Feet, f.MinLength, f.MaxLength)
	within(float64(b.Year), f.MinYear, f.MaxYear)
	if b.DraftM != nil {
		within(*b.DraftM, 0, f.MaxDraft)
	} else {
		within(0, 0, f.MaxDraft)
	}
	if f.MaxDistance > 0 {
		if b.DistanceKm == nil {
			unsure = true
		} else if *b.DistanceKm > f.MaxDistance {
			ok = false
		}
	}
	return ok, ok && unsure
}

// search returns the matching boats in order, and how many more were left out
// only because their advert does not state a value being filtered on.
func search(boats []*boat, f filter, now time.Time) (found []*boat, omitted int) {
	for _, b := range boats {
		ok, unsure := f.match(b, now)
		if !ok {
			continue
		}
		if unsure && !f.Unknown {
			omitted++
			continue
		}
		found = append(found, b)
	}
	sortBoats(found, f.Sort)
	return found, omitted
}

func sortBoats(boats []*boat, order string) {
	var key func(*boat) (float64, bool)
	descending := false
	switch order {
	case "price", "price-desc":
		key = func(b *boat) (float64, bool) { return b.GBP, b.GBP > 0 }
		descending = order == "price-desc"
	case "length-desc":
		key = func(b *boat) (float64, bool) { return b.Feet, b.Feet > 0 }
		descending = true
	case "year-desc":
		key = func(b *boat) (float64, bool) { return float64(b.Year), b.Year > 0 }
		descending = true
	case "distance":
		key = func(b *boat) (float64, bool) {
			if b.DistanceKm == nil {
				return 0, false
			}
			return *b.DistanceKm, true
		}
	default: // newest first
		key = func(b *boat) (float64, bool) { return float64(b.FirstSeen.Unix()), true }
		descending = true
	}
	sort.SliceStable(boats, func(i, j int) bool {
		a, aKnown := key(boats[i])
		b, bKnown := key(boats[j])
		if aKnown != bKnown {
			return aKnown // boats that do not say go last, whichever the direction
		}
		if a != b {
			return (a > b) == descending
		}
		return boats[i].ID > boats[j].ID
	})
}
