package models

import "time"

// Listing represents a boat listing
type Listing struct {
	ID           int64     `json:"id"`
	ListingID    string    `json:"listing_id"`    // Unique ID from source site
	Source       string    `json:"source"`        // e.g., "yachtworld", "apolloduck"
	URL          string    `json:"url"`
	Title        string    `json:"title"`
	Manufacturer string    `json:"manufacturer"`  // Boat manufacturer/make
	Model        string    `json:"model"`
	Year         int       `json:"year"`

	// Physical specifications
	LengthFt     *float64  `json:"length_ft"`     // Length in feet
	LengthM      *float64  `json:"length_m"`      // Length in meters
	DraftFt      *float64  `json:"draft_ft"`      // Draft in feet
	DraftM       *float64  `json:"draft_m"`       // Draft in meters
	KeelType     string    `json:"keel_type"`     // Keel type (e.g., "Scheel keel")

	// Price
	Price        *float64  `json:"price"`
	Currency     string    `json:"currency"`

	// Location
	Country      string    `json:"country"`
	Location     string    `json:"location"`
	Latitude     *float64  `json:"latitude"`      // GPS latitude
	Longitude    *float64  `json:"longitude"`     // GPS longitude
	DistanceKm   *float64  `json:"distance_km"`   // Distance from Swanage in km

	// Description and contact
	Description  string    `json:"description"`
	Broker       string    `json:"broker"`
	Contact      string    `json:"contact"`

	// Metadata
	FirstSeen    time.Time `json:"first_seen"`
	LastSeen     time.Time `json:"last_seen"`
	IsActive     bool      `json:"is_active"`
}

// SearchCriteria defines what we're looking for
type SearchCriteria struct {
	Models       []string // e.g., ["Moody 376", "Moody 38"]
	KeelTypes    []string // e.g., ["Scheel", "shallow draft"]
	MaxDraft     float64  // in meters
	MinYear      int
	MaxYear      int
	MaxPrice     int
	Locations    []string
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

	// Check draft if specified
	if l.DraftM != nil && *l.DraftM > criteria.MaxDraft {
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
