# Refresh Host Names Workflow

| Field | Value |
|-------|-------|
| **Status** | `ACTIVE` |
| **Queue** | `scheduled` |
| **Category** | `data` |
| **Tags** | `data`, `hosts` |
| **Trigger** | `Schedule` / `REST` |
| **Human-in-the-Loop** | `No` |
| **Launchpad Card** | `Launchable (no parameters)` |

## Overview

A host object belongs to one registrar, so a nameserver many registrars use (`ns1.cloudflare.com`) exists once per registrar. The Refresh Host Names Workflow counts, **for every name a host carries**, how many registrars hold a host of that name and how many domains use those hosts together ([ADR 0034](../../../docs/adr/0034-host-search.md), decision 7). The host names list (`GET /hosts/names`) reads what it writes; nothing else does.

Ranking names by either figure means counting every nameserver link in the registry. No request may do that, so the worker does, **a range of names at a time**: one activity, `CountHostNames`, takes the next 2,000 names in name order, counts them from the indexes of `hosts` and `domain_hosts` in one short transaction, writes only the names whose figures differ from those kept, removes the kept names of the range that no host carries any more, pauses 100 ms, and takes the next range. A pass never holds a long transaction or a lock a registrar's command waits on.

When the pass reaches the end it records itself (`host_name_count_runs`), which is where the list's "counted 3 hours ago" comes from.

## Flow Diagram

```mermaid
graph TD
    A["Start"] --> B["CountHostNames activity"]
    B --> C["Next 2,000 names after the last one counted"]
    C --> D["Count hosts and links per name; write what changed; remove names no host carries"]
    D --> H["Heartbeat: last name, figures so far"]
    H --> E{"End of the hosts?"}
    E -- No --> P["Pause 100 ms"] --> C
    E -- Yes --> R["Record the pass"]
    R --> DONE["✅ Return RefreshHostNamesResult"]
    D -- "range fails or times out" --> FAIL["❌ Activity errors → Temporal retries from the last heartbeat"]
```

## Input

```go
func RefreshHostNames(ctx workflow.Context, params RefreshHostNamesParams) (RefreshHostNamesResult, error)

type RefreshHostNamesParams struct{}
```

## Output

```go
type RefreshHostNamesResult struct {
    StartedAt   time.Time `json:"startedAt"`
    CompletedAt time.Time `json:"completedAt"`
    Names       int64     `json:"names"`   // host names counted
    Changed     int64     `json:"changed"` // names whose figures differed from those kept
    Removed     int64     `json:"removed"` // kept names no host carries any more
    Notes       []string  `json:"notes"`
}
```

## Query Handler

The workflow exposes a `progress` query handler returning the current `RefreshHostNamesResult`. How far a running pass has come is the activity's heartbeat details (the last name counted and the figures so far).

## Steps

### 1. Count host names
- **Activity**: `CountHostNames` (struct method on `HostNameActivities`, through `services.HostNameService.CountAll`)
- **Timeout**: 12 hours (start-to-close), 5 minutes (heartbeat; the activity heartbeats after every range, and the database stops a range after 2 minutes)
- **Retry**: Max 5 attempts, initial interval 1m, backoff coefficient 2.0, max interval 30min
- **Description**: counts the names a range at a time, as above. Safe to retry and safe beside another run: each range is one transaction that writes the figures as they are when it runs, and a retry goes on from the last heartbeat, repeating one range at most.

## Failure Modes

| Failure | Cause | Workflow Behavior | Manual Recovery |
|---------|-------|-------------------|-----------------|
| A range times out | One name on tens of millions of domains, or a database under load | The activity errors → retries from that range; after 5 attempts the run fails | The ranges already counted are written and stay; the pass is not recorded, so the list still shows the previous pass's time. Launch the workflow again when the database is quiet |
| Worker dies mid-pass | Deploy, crash | Heartbeat timeout → the activity is retried from the last heartbeat | None needed |
| Database unreachable | Outage | Activity errors → retries → the run fails | The next daily run counts everything again |

## Artifacts

No persistent artifacts. The figures are the `host_name_usage` table; the last complete pass is the one row of `host_name_count_runs`.

## Operational Notes

### Scheduling
Runs daily at 07:00 UTC. Schedule ID `refresh-host-names`, managed by bootstrap.

### Cost
A pass reads the unique index of `hosts` once and, for every host, the entries of `idx_domain_hosts_host_ro_id` that point to it: about one index entry per host and one per nameserver link. It writes only what changed since the last pass, so after the first pass the write volume follows the day's registrations, not the size of the registry.

### Freshness
A host made after a pass has no figures until the next one: `GET /hosts/names/{name}` answers 404 for a name no pass has seen. The hosts list (`GET /hosts`) and a host's usage (`GET /hosts/{roid}/usage`) are read live and do not depend on this workflow.

### Manual Intervention
- Launch `refresh-host-names` from the launchpad or the workflow API to count now, for instance after an escrow import.

---

> **Last updated**: 2026-12-28
> **Updated by**: Agent — created with the hosts list (ADR 0034)
