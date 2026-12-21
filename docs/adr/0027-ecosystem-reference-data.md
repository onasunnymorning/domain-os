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
| New gTLD Program 2026 round applications | applied-for strings and applicants, with each application's status | ICANN, as a CSV download from its site only |
| Public Suffix List | the zones below a TLD that take registrations | volunteers; not an authority |

There is no ICANN feed for ccTLDs, because ccTLDs have no contract with ICANN. IANA is their authority.

## Decision

1. **Reference data is a copy, kept apart.** Each source is stored whole in its own typed table (`reference_gtld_contracts`; `reference_root_tlds` for IANA's root data, whose three sources each write their own columns; `reference_gtld_applications` for the 2026 round; one per later publisher) and never merged into `tlds`, `registry_operators` or any other table the registry owns. A fact about a TLD from ICANN and the registry's own record of that TLD are two rows in two tables, and the code can always tell which is which.
2. **It suggests; it never decides.** Reference data fills a form, labels a page and raises a warning. It is never applied without an administrator accepting it, it never blocks an operation, and no protocol path (EPP, RDAP, WHOIS, DNS) reads it. Where it disagrees with the registry's own data, the registry's data stands and the difference is shown.
3. **Every fact carries its source and its age.** `reference_sets` holds one row per source: when the publisher generated what is stored, when this installation last fetched it, from where, and how many entries it holds. Anything the API or the UI shows from a source is shown with that.
4. **Platform-wide and readable by any authenticated caller.** The data is public and belongs to no tenant ([ADR 0006](0006-tenancy-model.md) does not apply). Refreshing it on request, and uploading a source that has to be uploaded, need `registry:policy:admin`.
5. **Refreshed by the worker, replaced whole, never backwards.** One workflow, `RefreshReferenceData`, on the `refresh-reference-data` schedule, fetches every source through activities that use the database directly: one for the sources published as a file, one for a source that has to be walked (decision 7). A source published as a file is replaced in one transaction, under a lock, only when the fetched generation is later than the stored one; the same generation fetched again records the fetch time and nothing else. One source failing does not stop the others. No request path fetches from a publisher.
6. **Sources are deployment settings.** Each source's URL is an environment variable with the publisher's URL as its default, registered in `internal/config/env_registry.go` (ADR 0018). Setting a source's URL to `off` disables it: an installation that must not make outbound requests loses the suggestions and nothing else. The interval is `REFERENCE_REFRESH_INTERVAL`, a day by default and never under eight hours, which is how long ICANN lets `gtlds.json` be cached.
7. **A polite client.** One request per source per refresh where the publisher offers a file; a conditional request (`If-Modified-Since`) where the stored copy is known; a size cap and a timeout on every download; redirects followed only to the same host. Where a publisher offers a query service and no file, and allows automated access to it (IANA's RDAP service for the root), the worker walks it: one request at a time, never more than one a second, only for the entries whose stored copy is older than that source's interval, and it stops when the service stops answering. A source that offers no file and disallows automated access to its API is not fetched at all: an administrator downloads the publisher's export and uploads it, and the upload time is shown as its age.
8. **No events.** A refresh changes no registry object, so it writes no outbox event. What happened is in the workflow's result and in `reference_sets`.
9. **Authority is named.** ICANN and IANA sources are labelled as such. A source that is not an authority (the Public Suffix List) is stored and shown under a label that says so.

## What ships first

The first source is `gtlds.json`: `ReferenceService` (`Status`, `Refresh`, `LookupTLD`, `SearchOperators`), `GET /reference`, `GET /reference/tlds/{name}`, `GET /reference/operators` and `POST /reference/refresh`. The shared pieces (`reference_sets`, the capped fetcher in `internal/infrastructure/reference`, the status and refresh endpoints) are keyed by source name and hold nothing specific to TLDs, so the next sources, and the older registrar and Spec 5 imports when they move, add a table and a parser and nothing else.

`gtlds.json` has two fields this installation does not store because ICANN publishes them empty for every entry today: `registryOperatorCountryCode` is kept as a column for when it is filled, and `registryClassDomainNameList` is not read.

## IANA's root data

The second source is what IANA publishes about the root zone. It is three sources, each with its own row in `reference_sets`, its own URL setting and its own `off`:

| Source | Setting | What it gives | How it is fetched |
|---|---|---|---|
| `iana-tlds` | `IANA_TLDS_URL` | every delegated TLD, by A-label | one file, daily |
| `iana-rdap-bootstrap` | `IANA_RDAP_BOOTSTRAP_URL` | the RDAP service of each TLD that has one | one file, daily |
| `iana-rdap` | `IANA_RDAP_URL`, `IANA_RDAP_INTERVAL` | per TLD: manager, administrative and technical contact, name servers, DS records, registration date, the registry's URL | one request per TLD, walked |

They fill one table, `reference_root_tlds`, a row per TLD. This is one table for one publisher's description of one thing, not a merge: each source writes only its own columns, and decision 1 holds between this table and `reference_gtld_contracts` and between both and the registry's own tables. The root list decides which rows are delegated TLDs; a row for a name only the bootstrap file lists is kept, not shown, so its URL is there when the root list catches up.

**The rate rule.** `iana-rdap` is about 1,440 requests, so it is never fetched whole on a timer and never on a request path. Each run of `RefreshReferenceData` asks only for the TLDs whose record is missing or older than `IANA_RDAP_INTERVAL` (a week by default, a day at least), at most one request a second, in an activity that heartbeats after each TLD and resumes after the last one when it is retried. A TLD whose request fails keeps the record it had and does not fail the run; five requests in a row that get no answer stop the walk, while an answer that is not a usable record is only that TLD's miss. `GET /reference/tlds/{name}` answers from the table and `POST /reference/refresh` reports the source as `deferred`: neither ever asks IANA.

**Contacts are the TLD's, not the operator's.** IANA records an administrative and a technical contact per TLD, and they are often the back-end provider's: for `.amsterdam` they are SIDN's, not Gemeente Amsterdam's. They are stored and returned with their organisation, and a form may only ever offer them as a suggestion that shows that organisation, never pre-filled. `GET /reference/operators` does not carry them: an operator's TLDs can have as many different contacts as it has back ends, and choosing among them is the administrator's job, from the TLD's own lookup.

**The TLD type.** A lookup carries `suggestedType`: `generic` for a TLD in `gtlds.json`; `country-code` for a TLD in the root list that is not in `gtlds.json` and is two letters or an IDN; nothing otherwise (`arpa`, a name in no source, or any name while `gtlds.json` has not been fetched, since then nothing is known to have no agreement). `CreateTLDCommand` and `POST /tlds` take an optional `Type`, validated by `TLD.SetType`; when it is absent the type is still guessed from the name's length, which takes `xn--p1ai` for a generic TLD. The registry does not look the type up itself: the form offers the suggestion and the administrator sends what they chose (decision 2).

## The 2026 round applications

The third source is the list of applications in ICANN's 2026 round of new gTLDs: `icann-gtld-applications`, in `reference_gtld_applications`, one row per application. An application is one applicant applying for one string; a string can have many, and an applicant's replacement string is an application of its own. On 2026-12-20 the list held 2,783 applications for 1,430 strings from 480 applicants.

**Why it is an upload.** ICANN shows the applications at `https://newgtldprogram-aps.icann.org/applications`. The page reads them from an API, and the site's `robots.txt` disallows that API, so decision 7 applies: the registry does not fetch it, from the worker or anywhere else. The page has a "Download CSV" button, which is ICANN's own export of the same data. An administrator downloads that file and uploads it with `POST /reference/gtld-applications` (`registry:policy:admin`), or with the upload control on the Reference Data page. There is no setting for this source and nothing to turn off: it makes no outbound request. `POST /reference/refresh` and the `refresh-reference-data` schedule report it as `uploaded` and leave it alone.

**Its age is the upload time.** The export does not say when ICANN generated it, so both times in `reference_sets` are the time of the upload, and the row's URL is `upload:` followed by the uploaded file's name (ICANN puts the download time in it). An upload always replaces the stored set whole, in one transaction: there is no generation to compare, and the administrator is the one who knows which file is the newer.

**What is refused.** The file is refused whole, and what is stored stands, when it is over 8 MB, is not UTF-8 CSV, has no header row, lacks a column the registry stores, holds no application, loses more rows than it keeps, or lists an application ID twice. Each refusal is a sentinel declared in `pkg/domain/entities` (INV-09). The header is found by its first column (`Priority`), not by counting lines, because the export starts with a disclaimer whose length is ICANN's to change. A row that is not a valid application is left out and counted, and the response describes the first ten.

**What is kept.** Per application: the string (as an A-label) and its U-label, its variants, the five `TLD Type` flags (brand, community, geographic self-designated, geographic confirmed, IDN), the application ID, the applicant, the application type, the status, the processing stage, and the applicant's location and region. The export's `Label:` columns (18 today: GAC Early Warning, Objection, Change Request and so on) are read by their prefix and stored as one list of the label names that are true, so a label ICANN adds or drops needs no schema change. Type, status and stage are stored as ICANN writes them: the lists are ICANN's and will grow as the round moves on.

**Only `Active` applications suggest.** More than half of the applications are not live: 1,169 are `Deactivated` (mostly replacement strings that were not chosen) and 92 `Withdrawn`. They are stored and returned, because they are the history of a string, but a suggestion is made only from applications whose status is `Active`:

- `GET /reference/tlds/{name}` returns every application for the string in `gtldApplications`, each with its status, beside the other sources. It is `null` until the applications have been uploaded and empty when nobody applied.
- `GET /reference/operators` also finds applicants. An organisation that holds no Registry Agreement is returned with `contracted: false`: it is an applicant, not an operator, and operates nothing yet. Its `applications` are its `Active` ones only, and an applicant with none is not listed. The two tables stay two tables (decision 1): a name is the same organisation only when ICANN wrote it the same way in both.
- The TLD wizard says "Applied for in the 2026 round by …, status …" for a name with no Registry Agreement. When several applicants are active for one string (213 strings on 2026-12-20) it names them and proposes none: who gets the string is ICANN's to settle, not the registry's to guess. The TLD page shows all of a string's applications as history.

`Active` is the only status that suggests because it is the only one the export has today for an application still in the round. When ICANN starts moving applications on (to contracting, say), the status it uses has to be added to what counts as live, or the applicants that matter most drop out of the suggestions; until then such an application is still stored and shown, with its status.

**A fetcher can replace the upload.** The parser (`internal/infrastructure/reference/applications_csv.go`) produces an `entities.GTLDApplicationSet`, and everything after it (the repository, the table, the lookups, the UI) knows only that set. If ICANN publishes the applications as a file that programs may fetch, a fetcher that produces the same set takes the upload's place with no change to the table or to anything that reads it; the source then gets a URL setting like the others, and its age becomes the publisher's.

## Consequences

- The worker makes outbound HTTPS requests to `www.icann.org` and `data.iana.org` once a day by default, and to `rdap.iana.org` for the records that are due: about 1,440 requests over half an hour on the first run and once a week after, a handful on other days. Deployments with egress rules need to allow them or set the source to `off`.
- A record from `iana-rdap` can be up to `IANA_RDAP_INTERVAL` older than IANA's, plus a day. Each record carries its own fetch time, and the API returns it.
- Suggestions are as old as the last successful refresh. The status endpoint and the UI show that age; nothing fails when a source is stale.
- `gtlds.json` lists terminated agreements with no operator. A lookup returns them marked as terminated; the operator search leaves them out.
- The 2026 round applications are as old as the last upload, and nothing reminds anyone to upload again. The Reference Data page and every fact shown from them say when that was. While nothing has been uploaded, no applicant is suggested anywhere and nothing else changes.
- A TLD's type can come from reference data instead of from the length of its name, as a suggestion the administrator accepts. A TLD created without a `Type` (the seed, an older client) is typed as before.

## Alternatives rejected

- **Fetching when the wizard asks.** It puts a third party on a request path and makes the form as slow and as available as the publisher.
- **Columns on `tlds` and `registry_operators`.** It erases the difference between what the registry decided and what someone else published, and a refresh would then be an update to registry data.
- **Calling the 2026 round site's API.** Its `robots.txt` disallows it. The site's own CSV export, uploaded by an administrator, carries the same data.
