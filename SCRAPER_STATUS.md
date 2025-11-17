# Boat Finder - Scraper Status

## Current Deployment Status

**Deployment Location**: `james@192.168.1.20:/opt/boat-finder`

**Last Updated**: 2025-11-17

## Scraper Results Summary

| Scraper | Status | Listings Found | Notes |
|---------|--------|----------------|-------|
| **ApolloDuck** | ✅ Working | 37 | Fully functional, best source |
| **MoodyOwners** | ✅ Working | 5 | Fixed - XenForo forum scraping |
| **WesterlyOwners** | ✅ Working | 3 | Fixed - URL slug title extraction |
| **NetworkYachtBrokers** | ✅ Working | 2 | Working after selector fixes |
| **YachtWorld** | ❌ Blocked | 0 | Cloudflare bot protection |
| **Boats.com** | ⚠️ Needs Work | 0 | Likely blocked or selectors need updating |
| **SoutherlyBrokerage** | ⚠️ Needs Work | 0 | Running but not finding listings |

**Total Active Listings**: 59 boats (47 unique in database)

## Detailed Status

### ✅ Working Scrapers

#### ApolloDuck
- **URL**: https://www.apolloduck.com
- **Method**: Browser-based (Playwright)
- **Status**: Fully functional
- **Listings**: 17 boats found
- **Models Found**:
  - Moody 376 (3 listings)
  - Moody 425 (1 listing)
  - Moody 37 (3 listings)
  - Southerly 115 (4 listings)
  - Westerly Oceanranger (3 listings)
  - Westerly Oceanlord (3 listings)

#### NetworkYachtBrokers
- **URL**: https://www.networkyachtbrokers.com
- **Method**: HTTP-based scraping
- **Status**: Working after selector fixes
- **Listings**: 1 boat (Westerly Oceanranger 38)
- **Notes**: Required HTML structure analysis to fix title/price extraction

### ❌ Blocked Scrapers

#### YachtWorld
- **URL**: https://www.yachtworld.com
- **Method**: Browser-based (Playwright)
- **Status**: Blocked by Cloudflare
- **Issue**: Cloudflare bot protection with challenge page
- **Resolution Options**:
  1. Accept limitation and rely on other sources
  2. Use commercial scraping service (ScraperAPI, BrightData)
  3. Look for YachtWorld API or RSS feed
  4. Manual checking as needed

#### MoodyOwners
- **URL**: https://www.moodyowners.info/forums/boats-for-sale-boats-wanted/
- **Method**: HTTP-based scraping
- **Status**: Working after selector fixes
- **Listings**: 5 boats found
- **Fix Applied**: Updated selectors to use XenForo forum structure (div.structItem)
- **Models Found**: Moody 38cc, Moody 376, and others

#### WesterlyOwners
- **URL**: https://westerly-owners.co.uk/boats-for-sale/
- **Method**: HTTP-based scraping
- **Status**: Working after title extraction fix
- **Listings**: 3 boats found (Westerly Seahawk 34, Westerly Seahawk 35, etc.)
- **Fix Applied**: Extract titles from URL slugs since site uses JavaScript for link text
- **Notes**: Successfully parsing adverts even though link text requires JavaScript

### ⚠️ Scrapers Needing Work

#### Boats.com
- **Status**: Likely blocked or needs selector updates
- **Findings**: 0 listings
- **Next Steps**: Check for bot protection, update selectors

#### SoutherlyBrokerage
- **Status**: Running but not finding listings
- **Possible Issues**:
  - CSS selectors don't match current HTML structure
  - Site may have changed layout
  - May need browser-based scraping instead of HTTP
- **Next Steps**:
  - Inspect actual HTML structure
  - Update selectors if needed

## Configuration

### Enabled Sites
```json
"enabled_sites": [
  "apolloduck",
  "yachtworld",
  "boats.com",
  "networkyachtbrokers",
  "moodyowners",
  "westerlyowners",
  "southerlybrokerage"
]
```

### Search Criteria
```json
"models": [
  "Moody 376",
  "Moody 38",
  "Moody 425",
  "Moody 37",
  "Southerly 115",
  "Westerly Oceanranger",
  "Westerly Oceanlord"
],
"keel_types": [],
"max_draft": 1.5,
"min_year": 1980,
"max_year": 2025
```

## Technical Details

### Fixed Issues
1. ✅ Keel type filtering - Fixed to allow empty keel_types array
2. ✅ NetworkYachtBrokers selectors - Updated to match actual HTML structure
3. ✅ Playwright installation - Deployed to remote server
4. ✅ Cloudflare detection - Added detection and waiting logic

### Known Limitations
1. **Cloudflare Protection**: YachtWorld uses aggressive bot detection
2. **Owner Sites**: May need updated selectors or different scraping approach
3. **Rate Limiting**: Respects robots.txt and has built-in rate limiting

## Recommendations

### Short Term
1. **Focus on working scrapers**: ApolloDuck (17 boats) + NYB (1 boat) = good coverage
2. **Disable non-working scrapers** to speed up scraping runs
3. **Monitor for new listings** on working scrapers

### Medium Term
1. **Fix owner sites**: Investigate HTML structure and update selectors
2. **Boats.com**: Check for bot protection, update if possible
3. **Add monitoring**: Email/Slack notifications for new listings

### Long Term
1. **YachtWorld alternatives**:
   - Look for official API
   - Consider commercial scraping service if critical
   - Manual checks as supplement
2. **Additional sources**: Research other UK boat listing sites
3. **Automation**: Set up cron job for regular scraping

## Usage

```bash
# Run scraper once
make run-remote

# View logs
make logs

# Check database
make db-count

# View status
make status
```

## Next Steps

To improve coverage, prioritize:
1. Fix MoodyOwners scraper (forum-based)
2. Fix WesterlyOwners scraper
3. Fix SoutherlyBrokerage scraper
4. Consider disabling YachtWorld until Cloudflare bypass solution found
