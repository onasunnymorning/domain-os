# Refresh Registry Reports Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data`, `reference`, `icann`, `explore` |
| **Trigger** | `Schedule` / `REST` (the backfill) |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `Launchable (tlds, kinds, from, to)` |

## Overview

The Refresh Registry Reports Workflow fetches **ICANN's monthly registry reports** and stores them as versioned files ([ADR 0029](../../../docs/adr/0029-public-explore-surface.md), decisions 4 and 8, and "The activity report"). ICANN publishes two CSV files per gTLD and month, about three months after the month ends, at `<ICANN_REGISTRY_REPORTS_URL>/{tld}/{tld}-{kind}-{YYYYMM}-en.csv`:

| Kind | File | What it holds |
|---|---|---|
| `transactions` | `{tld}-transactions-{YYYYMM}-en.csv` | One row per registrar. Only `total-domains` is kept: the domains each registrar sponsors at the end of the month. Explore reads it |
| `activity` | `{tld}-activity-{YYYYMM}-en.csv` | One row of counts for the whole TLD: operational registrars, WHOIS, RDAP and DNS queries, each EPP command. Every field is kept, in whichever of the report's three layouts the month has (39, 37 or 38 columns). Administrators only |
 The reports are reference data: no protocol path reads them and they decide nothing in the registry.

It runs in two ways, with the same code:

- **On its schedule**, with no parameters, it asks for what is **due**: for every TLD that already has a report stored, and for each kind, the months after the latest one stored of that kind, up to the last month that has ended. A TLD is followed once a backfill has stored a report of either kind for it; a kind it has nothing of yet is asked for from the TLD's earliest stored month, at most twelve months a run. When a month of a TLD's kind is not stored (not published yet, failed or refused), the later months of that kind are not asked for: the next run asks only for the months after the latest one stored, so going on would leave that month behind. The other kind goes on. One exception: while a TLD has nothing stored of a kind, a month ICANN does not have, or whose file is refused, does not stop the months after it, because the next run would start at that same month again. Once a month of the kind is found, a gap stops it as usual. A request that failed always stops it.
- **As a backfill**, launched with `tlds`, `from` and `to`, it asks for every month of the range for every TLD named, of both kinds unless `kinds` names one: at most 500 reports a run, so 250 TLD-months of both.

It is a **polite client**. ICANN's `robots.txt` sets `Crawl-delay: 10`, so requests are made one at a time and never less than ten seconds apart. The spacing is kept in the activity, not by a workflow timer: the fetcher holds the installation's turn to ask (a database lock shared by every worker) from before a request until the spacing after it has passed. Two runs at once, on one worker or several, are therefore spaced like one. `ICANN_REGISTRY_REPORTS_SPACING` can raise the spacing, up to five minutes, and never lower it.

Each file is read against the stored IANA registrar directory and stored through the report repository, which decides what becomes of it:

| Outcome | What happened | Stored |
|---|---|---|
| `published` | A valid file with bytes not seen before. It is the published version; the one published until then is superseded | A new version |
| `quarantined` | A transactions report whose rows do not add up to the `Totals` row, or where an ID that is not a registrar has domains. The published version stands. An activity report is never quarantined: it has nothing to be checked against | A new version, never shown |
| `unchanged` | ICANN still has bytes that are stored, in whatever state that version is now | Nothing |
| `not_published` | ICANN answered 404: the month is not published yet | Nothing |
| `refused` | What came back is not a report: over 8 MiB, the wrong header, a row that cannot be read. The published version stands | Nothing |
| `failed` | The request failed, or the store did. The published version stands | Nothing |

One report's outcome never stops the reports after it. The run **fails at the end** when any report was `refused` or `failed`, so that someone looks; `not_published` and `quarantined` do not fail it.

## Flow Diagram

```mermaid
graph TD
    A["Start"] --> P["PlanRegistryReports activity"]
    P --> O{"Source on?"}
    O -- No --> DONE0["✅ Nothing asked for"]
    O -- Yes --> L{"Next report"}
    L -- "TLD's earlier month not stored (scheduled)" --> SK["left out, counted"]
    SK --> L
    L -- "ask" --> F["FetchRegistryReport activity"]
    F --> T["Wait for the installation's turn"]
    T --> G["One GET, at most 8 MiB"]
    G --> H{"Answer"}
    H -- "404" --> NP["not_published"]
    H -- "error" --> FA["failed"]
    H -- "200" --> R{"A report?"}
    R -- No --> RF["refused"]
    R -- Yes --> S["Store: published, quarantined or unchanged"]
    NP --> W["Keep the turn for the crawl delay"]
    FA --> W
    RF --> W
    S --> W
    W --> L
    L -- "none left" --> E{"Any refused or failed?"}
    E -- No --> DONE["✅ Return RefreshRegistryReportsResult"]
    E -- Yes --> FAIL["❌ Run fails; what was published stands"]
```

## Input

```go
func RefreshRegistryReports(ctx workflow.Context, params RefreshRegistryReportsParams) (RefreshRegistryReportsResult, error)

type RefreshRegistryReportsParams struct {
    TLDs  []string `json:"tlds,omitempty"`  // none: the scheduled run
    Kinds []string `json:"kinds,omitempty"` // "transactions", "activity"; both when empty
    From string   `json:"from,omitempty"` // "2026-07" or "202607"
    To   string   `json:"to,omitempty"`   // From when empty; included
}
```

## Output

```go
type RefreshRegistryReportsResult struct {
    StartedAt    time.Time                       `json:"startedAt"`
    CompletedAt  time.Time                       `json:"completedAt"`
    Published    int                             `json:"published"`
    Quarantined  int                             `json:"quarantined"`
    Unchanged    int                             `json:"unchanged"`
    NotPublished int                             `json:"notPublished"`
    Refused      int                             `json:"refused"`
    Failed       int                             `json:"failed"`
    Skipped      int                             `json:"skipped"` // months left out behind one that was not stored; counted, not listed
    Reports      []queries.RegistryReportRefresh `json:"reports"` // tld, month, kind, outcome, error, fileId, version, state, reportedTotal, supersededVersion, problems
    Notes        []string                        `json:"notes"`
}
```

A run that fails returns no result; its `progress` query still does.

## Query Handler

The workflow exposes a `progress` query handler returning the current `RefreshRegistryReportsResult`.

## Steps

### 1. Plan
- **Activity**: `PlanRegistryReports` (struct method on `RegistryReportActivities`, through `interfaces.RegistryReportService`)
- **Timeout**: 2 minutes (start-to-close)
- **Retry**: Max 3 attempts, initial interval 30s, backoff coefficient 2.0, max interval 10m. A selection that cannot be asked for is not retried.
- **Description**: reads the database only. For a backfill it checks the selection (TLDs that are one DNS label, kinds that are kinds, a month range that ends no later than the last month that has ended, at most 500 reports). For the scheduled run it lists what is due from the stored versions, however many TLDs are followed. With transactions reports to ask for it refuses to plan while the registrar directory is empty: every registrar would be unidentified and every report quarantined. Activity reports alone need no directory.

### 2. Fetch each report
- **Activity**: `FetchRegistryReport` (struct method on `RegistryReportActivities`), once per report, one after the other
- **Timeout**: 30 minutes (start-to-close), 5 minutes (heartbeat; the activity heartbeats every 30 seconds)
- **Retry**: Max 3 attempts, initial interval 5m, backoff coefficient 2.0, max interval 1h. Only a database that cannot be reached is retried; what the publisher answers is an outcome.
- **Description**: waits for the installation's turn, makes one `GET` (no credentials, `Accept: text/csv`, a `User-Agent` that carries `ICANN_REGISTRY_REPORTS_CONTACT` when it is set, redirects followed only to the same host), keeps the bytes exactly as received, parses them with `reference.ParseRegistryTransactions` or `reference.ParseRegistryActivity`, stores the version, and holds the turn until the crawl delay has passed. Safe to retry and to run again: the same bytes are stored once. Three activities in a row that end in an error stop the run.

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---|---|---|---|
| A month is `not_published` | ICANN publishes a month about three months later | Not a failure. Nothing is stored; the scheduled run asks again next time | None |
| A request `failed` | ICANN down, address changed, egress blocked | The published version stands; the other reports are still asked for (on the schedule, not that TLD's later months); the run fails at the end | Read the failure (it names the address and the HTTP status). Fix `ICANN_REGISTRY_REPORTS_URL` or the egress rule, or set it to `off`. Run the backfill for the months missed |
| A file is `refused` | Not a report: a download over 8 MiB, an error page served with 200, a changed format | No version is stored; the published version stands; the run fails at the end | If the format changed, the parser has to follow it: `internal/infrastructure/reference/registry_transactions.go`, or `registry_activity.go` for an activity report (it knows the three layouts seen; another is refused until its header is added there) |
| A file is `quarantined` | Rows do not add up, or domains under an ID that is not a registrar | The version is stored with its problems and never shown; the published version stands. The run does not fail | Look at the version's problems. If the directory was behind, refresh it; the same bytes are not read again (ADR 0029, Open) |
| `unchanged`, in a state other than published | ICANN still serves bytes of a version that was withdrawn, superseded or quarantined | Nothing is written; a note names the version and its state | None, unless the note is a surprise |
| Planning refuses: the registrar directory is empty | `reconcile-registrars` has not run yet | The run fails before any request | Run `reconcile-registrars`, then this workflow again |
| Database unavailable | Connection or lock failure | The activity errors and Temporal retries; after three reports in a row the run stops | None; run it again |
| A TLD is never asked for by the schedule | It has no report stored | Not a failure: the schedule follows only TLDs a backfill has stored | Launch a backfill for it |
| A TLD stalls on a month ICANN never published | A registry skipped a month | The scheduled run keeps asking for that month and leaves the later ones out | Launch a backfill from the month after; the schedule goes on from the latest month stored |

## Schedule

`refresh-registry-reports`, every `ICANN_REGISTRY_REPORTS_INTERVAL` (default 168h, at least 24h), on the `scheduled` queue, managed by bootstrap. A run makes two requests per followed TLD, one for each kind, plus one for every report that has since been published.

## Backfill

`POST /workflows/launch` with the workflow type `refresh-registry-reports`:

```json
{"workflowType": "refresh-registry-reports", "params": {"tlds": ["accountants", "accountant"], "from": "2026-07", "to": "2026-08"}}
```

That is eight reports: two TLDs, two months, both kinds. Add `"kinds": ["activity"]` (or `["transactions"]`) to ask for one kind only.

The Launchpad's launch dialog does the same. Under **What to fetch** it offers **What is due**, which sends no parameters, and **Backfill**, which asks for the TLDs (separated by commas or spaces) and a month range and which reports (both, or one kind), and sends them as `tlds`, `from`, `to` and `kinds`. It counts the reports as they are typed and does not launch more than 500.

`tlds` and `kinds` may also be one string with commas. Without parameters the launch is the scheduled run, started by hand. A selection that cannot be asked for is answered 400 and starts nothing. Running a backfill again makes the same requests and stores nothing new.

## Related

- [ADR 0029](../../../docs/adr/0029-public-explore-surface.md) for what a valid report is, the four states of a version and what the data may be used for.
- `reconcile-registrars` keeps the registrar directory the reports are read against.
