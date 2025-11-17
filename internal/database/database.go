package database

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
	"boat-finder/internal/models"
)

// DB wraps the database connection
type DB struct {
	conn *sql.DB
}

// New creates a new database connection
func New(connStr string) (*DB, error) {
	conn, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Test the connection
	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	db := &DB{conn: conn}

	return db, nil
}

// migrate is no longer needed - Liquibase handles migrations
// Keeping for backward compatibility but it does nothing
func (db *DB) migrate() error {
	return nil
}

// Close closes the database connection
func (db *DB) Close() error {
	return db.conn.Close()
}

// SaveListing saves or updates a listing
func (db *DB) SaveListing(listing *models.Listing) error {
	// Check if listing exists
	var existingID int64
	var firstSeen time.Time
	err := db.conn.QueryRow(
		"SELECT id, first_seen FROM listings WHERE listing_id = $1 AND source = $2",
		listing.ListingID, listing.Source,
	).Scan(&existingID, &firstSeen)

	now := time.Now()

	if err == sql.ErrNoRows {
		// New listing - insert
		listing.FirstSeen = now
		listing.LastSeen = now
		listing.IsActive = true

		err := db.conn.QueryRow(`
			INSERT INTO listings (
				listing_id, source, url, title, manufacturer, model, year,
				length_ft, length_m, draft_ft, draft_m, keel_type,
				price, currency, country, location,
				latitude, longitude, distance_km,
				description, broker, contact,
				first_seen, last_seen, is_active
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)
			RETURNING id
		`,
			listing.ListingID, listing.Source, listing.URL, listing.Title,
			listing.Manufacturer, listing.Model, listing.Year,
			listing.LengthFt, listing.LengthM, listing.DraftFt, listing.DraftM, listing.KeelType,
			listing.Price, listing.Currency, listing.Country, listing.Location,
			listing.Latitude, listing.Longitude, listing.DistanceKm,
			listing.Description, listing.Broker, listing.Contact,
			listing.FirstSeen, listing.LastSeen, listing.IsActive,
		).Scan(&listing.ID)

		if err != nil {
			return fmt.Errorf("failed to insert listing: %w", err)
		}

		return nil
	} else if err != nil {
		return fmt.Errorf("failed to check existing listing: %w", err)
	}

	// Existing listing - update
	listing.ID = existingID
	listing.FirstSeen = firstSeen
	listing.LastSeen = now
	listing.IsActive = true

	_, err = db.conn.Exec(`
		UPDATE listings SET
			url = $1, title = $2, manufacturer = $3, model = $4, year = $5,
			length_ft = $6, length_m = $7, draft_ft = $8, draft_m = $9, keel_type = $10,
			price = $11, currency = $12, country = $13, location = $14,
			latitude = $15, longitude = $16, distance_km = $17,
			description = $18, broker = $19, contact = $20,
			last_seen = $21, is_active = $22
		WHERE id = $23
	`,
		listing.URL, listing.Title, listing.Manufacturer, listing.Model, listing.Year,
		listing.LengthFt, listing.LengthM, listing.DraftFt, listing.DraftM, listing.KeelType,
		listing.Price, listing.Currency, listing.Country, listing.Location,
		listing.Latitude, listing.Longitude, listing.DistanceKm,
		listing.Description, listing.Broker, listing.Contact,
		listing.LastSeen, listing.IsActive, listing.ID,
	)

	return err
}

// GetNewListings returns listings first seen after the given time
func (db *DB) GetNewListings(since time.Time) ([]*models.Listing, error) {
	rows, err := db.conn.Query(`
		SELECT id, listing_id, source, url, title, manufacturer, model, year,
			   length_ft, length_m, draft_ft, draft_m, keel_type,
			   price, currency, country, location,
			   latitude, longitude, distance_km,
			   description, broker, contact,
			   first_seen, last_seen, is_active
		FROM listings
		WHERE first_seen > $1 AND is_active = true
		ORDER BY first_seen DESC
	`, since)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return db.scanListings(rows)
}

// GetAllActiveListings returns all active listings
func (db *DB) GetAllActiveListings() ([]*models.Listing, error) {
	rows, err := db.conn.Query(`
		SELECT id, listing_id, source, url, title, manufacturer, model, year,
			   length_ft, length_m, draft_ft, draft_m, keel_type,
			   price, currency, country, location,
			   latitude, longitude, distance_km,
			   description, broker, contact,
			   first_seen, last_seen, is_active
		FROM listings
		WHERE is_active = true
		ORDER BY first_seen DESC
	`)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return db.scanListings(rows)
}

// MarkInactive marks listings as inactive if not seen recently
func (db *DB) MarkInactive(source string, seenIDs []string) error {
	if len(seenIDs) == 0 {
		// Mark all from this source as inactive
		_, err := db.conn.Exec(
			"UPDATE listings SET is_active = false WHERE source = $1",
			source,
		)
		return err
	}

	// Build placeholders for IN clause
	placeholders := ""
	for i := range seenIDs {
		if i > 0 {
			placeholders += ","
		}
		placeholders += fmt.Sprintf("$%d", i+2)
	}

	query := fmt.Sprintf(
		"UPDATE listings SET is_active = false WHERE source = $1 AND listing_id NOT IN (%s)",
		placeholders,
	)

	args := make([]interface{}, len(seenIDs)+1)
	args[0] = source
	for i, id := range seenIDs {
		args[i+1] = id
	}

	_, err := db.conn.Exec(query, args...)
	return err
}

// GetStats returns statistics about listings
func (db *DB) GetStats() (map[string]int, error) {
	stats := make(map[string]int)

	// Total listings
	var totalActive int
	err := db.conn.QueryRow("SELECT COUNT(*) FROM listings WHERE is_active = true").Scan(&totalActive)
	if err != nil {
		return nil, err
	}
	stats["total_active"] = totalActive

	// Listings by source
	rows, err := db.conn.Query("SELECT source, COUNT(*) FROM listings WHERE is_active = true GROUP BY source")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var source string
		var count int
		if err := rows.Scan(&source, &count); err != nil {
			return nil, err
		}
		stats[source] = count
	}

	return stats, nil
}

// scanListings is a helper to scan multiple listings from rows
func (db *DB) scanListings(rows *sql.Rows) ([]*models.Listing, error) {
	var listings []*models.Listing

	for rows.Next() {
		listing := &models.Listing{}
		err := rows.Scan(
			&listing.ID, &listing.ListingID, &listing.Source, &listing.URL,
			&listing.Title, &listing.Manufacturer, &listing.Model, &listing.Year,
			&listing.LengthFt, &listing.LengthM, &listing.DraftFt, &listing.DraftM, &listing.KeelType,
			&listing.Price, &listing.Currency, &listing.Country, &listing.Location,
			&listing.Latitude, &listing.Longitude, &listing.DistanceKm,
			&listing.Description, &listing.Broker, &listing.Contact,
			&listing.FirstSeen, &listing.LastSeen, &listing.IsActive,
		)
		if err != nil {
			return nil, err
		}
		listings = append(listings, listing)
	}

	return listings, rows.Err()
}

// Query executes a raw SQL query and returns rows
func (db *DB) Query(query string, args ...interface{}) (*sql.Rows, error) {
	return db.conn.Query(query, args...)
}
