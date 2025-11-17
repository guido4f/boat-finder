#!/bin/bash

echo "================================================"
echo "Boat Finder - Setup Script"
echo "================================================"
echo ""

# Create necessary directories
echo "Creating directories..."
mkdir -p data logs
echo "✓ Created data/ and logs/ directories"

# Copy example config files if they don't exist
if [ ! -f "config.json" ]; then
    cp config.example.json config.json
    echo "✓ Created config.json from example"
else
    echo "⚠ config.json already exists, skipping"
fi

if [ ! -f ".env" ]; then
    cp .env.example .env
    echo "✓ Created .env from example"
else
    echo "⚠ .env already exists, skipping"
fi

echo ""
echo "Installing Go dependencies..."
go mod download
go mod tidy
echo "✓ Dependencies installed"

echo ""
echo "Building application..."
go build -o boat-finder ./cmd/scraper
if [ $? -eq 0 ]; then
    echo "✓ Build successful"
else
    echo "✗ Build failed"
    exit 1
fi

echo ""
echo "================================================"
echo "Setup Complete!"
echo "================================================"
echo ""
echo "Next steps:"
echo "1. Edit config.json or .env to customize settings"
echo "2. Run './boat-finder -once' to test"
echo "3. Run './boat-finder' for continuous monitoring"
echo ""
echo "For more options, run: ./boat-finder -h"
echo "Or see README.md for detailed documentation"
echo ""
