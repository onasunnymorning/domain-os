# Refresh Reference Data Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data`, `reference`, `icann`, `iana`, `public-suffix-list` |
| **Trigger** | `Schedule` / `REST` |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `Read-only (scheduled)` |

## Overview

The Refresh Reference Data Workflow keeps the platform's copy of the **ecosystem reference data** current ([ADR 0027](../../../docs/adr/0027-ecosystem-reference-data.md)): what ICANN and IANA publish about TLDs and their operators, and what the Public Suffix List, a community list, says of the zones below them. The registry uses it only to suggest: to fill a form, label a page or raise a warning. No protocol path reads it, and nothing is applied without an administrator accepting it.

The sources today:

- **`icann-gtlds`**: ICANN's `gtlds.json`, every gTLD with a Registry Agreement, with its operator, U-label, contract and delegation dates and whether it is a brand TLD (Specification 13).
- **`iana-tlds`**: IANA's `tlds-alpha-by-domain.txt`, every TLD delegated in the root zone, ccTLDs included.
- **`iana-rdap-bootstrap`**: IANA's RDAP bootstrap file for domains, the RDAP service of each TLD that has one.
- **`iana-rdap`**: IANA's own RDAP service for the root, one record per TLD: its manager, administrative and technical contacts, name servers, DS records, registration date and the registry's URL. It has no file, so it is **walked**, one TLD a request.
- **`public-suffix-list`**: the ICANN section of the Public Suffix List, the names under which the public can register, second-level zones such as `co.uk` included. It is a **community list**, maintained by volunteers at publicsuffix.org, and not an authority. Its maintainers ask that it be fetched from publicsuffix.org only and **no more than once a day**.
- **`icann-registrars`**: ICANN's list of accredited registrars, as the CSV its site exports: each registrar's country, website and the public contact ICANN lists for it (which is not its abuse contact). It only suggests what to fill in when a registrar is onboarded. ICANN's site builds the export for each request and dates nothing, so it is asked **no more than once a day** and stored as the latest word each time.

The three IANA sources fill one table, `reference_root_tlds`, each its own columns, and each has its own row in `reference_sets`.

The first activity, `RefreshReferenceData`, handles the sources published as a file. It downloads each enabled one, parses it, and **replaces the source whole** in the database when the publisher's generation is later than the stored one, deciding under the source's lock: delete and insert in one transaction. The same generation fetched again only records the fetch time; the request is conditional (`If-Modified-Since`), so a publisher with nothing newer sends nothing. An entry that is not valid is left out and counted (`rejected`); a file that loses more entries than it keeps is refused. A source that fails keeps what was stored. No outbox event is written: a refresh changes no registry object.

The Public Suffix List is one of the first activity's sources, fetched like the others with two differences. Before it asks, the activity looks at when the list was last asked for: if that was earlier **the same UTC day**, by this schedule, by `POST /reference/refresh` or by another node, it makes no request and reports the source as `skipped`, with what is stored. And its request is conditional on the entity tag the server gave with the stored copy (`If-None-Match`), not on a time: publicsuffix.org dates the file a few seconds after the `VERSION` the file states, so a time would never match. Only the rules between `// ===BEGIN ICANN DOMAINS===` and `// ===END ICANN DOMAINS===` are stored, in `reference_public_suffixes`; a file without both markers, which is also what a download cut short looks like, or with no rule between them, is refused and what is stored stands. A request that failed is not repeated the same day either: the process that made it reports the source as `skipped` from then on, with that failure in the source's `error`, and asks nobody. The skip does not fail the run, so a retry of the activity can still succeed for the other sources. A refresh whose caller gave up (cancelled, or out of time) is not counted as the day's request.

The second activity, `RefreshRootRDAP`, is the walk. It asks IANA's RDAP service for the record of every delegated TLD whose stored record is missing or older than `IANA_RDAP_INTERVAL` (a week by default), by name, **one request at a time and never more than one a second**. Which TLDs are due is read from the table, so most daily runs ask for nothing, a TLD new to the root is fetched the day it appears, and a walk that was cut short is finished by the next run. The first run asks for every TLD: about 1,440 requests, half an hour. A TLD whose request fails keeps the record it had, is counted (`missed`), and is asked for again by the next run; five requests in a row that get no answer stop the walk, because by then the service is not answering. An answer that is not a usable record (a 404, a record that is not valid) is a miss for that TLD and never stops the walk. A walk that stored anything is recorded in `reference_sets`, however it ends.

A source whose URL is set to `off` (for example `ICANN_GTLDS_URL=off`, or `IANA_RDAP_INTERVAL=off` for the walk) is reported as `disabled` and not fetched, so the schedule exists on every installation and makes requests only where it is allowed to.

## Flow Diagram

```mermaid
graph TD
    A["Start"] --> B["RefreshReferenceData activity (files)"]
    B --> C{"Per source: enabled?"}
    C -- No --> X["disabled"]
    C -- Yes --> K{"Once-a-day source already asked today?"}
    K -- Yes --> S["skipped (no request)"]
    K -- No --> D["Conditional fetch"]
    S --> W
    D --> E{"Newer generation than stored?"}
    E -- No --> U["unchanged (fetch time recorded)"]
    E -- Yes --> R["Replace the source in one transaction"]
    X --> W["RefreshRootRDAP activity (walk)"]
    U --> W
    R --> W
    B -- "failed after retries" --> W
    W --> G{"TLDs with a record missing or older than IANA_RDAP_INTERVAL?"}
    G -- None --> F{"Either activity failed?"}
    G -- Some --> H["One request per TLD, at most one a second; heartbeat after each"]
    H --> F
    F -- No --> DONE["✅ Return RefreshReferenceDataResult"]
    F -- Yes --> FAIL["❌ Run fails; what was stored stands"]
```

## Input

```go
func RefreshReferenceData(ctx workflow.Context, params RefreshReferenceDataParams) (RefreshReferenceDataResult, error)

type RefreshReferenceDataParams struct{}
```

## Output

```go
type RefreshReferenceDataResult struct {
    StartedAt   time.Time                        `json:"startedAt"`
    CompletedAt time.Time                        `json:"completedAt"`
    Refreshed   int                              `json:"refreshed"`
    Failed      int                              `json:"failed"`
    Sources     []queries.ReferenceSourceRefresh `json:"sources"` // source, outcome (refreshed|unchanged|disabled|failed|deferred|uploaded|skipped), error, status; fetched and missed for the walk
    Notes       []string                         `json:"notes"`
}
```

## Query Handler

The workflow exposes a `progress` query handler returning the current `RefreshReferenceDataResult`.

## Steps

### 1. Refresh reference data
- **Activity**: `RefreshReferenceData` (struct method on `ReferenceActivities`, through `services.ReferenceService`)
- **Timeout**: 15 minutes (start-to-close), 5 minutes (heartbeat; the activity heartbeats every 30 seconds)
- **Retry**: Max 3 attempts, initial interval 5m, backoff coefficient 2.0, max interval 1h. Slow on purpose: the publishers are public services, and data a few hours older costs nothing.
- **Description**: fetches `ICANN_GTLDS_URL`, `IANA_TLDS_URL`, `IANA_RDAP_BOOTSTRAP_URL`, `PUBLIC_SUFFIX_LIST_URL` and `ICANN_REGISTRARS_URL` (public, no credentials; one request each, at most 16 MiB, redirects followed only to the same host); parses each; stores it when it supersedes the stored generation, deciding under the source's database lock. The root list decides which TLDs are delegated and leaves the other IANA sources' columns alone, so a TLD still listed keeps its RDAP base URL and its record. Safe to retry and safe beside a manual refresh: a stored source is never replaced by the same or an older generation, and the Public Suffix List is asked at most once a UTC day whoever asks. If it fails after its retries the walk still runs, and the run fails at the end.

### 2. Walk IANA's RDAP service
- **Activity**: `RefreshRootRDAP` (struct method on `ReferenceActivities`, through `services.ReferenceService`)
- **Timeout**: 3 hours (start-to-close), 5 minutes (heartbeat; the activity heartbeats after each TLD, with its name)
- **Retry**: Max 3 attempts, initial interval 5m, backoff coefficient 2.0, max interval 1h. A retry **resumes** after the TLD named by the last heartbeat.
- **Description**: `GET <IANA_RDAP_URL>/domain/<tld>` for each delegated TLD whose record is missing or older than `IANA_RDAP_INTERVAL`, at most one request a second, each capped at 1 MiB. Each record is validated and stored on its own; when the walk ends, the `iana-rdap` row of `reference_sets` gets the time it ended, how many TLDs have a record and how many this walk missed. No request path ever does this: `GET /reference/tlds/{name}` answers from the table, and `POST /reference/refresh` reports this source as `deferred`.

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---|---|---|---|
| A source cannot be fetched | Publisher down, URL changed, egress blocked | The source keeps its stored copy; the run fails after 3 attempts and the next scheduled run tries again | Check the failure message (it names the source and the HTTP status). Fix the source's URL setting or the egress rule, or set the URL to `off`. `POST /reference/refresh` retries by hand |
| A TLD's RDAP record cannot be fetched or is not valid | IANA answers an error for that TLD, or its record is not in the expected form | The TLD keeps the record it had; it is counted in `missed` and asked for again by the next run. The run does not fail | None. A TLD that is missed every day shows in the run's notes |
| IANA's RDAP service stops answering | Service down, rate limit, egress blocked | The walk stops after 5 unanswered requests in a row and records what it stored; Temporal retries it 3 times, resuming where it stopped; then the run fails and the next run picks up what is still due | Check the failure message. Fix `IANA_RDAP_URL` or the egress rule, or set `IANA_RDAP_INTERVAL=off` |
| The Public Suffix List is reported as `skipped` | It was already asked for today: by an earlier run (an interval under 24h), or by `POST /reference/refresh` | Not a failure. No request is made; the stored list stands and its fetch time says when it was asked | None. It is asked again on the first run of the next UTC day |
| The accredited registrar list is reported as `skipped` | It was already asked for today, as for the Public Suffix List | Not a failure. No request is made; the stored list stands |
| The accredited registrar list has no column it should have | ICANN's site answered with an error page, or the export's columns changed | The file is refused whole; the stored list stands. The source is `failed`; unlike the Public Suffix List it is asked again by the activity's retries and by the next run or `POST /reference/refresh`, since the once a day is the registry's own rule and not ICANN's. If it keeps failing, download the CSV by hand and compare its header with `internal/infrastructure/reference/icann_registrars.go` |
| The Public Suffix List has no ICANN section | A marker comment is missing or repeated: the download was cut short, the address serves something else, or the list's format changed | The file is refused whole; the stored list stands. The source is `failed`, then `skipped` with that failure as its `error`, and is not asked again until the next UTC day | Check `PUBLIC_SUFFIX_LIST_URL`. If the list's format changed, the parser has to follow it: `internal/infrastructure/reference/public_suffix_list.go` |
| A source cannot be parsed | The publisher changed the file's format or version | As above; nothing is stored from the file | The parser has to follow the format: `internal/infrastructure/reference` |
| Too many entries rejected | More entries invalid than valid | The file is refused whole | Inspect the file; this is a format change or a wrong URL |
| Database unavailable | Connection or lock failure | Activity errors and Temporal retries | None; the next run stores the source |

## Schedule

`refresh-reference-data`, every `REFERENCE_REFRESH_INTERVAL` (default 24h, at least 8h), on the `scheduled` queue, managed by bootstrap. The walk has no schedule of its own: every run asks for the records older than `IANA_RDAP_INTERVAL` (default 168h, at least 24h). The Public Suffix List has no interval of its own either: whatever the schedule's interval, it is asked on the first run of each UTC day and skipped by the others.

## Related

- The 2026 round applications (`icann-gtld-applications`) are not this workflow's: ICANN's site allows no automated access, so an administrator uploads its CSV export with `POST /reference/gtld-applications`. Both activities leave the source alone, and a refresh reports it as `uploaded`.
- `GET /reference` shows each source's freshness; `POST /reference/refresh` (needs `registry:policy:admin`) runs the first activity's refresh on request; the walk only ever runs here.
- [ADR 0027](../../../docs/adr/0027-ecosystem-reference-data.md) for what the data may and may not be used for.
