package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"boat-finder/internal/database"
)

func main() {
	// Command line flags
	manufacturer := flag.String("manufacturer", "", "Filter by manufacturer (e.g., Moody, Southerly, Westerly)")
	model := flag.String("model", "", "Filter by model (partial match)")
	country := flag.String("country", "", "Filter by country")
	minYear := flag.Int("min-year", 0, "Minimum year")
	maxYear := flag.Int("max-year", 0, "Maximum year")
	minPrice := flag.Float64("min-price", 0, "Minimum price")
	maxPrice := flag.Float64("max-price", 0, "Maximum price")
	maxDraft := flag.Float64("max-draft", 0, "Maximum draft in meters")
	keelType := flag.String("keel-type", "", "Filter by keel type (partial match)")
	search := flag.String("search", "", "Full-text search in title and description")
	limit := flag.Int("limit", 50, "Maximum number of results")

	flag.Parse()

	// Connect to database
	connStr := os.Getenv("DB_CONN_STRING")
	if connStr == "" {
		connStr = "host=localhost port=5432 user=boat_finder password=boat_finder_pass dbname=boat_finder sslmode=disable"
	}

	db, err := database.New(connStr)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Build query
	query := "SELECT id, title, manufacturer, model, year, price, currency, country, location, draft_m, keel_type, url FROM listings WHERE is_active = true"
	args := []interface{}{}
	argCount := 1

	if *manufacturer != "" {
		query += fmt.Sprintf(" AND manufacturer ILIKE $%d", argCount)
		args = append(args, *manufacturer)
		argCount++
	}

	if *model != "" {
		query += fmt.Sprintf(" AND model ILIKE $%d", argCount)
		args = append(args, "%"+*model+"%")
		argCount++
	}

	if *country != "" {
		query += fmt.Sprintf(" AND country ILIKE $%d", argCount)
		args = append(args, "%"+*country+"%")
		argCount++
	}

	if *minYear > 0 {
		query += fmt.Sprintf(" AND year >= $%d", argCount)
		args = append(args, *minYear)
		argCount++
	}

	if *maxYear > 0 {
		query += fmt.Sprintf(" AND year <= $%d", argCount)
		args = append(args, *maxYear)
		argCount++
	}

	if *minPrice > 0 {
		query += fmt.Sprintf(" AND price >= $%d", argCount)
		args = append(args, *minPrice)
		argCount++
	}

	if *maxPrice > 0 {
		query += fmt.Sprintf(" AND price <= $%d", argCount)
		args = append(args, *maxPrice)
		argCount++
	}

	if *maxDraft > 0 {
		query += fmt.Sprintf(" AND draft_m IS NOT NULL AND draft_m <= $%d", argCount)
		args = append(args, *maxDraft)
		argCount++
	}

	if *keelType != "" {
		query += fmt.Sprintf(" AND keel_type ILIKE $%d", argCount)
		args = append(args, "%"+*keelType+"%")
		argCount++
	}

	if *search != "" {
		query += fmt.Sprintf(" AND (to_tsvector('english', COALESCE(title, '') || ' ' || COALESCE(description, '')) @@ plainto_tsquery('english', $%d))", argCount)
		args = append(args, *search)
		argCount++
	}

	query += " ORDER BY price ASC"
	query += fmt.Sprintf(" LIMIT $%d", argCount)
	args = append(args, *limit)

	// Execute query
	rows, err := db.Query(query, args...)
	if err != nil {
		log.Fatalf("Query failed: %v", err)
	}
	defer rows.Close()

	// Display results
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println("Boat Finder - Query Results")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	count := 0
	for rows.Next() {
		var (
			id           int64
			title        string
			manufacturer *string
			model        *string
			year         *int
			price        *float64
			currency     *string
			country      *string
			location     *string
			draftM       *float64
			keelType     *string
			url          string
		)

		err := rows.Scan(&id, &title, &manufacturer, &model, &year, &price, &currency, &country, &location, &draftM, &keelType, &url)
		if err != nil {
			log.Printf("Error scanning row: %v", err)
			continue
		}

		count++

		fmt.Printf("📍 Listing #%d\n", count)
		fmt.Printf("   Title: %s\n", title)

		if manufacturer != nil && *manufacturer != "" {
			fmt.Printf("   Manufacturer: %s\n", *manufacturer)
		}

		if model != nil && *model != "" {
			fmt.Printf("   Model: %s\n", *model)
		}

		if year != nil && *year > 0 {
			fmt.Printf("   Year: %d\n", *year)
		}

		if price != nil && *price > 0 {
			curr := "GBP"
			if currency != nil {
				curr = *currency
			}
			fmt.Printf("   Price: %.2f %s\n", *price, curr)
		}

		if country != nil && *country != "" {
			fmt.Printf("   Country: %s\n", *country)
		}

		if location != nil && *location != "" {
			fmt.Printf("   Location: %s\n", *location)
		}

		if draftM != nil {
			fmt.Printf("   Draft: %.2f m (%.2f ft)\n", *draftM, *draftM/0.3048)
		}

		if keelType != nil && *keelType != "" {
			fmt.Printf("   Keel Type: %s\n", *keelType)
		}

		fmt.Printf("   URL: %s\n", url)
		fmt.Println(strings.Repeat("-", 80))
	}

	if err := rows.Err(); err != nil {
		log.Fatalf("Error iterating rows: %v", err)
	}

	fmt.Println()
	fmt.Printf("Total Results: %d\n", count)
	fmt.Println(strings.Repeat("=", 80))
}
