# Refresh Reference Data Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data`, `reference`, `icann`, `iana` |
| **Trigger** | `Schedule` / `REST` |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `Read-only (scheduled)` |

## Overview

The Refresh Reference Data Workflow keeps the platform's copy of the **ecosystem reference data** current ([ADR 0027](../../../docs/adr/0027-ecosystem-reference-data.md)): what ICANN and IANA publish about TLDs and their operators. The registry uses it only to suggest: to fill a form, label a page or raise a warning. No protocol path reads it, and nothing is applied without an administrator accepting it.

The sources today:

- **`icann-gtlds`**: ICANN's `gtlds.json`, every gTLD with a Registry Agreement, with its operator, U-label, contract and delegation dates and whether it is a brand TLD (Specification 13).

One activity, `RefreshReferenceData`, downloads each enabled source, parses it, and **replaces the source whole** in the database when the publisher's generation is later than the stored one, deciding under the source's lock: delete and insert in one transaction. The same generation fetched again only records the fetch time; the request is conditional (`If-Modified-Since`), so a publisher with nothing newer sends nothing. An entry that is not valid is left out and counted (`rejected`); a file that loses more entries than it keeps is refused. A source that fails keeps what was stored. No outbox event is written: a refresh changes no registry object.

A source whose URL is set to `off` (for example `ICANN_GTLDS_URL=off`) is reported as `disabled` and not fetched, so the schedule exists on every installation and makes requests only where it is allowed to.

## Flow Diagram

```mermaid
graph TD
    A["Start"] --> B["RefreshReferenceData activity"]
    B --> C{"Per source: enabled?"}
    C -- No --> X["disabled"]
    C -- Yes --> D["Conditional fetch"]
    D --> E{"Newer generation than stored?"}
    E -- No --> U["unchanged (fetch time recorded)"]
    E -- Yes --> R["Replace the source in one transaction"]
    X --> F{"Any source failed?"}
    U --> F
    R --> F
    F -- No --> DONE["✅ Return RefreshReferenceDataResult"]
    F -- Yes --> FAIL["❌ Activity errors → Temporal retries"]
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
    Sources     []queries.ReferenceSourceRefresh `json:"sources"` // source, outcome (refreshed|unchanged|disabled|failed), error, status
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
- **Description**: fetches `ICANN_GTLDS_URL` (public, no credentials; one request, at most 16 MiB, redirects followed only to the same host); parses it; stores it when it supersedes the stored generation, deciding under the source's database lock. Safe to retry and safe beside a manual refresh: a stored source is never replaced by the same or an older generation.

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---|---|---|---|
| A source cannot be fetched | Publisher down, URL changed, egress blocked | The source keeps its stored copy; the run fails after 3 attempts and the next scheduled run tries again | Check the failure message (it names the source and the HTTP status). Fix `ICANN_GTLDS_URL` or the egress rule, or set the URL to `off`. `POST /reference/refresh` retries by hand |
| A source cannot be parsed | The publisher changed the file's format or version | As above; nothing is stored from the file | The parser has to follow the format: `internal/infrastructure/reference` |
| Too many entries rejected | More entries invalid than valid | The file is refused whole | Inspect the file; this is a format change or a wrong URL |
| Database unavailable | Connection or lock failure | Activity errors and Temporal retries | None; the next run stores the source |

## Schedule

`refresh-reference-data`, every `REFERENCE_REFRESH_INTERVAL` (default 24h, at least 8h), on the `scheduled` queue, managed by bootstrap.

## Related

- `GET /reference` shows each source's freshness; `POST /reference/refresh` (needs `registry:policy:admin`) runs the same refresh on request.
- [ADR 0027](../../../docs/adr/0027-ecosystem-reference-data.md) for what the data may and may not be used for.
