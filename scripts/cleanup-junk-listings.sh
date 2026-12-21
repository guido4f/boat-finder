#!/bin/bash
#
# Remove rows that were never boat listings.
#
# The generic broker scraper used to accept category pages ("All Yachts",
# "Oceanis") and parsed its fields out of raw page text, so descriptions filled
# with inline JavaScript, prices came from finance widgets and years from
# copyright lines. The scraper no longer does either, but rows written before
# that cannot heal: the URL filter now rejects them, so they are never visited
# again and never refreshed.
#
# Real listings are left alone - they are refreshed on every sighting.
#
# Usage:
#   ./cleanup-junk-listings.sh            # report what would go (default)
#   ./cleanup-junk-listings.sh --apply    # actually delete it
#

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

DB_NAME="${DB_NAME:-boat_finder}"
DB_USER="${DB_USER:-boat_finder}"
DB_HOST="${DB_HOST:-localhost}"
export PGPASSWORD="${DB_PASSWORD:-boat_finder_pass}"

APPLY="no"
if [ "${1:-}" = "--apply" ]; then
    APPLY="yes"
fi

# The three signatures of a row that was never a listing:
#   1. the description is page markup rather than prose
#   2. the price came from a finance teaser or similar
#   3. the URL has no number anywhere in its path, which is what a category
#      page looks like - a real boat carries a stock number or a model size
WHERE_JUNK="
       description LIKE '%ewww_webp_supported%'
    OR description LIKE '%googletagmanager%'
    OR description LIKE '%document.body.classList%'
    OR (price IS NOT NULL AND price < 1000)
    OR regexp_replace(url, '^https?://[^/]+', '') !~ '[0-9]'
"

psql_run() {
    psql -h "$DB_HOST" -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1 "$@"
}

log_info "Rows that look like page furniture rather than boats:"
psql_run -c "SELECT source, COUNT(*) AS junk_rows FROM listings WHERE $WHERE_JUNK GROUP BY source ORDER BY junk_rows DESC;"

log_info "A sample of what would be removed:"
psql_run -c "SELECT source, title, price, url FROM listings WHERE $WHERE_JUNK ORDER BY source, id LIMIT 15;"

if [ "$APPLY" != "yes" ]; then
    log_warn "Nothing deleted. Re-run with --apply once the list above looks right."
    exit 0
fi

log_warn "Deleting..."
psql_run -c "DELETE FROM listings WHERE $WHERE_JUNK;"
log_info "Done. Remaining active listings:"
psql_run -c "SELECT COUNT(*) AS active FROM listings WHERE is_active = true;"
