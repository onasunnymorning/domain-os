# ADR 0027 — Ecosystem reference data: what ICANN and IANA publish, kept beside the registry's own data

- **Status:** Accepted
- **Date:** 2026-12-20
- **Deciders:** Platform / Registry
- **Relates to:** [ADR 0018](0018-where-configuration-lives.md) (source URLs are deployment settings; the data is in typed tables), [ADR 0010](0010-database-migrations.md) (the tables are additive), [ADR 0024](0024-launch-phases-and-epp-launch-extension.md) §4 (the TMCH refresh, whose shape this follows), [ADR 0011](0011-reserved-domains-and-blocked-names.md) (the Spec 5 import, an earlier one not yet on this pattern)

## Context

A registry does not exist alone. Every TLD it runs is also described by someone else: ICANN publishes the contract behind each gTLD, IANA the delegation of every TLD in the root. Until now the registry knew none of that. An administrator setting up a TLD typed its name, chose its operator and accepted a type guessed from the name's length, and nothing said whether the name was a contracted gTLD, who ICANN thinks operates it, or that an IDN ccTLD is not a generic TLD.

The data exists and is public. What was missing is a rule for holding it: where it lives, how fresh it must be, and how much the registry is allowed to trust it.

The sources, checked on 2026-12-20:

| Source | Covers | Publisher |
|---|---|---|
| `gtlds.json` (v2) | every gTLD with a Registry Agreement, past or present: operator, U-label, contract and delegation dates, Specification 13 | ICANN |
| `tlds-alpha-by-domain.txt`, RDAP for the root, the RDAP bootstrap file | every delegated TLD, ccTLDs included: manager, contacts, name servers, DS records | IANA |
| New gTLD Program 2026 round applications | applied-for strings and applicants | ICANN, as a CSV download only |
| Public Suffix List | the zones below a TLD that take registrations | volunteers; not an authority |

There is no ICANN feed for ccTLDs, because ccTLDs have no contract with ICANN. IANA is their authority.

## Decision

1. **Reference data is a copy, kept apart.** Each source is stored whole in its own typed table (`reference_gtld_contracts`, and one per later source) and never merged into `tlds`, `registry_operators` or any other table the registry owns. A fact about a TLD from ICANN and the registry's own record of that TLD are two rows in two tables, and the code can always tell which is which.
2. **It suggests; it never decides.** Reference data fills a form, labels a page and raises a warning. It is never applied without an administrator accepting it, it never blocks an operation, and no protocol path (EPP, RDAP, WHOIS, DNS) reads it. Where it disagrees with the registry's own data, the registry's data stands and the difference is shown.
3. **Every fact carries its source and its age.** `reference_sets` holds one row per source: when the publisher generated what is stored, when this installation last fetched it, from where, and how many entries it holds. Anything the API or the UI shows from a source is shown with that.
4. **Platform-wide and readable by any authenticated caller.** The data is public and belongs to no tenant ([ADR 0006](0006-tenancy-model.md) does not apply). Refreshing it on request, and uploading a source that has to be uploaded, need `registry:policy:admin`.
5. **Refreshed by the worker, replaced whole, never backwards.** One workflow, `RefreshReferenceData`, on the `refresh-reference-data` schedule, fetches every source through one activity that uses the database directly. A source is replaced in one transaction, under a lock, only when the fetched generation is later than the stored one; the same generation fetched again records the fetch time and nothing else. One source failing does not stop the others. No request path fetches from a publisher.
6. **Sources are deployment settings.** Each source's URL is an environment variable with the publisher's URL as its default, registered in `internal/config/env_registry.go` (ADR 0018). Setting a source's URL to `off` disables it: an installation that must not make outbound requests loses the suggestions and nothing else. The interval is `REFERENCE_REFRESH_INTERVAL`, a day by default and never under eight hours, which is how long ICANN lets `gtlds.json` be cached.
7. **A polite client.** One request per source per refresh where the publisher offers a file; a conditional request (`If-Modified-Since`) where the stored copy is known; a size cap and a timeout on every download; redirects followed only to the same host. A source that offers no file and disallows automated access to its API is not fetched at all: an administrator downloads the publisher's export and uploads it, and the upload time is shown as its age.
8. **No events.** A refresh changes no registry object, so it writes no outbox event. What happened is in the workflow's result and in `reference_sets`.
9. **Authority is named.** ICANN and IANA sources are labelled as such. A source that is not an authority (the Public Suffix List) is stored and shown under a label that says so.

## What ships first

The first source is `gtlds.json`: `ReferenceService` (`Status`, `Refresh`, `LookupTLD`, `SearchOperators`), `GET /reference`, `GET /reference/tlds/{name}`, `GET /reference/operators` and `POST /reference/refresh`. The shared pieces (`reference_sets`, the capped fetcher in `internal/infrastructure/reference`, the status and refresh endpoints) are keyed by source name and hold nothing specific to TLDs, so the next sources, and the older registrar and Spec 5 imports when they move, add a table and a parser and nothing else.

`gtlds.json` has two fields this installation does not store because ICANN publishes them empty for every entry today: `registryOperatorCountryCode` is kept as a column for when it is filled, and `registryClassDomainNameList` is not read.

## Consequences

- The worker makes outbound HTTPS requests to `www.icann.org` once a day by default. Deployments with egress rules need to allow it or set `ICANN_GTLDS_URL=off`.
- Suggestions are as old as the last successful refresh. The status endpoint and the UI show that age; nothing fails when a source is stale.
- `gtlds.json` lists terminated agreements with no operator. A lookup returns them marked as terminated; the operator search leaves them out.
- A TLD's type can come from reference data instead of from the length of its name. That change to `CreateTLDCommand` arrives with the IANA sources, which are what distinguish an IDN ccTLD from a gTLD.

## Alternatives rejected

- **Fetching when the wizard asks.** It puts a third party on a request path and makes the form as slow and as available as the publisher.
- **Columns on `tlds` and `registry_operators`.** It erases the difference between what the registry decided and what someone else published, and a refresh would then be an update to registry data.
- **Calling the 2026 round site's API.** Its `robots.txt` disallows it. The site's own CSV export, uploaded by an administrator, carries the same data.
