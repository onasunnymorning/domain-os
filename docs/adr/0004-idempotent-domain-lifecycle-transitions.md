# ADR 0004 — Idempotent, set-based domain lifecycle transitions

- **Status:** Accepted
- **Date:** 2026-07-16
- **Deciders:** Platform / Registry
- **Supersedes:** none

## Context

The domain lifecycle (expiry → auto-renew or pendingDelete → redemption →
purge, plus restore completion) is driven by three Temporal workflows on the
`lifecycle` queue, created and reconciled at worker startup by
`internal/infrastructure/bootstrap/ensure.go`:

| Schedule | Workflow | Interval |
|----------|----------|----------|
| `expiry-loop` | `ExpiryLoop` | hourly |
| `purge-loop` | `PurgeLoop` | hourly, +30 min offset |
| `restore-loop` | `Restore` | every 4 hours |

An investigation of this system (July 2026) confirmed the architecture —
**scheduled sweeps over indexed DB state, with Temporal as scheduler, retry
harness, and observability surface** — but found five defects in the
implementation:

1. **Non-idempotent batch writes under Temporal retries.** The batch
   activities run with `MaximumAttempts: 3` and 30-minute timeouts, and their
   heartbeats do not checkpoint progress. A retry after a partially completed
   attempt re-processed the whole name list. `Domain.Renew()` never checks
   that a domain is actually expired, so already-renewed domains received a
   second `ExpiryDate += 1 year` **and a second `domain.auto_renewed` event
   with a Quote attached** — a billing-integrity bug. Restore had the same
   exposure via `ForceRenew`, and purge retries mislabelled already-purged
   domains as failures.
2. **Purge activities dropped their query.** `ListPurgeableDomains` and
   `GetPurgeableDomainCount` accepted a `PurgeableDomainsQuery` but never
   serialized it; the server defaulted the cutoff to its own `time.Now()` at
   two different instants. The workflow's "locked reference time" was a
   no-op for purge, `ReferenceTimeOverride` and dry-run previews silently did
   nothing, and the TOCTOU race the code claimed to eliminate persisted. A
   related latent bug: the postgres `ListPurgeableDomains` implementation
   declared `(clid, cursor, tld)` while the repository interface declared
   `(clid, tld, cursor)` — the TLD filter landed in the cursor argument and
   was never applied in SQL.
3. **Per-domain HTTP eligibility fan-out.** `CheckDomainsCanAutoRenew`
   issued up to 1,000 individual `GET /domains/{name}/canautorenew` requests
   at 20-way concurrency inside a single activity with a **1-minute**
   StartToCloseTimeout and no heartbeat. The same policy checks were then
   re-evaluated (with different failure semantics) inside
   `BatchAutoRenewDomains`.
4. **Continue-as-new hot loop.** Both loops re-ran with identical params when
   `listed < count`. Failed domains stay in the query set, so a batch of
   persistently failing domains (> batch size) spun the workflow in an
   unbounded zero-delay continue-as-new chain, while the schedule's
   `OVERLAP_SKIP` policy suppressed all subsequent scheduled runs.
5. **Dead configuration and misleading names.** `BatchSize` and
   `ConcurrencyLimit` params were documented but ignored;
   `PurgeableDomainsQuery.After` actually meant `purge_date <= X`;
   `RestoreWorkflow` processed only the first page every 4 hours and
   completed restores with two non-transactional writes plus manual
   compensation.

## Decision

Keep the sweep-based architecture. Alternatives considered and rejected:

- **One Temporal workflow per domain lifetime (durable timers).** Exact-time
  transitions, but at registry scale it means millions of long-lived
  workflows, painful code migrations for in-flight executions on every policy
  change, and a standing reconciliation problem between workflow timers and
  the authoritative `expiry_date`/`purge_date` columns the DB already
  indexes.
- **Plain cron / pg_cron.** Loses retries with backoff, dry-runs, progress
  queries, manual triggering, and run history that Temporal provides for
  free.

Within that architecture, make the following changes (implemented together
with this ADR):

1. **Every batch lifecycle write is a guarded, skip-on-converged transition.**
   `BatchResult` gains a `Skipped` list. Before writing, each operation
   checks whether the domain is already in (or past) the target state and
   skips it:
   - auto-renew skips domains whose `ExpiryDate` is in the future,
   - expire skips domains already `pendingDelete`,
   - purge skips domains that no longer exist,
   - restore-completion skips domains no longer `pendingRestore`.
   Re-running any batch is therefore a no-op for already-processed domains:
   **activity retries cannot double-renew, double-bill, or double-expire.**
   "Domain not found" is treated as convergence (skip), not failure, in all
   four operations.
2. **Restore completion is one atomic write.** `BatchRestoreDomains` applies
   `UnSetStatus(pendingRestore)` and `ForceRenew(1y)` to the entity in memory
   and persists with a single `UpdateDomain` call (quote fetched before any
   mutation). The half-restored state and its compensation logic are gone.
   One `domain.renewed` event (with quote) is published per completion.
3. **Eligibility is partitioned set-based in the worker.**
   `DomainService.PartitionExpiredDomains` resolves auto-renew vs. expire for
   a whole batch with one domain fetch, one TLD+phase lookup per TLD and one
   registrar lookup per ClID, exposed as the
   `BatchCheckAutoRenewEligibility` activity (chunked, heartbeating,
   30-minute timeout). The per-domain HTTP activities
   (`CheckDomainCanAutoRenew`, `CheckDomainsCanAutoRenew`) are deprecated but
   stay registered so in-flight executions on the drain queues can complete.
4. **Continue-as-new is guarded.** A run only continues when it made progress
   (`succeeded + skipped > 0`) and the chain is capped at
   `maxContinuationRuns` (50). Otherwise the run completes with an
   explanatory note and the next scheduled run retries — a poison batch can
   no longer starve the schedule.
5. **Queries are serialized end-to-end and named for what they do.** The
   purge activities now send `before` (cutoff), `clid`, `tld` and `pagesize`;
   `PurgeableDomainsQuery.After` is renamed `Before`; the REST endpoints
   accept `before` and keep `after` as a deprecated alias; the postgres
   parameter-order bug is fixed and the TLD filter applied. `BatchSize` is
   wired through all three workflows (`PageSize` on the query structs);
   `ConcurrencyLimit` is removed. `RestoreWorkflow` takes optional params,
   paginates via guarded continue-as-new, and remains compatible with
   argument-less starts (Temporal pads missing inputs with zero values).

## Consequences

**Positive**

- Billing integrity: renewal/billing events are emitted at most once per
  domain transition, regardless of worker crashes, timeouts, or retries.
- Purge evaluates the workflow's locked reference time; dry-runs and
  `ReferenceTimeOverride` now mean what they say.
- Eligibility checking drops from O(N) HTTP requests to ~3 DB round-trips per
  200-domain chunk, inside a properly heartbeated 30-minute activity.
- Poison batches degrade gracefully (visible failure notes, hourly retries)
  instead of hot-looping and blocking scheduled runs.
- `Skipped` counters make retry no-ops observable in run results.

**Negative / accepted trade-offs**

- The deploy that ships this change breaks replay determinism for lifecycle
  workflow runs in flight at rollout (the loops are short-lived and hourly;
  an interrupted run is retried by the next schedule fire — acceptable).
- Eligibility semantics live in the worker's service layer; the
  `/domains/{name}/canautorenew` endpoint remains for ad-hoc use but is no
  longer on the lifecycle hot path.
- Failed (non-skippable) domains are retried every scheduled run
  indefinitely. A dead-letter mechanism (attempt counter + "needs attention"
  flag + alert) is the natural next step and is out of scope here, as is
  emitting Prometheus metrics per run.

**Deployment note**

- The renamed repository parameters and the REST `before` alias are
  backwards-compatible; external callers using `after` keep working.
- Existing Temporal schedules need no migration: `restore-loop` keeps
  starting the workflow without args (zero-value params apply), and the
  schedule reconciler updates nothing because intervals/queues are unchanged.

## Amendment, 2026-10-23: the restore loop reverts instead of completing (EPP Phase 4i-2)

RFC 3915 restores a deleted domain in two registrar steps, a request and a
report, and the EPP server now offers both. The report completes the restore
in its own command, written over the domain as read, with its charges (the
restore fee and the renewal). Restore completion is therefore no longer a
lifecycle transition, and `BatchRestoreDomains` is gone.

What remains time-driven is a request whose report never came. `restore-loop`
(workflow type `Restore`, unchanged) now runs hourly at :45 and reverts those:
a domain `pendingRestore` past its `pendingRestoreEnd` returns to
`pendingDelete` as before the request. It keeps this ADR's rules: it lists by
an indexed column (`pending_restore_end`), re-checks every domain before
writing (a domain restored, already reverted or not yet lapsed is Skipped),
writes only over the domain as read, and pages with a (deadline, ROID) cursor
carried across continue-as-new, as the transfer approval loop does, so a
domain it cannot revert does not hold back the others. The revert and the
sponsor's poll message are one transaction. The reconciler applies
the new interval to the existing schedule. The purge loop skips a domain with
a restore pending, which stays `pendingDelete` meanwhile (RFC 3915 §4), until
it is reverted.

Deploying it, as this ADR accepts for lifecycle loops: a `Restore` run in
flight at the rollout was scheduled with the old activities
(`ListRestoredDomains`, `BatchRestoreDomains`) and cannot replay on the new
worker. It fails, and the next hourly fire runs the new sweep; no versioned
branch keeps the old code (pre-v1, one model). The restores that run would
have completed are moved to the new model by the `migrate` job
(`migrateLegacyPendingRestores`): pendingDelete again, with their report due
the default pending restore period later.

## Amendment, 2026-12-24: what a load test of the loops showed

A full escrow deposit of 3.4 million domains was imported into a local stack
and the scheduled loops were left to run against it untouched. The deposit
was two and a half months old, so 616,531 domains were past their expiry
date: 80,834 arrived `pendingDelete` and 535,697 were left to the expiry
loop. Every sponsoring registrar was `provisioned`, not connected, so the
bound of ADR 0028 applied to all of them (500 auto-renewals each, the
default). The numbers below are from that one evening, on one laptop, with
one worker process. They say how the loops behave, not how fast production
is.

This amendment records what was measured, what it confirms in the decision
above, the defects it found, and what was decided or put off. It changes
none of the five decisions.

### Measured

| | Expiry loop, first run | Expiry loop, second run | Purge loop |
|---|---|---|---|
| Pages (runs in the chain) | 51 (the cap) | 28 | 21 |
| Wall time | 16 min 51 s | 2 min 31 s | 65 s, after a 44.5 min release offset |
| Auto-renewed | 16,641 | about 1,600 | n/a |
| Expired / purged | 28,368 expired | about 180 expired | 15,106 purged |
| Ended with | continuation cap | "no progress" | backlog drained but for 470 failures |
| Retries, timeouts | none | none | none |

- An auto-renewal took about 40 ms a domain; an expiry about 2 ms; a purge
  about 3.5 ms. Counting and listing stayed at 0.1 to 0.2 s a page.
- Each page was its own run with a 35-event history. Payloads and history
  never came near a limit.
- At the cap the expiry loop moves about 51,000 domains per hourly fire: it
  worked for 17 minutes and was idle for 43.
- 18 registrars reached the bound in the first run and one more in the
  second. Their remaining expired domains, about 459,000, left the listing
  with the holds.

### What it confirms

Sweeping indexed state with one activity per page held up: no retry, no
timeout and no heartbeat miss in 100 pages, and the conditional write and
skip-on-converged rule (decision 1) were never contradicted by the data.
Temporal's own guidance for records that need no orchestration of their own
is the same shape: a page per run, continue-as-new with a small cursor and a
running total, and the page fetched in an activity
(<https://docs.temporal.io/design-patterns/batch-iterator>). The loops follow
the first part of that and, as the defects below show, not yet the cursor or
the running total.

### Defects found

1. **Held domains were dropped between the partition and the workflow.** The
   `BatchCheckAutoRenewEligibility` activity copied four of the partition's
   five lists and left out `Held`; the auto-renew and expire activities
   dropped `Held` and `Skipped` in the same way. A registrar whose 500th
   renewal fell inside a page was still held, by the auto-renew batch. A
   registrar that landed on exactly 500 at the end of a page was not: its
   remaining domains were judged held, dropped, never recorded and never
   taken out of the listing. Three such registrars filled a page in the
   second run, which ended "no progress" with 29,719 domains of 132
   registrars behind them, and would have ended so every hour. The workflow
   test mocked the activity and could not see it. **Fixed** in #617, with
   tests that run the real activities.
2. **A domain that cannot be expired or purged is listed again on every
   page.** The expiry and purge listings take the lowest 1,000 ROIDs each
   time, with no cursor. 199 expired domains in `pendingTransfer` failed to
   expire ("invalid Domain status combination") on every page they appeared
   in, 20 a page by the end of the first run. In the purge loop the failures
   per page rose from 36 to 470 in 21 pages. Neither filled a page, which is
   the only reason neither run stopped on it. **Not fixed yet.**
3. **The result of a chain is the result of its last page.** The first
   expiry run closed with `totalProcessed: 369` after processing about
   45,000 domains; the counters of the fifty pages before it are in runs
   that ended continued-as-new. The totals above were read from the
   database. **Not fixed yet.**
4. **`pendingTransfer` with no transfer behind it.** The deposit carried 457
   pending transfers; the import loaded the status and not the transfer, so
   nothing could ever end them. **Fixed** at the source: #618 stages the
   deposit's transfers and fails the import's quality gate on a
   `pendingTransfer` domain with no pending transfer, and #619 imports the
   pending ones.
5. **A domain with three or more nameservers cannot be purged**: "host
   removal failed: host not found". `RemoveAllDomainHosts` ranges over
   `dom.Hosts` while `Domain.RemoveHost` removes from that same slice, so
   from the third host on it asks for a host already removed. All 470
   domains left by the purge run had three or more hosts and none had fewer;
   about 7,500 of the 95,500 domains then `pendingDelete` are in that case.
   It is not specific to the import. **Not fixed yet.**
   The batch purge also writes no tombstone: only the single-domain
   `PurgeDomain` does, best-effort, and the worker's `DomainService` has no
   tombstone repository. `domain_tombstones` was empty after 15,106 purges.
6. **The event relay cannot keep up and overwrites its own archive.** A run
   relays at most 10 batches of 200 every five minutes, about 24,000 events
   an hour, against about 51,000 an hour written by the expiry loop alone:
   45,033 of 77,244 events were unpublished after two hours. All ten batches
   of a run are written to one object key, built from the Unix second and
   the batch size, so each run marks 2,000 events published and its archive
   object holds the last 200. The key collision was read from the run
   results (ten keys, one distinct); the bucket was not opened. **Not fixed
   yet.**

### Decided

- **An expired domain in `pendingTransfer` is skipped and counted, not
  expired.** Expiring it can never succeed, and the transfer approval loop
  ends the transfer within the pending transfer period. Auto-renewing it,
  as some registries do, was considered and not chosen: skipping changes no
  billing.
- **The expiry and purge listings get a keyset cursor**, carried across
  continue-as-new as the restore and transfer approval loops already do
  (amendment of 2026-10-23), so a domain that fails does not take a slot on
  every later page. This is the first step towards the dead-letter mechanism
  the trade-offs above leave out of scope; it does not replace it.
- **A chain carries its running totals**, so the result of the last run is
  the result of the chain.
- **The auto-renew quote is taken from the phase and the domain the batch
  already holds.** Per domain, `GetQuote` loads the TLD with every phase,
  price and fee and reads the domain again; expiry shares the rest of the
  write path and is twenty times faster. The attribution is from reading the
  code, not from a profile: measure before and after.
- **The count of auto-renewals for a registrar that is not connected stays
  one write per renewal, in the renewal's transaction.** Writing it once a
  page was considered. Against a bound of 500, a crash that loses up to a
  page of counts is not a small error.

### Put off, on purpose

- **Throughput.** The cap of decision 4 is a guard, not a target, and at
  51,000 domains an hour a backlog of this size takes eleven hours. The
  levers are the page size, the continuation cap (or a budget of elapsed
  time in its place) and the schedule interval; fanning out by ROID range
  is the step after those. None is pulled until the quote change is in and
  measured, so that more load is more useful work. A migration is the case
  to size for: day to day the loops are idle.
- **Whether the release should be randomised at all.** The purge loop waits
  a random offset of up to 45 minutes so that the moment a name is released
  cannot be known (`docs/epp/ARCHITECTURE.md` §5). Two things count against
  it as it stands. A drop at an unknown time gives a drop-catcher a reason
  to poll for the whole window, where a known time gives a short burst; the
  per-registrar and per-family limits bound either, and the failed-create
  counts during a window would say which is worse. And an offset drawn near
  the top of the window, as here, leaves the run fifteen minutes before the
  next fire, which Skip then drops if the run is still going. Revisit with
  those counts.
- **Retries bounded by time.** The batch activities stop after three
  attempts and have no schedule-to-close timeout. Temporal advises bounding
  retries by time and not by attempts
  (<https://docs.temporal.io/encyclopedia/retry-policies>). Nothing retried
  in this test, so there is no evidence here either way.
- **A failed batch activity still leaves the run green**, folded into the
  result as one failure. With the dead-letter mechanism and per-run
  metrics, this is the part of "visible failure" still missing.
