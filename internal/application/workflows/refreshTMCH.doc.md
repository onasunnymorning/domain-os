# Refresh TMCH Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data`, `launch`, `tmch` |
| **Trigger** | `Schedule` / `REST` |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `Read-only (scheduled)` |

## Overview

The Refresh TMCH Workflow keeps the platform's copy of the **Trademark Clearinghouse data** current ([ADR 0024](../../../docs/adr/0024-launch-phases-and-epp-launch-extension.md) §4 and [ADR 0026](../../../docs/adr/0026-rights-protection-at-launch.md), roadmap 9a and 9b). The Clearinghouse publishes four data sets to registries, none of which belongs to a TLD or a phase:

- the **TMCH CA certificate bundle**, which signed marks (SMDs, RFC 7848) are verified against in a sunrise;
- the **TMCH CA's certificate revocation list (CRL)**, the validator certificates that no longer count (RFC 9361 §5.2.2 step 4);
- the **SMD revocation list (SMDRL)**, the signed marks the Clearinghouse has revoked;
- the **DNL list**, the labels that match a trademark record, each with the lookup key a registrar needs for the claims notice.

One activity, `RefreshTMCHData`, downloads the four files, parses them, and **replaces each set whole** in the database when it supersedes the one stored (a later generation, or for the CA bundle different contents), deciding under the set's lock: delete and insert in one transaction, with a `tmch.<set>.refreshed` outbox event in the same transaction. The same generation fetched again only records the fetch time. A row of a list that is not an entry is left out and counted (`rejected`); a file that loses more rows than it keeps is refused. A set that fails keeps what was stored.

The CRL is fetched after the bundle and kept only if a certificate of the bundle **as stored at that moment** signed it and it is within its validity (`thisUpdate` to `nextUpdate`): a list anyone could have written must not be able to revoke, or by omission un-revoke, a certificate. With no bundle stored there is nothing to check a list against, and the set fails by name.

On an installation with no TMCH credentials (`TMCH_USERNAME`, `TMCH_PASSWORD` unset) the activity reports that and does nothing, so the schedule exists everywhere and does work only where it can.

## Flow Diagram

```mermaid
graph TD
    A["Start"] --> B["RefreshTMCHData activity"]
    B --> C{"Feed configured?"}
    C -- No --> N["Return: nothing to refresh"]
    C -- Yes --> D["Fetch CA bundle, CRL, SMDRL, DNL list"]
    D --> E{"Per set: newer generation than stored?"}
    E -- No --> U["unchanged"]
    E -- Yes --> R["Replace set + outbox event in one transaction"]
    U --> F{"Any set failed?"}
    R --> F
    F -- No --> DONE["✅ Return RefreshTMCHResult"]
    F -- Yes --> FAIL["❌ Activity errors → Temporal retries"]
```

## Input

```go
func RefreshTMCH(ctx workflow.Context, params RefreshTMCHParams) (RefreshTMCHResult, error)

type RefreshTMCHParams struct{}
```

## Output

```go
type RefreshTMCHResult struct {
    StartedAt   time.Time                `json:"startedAt"`
    CompletedAt time.Time                `json:"completedAt"`
    Refreshed   int                      `json:"refreshed"`
    Failed      int                      `json:"failed"`
    Sets        []queries.TMCHSetRefresh `json:"sets"`   // set, outcome (refreshed|unchanged|failed), error, status
    Notes       []string                 `json:"notes"`
}
```

## Query Handler

The workflow exposes a `progress` query handler returning the current `RefreshTMCHResult`.

## Steps

### 1. Refresh TMCH data
- **Activity**: `RefreshTMCHData` (struct method on `TMCHActivities`, through `services.TMCHService`)
- **Timeout**: 30 minutes (start-to-close), 5 minutes (heartbeat; the activity heartbeats every 30 seconds)
- **Retry**: Max 4 attempts, initial interval 1m, backoff coefficient 2.0, max interval 30min
- **Description**: fetches `TMCH_CA_URL` and `TMCH_CRL_URL` (public; the CRL is checked against the stored bundle's signature), then `TMCH_SMDRL_URL` and `TMCH_DNL_URL` with the registry's credentials; parses the CSV lists (version and generation time on the first line); stores each set that supersedes the stored one, deciding under the set's database lock. Safe to retry and safe beside a manual refresh: a stored set is never replaced by the same or an older generation, and a fetch that brings nothing new only records its time.

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---------|-------|-------------------|-----------------|
| One set fails | Clearinghouse error, bad credentials, malformed file | The other sets are stored; the activity errors → retries → the run fails (visible red run); the failed set keeps its previous copy | The run's failure message names each failed set and why; `GET /tmch` shows what is stored; fix credentials or wait for the next run |
| All sets fail | Clearinghouse down, network error | As above | `TMCHDataStale` fires if it lasts; see the runbook |
| Crash mid-replace | Worker dies inside the transaction | Transaction rolls back; the previous generation remains | None needed |
| Feed not configured | No `TMCH_USERNAME`/`TMCH_PASSWORD` | The run completes with no sets and a note | Configure the feed if the installation runs sunrise or claims |

## Artifacts

No persistent artifacts. The sets are the `tmch_sets`, `tmch_certificates`, `tmch_smd_revocations` and `tmch_dnl_labels` tables.

## Operational Notes

### Scheduling
Runs every `TMCH_REFRESH_INTERVAL` (default 6h, minimum 1h). Schedule ID `refresh-tmch`, managed by bootstrap; the reconciler applies an interval change when the worker starts.

### Monitoring
- `GET /tmch` on the admin API reports each set's generation and fetch time.
- The admin API serves `tmch_set_generated_timestamp_seconds`, `tmch_set_fetched_timestamp_seconds`, `tmch_set_entries` and `tmch_certificates_not_after_timestamp_seconds`; the alerts in `prometheus/rules/tmch.rules.yml` link to [the runbook](../../../docs/epp/RUNBOOK.md#tmch-data-is-stale).

### Manual Intervention
- `POST /tmch/refresh` on the admin API (permission `registry:policy:admin`) runs the same refresh at once.
- Trigger `refresh-tmch` via the workflow API.

---

> **Last updated**: 2026-11-04
> **Updated by**: Agent — created with roadmap 9a (ADR 0024)
