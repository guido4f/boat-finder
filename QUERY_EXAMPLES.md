# Boat Finder - Query Examples

Now that the boat finder scrapes all boats and stores them in PostgreSQL, you can query and filter the data using SQL.

## Database Connection

```bash
PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder
```

## Useful Queries

### 1. Find all Moody boats under £60,000 in the UK

```sql
SELECT title, year, price, currency, location, url
FROM listings
WHERE manufacturer = 'Moody'
  AND country = 'United Kingdom'
  AND price < 60000
  AND currency = 'GBP'
  AND is_active = true
ORDER BY price ASC;
```

### 2. Find boats with shallow draft (< 1.5m)

```sql
SELECT title, manufacturer, model, draft_m, price, currency, location, url
FROM listings
WHERE draft_m IS NOT NULL
  AND draft_m < 1.5
  AND is_active = true
ORDER BY draft_m ASC;
```

### 3. Find boats by keel type

```sql
SELECT title, manufacturer, model, keel_type, draft_m, price, currency, url
FROM listings
WHERE keel_type LIKE '%scheel%'
  AND is_active = true
ORDER BY price ASC;
```

### 4. Find Southerly boats with lifting keels

```sql
SELECT title, year, price, currency, location, keel_type, url
FROM listings
WHERE manufacturer = 'Southerly'
  AND (keel_type LIKE '%lift%' OR description LIKE '%lifting keel%')
  AND is_active = true
ORDER BY year DESC;
```

### 5. Search by description (full-text search)

```sql
SELECT title, manufacturer, model, price, currency, location, url
FROM listings
WHERE to_tsvector('english', description) @@ to_tsquery('english', 'bluewater & cruising')
  AND is_active = true
LIMIT 20;
```

### 6. Find boats by year range and price range

```sql
SELECT title, manufacturer, model, year, price, currency, location, url
FROM listings
WHERE year BETWEEN 1990 AND 2005
  AND price BETWEEN 40000 AND 80000
  AND currency = 'GBP'
  AND is_active = true
ORDER BY year DESC, price ASC;
```

### 7. Count boats by manufacturer

```sql
SELECT manufacturer, COUNT(*) as count,
       AVG(price) as avg_price,
       MIN(price) as min_price,
       MAX(price) as max_price
FROM listings
WHERE is_active = true
  AND price IS NOT NULL
GROUP BY manufacturer
ORDER BY count DESC;
```

### 8. Count boats by country

```sql
SELECT country, COUNT(*) as count
FROM listings
WHERE is_active = true
  AND country != ''
GROUP BY country
ORDER BY count DESC;
```

### 9. Find new listings from last 24 hours

```sql
SELECT title, manufacturer, model, price, currency, location, first_seen, url
FROM listings
WHERE first_seen > NOW() - INTERVAL '24 hours'
  AND is_active = true
ORDER BY first_seen DESC;
```

### 10. Find boats that went offline (recently deactivated)

```sql
SELECT title, manufacturer, model, price, currency, last_seen, url
FROM listings
WHERE is_active = false
  AND last_seen > NOW() - INTERVAL '7 days'
ORDER BY last_seen DESC;
```

### 11. Find all Westerly Oceanrangers

```sql
SELECT title, year, price, currency, location, draft_m, keel_type, url
FROM listings
WHERE manufacturer = 'Westerly'
  AND model LIKE '%Oceanranger%'
  AND is_active = true
ORDER BY price ASC;
```

### 12. Complex search: UK boats, specific criteria

```sql
SELECT
    title,
    manufacturer,
    model,
    year,
    price,
    currency,
    draft_m,
    keel_type,
    location,
    url
FROM listings
WHERE country = 'United Kingdom'
  AND year >= 1985
  AND price <= 70000
  AND currency = 'GBP'
  AND (
    (draft_m IS NOT NULL AND draft_m <= 1.6)
    OR keel_type LIKE '%scheel%'
    OR keel_type LIKE '%lift%'
  )
  AND is_active = true
ORDER BY
    CASE
        WHEN keel_type LIKE '%scheel%' THEN 1
        WHEN keel_type LIKE '%lift%' THEN 2
        ELSE 3
    END,
    price ASC;
```

## Export to CSV

Export query results to CSV file:

```bash
PGPASSWORD=boat_finder_pass psql -U boat_finder -h localhost -d boat_finder -c "
COPY (
    SELECT title, manufacturer, model, year, price, currency, country, location, url
    FROM listings
    WHERE is_active = true
    ORDER BY manufacturer, model, price
) TO STDOUT WITH CSV HEADER" > boats.csv
```

## Database Statistics

```sql
-- Overall statistics
SELECT
    COUNT(*) as total_listings,
    COUNT(DISTINCT manufacturer) as manufacturers,
    COUNT(DISTINCT country) as countries,
    COUNT(*) FILTER (WHERE is_active = true) as active_listings,
    MIN(first_seen) as oldest_listing,
    MAX(first_seen) as newest_listing
FROM listings;
```

## Notes

- All prices are stored as numeric values for easy comparison
- Draft is stored in both feet and meters
- Use `is_active = true` to filter out listings that are no longer available
- Full-text search is available on `title` and `description` fields using PostgreSQL's `to_tsvector` and `to_tsquery`
