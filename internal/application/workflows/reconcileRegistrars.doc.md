# Reconcile Registrars Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data` |
| **Trigger** | `Schedule` / `REST` |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `Read-only (scheduled)` |

## Overview

The Reconcile Registrars Workflow keeps the **directory of IANA registrars** current and compares the platform's registrars with it ([ADR 0028](../../../docs/adr/0028-registrar-directory-and-connection.md), decision 7). It replaced `SyncRegistrars`.

One activity, `ReconcileRegistrars`, runs on the worker's own database connection:

1. It asks IANA for its registrar ID registry (`IANA_REGISTRARS_URL`), only if it changed since it was stored, and replaces the stored directory in one transaction with its freshness (reference source `iana-registrars`, shown by `GET /reference`). An unchanged list is noted and the stored directory is compared. A list that is empty or more than a tenth shorter than the stored one is refused and the stored directory stays.
2. It compares each registrar **that has an IANA ID** with its entry:
   - `IANAStatus` is brought in step and a `registrar.iana_status_updated` event is raised.
   - A name that differs is reported as a **proposal**. Nothing is renamed.
   - A status that becomes Terminated opens a **termination case** with the registrar's gTLD domains counted per TLD, and raises `registrar.accreditation_terminated`. A registrar has one open case, so a second run opens nothing.

It **creates no registrar** and **never changes a registrar's `Status`**: a wrong or truncated file can raise proposals and open cases, and cannot change what a registrar may do. A registrar whose accreditation was terminated can still transact until an operator acts.

The status, the case and their events are written in one transaction per registrar.

3. It checks the **poll queues of registrars that are not connected** (ADR 0028, decision 5): each one with at least `pollQueueWarning` messages waiting (`GET /unconnected-registrar-rules`, default 1000) gets a `registrar.poll_queue_warning` event and is listed in the result, on every daily run while that holds. This has nothing to do with the directory; it rides on this job because it is the daily one about registrars. If the check fails, the run fails after the comparison has been reported.

## Flow Diagram

```mermaid
graph TD
    A["Start"] --> B["ReconcileRegistrars activity"]
    B --> C{"Source on?"}
    C -- No --> E["Compare against the stored directory"]
    C -- Yes --> D["Fetch IANA's list, replace the directory (guarded)"]
    D --> E
    E --> F{"Per registrar with an IANA ID"}
    F --> G["IANA status differs → record it + event"]
    F --> H["Name differs → proposal in the result"]
    G --> I{"Newly terminated?"}
    I -- Yes --> J["Open termination case + event (once)"]
    J --> K{"Refresh or any registrar failed?"}
    H --> K
    I -- No --> K
    K -- No --> DONE["✅ Return ReconcileRegistrarsResult"]
    K -- Yes --> FAIL["❌ Activity errors → Temporal retries"]
```

## Input

```go
func ReconcileRegistrars(ctx workflow.Context, params ReconcileRegistrarsParams) (ReconcileRegistrarsResult, error)

type ReconcileRegistrarsParams struct{}
```

## Output

```go
type ReconcileRegistrarsResult struct {
    StartedAt   time.Time                        `json:"startedAt"`
    CompletedAt time.Time                        `json:"completedAt"`
    Notes       []string                         `json:"notes"`
    Reconcile   queries.RegistrarReconcileResult `json:"reconcile"`
}
```

`Reconcile` carries whether the directory was refreshed (and why not), how many registrars were compared, and six lists: `statusChanges`, `nameProposals`, `terminations`, `notInDirectory`, `failures` and `pollQueueWarnings`.

## Steps

### 1. Reconcile registrars
- **Activity**: `ReconcileRegistrars` (`activities.DirectoryActivities`)
- **Timeout**: Start-to-close 15min, heartbeat 5min (the activity heartbeats every 30s)
- **Retry**: Max 3 attempts, initial interval 5min, backoff coefficient 2.0, max interval 1h
- **Description**: Refreshes the directory, then compares. A retry is safe: a status already recorded is no change, and a registrar has one open case.

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---------|-------|-------------------|-----------------|
| Download failure | IANA is down, or `IANA_REGISTRARS_URL` is wrong | The comparison still runs against the stored directory; the activity then errors and retries; the workflow fails after 3 attempts | Check the URL; start the workflow again when IANA is back |
| Fetched list refused | IANA's file is empty, truncated or much shorter than the stored directory | As above; the stored directory is unchanged | Look at the file. If the shorter list is right, `POST /reference/refresh/iana-registrars?force=true` (needs `registry:policy:admin`), then start the workflow again |
| A registrar could not be written | Database error for that registrar | The others are reconciled; the registrar is listed under `failures`; the activity errors and retries | Check PostgreSQL health; the next run picks it up |
| Source turned off | `IANA_REGISTRARS_URL=off` | Not a failure: noted in the result, the stored directory is compared | None |

## Artifacts

No file artifacts. Tables written: `iana_registrars` (replaced), `registrars.iana_status`, `registrar_termination_cases`, and the event outbox.

## Operational Notes

### Scheduling
Schedule `reconcile-registrars`, daily, managed by bootstrap.

### After a run
- **Name proposals**: accept one by updating the registrar's name (`PUT /registrars/{clid}`). A proposal that is not accepted is reported again on every run.
- **Terminations**: `GET /registrar-termination-cases` lists the open cases. ICANN names the gaining registrar on its bulk transfers page. Nothing has been locked: set the registrar's status yourself if it must stop transacting.
- **Not in the directory**: a registrar whose IANA ID IANA does not list. Check the ID.

### Manual Intervention
- Start a run: `POST /workflows/registrars/reconcile`, or from the Launchpad.

---

> **Last updated**: 2026-12-21
