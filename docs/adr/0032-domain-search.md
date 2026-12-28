# ADR 0032 — The domain list is one filter, a few orders, a bounded count and a time limit

- Status: Accepted
- Date: 2026-12-26
- Relates to: ADR 0031 (list exports), ADR 0010 (schema changes), ADR 0025 (registrar families), INV-11 (cursor pagination)

## Context

The domain list is what an administrator searches, and since ADR 0031 what they export. It had six filters, one order (ROID), an exact count over the whole table shown as the total whatever the filters, a name search (`ILIKE '%…%'`) no index could serve, and nothing that stopped a slow query. At a few million domains each of those is a way to hang a page or the database.

## Decision

1. **One filter type, validated in the domain.** `queries.ListDomainsFilter` is what the list, the count and the export all take, so they cannot ask different questions. `Validate()` refuses what makes no sense (an unknown status, lifecycle or order; a nameserver together with "no nameservers") with `entities.ErrInvalidDomainFilter`, answered as 400. The SQL for every filter is written once, in `setDomainFilters` (`internal/infrastructure/db/postgres/domain_search.go`).

2. **The filters.** Beside name, registrar, TLD, ROID range and the created and expiry ranges:

   | Parameter | Matches |
   |---|---|
   | `status` | every EPP status listed (comma-separated), e.g. `clientHold,serverTransferProhibited` |
   | `lifecycle` | `expired`, `add_grace`, `renew_grace`, `auto_renew_grace`, `transfer_grace`, `redemption`, `pending_purge`, `pending_restore` (`entities.DomainLifecycles`), judged at the time of the request |
   | `contact_id` | the contact in any role (registrant, admin, tech, billing) |
   | `nameserver` | delegated to this host: a host name (every registrar's host of it) or a host ROID (that one host object) |
   | `no_nameservers` | no host attached |
   | `dnssec` | `signed` or `unsigned` (has DS records or not) |
   | `registration_phase` | registered in the phase of this name (ADR 0030) |
   | `transferred_after` | last changed registrar after this time |
   | `family_equals` | sponsored by a member of this registrar family (ADR 0025) |
   | `idn` | internationalised names only (`xn--`) |

   The ROID bounds take a ROID or its plain number. "Expiring within N days" is not a parameter: it is an expiry range, which the page builds.

3. **Four orders, each with its own cursor.** `sort_by` is `roid` (the default), `name`, `expiry` or `created`; `sort_order` is `asc` or `desc`. Every order ends on the ROID, so it is total, and pages by keyset: the cursor carries the last row's value and ROID and the next page is a row comparison (`(expiry_date, ro_id) > (?, ?)`), never an offset. A cursor belongs to the order that issued it; one that cannot be read under the order asked for is refused as an invalid filter. The ROID order keeps the cursor it always had, so existing callers are not affected.

4. **A count stops at 100,000.** `GET /domains/count` takes the list's filters and counts at most `entities.DomainCountCap` matching rows; past that it answers the cap with `Capped: true`, which the page shows as "100,000+". With no filter and a table larger than the cap it answers the planner's estimate with `Estimated: true` instead of scanning. An exact count of millions of rows is not worth what it costs to show a total. `DomainRepository.Count` (exact) stays for the callers that need a true figure and are not on a request path.

5. **A search has a time limit.** The list runs under a 15 second statement timeout and the count under 5 (`SET LOCAL` in the query's own transaction). A query stopped by it is `entities.ErrDomainSearchTimeout`, answered as 503 with "narrow the filters". The page treats the count as optional: without it the list still shows. The limits are constants, not settings (ADR 0018): nothing about a deployment should make a slower search acceptable.

6. **Indexes are built at startup, without blocking.** `ensureDomainSearchIndexes` creates `pg_trgm` and four indexes with `CREATE INDEX CONCURRENTLY IF NOT EXISTS`: a trigram index on the name (what makes "contains" search usable), `created_at`, and partial indexes on `transferred_at` and on IDN names. A failure is logged and startup goes on: the search works without them, slower, and the next start tries again (an index left invalid by an interrupted build is dropped first). One node builds at a time, under an advisory lock: an index another node is still building looks invalid too, so a node that does not get the lock leaves the indexes alone. This is expand-only (ADR 0010).

## Consequences

- The list is not a snapshot under any order. Sorting by expiry over a table that is being renewed can show a domain twice or skip it between pages, as any keyset over a changing column does. An export in a non-default order inherits this; the default ROID order does not move.
- Status and lifecycle filters read columns no index covers. They are fast when combined with a TLD, a registrar or a date range and bounded by the time limit when they are not. An index per status was not added: seventeen boolean indexes cost every write.
- The trigram index needs the `pg_trgm` extension, which the database role must be allowed to create. Where it is not, name search stays a scan and is cut off by the time limit on a large table.
- Searches shorter than three characters cannot use the trigram index.
- The capped count means the page can say "100,000+" and no more. The export does not depend on the count (ADR 0031, decision 2).

## What a new filter needs

1. A field on `queries.ListDomainsFilter`, in `Validate()` if it can be wrong, in `ToQueryParams()` and in `IsEmpty()`.
2. Its predicate in `setDomainFilters`, and a case in `DomainSearchSuite`.
3. Its query parameter in `getDomainListFilterFromContext`.
4. On the page: a field in `frontend/lib/domains/listFilters.ts` (address key and API parameter) and its control.

The export needs nothing: it carries the same filter.
