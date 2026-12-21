package geocoding

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Swanage, Dorset coordinates
const (
	SwanageLat = 50.6081
	SwanageLon = -1.9592
)

// Geocoder handles geocoding requests
type Geocoder struct {
	client    *http.Client
	userAgent string
	// Rate limiting - Nominatim requires max 1 req/sec
	lastRequest time.Time
	minInterval time.Duration
	// Lookups are cached, failures included. Broker locations repeat constantly
	// ("Lymington", "Hamble") and at one request per second an uncached run
	// spends minutes re-asking the same questions.
	mu    sync.Mutex
	cache map[string]geocodeResult
	// baseURL is the Nominatim search endpoint; overridable in tests
	baseURL string
}

// geocodeResult is a remembered lookup, successful or not
type geocodeResult struct {
	lat, lon float64
	err      error
}

// NominatimResult represents a geocoding result from Nominatim
type NominatimResult struct {
	Lat         string `json:"lat"`
	Lon         string `json:"lon"`
	DisplayName string `json:"display_name"`
}

// NewGeocoder creates a new geocoder instance
func NewGeocoder(userAgent string) *Geocoder {
	return &Geocoder{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		userAgent:   userAgent,
		minInterval: 1 * time.Second, // Nominatim rate limit
		cache:       make(map[string]geocodeResult),
		baseURL:     "https://nominatim.openstreetmap.org/search",
	}
}

// Geocode converts a location string to GPS coordinates using Nominatim
func (g *Geocoder) Geocode(location string) (lat, lon float64, err error) {
	if location == "" {
		return 0, 0, fmt.Errorf("empty location")
	}

	key := strings.ToLower(strings.TrimSpace(location))
	g.mu.Lock()
	cached, ok := g.cache[key]
	g.mu.Unlock()
	if ok {
		return cached.lat, cached.lon, cached.err
	}

	// remember records the outcome so the same location is never looked up twice
	remember := func(lat, lon float64, err error) (float64, float64, error) {
		g.mu.Lock()
		g.cache[key] = geocodeResult{lat: lat, lon: lon, err: err}
		g.mu.Unlock()
		return lat, lon, err
	}

	// Respect rate limiting
	timeSinceLastRequest := time.Since(g.lastRequest)
	if timeSinceLastRequest < g.minInterval {
		time.Sleep(g.minInterval - timeSinceLastRequest)
	}

	// Build request URL
	params := url.Values{}
	params.Set("q", location)
	params.Set("format", "json")
	params.Set("limit", "1")

	requestURL := fmt.Sprintf("%s?%s", g.baseURL, params.Encode())

	// Create request with required User-Agent header
	req, err := http.NewRequest("GET", requestURL, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", g.userAgent)

	// Execute request
	g.lastRequest = time.Now()
	resp, err := g.client.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("geocoding request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, 0, fmt.Errorf("geocoding failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to read response: %w", err)
	}

	var results []NominatimResult
	if err := json.Unmarshal(body, &results); err != nil {
		return 0, 0, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(results) == 0 {
		return remember(0, 0, fmt.Errorf("no results found for location: %s", location))
	}

	// Parse coordinates from first result
	result := results[0]
	var parsedLat, parsedLon float64
	if _, err := fmt.Sscanf(result.Lat, "%f", &parsedLat); err != nil {
		return remember(0, 0, fmt.Errorf("failed to parse latitude: %w", err))
	}
	if _, err := fmt.Sscanf(result.Lon, "%f", &parsedLon); err != nil {
		return remember(0, 0, fmt.Errorf("failed to parse longitude: %w", err))
	}

	log.Printf("Geocoded '%s' -> %s (%.4f, %.4f)", location, result.DisplayName, parsedLat, parsedLon)

	return remember(parsedLat, parsedLon, nil)
}

// CalculateDistance calculates the distance in kilometers between two GPS coordinates
// using the Haversine formula
func CalculateDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0

	// Convert degrees to radians
	lat1Rad := lat1 * math.Pi / 180
	lon1Rad := lon1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	lon2Rad := lon2 * math.Pi / 180

	// Haversine formula
	dLat := lat2Rad - lat1Rad
	dLon := lon2Rad - lon1Rad

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(dLon/2)*math.Sin(dLon/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	distance := earthRadiusKm * c
	return distance
}

// CalculateDistanceFromSwanage calculates the distance from Swanage, Dorset
func CalculateDistanceFromSwanage(lat, lon float64) float64 {
	return CalculateDistance(SwanageLat, SwanageLon, lat, lon)
}

// GeocodeAndCalculateDistance geocodes a location and calculates distance from Swanage
func (g *Geocoder) GeocodeAndCalculateDistance(location string) (lat, lon, distanceKm float64, err error) {
	// Clean up location string
	location = strings.TrimSpace(location)
	if location == "" {
		return 0, 0, 0, fmt.Errorf("empty location")
	}

	// Geocode
	lat, lon, err = g.Geocode(location)
	if err != nil {
		return 0, 0, 0, err
	}

	// Calculate distance from Swanage
	distanceKm = CalculateDistanceFromSwanage(lat, lon)

	return lat, lon, distanceKm, nil
}
