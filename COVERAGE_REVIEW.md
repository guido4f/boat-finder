Boat Finder coverage review — 2 November 2026
===========================================

The running search has substantial coverage gaps. The highest-value work is to restore existing sources, follow their results pages, and make coverage failures visible. The agreed target is sailing boats in the **UK and France**, at least **35 ft**, with a **£130,000** asking-price ceiling. The length, budget and sailing preference come from the deployed settings/local defaults; UK and France was confirmed during this review.

This review inspected the current working tree, the deployed configuration, cron schedule, logs and PostgreSQL records, and public listing pages. Production was inspected read-only. No scraper, configuration, database or notification changes were deployed. The working tree already contained substantial uncommitted development before this review.

**Confirmed example: the user's 1991 Ovni 43s**

The [Waterside advert supplied during the review](https://www.watersideboatsales.com/boats-for-sale/1991-ovni-43s-hayling-island-hampshire-10355163/) advertises a sailing boat at **£115,000**, **13 m / about 42.7 ft**, in **Hayling Island, Hampshire**. It fits the requested size, budget and UK/France location. A database search for the listing ID and Ovni titles returned only two different, old Ovni listings; this advert was absent.

The causes were verified from the production server:

- `watersideboatsales` is not in the deployed `enabled_sites` list, so the daily job never runs this broker's adapter.
- The deployed user-agent, `BoatFinder/1.0 (Boat listing monitor)`, receives **HTTP 403** for the broker's robots.txt, index and this detail page. The newer local default, `Mozilla/5.0 (compatible; BoatFinder/1.0; boat listing monitor)`, receives **HTTP 200** for all three. It still identifies itself as BoatFinder. Updating the remote user-agent explicitly is necessary; a binary update alone retains the old configured value.
- The advert is on **results page 5**, not page 1. This was verified by following the broker's published numbered links at three-second intervals. The newer local generic adapter recognizes these pagination links, within its 25-page cap. The published robots rules allow the ordinary index/detail paths used for this check; disallowed query variants were not used.
- Replaying the captured page-five HTML and this boat's detail HTML through the existing local collector produced `1991 Ovni 43s`, `115000 GBP`, `42.65 ft`, type `sail`, and passed the current size/price/type matcher. Other boats' detail requests were stubbed in that offline check; this proves the specific Ovni path, not every Waterside listing.

The first concrete repair should therefore be a compatible deployment plus explicit configuration updates for **Waterside and the HTTP user-agent**, followed by a dry-run assertion that this exact URL is discovered through pagination. The local code already contains relevant improvements, but they have not been connected to the daily production configuration. The broker's [syndicated advert](https://uk.boats.com/sailing-boats/1991-ovni-43s-10355163/) also reports the same price, size and location; Boats.com's current blocking prevents relying on that route.

**Measured coverage**

The daily job runs at 11:00 through cron. The inactive systemd service does not mean the scheduled job has stopped. On 2 November the job reported 208 records, but the database contained only 71 distinct listing records refreshed that day:

| Source | Records reported by scraper | Distinct database records refreshed today | Finding |
| --- | ---: | ---: | --- |
| Apollo Duck | 8 | 8 | One unfiltered results page |
| Moody Owners | 176 | 40 | Repeated parsing of nested forum elements inflates the count |
| Network Yacht Brokers | 24 | 23 | One results page; duplicates also occur |
| Westerly Owners | 0 | 0 | Site migration has broken the advert selector |
| YachtWorld | 0 | 0 | Unresolved Cloudflare challenge |
| Boats.com | 0 | 0 | Unresolved Cloudflare challenge |
| Southerly Brokerage | 0 | 0 | No cards matched; zero alone does not establish whether suitable unsold stock exists |
| Hallberg-Rassy, Hanse and Jeanneau owners | 0 each | 0 | No results; adapters need individual verification |
| Beneteau Owners | Error | 0 | TLS handshake timeout |

There are **4,218 records marked active**, of which **3,825 (90.7%) have not been seen for over 30 days**. These are stored listing records, not a verified count of unique boats currently for sale. Many broker sources last refreshed on 23–24 September; Boatshed and The Yacht Market last refreshed on 31 March. Westerly last refreshed on 21 October.

**1. Restore sources through an explicit configuration update — highest priority.**

The deployed `enabled_sites` contains 11 sources. The local registry/default configuration supports 32, including Clarke & Carter, Clipper Marine, Ancasta, Yachtsnet, Boatpoint and other broker sources absent from the daily configuration. Loading the configuration replaces the default source list; deploying a newer binary alone does not enable them. The Makefile also deliberately preserves the remote configuration during deployment.

Verify each additional source using a run that writes neither to the database nor email, then add the working sources explicitly. Start with brokers that previously supplied records and relevant UK/France stock. A registered adapter is not evidence that a source works today, so do not treat all 32 as validated coverage.

References: [configuration defaults](internal/config/config.go), [source registry](internal/scraper/scraper.go), [broker adapters](internal/scraper/generic_brokers.go), [deployment targets](Makefile).

**2. Repair Westerly Owners for its new site.**

The old domain redirects to `westerly-owners.org`. A direct HTTP request from the production server during this review returned 200, **61 results**, 12 `/product/` links on the first page and no `/advert/` links. The current scraper only selects `/advert/` and assumes a single page. The published second-page URL uses `?product-page=2`; the shared pagination recognizer does not support this key either. Cached web results showed an older total of 55, so the direct server response was used for the count above. These totals include sold and unsuitable boats.

Update the domain, product-card parsing, stable listing identity and pagination together. Preserve old/new URL aliases so the domain migration does not email previously seen boats again. Extract explicit sale status from each card/detail page; avoid interpreting references to a previous sale in prose as the current boat being sold.

Evidence: [current sales index](https://westerly-owners.org/boats-for-sale/), [second results page](https://westerly-owners.org/boats-for-sale/?product-page=2), [current scraper](internal/scraper/westerlyowners.go).

**3. Crawl beyond page one and distinguish complete from partial crawls.**

Apollo Duck, Network Yacht Brokers, YachtWorld and Boats.com each fetch one results page per search. With an empty model list, Apollo Duck requests `/boats/`, so eight recent listings across a broad inventory were the entire day's input. NYB explicitly logs that pagination is limited to page one. Its public unfiltered index displayed 948 boats over 40 pages when checked; that is the worldwide inventory, not the count matching the user's criteria. Its page links use `page_no`, which the shared pagination helper does not recognize.

The generic broker crawler follows some pagination but stops at 25 index pages and 400 detail requests. That may cover a small broker, but it does not establish complete aggregator coverage. Boats.com additionally constructs a date filter for yesterday, so its intended discovery window would miss older stock and recovery after outages if the site honors that parameter.

Use source-published next links, deduplicate URLs and stable IDs, preserve the search filters and return a completion status when a limit, error or cancellation interrupts the crawl. Use frequent discovery of recent listings plus a periodic full inventory sweep with a saved cursor for large sources. A new-only search is insufficient for price reductions and older listings that become relevant.

References: [Apollo Duck](internal/scraper/apolloduck.go), [NYB](internal/scraper/networkyachtbrokers.go), [Boats.com](internal/scraper/boatscom.go), [pagination helper and limits](internal/scraper/generic_brokers.go), [NYB public results](https://www.networkyachtbrokers.com/results/).

**4. Implement UK and France consistently, including French numbers and currencies.**

NYB hard-codes `country=GB`; Boats.com hard-codes the United Kingdom. Other adapters search worldwide. `SearchCriteria.Locations` is not used by `Matches`, and the configuration has no country list. France is therefore not a consistently covered search region.

Add an explicit country list such as `countries: ["GB", "FR"]`, and use the boat's advertised location. Run separate country searches when a source only supports one country at a time. Keep unresolved locations as candidates for checking, rather than silently rejecting them. The current country parser uses substring matching, including `us`, so it needs normalization before it can safely enforce country restrictions.

Temporary diagnostic tests against the current code reproduced these parsing results:

| Input | Current result | Consequence |
| --- | --- | --- |
| `110 000,00 €` | €11,000,000 | Can falsely reject an affordable boat |
| `95.000,00 €` | €95 | Can admit an expensive boat at a false price |
| `Prix: 95 000 € TTC` through the generic broker price extractor | No price | Budget cannot be checked |
| `LOA 11,50 m` | No length | Minimum length cannot be checked |

Support decimal commas, spaces/nonbreaking spaces, currency symbols before or after amounts, and French specification labels. Preserve the original amount/currency, and compare a GBP conversion using a dated exchange rate. Currently the EUR check only rejects figures above twice the GBP ceiling; it is not a conversion. Unknown prices should remain clearly marked for checking.

After existing coverage is working, evaluate additional French sources with accessible stock, such as [AYC's sailing inventory](https://www.ayc-yachtbroker.com/voiliers) and [XBOAT's sailing inventory](https://www.xboat.fr/bateaux-occasion-voiliers.html). Their inventories were located during this review; working adapters and permitted crawl paths have not been validated.

References: [search configuration](internal/config/config.go), [matching/currency logic](internal/models/models.go), [price and country extraction](internal/scraper/yachtworld.go), [length extraction](internal/scraper/ownersforums.go).

**5. Make failures and duplicates visible before trusting totals.**

The browser scraper logs an unresolved challenge but returns its HTML for parsing. Several model-based scrapers catch fetch failures and return zero listings without an error. The manager reports overall success if some other source returns data. Thus a successful daily job currently masks severe loss of coverage.

Return a per-source result with status, pages visited, unique listings discovered, matches, rejection reasons, detail failures and last successful run. Distinguish `complete`, `partial`, `blocked`, `failed`, and a verified empty inventory. Deduplicate before counting or saving. For Moody Owners, select outer topic rows rather than every element whose class contains `structItem`.

For blocked sources, use permitted feeds or direct broker coverage where available; do not rely on attempts to get past a challenge. Source-health reporting should make gaps apparent even when a run still finds some boats.

References: [browser challenge handling](internal/scraper/browser.go), [manager error handling](internal/scraper/scraper.go), [Moody topic selection](internal/scraper/moodyowners.go).

**6. Separate fresh, stale and confirmed unavailable listings.**

Today the database stored `2022 Jade 10ft Sailing Dinghy` as **68.90 ft** and the job emailed it. This is a confirmed production parsing error. Local length-parsing changes exist, but the current parser also disregards figures below 16 ft; it should recognize explicit small-boat lengths and reject those boats against the user's minimum. Keep unknown dimensions distinct from positively identified small boats, and log inconsistent title/specification values.

Stale stock also obscures useful changes. For example, the stored [Yachtsnet Victory 41](https://www.yachtsnet.co.uk/boats/b102425/b102425.htm) is £54,000 and was last seen on 2 January, while the checked [broker index](https://www.yachtsnet.co.uk/) advertised £42,000 and under offer.

The current retirement heuristic trusts a run if it sees at least half a source's active count, using a list that can include duplicates. An incomplete scrape can therefore retire valid records; repeated zero/small scrapes can also leave old records active indefinitely. Retire based on explicit sale status or repeated absence from verified complete crawls. Represent stale/unverified stock separately and display `last_seen`. Retain history and do not mass-delete records based on this audit.

The generic parser also filters against search criteria before storage, despite the top-level promise to save all listings. Store discoveries and evaluate matching centrally so rejected boats can be audited and re-evaluated when details, price or preferences change. Replace generic requirements such as a digit in every listing URL with source-specific listing patterns where needed.

References: [retirement](cmd/scraper/main.go), [generic filtering](internal/scraper/generic_brokers.go), [length extraction](internal/scraper/ownersforums.go).

**Deployment order and acceptance checks**

The production `listings` table currently has no `notified_at` column. The local database code requires it. Deploying the current local binary before its migration would break listing reads/saves. Migration 003 also marks all historical rows as already notified, which means it cannot by itself recover missed historical notifications.

1. Add a dry-run audit mode, source health results and representative regression fixtures. Keep the existing live job running during preparation.
2. Fix Westerly, pagination and deduplication; add UK/France scope and locale-aware parsing. Verify each restored source without database writes or email.
3. Review and back up the current database/configuration, apply compatible migrations, then deploy the tested binary and explicit source configuration.
4. Run a complete UK/France inventory refresh. Compare unique listings and matched boats by source against this baseline; count additions separately from duplicates and stale records.
5. Prepare a catch-up list of verified matches for review. Sending it is a separate action; this review sent no notifications.
6. Run frequent discovery plus periodic full sweeps, and surface failed/stale sources in the normal run summary.

Acceptance should prove that page-two boats are found, crawl failures cannot retire unseen stock, French monetary/length formats parse correctly, UK and France are both searched, genuine 10-foot boats fail the minimum, and a price reduction into budget can generate the intended notification without repeats. Record counts alone are not sufficient evidence of improvement.

The existing test suite passed with Go 1.25.6 (`go test ./...`). The temporary French-format diagnostic reproductions above confirmed uncovered cases; they were observations, not regression tests proving fixes. The separate offline Ovni collection assertion passed against captured live HTML. No application source files were changed by this review. At least one qualifying missed boat is confirmed; the full number of additional qualifying boats cannot be measured until the repairs and full refresh are completed.
