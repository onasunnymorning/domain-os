# ADR 0033 — The contact list is one filter, one search index, a count that estimates and a usage worked out on read

- Status: Accepted
- Date: 2026-12-28
- Relates to: ADR 0032 (the domain list, whose rules this follows), ADR 0024 §3 (launch applications name contacts), ADR 0010 (schema changes), INV-11 (cursor pagination)

## Context

An administrator has to find a contact, see whose it is and where it is used, and find the contacts nothing uses. The API had a contact list no page read. Its two text filters (`id_like`, `email_like`) were `ILIKE '%…%'` with no index, its filtered count was exact and unbounded, nothing stopped a slow query, and every row carried the contact's authorisation code.

A registry can be assumed to hold more contacts than domains: up to four per domain, and the ones left behind when a domain is deleted or its contacts are replaced.

The stored `linked` status is not kept up to date. EPP works it out on each `info` from the domains and the open launch applications (`CountContactLinks`), so "unused" cannot be read from a column.

## Decision

1. **One filter type, validated in the domain.** `queries.ListContactsFilter` is what the list and the count take. `Validate()` refuses what makes no sense with `entities.ErrInvalidContactFilter`, answered as 400. The SQL for every filter is written once, in `setContactFilters` (`internal/infrastructure/db/postgres/contact_search.go`).

2. **The filters.**

   | Parameter | Matches |
   |---|---|
   | `q` | the ID, email, name or organisation contains this text, whatever its case; at least three characters |
   | `id_equals` | this contact ID |
   | `clid_equals` | sponsored by this registrar |
   | `country_equals` | an address in this country |
   | `status` | every status listed (comma-separated); not `linked`, see `usage` |
   | `usage` | `used` or `unused` (decision 5) |
   | `created_after`, `created_before` | the creation date |
   | `roid_greater_than`, `roid_less_than` | the ROID |

   `id_like` and `email_like` are gone; nothing read them.

3. **One search box, one index.** `q` reads one expression: the ID, the email and both forms (internationalised and localised) of the name and the organisation, joined and lower-cased (`contactSearchText`). One trigram index over that expression answers "contains" for all six columns. Four indexes, one per column, would let each be searched apart, and would cost every contact create and update four times over; an administrator looking for a contact does not know which column holds what they remember. A search shorter than three characters is refused, not run: it could not use the index and would read every contact.

4. **Pages by ROID.** The list is ordered by ROID, ascending by default and descending with `sort_order=desc`, and pages by keyset on it. There is no other order: nothing asks for one, and each would need its own index.

5. **Usage is worked out when asked, not stored.** A contact is used when a domain names it in any role or an open launch application does, which is the rule an EPP `<contact:delete>` already goes by. `usage=unused` is eight `NOT EXISTS`, each one probe of an index that already exists (the four contact columns of `domains` and of `launch_applications`). It is always right, and it costs a few index reads per contact examined.

   The cost is that where nearly every contact is used, filling a page of unused ones means examining many, and the time limit is what bounds it. A stored flag would read at once, and would have to be kept right by every domain create, update, delete, transfer, purge and import, and by every change of a launch application. It was not built. If the time limit is met in practice, the flag is the next step, and this ADR is where to record it.

   Each row of the list says whether the contact is used (`Used`), from the same predicate, asked only for the rows of the page.

6. **Where a contact is used.** `GET /contacts/{id}/usage` gives the number of domains that name the contact, the number per role, how many of those domains another registrar sponsors, and the number of open launch applications (`entities.ContactUsage`). It reads at most `entities.ContactCountCap` domains in one pass and says `Capped` past that, so a contact on millions of domains (a privacy service's) costs no more than one on a hundred thousand. The domains themselves are the domain list's `contact_id` filter (ADR 0032); there is no second list of them.

7. **A count is exact to 100,000 and an estimate past it.** `GET /contacts/count` counts at most `entities.ContactCountCap` matching rows. Past that it asks the planner how many rows it expects for the same filter (`EXPLAIN`, which plans and does not run) and answers that with `Estimated: true`, so a page can say "about 2.4 million". Only when the planner's figure is no use (it does not agree there are more than the cap) is the answer the cap with `Capped: true`. With no filter it is the planner's estimate of the table.

   This differs from ADR 0032, where a count past the cap is always "100,000+". That answer says the least exactly where the number matters most. The estimate is good for what an index knows (a registrar, a date range) and rough for a text search or a usage filter; it is labelled an estimate either way. The domain list should follow; that is a change to ADR 0032 and is not made here.

8. **A search has a time limit.** As in ADR 0032: the list runs under a 15 second statement timeout, the count and the usage under 5. A query stopped by it is `entities.ErrContactSearchTimeout`, answered as 503. The limits are constants (ADR 0018).

9. **The list returns a row, not the contact.** `entities.ContactListItem` has the ID, ROID, name, organisation, email, country, sponsoring registrar, dates and `Used`. The authorisation code and the rest of the postal detail stay on `GET /contacts/{id}`.

10. **Indexes are built at startup, without blocking**, by the pass that builds the domain list's (`ensureDomainSearchIndexes`, under its advisory lock): the trigram index of decision 3, `(cl_id, ro_id)` so that a registrar's contacts are paged from the index, and `created_at`. Expand-only (ADR 0010).

11. **The list can be exported** (ADR 0031). `POST /contacts/exports` takes the list's parameters, and `ContactExportSource` reads its pages through `ListContacts`, so a file holds the rows of decision 9 and nothing more: no authorisation code, no postal detail. Its first line names the filters, from `ListContactsFilter.Describe()`.

## Consequences

- A text search cannot be limited to one column. Searching for `example.com` finds it in an email and in an organisation's name alike.
- Country and status read columns no index covers. They are fast with a registrar or a search, and bounded by the time limit alone.
- The trigram index needs `pg_trgm`, as the domain list's does. Without it `q` is a scan, cut off by the time limit on a large table.
- A contact created a moment ago is unused until its domain is. A page that lists unused contacts to clean up should leave out the newest, with `created_before`.
- Unused says nothing uses the contact now. It does not say the contact may be deleted: a status may forbid it.
- An export of a filter that the time limit cuts off fails the same way the list does, on the page it stopped at; the background export resumes from its last part on a retry (ADR 0031).
- A search asks first how many contacts it matches, so that a search with few matches is never answered by walking the ROID index (ADR 0034, decision 10).
- The estimate moves with the table's statistics. Two counts of the same filter can differ after an `ANALYZE`.

## What a new filter needs

1. A field on `queries.ListContactsFilter`, in `Validate()` if it can be wrong, in `ToQueryParams()` and in `IsEmpty()`.
2. Its predicate in `setContactFilters`, and a case in `ContactSearchSuite`.
3. Its query parameter in `getContactListFilterFromContext`.
