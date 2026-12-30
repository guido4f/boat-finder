// Package dedupe recognises one boat advertised on several sites.
//
// It leans towards leaving boats apart: showing a boat twice is a nuisance,
// but merging two similar boats would hide one of them.
package dedupe

import (
	"math"
	"strings"
	"time"
	"unicode"

	"boat-finder/internal/models"
)

const (
	// minPrice is the least that counts as a real asking price.
	minPrice = 1000
	// Two adverts share their text if a run of sharedRun words from the first
	// openingWords of either appears in the other. Index pages often give only
	// the opening of the description.
	sharedRun    = 8
	openingWords = 25
	// recent is how far behind the latest sighting an advert can be and still
	// be compared. Older ones are probably for boats already sold.
	recent = 14 * 24 * time.Hour
)

type match int

const (
	different match = iota
	sameDetails
	sameText
)

type advert struct {
	*models.Listing
	name, numbers map[string]bool
	words         []string
	text          string
}

func newAdvert(l *models.Listing) *advert {
	a := &advert{Listing: l, name: map[string]bool{}, numbers: map[string]bool{}}
	title, _, _ := strings.Cut(strings.TrimSpace(l.Title), "\n")
	title, _, _ = strings.Cut(title, "Price:")
	for _, w := range nameWords(title) {
		a.name[w] = true
		if w[0] >= '0' && w[0] <= '9' {
			a.numbers[w] = true
		}
	}
	a.words = strings.FieldsFunc(strings.ToLower(l.Description), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	a.text = " " + strings.Join(a.words, " ") + " "
	return a
}

var fillerWords = map[string]bool{
	"for": true, "sale": true, "the": true, "yacht": true, "yachts": true,
	"sailing": true, "boat": true, "boats": true, "with": true, "and": true,
	"new": true, "used": true,
}

// nameWords splits a title into words and numbers, so that "J109" and "J/109"
// agree, leaving out filler and the year of build.
func nameWords(title string) []string {
	var words []string
	add := func(w string) {
		isYear := len(w) == 4 && (w[:2] == "19" || w[:2] == "20") && w[2] <= '9' && w[3] <= '9'
		if w != "" && !isYear && !fillerWords[w] {
			words = append(words, w)
		}
	}
	var current strings.Builder
	var last rune
	for _, r := range strings.ToLower(title) {
		digit, letter := r >= '0' && r <= '9', unicode.IsLetter(r)
		if (digit && unicode.IsLetter(last)) || (letter && last >= '0' && last <= '9') || (!digit && !letter) {
			add(current.String())
			current.Reset()
		}
		if digit || letter {
			current.WriteRune(r)
		}
		last = r
	}
	add(current.String())
	return words
}

func subset(a, b map[string]bool) bool {
	for w := range a {
		if !b[w] {
			return false
		}
	}
	return true
}

func sharesOpening(a, b *advert) bool {
	opening := a.words[:min(len(a.words), openingWords)]
	for i := 0; i+sharedRun <= len(opening); i++ {
		if strings.Contains(b.text, " "+strings.Join(opening[i:i+sharedRun], " ")+" ") {
			return true
		}
	}
	return false
}

// compare judges two adverts that are already known to ask the same price.
func compare(a, b *advert) match {
	if a.Source == b.Source {
		return different
	}
	if len(a.numbers) != len(b.numbers) || !subset(a.numbers, b.numbers) {
		return different
	}
	common := false
	for w := range a.name {
		common = common || b.name[w]
	}
	yearsKnown := a.Year > 0 && b.Year > 0
	if !common || (yearsKnown && (a.Year-b.Year > 1 || b.Year-a.Year > 1)) {
		return different
	}
	if sharesOpening(a, b) || sharesOpening(b, a) {
		return sameText
	}
	if !yearsKnown || a.Year != b.Year || !(subset(a.name, b.name) || subset(b.name, a.name)) {
		return different
	}
	if a.LengthM == nil || b.LengthM == nil ||
		math.Abs(*a.LengthM-*b.LengthM) > 0.02*math.Max(*a.LengthM, *b.LengthM) {
		return different
	}
	if a.Country != "" && b.Country != "" && !strings.EqualFold(a.Country, b.Country) {
		return different
	}
	return sameDetails
}

// Groups sorts listings into boats, keeping their order. Every listing is in
// exactly one group, and a group never holds two from the same source.
func Groups(listings []*models.Listing) [][]*models.Listing {
	var latest time.Time
	for _, l := range listings {
		if l.LastSeen.After(latest) {
			latest = l.LastSeen
		}
	}

	type asking struct {
		currency string
		price    int64
	}
	adverts := make([]*advert, len(listings))
	byPrice := map[asking][]int{}
	for i, l := range listings {
		if l.Price == nil || *l.Price < minPrice || latest.Sub(l.LastSeen) > recent {
			continue
		}
		adverts[i] = newAdvert(l)
		key := asking{strings.ToUpper(strings.TrimSpace(l.Currency)), int64(math.Round(*l.Price))}
		byPrice[key] = append(byPrice[key], i)
	}

	// best is an advert's closest match on another site. A tie means there is
	// no telling which one it is, so neither is used.
	type best struct {
		index int
		match match
		tied  bool
	}
	closest := make([]map[string]best, len(listings))
	consider := func(i, j int, m match) {
		if closest[i] == nil {
			closest[i] = map[string]best{}
		}
		source := listings[j].Source
		if was := closest[i][source]; m > was.match {
			closest[i][source] = best{j, m, false}
		} else if m == was.match {
			was.tied = true
			closest[i][source] = was
		}
	}
	for _, same := range byPrice {
		for n, i := range same {
			for _, j := range same[n+1:] {
				if m := compare(adverts[i], adverts[j]); m != different {
					consider(i, j, m)
					consider(j, i, m)
				}
			}
		}
	}

	group := make([]int, len(listings)) // the index of each group's first member
	members := make([][]int, len(listings))
	for i := range listings {
		group[i], members[i] = i, []int{i}
	}
	for i := range listings {
		for j := i + 1; j < len(listings) && closest[i] != nil; j++ {
			there, back := closest[i][listings[j].Source], best{}
			if closest[j] != nil {
				back = closest[j][listings[i].Source]
			}
			if there.match == different || there.tied || there.index != j || back.tied || back.index != i {
				continue
			}
			into, from := min(group[i], group[j]), max(group[i], group[j])
			if into == from || shareSource(listings, members[into], members[from]) {
				continue
			}
			for _, k := range members[from] {
				group[k] = into
			}
			members[into] = append(members[into], members[from]...)
			members[from] = nil
		}
	}

	var groups [][]*models.Listing
	for _, m := range members {
		if len(m) == 0 {
			continue
		}
		g := make([]*models.Listing, len(m))
		for n, i := range m {
			g[n] = listings[i]
		}
		groups = append(groups, g)
	}
	return groups
}

func shareSource(listings []*models.Listing, a, b []int) bool {
	for _, i := range a {
		for _, j := range b {
			if listings[i].Source == listings[j].Source {
				return true
			}
		}
	}
	return false
}
