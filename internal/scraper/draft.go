package scraper

import (
	"regexp"
	"strconv"
	"strings"

	"boat-finder/internal/models"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

const (
	metricPattern = `\d{1,3}(?:[.,]\d{1,3})?[\s-]*(?:cm|metres?|meters?|mtrs?|m)(?:\b|(?-i:[A-Z]))`
	feetPattern   = `\d{1,2}(?:\.\d+)?\s*(?:ft|feet|foot|['’′])\.?(?:\s*\d{1,2}(?:\.\d+)?\s*(?:inches|ins?\b|["”″]|''|’’)?)?`
	valuePattern  = `(` + metricPattern + `|` + feetPattern + `)`
)

var (
	// draftLabelRE is a draft followed by its figure: "Draft: 1.85 m",
	// "Draught 5' 6\"", "Draft (max) - 2.1m", "draft of 1.12 meters". A figure
	// with no unit is passed over in favour of the one in brackets after it:
	// "Draft: 1.30 (4ft 3.1in)".
	draftLabelRE = regexp.MustCompile(`(?i)\b(air|bridge|min(?:imum)?\.?|max(?:imum)?\.?)?[\s-]*\bdra(?:ft|ught)\b` +
		`[\s:.~=|–—-]*(?:\(?(?:max(?:imum)?|approx(?:imately)?|of|is|keel)\b\.?\)?[\s:.~=|–—-]*)?\(?(?:\d+(?:\.\d+)?\s*\()?` + valuePattern)
	// draftUnitRE has the unit in the label: "Draft (m): 1.85".
	draftUnitRE = regexp.MustCompile(`(?i)\b(air|bridge)?[\s-]*\bdra(?:ft|ught)\s*\(?\b(m|metres|meters|ft|feet)\b\)?[\s:]*(\d{1,2}(?:\.\d+)?)`)
	// draftProseRE has the figure first: "her shallow 1.50 m draft". It needs
	// the lead-in word, because in a spec table the figure before "Draft" is
	// the beam.
	draftProseRE = regexp.MustCompile(`(?i)\b(?:a|her|with|only|just|shallow|shoal|deep)\s+(?:[a-z]+\s+)?` + valuePattern + `[\s-]*(?:shoal|shallow|deep)?[\s-]*dra(?:ft|ught)\b`)

	metricValueRE = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?)[\s-]*(cm|m)`)
	feetValueRE   = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(?:ft|feet|foot|['’′])\.?(?:\s*(\d+(?:\.\d+)?))?`)
)

// extractDraftToListing reads a boat's draft out of advert text. Figures that
// cannot be this boat's draft are passed over for the next one: adverts carry
// typing slips such as a 13m motor yacht drawing 9m.
func extractDraftToListing(text string, listing *models.Listing) {
	var stated, others []float64
	for _, m := range draftLabelRE.FindAllStringSubmatch(text, -1) {
		qualifier := strings.ToLower(m[1])
		value, ok := parseDraftValue(m[2])
		switch {
		case !ok || qualifier == "air" || qualifier == "bridge" || strings.HasPrefix(qualifier, "min"):
		case strings.HasPrefix(qualifier, "max"):
			// With a lifting keel this is the figure with the keel down.
			stated = append(stated, value)
		default:
			others = append(others, value)
		}
	}
	for _, m := range draftUnitRE.FindAllStringSubmatch(text, -1) {
		if m[1] != "" {
			continue
		}
		unit := "m"
		if strings.HasPrefix(strings.ToLower(m[2]), "f") {
			unit = "ft"
		}
		if value, ok := parseDraftValue(m[3] + unit); ok {
			others = append(others, value)
		}
	}
	for _, m := range draftProseRE.FindAllStringSubmatch(text, -1) {
		if value, ok := parseDraftValue(m[1]); ok {
			others = append(others, value)
		}
	}
	for _, meters := range append(stated, others...) {
		if plausibleDraft(meters, listing) {
			feet := meters / 0.3048
			listing.DraftM, listing.DraftFt = &meters, &feet
			return
		}
	}
}

func parseDraftValue(s string) (float64, bool) {
	if m := metricValueRE.FindStringSubmatch(s); m != nil {
		n, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
		if strings.EqualFold(m[2], "cm") {
			n /= 100
		}
		return n, err == nil
	}
	if m := feetValueRE.FindStringSubmatch(s); m != nil {
		feet, err := strconv.ParseFloat(m[1], 64)
		if inches, inchErr := strconv.ParseFloat(m[2], 64); inchErr == nil && inches < 12 {
			feet += inches / 12
		}
		return feet * 0.3048, err == nil
	}
	return 0, false
}

func plausibleDraft(meters float64, listing *models.Listing) bool {
	if meters < 0.15 || meters > 6 {
		return false
	}
	length := 0.0
	if listing.LengthM != nil {
		length = *listing.LengthM
	} else if listing.LengthFt != nil {
		length = *listing.LengthFt * 0.3048
	}
	if length <= 0 {
		return true
	}
	if listing.BoatType() == "sail" && meters < 0.04*length {
		return false
	}
	return meters <= 0.35*length
}

// spacedPageText is a page's visible text with a space between elements, which
// pageText does not promise: table cells otherwise run together as
// "Draft1.78 mConstruction".
func spacedPageText(doc *goquery.Document) string {
	body := doc.Find("body").Clone()
	body.Find("script, style, noscript, iframe, nav, form").Remove()
	body.Find(`[class*="similar"], [class*="related"], [id*="similar"], [id*="related"]`).Remove()
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
			sb.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range body.Nodes {
		walk(n)
	}
	return cleanListingText(sb.String())
}
