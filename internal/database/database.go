package database

import (
	"database/sql"
	"fmt"
	"time"

	"boat-finder/internal/models"

	"github.com/lib/pq"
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
	var notifiedAt sql.NullTime
	err := db.conn.QueryRow(
		"SELECT id, first_seen, notified_at FROM listings WHERE listing_id = $1 AND source = $2",
		listing.ListingID, listing.Source,
	).Scan(&existingID, &firstSeen, &notifiedAt)

	now := time.Now()

	if err == sql.ErrNoRows {
		// New to (listing_id, source) - but url carries its own unique
		// constraint and aggregator indexes link to boats hosted on other
		// brokers' domains, so the same url routinely arrives under a second
		// source. Insert with a conflict clause rather than failing the save.
		//
		// The conflict update deliberately leaves listing_id, source and
		// first_seen alone: a listing keeps the identity of whichever source
		// found it first, and returning the stored first_seen keeps the
		// "new today" test in runScrape honest.
		listing.FirstSeen = now
		listing.LastSeen = now
		listing.IsActive = true

		var insertedNotifiedAt sql.NullTime
		err := db.conn.QueryRow(`
			INSERT INTO listings (
				listing_id, source, url, title, manufacturer, model, year,
				length_ft, length_m, draft_ft, draft_m, keel_type,
				price, currency, country, location,
				latitude, longitude, distance_km,
				description, broker, contact,
				first_seen, last_seen, is_active
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)
			ON CONFLICT (url) DO UPDATE SET
				title = EXCLUDED.title,
				manufacturer = EXCLUDED.manufacturer,
				model = EXCLUDED.model,
				year = EXCLUDED.year,
				length_ft = EXCLUDED.length_ft,
				length_m = EXCLUDED.length_m,
				draft_ft = COALESCE(EXCLUDED.draft_ft, listings.draft_ft),
				draft_m = COALESCE(EXCLUDED.draft_m, listings.draft_m),
				keel_type = EXCLUDED.keel_type,
				price = EXCLUDED.price,
				currency = EXCLUDED.currency,
				country = EXCLUDED.country,
				location = EXCLUDED.location,
				latitude = EXCLUDED.latitude,
				longitude = EXCLUDED.longitude,
				distance_km = EXCLUDED.distance_km,
				description = EXCLUDED.description,
				broker = EXCLUDED.broker,
				contact = EXCLUDED.contact,
				last_seen = EXCLUDED.last_seen,
				is_active = true
			RETURNING id, first_seen, notified_at
		`,
			listing.ListingID, listing.Source, listing.URL, listing.Title,
			listing.Manufacturer, listing.Model, listing.Year,
			listing.LengthFt, listing.LengthM, listing.DraftFt, listing.DraftM, listing.KeelType,
			listing.Price, listing.Currency, listing.Country, listing.Location,
			listing.Latitude, listing.Longitude, listing.DistanceKm,
			listing.Description, listing.Broker, listing.Contact,
			listing.FirstSeen, listing.LastSeen, listing.IsActive,
		).Scan(&listing.ID, &listing.FirstSeen, &insertedNotifiedAt)

		if err != nil {
			return fmt.Errorf("failed to insert listing: %w", err)
		}
		listing.NotifiedAt = nullTimePtr(insertedNotifiedAt)

		return nil
	} else if err != nil {
		return fmt.Errorf("failed to check existing listing: %w", err)
	}

	// Existing listing - update. A draft already known is kept when this scrape
	// has none: it comes from the boat's own page, which is read only once.
	listing.ID = existingID
	listing.FirstSeen = firstSeen
	listing.NotifiedAt = nullTimePtr(notifiedAt)
	listing.LastSeen = now
	listing.IsActive = true

	_, err = db.conn.Exec(`
		UPDATE listings SET
			url = $1, title = $2, manufacturer = $3, model = $4, year = $5,
			length_ft = $6, length_m = $7, draft_ft = COALESCE($8, draft_ft), draft_m = COALESCE($9, draft_m), keel_type = $10,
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

// SetLength stores a listing's length.
func (db *DB) SetLength(id int64, lengthFt, lengthM float64) error {
	_, err := db.conn.Exec(
		"UPDATE listings SET length_ft = $1, length_m = $2 WHERE id = $3",
		lengthFt, lengthM, id,
	)
	return err
}

// ListingsMissingDraft returns the active listings from the given sources, seen
// since the given time, whose draft is unknown and has not been looked up.
func (db *DB) ListingsMissingDraft(sources []string, seenSince time.Time) ([]*models.Listing, error) {
	rows, err := db.conn.Query(`
		SELECT id, listing_id, source, url, title, manufacturer, model, year,
			   length_ft, length_m, draft_ft, draft_m, keel_type,
			   price, currency, country, location,
			   latitude, longitude, distance_km,
			   description, broker, contact,
			   first_seen, last_seen, is_active, notified_at
		FROM listings
		WHERE is_active = true AND source = ANY($1) AND last_seen >= $2
			AND draft_m IS NULL AND draft_checked_at IS NULL
		ORDER BY first_seen DESC
	`, pq.Array(sources), seenSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return db.scanListings(rows)
}

// RecordDraftCheck stores the result of reading a boat's own page for its
// draft. A nil draft records that the page did not give one.
func (db *DB) RecordDraftCheck(id int64, draftFt, draftM *float64) error {
	_, err := db.conn.Exec(`
		UPDATE listings SET draft_ft = COALESCE($1, draft_ft), draft_m = COALESCE($2, draft_m),
			draft_checked_at = $3 WHERE id = $4
	`, draftFt, draftM, time.Now(), id)
	return err
}

// MarkInactiveByID retires a single listing.
func (db *DB) MarkInactiveByID(id int64) error {
	_, err := db.conn.Exec("UPDATE listings SET is_active = false WHERE id = $1", id)
	return err
}

// MarkNotified records that the given listings have been emailed, so later runs
// do not email them again.
func (db *DB) MarkNotified(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := db.conn.Exec(
		"UPDATE listings SET notified_at = $1 WHERE id = ANY($2)",
		time.Now(), pq.Array(ids),
	)
	return err
}

func nullTimePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// GetNewListings returns listings first seen after the given time
func (db *DB) GetNewListings(since time.Time) ([]*models.Listing, error) {
	rows, err := db.conn.Query(`
		SELECT id, listing_id, source, url, title, manufacturer, model, year,
			   length_ft, length_m, draft_ft, draft_m, keel_type,
			   price, currency, country, location,
			   latitude, longitude, distance_km,
			   description, broker, contact,
			   first_seen, last_seen, is_active, notified_at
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
			   first_seen, last_seen, is_active, notified_at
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

// MarkInactive marks every listing from a source inactive except the ones just
// seen, and reports how many it retired. Passing an empty seenIDs retires the
// source's entire inventory, so callers must be sure that is what they mean.
func (db *DB) MarkInactive(source string, seenIDs []string) (int64, error) {
	if len(seenIDs) == 0 {
		// Mark all from this source as inactive
		result, err := db.conn.Exec(
			"UPDATE listings SET is_active = false WHERE source = $1 AND is_active = true",
			source,
		)
		if err != nil {
			return 0, err
		}
		return result.RowsAffected()
	}

	// "<> ALL($2)" is NOT IN with a single array parameter, which keeps large
	// sources well clear of PostgreSQL's 65535 parameter limit.
	result, err := db.conn.Exec(
		"UPDATE listings SET is_active = false WHERE source = $1 AND is_active = true AND listing_id <> ALL($2)",
		source, pq.Array(seenIDs),
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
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
		var notifiedAt sql.NullTime
		err := rows.Scan(
			&listing.ID, &listing.ListingID, &listing.Source, &listing.URL,
			&listing.Title, &listing.Manufacturer, &listing.Model, &listing.Year,
			&listing.LengthFt, &listing.LengthM, &listing.DraftFt, &listing.DraftM, &listing.KeelType,
			&listing.Price, &listing.Currency, &listing.Country, &listing.Location,
			&listing.Latitude, &listing.Longitude, &listing.DistanceKm,
			&listing.Description, &listing.Broker, &listing.Contact,
			&listing.FirstSeen, &listing.LastSeen, &listing.IsActive, &notifiedAt,
		)
		if err != nil {
			return nil, err
		}
		listing.NotifiedAt = nullTimePtr(notifiedAt)
		listings = append(listings, listing)
	}

	return listings, rows.Err()
}

// Query executes a raw SQL query and returns rows
func (db *DB) Query(query string, args ...interface{}) (*sql.Rows, error) {
	return db.conn.Query(query, args...)
}
