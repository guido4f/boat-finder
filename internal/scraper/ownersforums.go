package scraper

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
	"github.com/PuerkitoBio/goquery"
)

// OwnersForumScraper reads public sale-topic indexes from make-specific owner communities.
type OwnersForumScraper struct {
	*BaseScraper
	source   string
	indexURL string
}

func NewOwnersForumScraper(cfg *config.ScraperConfig, name, source, baseURL, indexURL string) *OwnersForumScraper {
	return &OwnersForumScraper{BaseScraper: NewBaseScraper(name, baseURL, cfg), source: source, indexURL: indexURL}
}

func (s *OwnersForumScraper) Scrape(ctx context.Context, criteria *models.SearchCriteria) ([]*models.Listing, error) {
	doc, err := s.FetchPage(ctx, s.indexURL)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var listings []*models.Listing
	doc.Find("a[href]").Each(func(_ int, link *goquery.Selection) {
		title := strings.TrimSpace(link.Text())
		href, ok := link.Attr("href")
		if !ok || title == "" || !isBoatSaleTopic(title) {
			return
		}
		u, err := url.Parse(href)
		if err != nil {
			return
		}
		base, _ := url.Parse(s.baseURL)
		absolute := base.ResolveReference(u).String()
		if seen[absolute] {
			return
		}
		seen[absolute] = true
		card := link.Parent()
		text := strings.TrimSpace(card.Text())
		for i := 0; i < 4 && len(text) < len(title)+25; i++ {
			card = card.Parent()
			text = strings.TrimSpace(card.Text())
		}
		if len(text) > 4000 {
			text = title
		}
		if text == "" {
			text = title
		}
		if isClosedSale(text) {
			return
		}
		listing := &models.Listing{Source: s.source, URL: absolute, ListingID: forumListingID(absolute), Title: title, Description: text}
		listing.Model = extractModel(title)
		listing.Manufacturer = extractManufacturer(title)
		listing.Price, listing.Currency = extractPrice(title + " " + text)
		PopulateListingLength(listing)
		if criteria != nil && criteria.MinLengthFt > 0 && listing.LengthFt == nil {
			if detail, detailErr := s.FetchPage(ctx, absolute); detailErr == nil {
				listing.Description = pageText(detail.Find("body"))
				PopulateListingLength(listing)
			}
		}
		if listing.Matches(criteria) {
			listings = append(listings, listing)
		}
	})
	return listings, nil
}

func isBoatSaleTopic(title string) bool {
	t := strings.ToLower(title)
	for _, term := range []string{"for sale", "for-sale", "selling", "boat for sale", "yacht for sale"} {
		if strings.Contains(t, term) {
			return true
		}
	}
	return false
}

// closedSaleRE matches a topic marked as sold or withdrawn. It is matched on
// whole words: a bare substring test dropped any advert that mentioned
// "unsold" or "soldered" anywhere in its text.
var closedSaleRE = regexp.MustCompile(`(?i)\b(?:sold|withdrawn|no longer available)\b`)

func isClosedSale(text string) bool {
	return closedSaleRE.MatchString(text)
}

func forumListingID(link string) string {
	if u, err := url.Parse(link); err == nil && u.Path != "" {
		return strings.Trim(strings.ReplaceAll(u.Path, "/", "-"), "-")
	}
	return fmt.Sprintf("%x", link)
}

// The leading guard stops a number being read out of the tail of a decimal.
// A word boundary sits happily between "." and a digit, so "5.69 m" was taken
// as 69 metres - which is how a 19ft day boat came to be listed at 226ft and
// sailed past a 35ft minimum. Metres are matched from one digit up for the
// same reason: a 5.69m boat has to parse as 5.69m, not as something else.
var (
	lengthFeetRE   = regexp.MustCompile(`(?i)(?:^|[^\d.,])(?:loa\s*[:=]?\s*)?(\d{2}(?:\.\d+)?)\s*(?:ft|feet|foot)\b`)
	lengthPrimeRE  = regexp.MustCompile(`(?i)(?:^|[^\d.,])(?:loa\s*[:=]?\s*)?(\d{2})(?:\s*'\s*(\d{1,2})\s*(?:\"|”)?|\s*')`)
	lengthMetersRE = regexp.MustCompile(`(?i)(?:^|[^\d.,])(?:loa\s*[:=]?\s*)?(\d{1,2}(?:\.\d+)?)\s*(?:m|metres|meters)\b`)
)

// PopulateListingLength extracts a boat's own length from its title or
// description.
//
// Listing text names plenty of lengths that are not the boat's - a 10ft
// tender, 8m of anchor chain, a 16m air draft, a sistership in a "similar
// boats" panel - and taking the first one found rejected real 38-footers as
// too short. So a figure labelled as the length (LOA, length overall) wins
// outright; figures beside an accessory or another dimension are ignored; and
// of what remains the largest is taken, title before description. An
// overestimate only costs a boat that turns out too small, whereas an
// underestimate silently loses one that fits.
func PopulateListingLength(listing *models.Listing) {
	if listing == nil || listing.LengthFt != nil || listing.LengthM != nil {
		return
	}
	feet, found := bestLength(listing.Title)
	if !found {
		feet, found = bestLength(listing.Title + " " + listing.Description)
	}
	if !found {
		return
	}
	meters := feet / 3.280839895
	listing.LengthFt = &feet
	listing.LengthM = &meters
}

// Bounds on a figure believable as a cruising boat's overall length.
const (
	minPlausibleLengthFt = 16
	maxPlausibleLengthFt = 130
)

var (
	// lengthLabelRE matches a label ending right before a length figure.
	// "Length" alone counts, but not "length on waterline" or "LWL".
	lengthLabelRE = regexp.MustCompile(`(?i)(?:\bloa|\blength overall|\boverall length|\blength o\.?a\.?|\bhull length|\blength)\s*(?:\((?:m|ft|metres|feet)\))?\s*[:=\-]?\s*(?:approx\.?\s*)?$`)
	// notBoatLengthRE matches the words that mark a figure as some other
	// dimension or a piece of equipment rather than the boat itself.
	// otherLengthLabelRE matches a length label that belongs to something
	// else: "chain length 30m", "tender LOA 2.9m".
	otherLengthLabelRE = regexp.MustCompile(`(?i)\b(?:tender|dinghy|rib|chain|rode|warp|anchor|cable|rope|line|hose|pole|boom|mast|spar|berth|pontoon|mooring|trailer|cockpit|bowsprit|waterline)\s+(?:loa|length)\b[^.;]*$`)
	notBoatLengthRE    = regexp.MustCompile(`(?i)\b(?:tender|dinghy|rib|chain|rode|warp|anchor|cable|rope|line|lines|hose|pole|boom|mast|spar|beam|draft|draught|air draft|waterline|lwl|headroom|berth|bunk|pontoon|mooring|trailer|cockpit|saloon|cabin|bowsprit|sail|sails)\b`)
)

// lengthContextWindow is how much text either side of a figure is read to
// decide what the figure measures.
const lengthContextWindow = 24

// bestLength returns the boat's length in feet from text, following the
// preference order described on PopulateListingLength.
func bestLength(text string) (float64, bool) {
	best, found := 0.0, false
	for _, re := range []*regexp.Regexp{lengthMetersRE, lengthPrimeRE, lengthFeetRE} {
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			feet, ok := lengthMatchFeet(re, text, m)
			if !ok || feet < minPlausibleLengthFt || feet > maxPlausibleLengthFt {
				continue
			}
			numStart, matchEnd := m[2], m[1]
			before := text[max(0, numStart-lengthContextWindow):numStart]
			if lengthLabelRE.MatchString(before) && !otherLengthLabelRE.MatchString(before) {
				return feet, true
			}
			// The words nearest the figure say what it measures: "10ft
			// tender", "chain: 8m", "air draft 16m".
			after := text[matchEnd:min(len(text), matchEnd+lengthContextWindow/2)]
			nearBefore := text[max(0, numStart-lengthContextWindow/2):numStart]
			if notBoatLengthRE.MatchString(nearBefore) || notBoatLengthRE.MatchString(after) {
				continue
			}
			if feet > best {
				best, found = feet, true
			}
		}
	}
	return best, found
}

// lengthMatchFeet converts one match of a length pattern to feet.
func lengthMatchFeet(re *regexp.Regexp, text string, m []int) (float64, bool) {
	value, err := strconv.ParseFloat(text[m[2]:m[3]], 64)
	if err != nil {
		return 0, false
	}
	switch re {
	case lengthMetersRE:
		return value * 3.280839895, true
	case lengthPrimeRE:
		if len(m) > 5 && m[4] >= 0 {
			if inches, err := strconv.ParseFloat(text[m[4]:m[5]], 64); err == nil {
				value += inches / 12
			}
		}
		return value, true
	default:
		return value, true
	}
}
