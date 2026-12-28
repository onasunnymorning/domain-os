# ADR 0034 — The host list follows the contact list, and a host name is counted across registrars by the worker

- Status: Accepted
- Date: 2026-12-28
- Relates to: ADR 0033 (the contact list, whose rules this follows), ADR 0032 (the domain list), ADR 0031 (list exports), ADR 0024 §3 (launch applications name hosts), ADR 0010 (schema changes), ADR 0018 (where a setting lives), INV-11 (cursor pagination)

## Context

An administrator has to find a host, see whose it is and what uses it, find the hosts nothing uses, and see which nameservers the registry leans on. The API had a host list no page read. Its one text filter (`name_like`) was `ILIKE '%…%'` with no index, its count was exact and unbounded, and nothing stopped a slow query.

Two things about hosts shape the answer.

**A host object belongs to one registrar.** The same name (`ns1.cloudflare.com`) exists once for every registrar whose customers use it. One host object says little; the name, taken across registrars, says how much of the registry depends on it.

**A registry holds more nameserver links than anything else.** Every domain has two or more. "Which hosts have the most domains" is a count of every link, and "how many domains use this name" for a large DNS provider is a count of millions.

The stored `linked` status is recomputed when a domain's nameservers change, but not by every path that changes a link (an import, a purge), and it knows nothing of launch applications. EPP works a host's links out when it needs them (`GetHostAssociationCount`).

## Decision

1. **One filter type, validated in the domain.** `queries.ListHostsFilter` is what the list, the count and the export take. `Validate()` refuses what makes no sense with `entities.ErrInvalidHostFilter`, answered as 400. The SQL for every filter is written once, in `setHostFilters` (`internal/infrastructure/db/postgres/host_search.go`).

2. **The filters.**

   | Parameter | Matches |
   |---|---|
   | `q` | the name contains this text, whatever its case; at least three characters |
   | `name_equals` | exactly this name: one host for each registrar that made it |
   | `clid_equals` | sponsored by this registrar |
   | `address` | has this IP address |
   | `status` | every status listed (comma-separated); not `linked`, see `usage` |
   | `usage` | `used` or `unused` (decision 4) |
   | `created_after`, `created_before` | the creation date |
   | `roid_greater_than`, `roid_less_than` | the ROID |

   `name_like` is gone; nothing read it.

3. **Pages by ROID**, ascending by default and descending with `sort_order=desc`, by keyset. There is no other order of host objects: the order an administrator wants beyond "newest" is "most used", and that is an order of names (decision 7).

4. **Usage is worked out when asked, not stored.** A host is used when a domain has it as a nameserver or an open launch application of its registrar names it, which is the rule an EPP `<host:delete>` already goes by. `usage=unused` is two `NOT EXISTS`, each one probe of an index that already exists. As for contacts (ADR 0033, decision 5), where nearly every host is used a page of unused ones means examining many, and the time limit bounds it.

5. **A row counts its domains, to a low cap.** Each row of a page says how many domains use the host, counted from the index of `domain_hosts` as far as `entities.HostListLinkCap` (1,000) and no further (`DomainsCapped`). A page of fifty therefore reads fifty thousand index entries at the very most, whatever the hosts are. The exact figure for one host is its usage (decision 6); the figure for a name is decision 7.

6. **Where a host is used.** `GET /hosts/{roid}/usage` gives the number of domains that have the host as a nameserver, how many of those another registrar sponsors, the number of open launch applications, and how many host objects carry the same name (`entities.HostUsage`). It reads at most `entities.HostCountCap` (100,000) links and says `Capped` past that. The domains themselves are the domain list's `nameserver` filter (ADR 0032); there is no second list of them. Given a name it matches every registrar's host of that name; given a host ROID it matches that one host object, which is what a host's page asks for. A host's page does not narrow by the host's registrar: a domain can use a host another registrar sponsors (imported data, a domain transferred away from its hosts' registrar), and `OtherRegistrarDomains` says how many do.

7. **A host name is counted across registrars by the worker, and the list of names reads what it wrote.** `host_name_usage` holds one row per name a host carries: how many host objects have it (which is how many registrars, since a registrar has at most one) and how many nameserver links they have together. `GET /hosts/names` lists the rows from the highest figure down, by domains (the default) or by hosts (`sort_by`), each order ending on the name and paged by keyset; `q`, `shared=true` (more than one registrar) and `usage` narrow it. `GET /hosts/names/{name}` reads one row.

   The figures cannot be worked out on a request: ranking names is a count of every link. They cannot cheaply be kept right on every write either. A counter per name would be changed by every domain create, update, delete, transfer, purge and import, each of which would then contend for the row of the name it shares with a million other domains. That is the contention a registry must not have on its busiest row.

   So the `refresh-host-names` schedule counts them, daily, **a range of names at a time** (`HostNameUsageRepository.CountHostNames`): the next 2,000 names in name order, read from the unique index of `hosts` and the host index of `domain_hosts`, in one short transaction, then a pause. It writes only the names whose figures changed and removes the names no host carries any more, so after the first pass the write volume follows the day's registrations and not the size of the registry. A pass that stops goes on from its last range. Because a row is written only when it changes, its stored time is when its figures last changed; what the API reports as a name's `CountedAt` is the last complete pass when that is later (`HostNameService`).

   The cost is that the figures are as old as the last pass. The list says when that was (`Counted`), and a host made since has no row (`GET /hosts/names/{name}` is 404, `entities.ErrHostNameNotCounted`). Everything about one host object (decisions 4 to 6) is read live and does not depend on the pass.

8. **A count is exact to 100,000 and an estimate past it**, as for contacts (ADR 0033, decision 7): `GET /hosts/count` counts at most `entities.HostCountCap` matching rows, then asks the planner (`Estimated`), and answers the bare cap (`Capped`) only when the planner has no usable figure. The shared code is `countUpTo`.

9. **A search has a time limit.** The list runs under a 15 second statement timeout, the count and the usage under 5, one range of the worker's count under 2 minutes. A request stopped by it is `entities.ErrHostSearchTimeout`, answered as 503. The limits are constants (ADR 0018).

10. **A text search asks first how much it matches.** A list ordered by an indexed column and narrowed by "contains" has two plans: find the matches in the trigram index and sort them, or walk the order's index and test every row. The planner chooses by its estimate of how many rows match, and when it expects many and there are few it walks most of the table to fill one page. On three million hosts a search for one provider's four names took 2.2 seconds that way and 4 milliseconds the other.

    So a list with a search first counts its matches in the trigram index, as far as 10,000 (`fewMatch`, a few milliseconds). With that many or fewer it orders by an expression no index holds (`orderFor`), which leaves the planner only the first plan. With more it orders by the column, and the walk fills a page quickly because matches are dense. The hosts list, the host names list and the contacts list all do this; the contacts list had the same fault.

11. **The list returns a row, not the host.** `entities.HostListItem` has the name, ROID, addresses, sponsoring registrar, dates, `Domains` and `Used`. Statuses and who created and last updated the host stay on `GET /hosts/{roid}`.

12. **Indexes are built at startup, without blocking**, by the pass that builds the domain list's (`ensureDomainSearchIndexes`, under its advisory lock): a trigram index of the host name, `(cl_id, ro_id)` so that a registrar's hosts are paged from the index, `created_at`, the address column of `host_addresses` (its key starts with the host), and on `host_name_usage` one index per order and a trigram index of the name. Expand-only (ADR 0010).

13. **The list can be exported** (ADR 0031). `POST /hosts/exports` takes the list's parameters, and `HostExportSource` reads its pages through `ListHosts`, so a file holds the rows of decision 11. A count of domains that stopped at the row's cap is written `1000+`.

## Consequences

- "Most used" is a question about names, not host objects. The hosts list cannot be ordered by domains; the names list can, and each name links to its host objects (`name_equals`) and to its domains (`nameserver`).
- The names list is a day old at worst, and says how old. After an escrow import the pass can be started by hand (the `refresh-host-names` workflow).
- The first pass after this is deployed writes a row per name. It runs in ranges like every other pass; it only takes longer.
- A name on tens of millions of domains makes its range of the count slow (about a second per million links). Past the two-minute limit the pass fails on that range and is retried; if such a name exists the limit is what to revisit, here.
- The count of unused hosts reads until it has found 100,000 of them or its 5 seconds are up. In a registry where few hosts are unused it is stopped, the page shows no total, and the list itself still works.
- A host created a moment ago is unused until its domain is. A page that lists unused hosts to clean up should leave out the newest, with `created_before`.
- Unused says nothing uses the host now. It does not say the host may be deleted: a status may forbid it.
- The trigram indexes need `pg_trgm`, as the other lists' do. Without it `q` is a scan, cut off by the time limit on a large table.
- `idx_hosts_cl_id` is now covered by `idx_hosts_cl_id_ro_id`. It stays until a contract migration drops it (ADR 0010).

## Not decided here: what a nameserver is used for

Which names belong to parking services, to DNS providers, to registrars' own defaults is not something the registry's data says. It is a classification of host names, kept as reference data (ADR 0027), and `host_name_usage` is what it would join to: with a class on a name, "how many domains are parked" is a sum over rows that already exist. That is a follow-up with decisions of its own (who maintains the classes, whether a pattern or a list, what is shown publicly) and gets its own ADR.

## What a new filter needs

1. A field on `queries.ListHostsFilter`, in `Validate()` if it can be wrong, in `ToQueryParams()`, `IsEmpty()` and `Describe()`.
2. Its predicate in `setHostFilters`, and a case in `HostSearchSuite`.
3. Its query parameter in `getHostListFilterFromContext`.
4. On the page: `frontend/lib/hosts/listFilters.ts`.
