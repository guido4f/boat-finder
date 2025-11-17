#!/bin/bash

# PostgreSQL Setup Script for Boat Finder
# Run this script with sudo privileges

set -e

echo "Creating PostgreSQL database and user..."

# Create the database
sudo -u postgres psql <<EOF
CREATE DATABASE boat_finder;
CREATE USER boat_finder WITH PASSWORD 'boat_finder_pass';
GRANT ALL PRIVILEGES ON DATABASE boat_finder TO boat_finder;
ALTER DATABASE boat_finder OWNER TO boat_finder;
EOF

echo "Database created successfully!"
echo ""
echo "Connection details:"
echo "  Database: boat_finder"
echo "  Username: boat_finder"
echo "  Password: boat_finder_pass"
echo "  Host: localhost"
echo "  Port: 5432"
echo ""
echo "Now updating liquibase.properties with the new credentials..."
