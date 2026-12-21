package models

import "time"

// Listing represents a boat listing
type Listing struct {
	ID           int64  `json:"id"`
	ListingID    string `json:"listing_id"` // Unique ID from source site
	Source       string `json:"source"`     // e.g., "yachtworld", "apolloduck"
	URL          string `json:"url"`
	Title        string `json:"title"`
	Manufacturer string `json:"manufacturer"` // Boat manufacturer/make
	Model        string `json:"model"`
	Year         int    `json:"year"`

	// Physical specifications
	LengthFt *float64 `json:"length_ft"` // Length in feet
	LengthM  *float64 `json:"length_m"`  // Length in meters
	DraftFt  *float64 `json:"draft_ft"`  // Draft in feet
	DraftM   *float64 `json:"draft_m"`   // Draft in meters
	KeelType string   `json:"keel_type"` // Keel type (e.g., "Scheel keel")
	// TypeHint is "sail" or "motor" where the source files the boat as one or
	// the other itself. Not stored: it is a parsing detail, used while
	// deciding whether a listing matches.
	TypeHint string `json:"-"`

	// Price
	Price    *float64 `json:"price"`
	Currency string   `json:"currency"`

	// Location
	Country    string   `json:"country"`
	Location   string   `json:"location"`
	Latitude   *float64 `json:"latitude"`    // GPS latitude
	Longitude  *float64 `json:"longitude"`   // GPS longitude
	DistanceKm *float64 `json:"distance_km"` // Distance from Swanage in km

	// Description and contact
	Description string `json:"description"`
	Broker      string `json:"broker"`
	Contact     string `json:"contact"`

	// Metadata
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	IsActive  bool      `json:"is_active"`
	// NotifiedAt is when this boat was emailed, nil until then. A boat is
	// emailed the first run it matches the search, which need not be the run
	// it was first seen on: its price may drop into budget later, or an
	// earlier email may have failed to send.
	NotifiedAt *time.Time `json:"notified_at"`
}

// SearchCriteria defines what we're looking for
type SearchCriteria struct {
	Models      []string // e.g., ["Moody 376", "Moody 38"]
	BoatType    string   // "sail", "motor", or "" for no preference
	MinLengthFt float64  // zero means no minimum length
	MaxPrice    int      // maximum price in GBP; zero means no price ceiling
	KeelTypes   []string // e.g., ["Scheel", "shallow draft"]
	MaxDraft    float64  // in meters
	MinYear     int
	MaxYear     int
	Locations   []string
}

// Matches checks if a listing matches the search criteria
func (l *Listing) Matches(criteria *SearchCriteria) bool {
	// If no criteria, everything matches
	if criteria == nil {
		return true
	}

	// Check model - must match at least one if specified
	if len(criteria.Models) > 0 {
		modelMatch := false
		for _, model := range criteria.Models {
			if containsIgnoreCase(l.Title, model) || containsIgnoreCase(l.Model, model) {
				modelMatch = true
				break
			}
		}
		if !modelMatch {
			return false
		}
	}
	// Check hull type. Listings whose text does not say either way are kept:
	// a thin description should not silently drop a boat that may well be a
	// sailing yacht.
	if criteria.BoatType != "" {
		if boatType := l.BoatType(); boatType != "" && boatType != criteria.BoatType {
			return false
		}
	}

	// Length and price are both frequently unparseable from a broker's page, so
	// an unknown value is never grounds for rejection: a boat is only dropped
	// when its length is known and too short, or its price is known, in GBP,
	// and over budget. Scraping gaps are common and silent; losing a real boat
	// to one is worse than seeing a boat that turns out not to fit.
	if criteria.MinLengthFt > 0 {
		lengthFt := l.LengthFt
		if lengthFt == nil && l.LengthM != nil {
			converted := *l.LengthM * 3.280839895
			lengthFt = &converted
		}
		if lengthFt != nil && *lengthFt < criteria.MinLengthFt {
			return false
		}
	}
	if criteria.MaxPrice > 0 && l.Price != nil {
		// The ceiling is denominated in GBP, so it applies directly only to a
		// GBP price. A price in another currency is kept rather than converted
		// at a rate that would silently go stale.
		if containsIgnoreCase(l.Currency, "GBP") && *l.Price > float64(criteria.MaxPrice) {
			return false
		}
		// A foreign price far above the ceiling is over budget whatever the
		// rate, and international indexes carry plenty of them. The multiple
		// is deliberately loose and only the currencies that stay within it
		// against sterling are judged this way: a price in krone or yen is
		// left alone, since a large number there can still be a small sum.
		for _, ceiling := range currencyCeilings {
			if containsIgnoreCase(l.Currency, ceiling.code) && *l.Price > ceiling.multiple*float64(criteria.MaxPrice) {
				return false
			}
		}
	}

	// Check keel type - only if criteria specified
	if len(criteria.KeelTypes) > 0 {
		keelMatch := false
		searchIn := l.Description + " " + l.KeelType + " " + l.Title
		for _, keelType := range criteria.KeelTypes {
			if containsIgnoreCase(searchIn, keelType) {
				keelMatch = true
				break
			}
		}
		if !keelMatch {
			return false
		}
	}

	// Check draft if specified - zero means no draft limit
	if criteria.MaxDraft > 0 && l.DraftM != nil && *l.DraftM > criteria.MaxDraft {
		return false
	}

	// Check year
	if l.Year > 0 {
		if criteria.MinYear > 0 && l.Year < criteria.MinYear {
			return false
		}
		if criteria.MaxYear > 0 && l.Year > criteria.MaxYear {
			return false
		}
	}

	return true
}

// currencyCeilings holds, per currency, how far above a sterling ceiling a
// price has to be before no plausible exchange rate could bring it under.
// Both of these have traded between roughly 1.0 and 1.5 to the pound for
// decades, so twice the ceiling leaves a wide margin for error.
var currencyCeilings = []struct {
	code     string
	multiple float64
}{
	{"EUR", 2},
	{"USD", 2},
}

// Markers that distinguish a sailing yacht from a motor boat. Terms common to
// both - "engine", "cruiser", "cabin", "yacht" - are deliberately absent: a
// sailing yacht has an auxiliary engine and brokers call everything a cruiser.
var (
	sailMarkers = []string{
		"sailing yacht", "sailing boat", "sail boat", "sailboat", "sailing cruiser",
		"sloop", "ketch", "yawl", "cutter rig", "schooner", "gaff rig", "bermudan",
		"masthead", "fractional rig", "mainsail", "genoa", "spinnaker", "headsail",
		// "rigging" alone is left out: it is subsumed by "standing rigging"
		// below, so a page naming that once scored two sail markers for it,
		// and brokers list standing rigging as an empty row in the spec table
		// of a motor boat.
		"furling", "bilge keel", "fin keel", "wing keel", "lifting keel",
		"swing keel", "scheel keel", "long keel", "twin keel", "centreboard",
		"daggerboard", "trimaran", "sail area", "standing rigging", "boom",
	}
	motorMarkers = []string{
		"motor yacht", "motor boat", "motorboat", "motor cruiser", "power boat",
		"powerboat", "flybridge", "fly bridge", "sports cruiser", "sportsfisher",
		"sport fisher", "sportfish", "express cruiser", "cabin cruiser",
		// "outboard", "shaft drive", "hardtop" and "wheelhouse" are left out:
		// a sailing yacht's tender has an outboard, its auxiliary is commonly
		// a shaft drive, and deck saloon yachts and motor sailers have a
		// hardtop or wheelhouse. Each one tipped real yachts over to "motor".
		"sterndrive", "stern drive", "twin engines",
		"twin diesel", "planing hull", "rigid inflatable", "trawler yacht",
		"day boat", "speedboat",
	}
)

// BoatType classifies a listing as "sail" or "motor", or returns "" when its
// text does not say. The URL is checked first: brokers file boats under paths
// like /used/sail/ or /motor-boats/, which is far more reliable than prose.
func (l *Listing) BoatType() string {
	// A hull type the source states outright beats anything inferred from its
	// sales copy.
	if l.TypeHint == "sail" || l.TypeHint == "motor" {
		return l.TypeHint
	}
	switch {
	case containsIgnoreCase(l.URL, "/sail/") || containsIgnoreCase(l.URL, "sail-boats") ||
		containsIgnoreCase(l.URL, "sailing-yachts") || containsIgnoreCase(l.URL, "yachts-for-sale/sail"):
		return "sail"
	case containsIgnoreCase(l.URL, "/motor/") || containsIgnoreCase(l.URL, "motor-boats") ||
		containsIgnoreCase(l.URL, "motor-yachts") || containsIgnoreCase(l.URL, "power-boats") ||
		containsIgnoreCase(l.URL, "powerboats"):
		return "motor"
	}

	text := l.Title + " " + l.Manufacturer + " " + l.Model + " " + l.KeelType + " " + l.Description

	sail := 0
	for _, marker := range sailMarkers {
		if containsIgnoreCase(text, marker) {
			sail++
		}
	}
	motor := 0
	for _, marker := range motorMarkers {
		if containsIgnoreCase(text, marker) {
			motor++
		}
	}

	switch {
	case sail > motor:
		return "sail"
	case motor > sail:
		return "motor"
	default:
		return ""
	}
}

// Helper function for case-insensitive contains
func containsIgnoreCase(s, substr string) bool {
	s = toLower(s)
	substr = toLower(substr)
	return contains(s, substr)
}

func toLower(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		result[i] = c
	}
	return string(result)
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
