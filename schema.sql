-- Boat Finder Database Schema
-- PostgreSQL 17.6

-- Create database (run separately as postgres user)
-- CREATE DATABASE boat_finder;

-- Drop existing tables if they exist
DROP TABLE IF EXISTS listings CASCADE;

-- Main listings table
CREATE TABLE listings (
    id SERIAL PRIMARY KEY,

    -- Unique identifiers
    listing_id VARCHAR(255),
    source VARCHAR(100) NOT NULL,
    url TEXT NOT NULL UNIQUE,

    -- Basic info
    title TEXT,
    manufacturer VARCHAR(255),
    model VARCHAR(255),
    year INTEGER,

    -- Physical specs
    length_ft DECIMAL(10, 2),
    length_m DECIMAL(10, 2),
    draft_ft DECIMAL(10, 2),
    draft_m DECIMAL(10, 2),
    keel_type VARCHAR(100),

    -- Price
    price DECIMAL(15, 2),
    currency VARCHAR(10),

    -- Location
    country VARCHAR(100),
    location TEXT,

    -- Description
    description TEXT,

    -- Contact
    broker TEXT,
    contact TEXT,

    -- Metadata
    first_seen TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_active BOOLEAN DEFAULT true,
    notified_at TIMESTAMP,  -- when the listing was emailed; NULL means not yet

    -- Indexes for common queries
    CONSTRAINT unique_source_listing_id UNIQUE (source, listing_id)
);

-- Indexes for performance
CREATE INDEX idx_listings_source ON listings(source);
CREATE INDEX idx_listings_manufacturer ON listings(manufacturer);
CREATE INDEX idx_listings_model ON listings(model);
CREATE INDEX idx_listings_year ON listings(year);
CREATE INDEX idx_listings_country ON listings(country);
CREATE INDEX idx_listings_price ON listings(price);
CREATE INDEX idx_listings_draft_m ON listings(draft_m);
CREATE INDEX idx_listings_keel_type ON listings(keel_type);
CREATE INDEX idx_listings_is_active ON listings(is_active);
CREATE INDEX idx_listings_first_seen ON listings(first_seen);
CREATE INDEX idx_listings_last_seen ON listings(last_seen);

-- Full text search index on title and description
CREATE INDEX idx_listings_title_fts ON listings USING GIN(to_tsvector('english', COALESCE(title, '')));
CREATE INDEX idx_listings_description_fts ON listings USING GIN(to_tsvector('english', COALESCE(description, '')));

-- Comments
COMMENT ON TABLE listings IS 'All boat listings scraped from various websites';
COMMENT ON COLUMN listings.listing_id IS 'Unique listing ID from the source website (if available)';
COMMENT ON COLUMN listings.source IS 'Website source (e.g., apolloduck, yachtworld, boats.com)';
COMMENT ON COLUMN listings.url IS 'Full URL to the listing';
COMMENT ON COLUMN listings.manufacturer IS 'Boat manufacturer/make (e.g., Moody, Southerly, Westerly)';
COMMENT ON COLUMN listings.model IS 'Boat model (e.g., 376, 115, Oceanranger)';
COMMENT ON COLUMN listings.length_ft IS 'Length in feet';
COMMENT ON COLUMN listings.length_m IS 'Length in meters';
COMMENT ON COLUMN listings.draft_ft IS 'Draft in feet';
COMMENT ON COLUMN listings.draft_m IS 'Draft in meters';
COMMENT ON COLUMN listings.keel_type IS 'Type of keel (e.g., fin, lifting, bilge)';
COMMENT ON COLUMN listings.first_seen IS 'Timestamp when listing was first discovered';
COMMENT ON COLUMN listings.last_seen IS 'Timestamp when listing was last seen (for tracking removed listings)';
COMMENT ON COLUMN listings.is_active IS 'Whether the listing is still active/available';
