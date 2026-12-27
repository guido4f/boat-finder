package scraper

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"boat-finder/internal/models"
	"github.com/PuerkitoBio/goquery"
)

// ldProduct is the part of a schema.org Product that describes a boat. Brokers
// running on WordPress or a listings platform publish one per boat, and it
// states plainly what page text only hints at: a detail page whose visible
// text mentions a £30,000 sistership still carries price 115000 GBP here.
type ldProduct struct {
	URL         string
	Name        string
	Description string
	Brand       string
	Price       *float64
	Currency    string
	HullType    string            // "sail" or "motor", where the site's own naming says
	Properties  map[string]string // additionalProperty, keyed by lowercased name
}

// minLDDescription is how much text a product has to carry before its own
// description is preferred over the page text around it.
const minLDDescription = 40

// ldProductTypes are the schema.org types a broker uses for a boat on offer.
var ldProductTypes = map[string]bool{
	"product":           true,
	"individualproduct": true,
	"vehicle":           true,
	"boat":              true,
}

// jsonLDProducts returns every product-like node in a document's ld+json
// blocks, in document order. Sites nest them differently - bare, inside an
// @graph, or as the items of an ItemList - so the whole tree is walked rather
// than any one shape assumed.
func jsonLDProducts(doc *goquery.Document) []ldProduct {
	var products []ldProduct
	// Matched loosely: some sites add a charset to the type attribute.
	doc.Find(`script[type*="ld+json"]`).Each(func(_ int, s *goquery.Selection) {
		var node any
		if err := json.Unmarshal([]byte(s.Text()), &node); err != nil {
			return
		}
		collectLDProducts(node, &products)
	})
	return products
}

func collectLDProducts(node any, products *[]ldProduct) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			collectLDProducts(item, products)
		}
	case map[string]any:
		if ldTypeMatches(value["@type"], ldProductTypes) {
			*products = append(*products, ldProductFrom(value))
		}
		for key, child := range value {
			// additionalProperty and offers belong to the product just read;
			// anything else may hold products of its own, such as the items of
			// an ItemList or the nodes of an @graph.
			if key == "@type" || key == "additionalProperty" || key == "offers" {
				continue
			}
			collectLDProducts(child, products)
		}
	}
}

func ldTypeMatches(node any, want map[string]bool) bool {
	for _, value := range ldSlice(node) {
		name := strings.ToLower(strings.TrimPrefix(ldString(value), "https://schema.org/"))
		if want[strings.TrimPrefix(name, "http://schema.org/")] {
			return true
		}
	}
	return false
}

func ldProductFrom(node map[string]any) ldProduct {
	product := ldProduct{
		URL:         ldString(node["url"]),
		Name:        cleanListingText(ldString(node["name"])),
		Description: cleanListingText(ldString(node["description"])),
		Properties:  make(map[string]string),
	}
	if brand, ok := node["brand"].(map[string]any); ok {
		product.Brand = cleanListingText(ldString(brand["name"]))
	} else {
		product.Brand = cleanListingText(ldString(node["brand"]))
	}
	product.Price, product.Currency = ldOfferPrice(node["offers"])
	product.HullType = ldHullType(node["image"])
	for _, property := range ldSlice(node["additionalProperty"]) {
		fields, ok := property.(map[string]any)
		if !ok {
			continue
		}
		name := strings.ToLower(cleanListingText(ldString(fields["name"])))
		value := cleanListingText(ldString(fields["value"]))
		if name != "" && value != "" {
			product.Properties[name] = value
		}
	}
	return product
}

// ldHullTypeRE matches the hull type a listing platform puts in its image
// paths, as in 1991-ovni-43s-sail-10355163-20261014012322362-4.jpg.
var ldHullTypeRE = regexp.MustCompile(`(?i)[-/](sail|power|motor)[-/]\d`)

// ldHullType reads the hull type out of a product's image paths. That is the
// site's own filing of the boat, and far steadier than counting words in the
// sales copy: a motor boat's spec table carries an empty "standing rigging"
// row, and every sailing yacht has an engine.
func ldHullType(node any) string {
	for _, image := range ldSlice(node) {
		match := ldHullTypeRE.FindStringSubmatch(ldString(image))
		if match == nil {
			continue
		}
		if strings.EqualFold(match[1], "sail") {
			return "sail"
		}
		return "motor"
	}
	return ""
}

// ldOfferPrice reads the asking price from a product's offers, which may be a
// single offer, several, or an offer that defers to a priceSpecification.
func ldOfferPrice(node any) (*float64, string) {
	for _, offer := range ldSlice(node) {
		fields, ok := offer.(map[string]any)
		if !ok {
			continue
		}
		currency := strings.ToUpper(cleanListingText(ldString(fields["priceCurrency"])))
		for _, key := range []string{"price", "lowPrice"} {
			price, textCurrency := extractPrice(ldString(fields[key]))
			if price == nil || *price < minBrokerPrice {
				continue
			}
			if currency == "" {
				currency = textCurrency
			}
			return price, currency
		}
		if price, nested := ldOfferPrice(fields["priceSpecification"]); price != nil {
			if nested == "" {
				nested = currency
			}
			return price, nested
		}
	}
	return nil, ""
}

// ldSlice treats a field that may be a single value or a list as a list, which
// schema.org allows for every property.
func ldSlice(node any) []any {
	switch value := node.(type) {
	case nil:
		return nil
	case []any:
		return value
	default:
		return []any{node}
	}
}

// ldString renders a JSON scalar as text. Numbers arrive as float64, so a
// price of 115000 has to be formatted rather than asserted to a string.
func ldString(node any) string {
	switch value := node.(type) {
	case string:
		return strings.TrimSpace(value)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	default:
		return ""
	}
}

// bestLDProduct picks the product that describes the given page. A detail page
// may also carry products for the boats in its "similar listings" strip, so a
// product is only accepted when it names this URL or is the only one there.
func bestLDProduct(products []ldProduct, pageURL string) (ldProduct, bool) {
	for _, product := range products {
		if product.URL != "" && sameListingURL(product.URL, pageURL) {
			return product, true
		}
	}
	if len(products) == 1 {
		return products[0], true
	}
	return ldProduct{}, false
}

func sameListingURL(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, "/"), strings.TrimRight(b, "/"))
}

// applyLDProduct copies a page's structured data onto a listing, overwriting
// what text parsing produced. The site states its own price and the boat's
// name here, while the text versions are inferences drawn from whichever
// figure or phrase happened to match first.
func applyLDProduct(listing *models.Listing, product ldProduct) {
	if product.Name != "" {
		listing.Title = product.Name
		if year := yearRE.FindString(product.Name); year != "" {
			fmt.Sscanf(year, "%d", &listing.Year)
		}
		// The model was derived from whatever text the index card carried,
		// which on a card that says "New Model New Build" is nonsense. Derive
		// it again from the name the site itself gives the boat.
		listing.Model = extractModel(product.Name)
	}
	if product.Price != nil {
		listing.Price, listing.Currency = product.Price, product.Currency
	}
	if product.HullType != "" {
		listing.TypeHint = product.HullType
	}
	if product.Brand != "" {
		listing.Manufacturer = product.Brand
	}
	// A product's own description is preferred even when shorter than what was
	// scraped from the page. The alternative is the whole body text, which
	// reads as junk in an email and carries the spec table of every related
	// boat in the sidebar - enough sail wording to file a motor boat as a
	// sailing yacht.
	if len(product.Description) >= minLDDescription || listing.Description == "" {
		if product.Description != "" {
			listing.Description = product.Description
		}
	}
	for name, value := range product.Properties {
		switch {
		case strings.Contains(name, "length") || name == "loa":
			setLDLength(listing, value)
		case (strings.Contains(name, "draft") || strings.Contains(name, "draught")) && !strings.Contains(name, "air"):
			extractDraftToListing("draft: "+value, listing)
		case strings.Contains(name, "keel") && listing.KeelType == "":
			listing.KeelType = value
		}
	}
	if listing.Manufacturer == "" {
		listing.Manufacturer = extractManufacturer(listing.Title)
	}
	if listing.Year == 0 {
		if year := yearRE.FindString(listing.Title); year != "" {
			fmt.Sscanf(year, "%d", &listing.Year)
		}
	}
	PopulateListingLength(listing)
}

// setLDLength reads a stated length such as "13 m" or "42 ft 8 in", reusing
// the same parser as free text so both routes agree on a boat's size. A stated
// length replaces one found in the page text, which on a detail page can just
// as easily have come from a tender, a berth or a sistership: this boat's own
// text offers both "13 m" and a 24 m figure, and only one of them is the boat.
func setLDLength(listing *models.Listing, value string) {
	feet, ok := parseStatedLength(value)
	if !ok {
		return
	}
	meters := feet / 3.280839895
	listing.LengthFt, listing.LengthM = &feet, &meters
}

// statedLengthRE reads a length a site gives in its own field: "11.2m",
// "16.46 m", "24' 5\"", "36 ft". Unlike free text, such a field names nothing
// but the boat, so no plausibility bounds apply: a 3m tender stated as 3m must
// read as 3m, or the boat counts as unknown length and passes a 35ft minimum.
var statedLengthRE = regexp.MustCompile(`(?i)(\d{1,3}(?:[.,]\d+)?)\s*(m\b|metres?\b|meters?\b|ft\b|feet\b|foot\b|')(?:\s*(\d{1,2})\s*(?:"|”|in\b))?`)

func parseStatedLength(value string) (float64, bool) {
	m := statedLengthRE.FindStringSubmatch(value)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	unit := strings.ToLower(m[2])
	if strings.HasPrefix(unit, "m") {
		return n * 3.280839895, true
	}
	if m[3] != "" {
		if inches, err := strconv.ParseFloat(m[3], 64); err == nil {
			n += inches / 12
		}
	}
	return n, true
}
