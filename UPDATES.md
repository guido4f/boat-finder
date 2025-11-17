# Latest Updates

## Changes Made - 2025-11-17 (Part 2)

### 4. GPS Geocoding and Distance Calculation
- **Feature**: Automatic geocoding of boat locations using free Nominatim (OpenStreetMap) API
- **Implementation**:
  - Added `latitude`, `longitude`, and `distance_km` fields to database
  - Created geocoding package with Nominatim integration
  - Respects 1 request/second rate limit per usage policy
  - Automatically calculates distance from Swanage, Dorset

- **Email Enhancements**:
  - Shows distance from Swanage for each boat (e.g., "14 km from Swanage")
  - Adds "View on Map" button linking to Google Maps with exact coordinates
  - Boats sorted by distance in database queries

- **Results**:
  - Successfully geocoded 35+ locations in test run
  - Found boats as close as 14 km from Swanage (Wareham)
  - Coordinates cached in database to avoid repeated API calls

**Example locations geocoded:**
- Wareham, UK: 14 km from Swanage
- Portland, UK: 35 km from Swanage
- Weymouth, UK: 35 km from Swanage
- East Cowes Marina: 50 km from Swanage

## Changes Made - 2025-11-17 (Part 1)

### 1. Email Notification Deduplication
- **Problem**: Email was showing 59 boats but only 47 unique boats in database
- **Fix**:
  - Now deduplicates listings by URL before sending email
  - Uses `seenURLs` map to track and eliminate duplicates across sources
  - Only sends truly unique boats

### 2. Only Send New Boats Found Today
- **Problem**: Email was sending all boats, including previously seen ones
- **Fix**:
  - Changed logic to only send boats with `first_seen` after midnight today
  - Uses `time.Now().Truncate(24 * time.Hour)` to get start of today
  - Ensures email only contains genuinely new discoveries

### 3. Improved Location Extraction
- **MoodyOwners**: Now extracts location from title patterns like "Moody 376 - Helensburgh, Scotland"
- **WesterlyOwners**: Now extracts location from title patterns
- **Country Detection**: Auto-detects "United Kingdom" for Scotland/England/Wales/UK locations

## Summary of Changes

**Before:**
- Email: 59 boats (with duplicates)
- Location: Missing for forum-based scrapers
- New detection: Sent previously seen boats

**After:**
- Email: Only unique boats (deduplicated by URL)
- Location: Extracted from titles for MoodyOwners and WesterlyOwners
- New detection: Only boats first seen today
- Country: Auto-detected for UK locations

## Technical Implementation Details

### Geocoding Service
The system now uses **Nominatim (OpenStreetMap)** for free geocoding:

- **API**: `https://nominatim.openstreetmap.org/search`
- **Rate Limit**: 1 request/second (automatically enforced)
- **User-Agent**: Required - uses "BoatFinder/1.0 (boats@fawke.co.uk)"
- **Caching**: Coordinates stored in database to avoid repeated lookups

### Distance Calculation
Uses the **Haversine formula** to calculate great-circle distance:
- Reference point: Swanage, Dorset (50.6081°N, 1.9592°W)
- Returns distance in kilometers
- Accurate for calculating distances between GPS coordinates on Earth's surface

### Database Schema
New fields added to `listings` table:
```sql
latitude DOUBLE PRECISION    -- GPS latitude (-90 to 90)
longitude DOUBLE PRECISION   -- GPS longitude (-180 to 180)
distance_km DOUBLE PRECISION -- Distance from Swanage in km
```

### Email Template
Enhanced HTML email with:
- Distance badge showing "X km from Swanage" in orange
- "View on Map" button linking to Google Maps
- Coordinates formatted as `https://www.google.com/maps?q=LAT,LON`
