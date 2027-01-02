# ADR 0036 — EPP overload protection: the protection model of ADR 0035, with EPP's own budgets, and isolation by registrar and TLD

- **Status:** Proposed
- **Date:** 2027-01-02
- **Deciders:** Platform / Registry, Compliance
- **Companion to:** [ADR 0035](0035-rdap-adaptive-protection.md), whose modes, controller, incident record and [guardrails](0035-rdap-adaptive-protection.md#guardrails) it reuses
- **Builds on:** [ADR 0013](0013-epp-server-architecture.md) (the server; fail open), [ADR 0019](0019-epp-policies.md) (policies, command rates, the refusal codes), [ADR 0025](0025-registrar-families.md) (families limited together)
- **Departs from, as built:** ADR 0019 decision 9, which limits by registrar and command class only, and possibly its use of 2502; see [Open](#open)
- **Composes with:** [ADR 0006](0006-tenancy-model.md) (contacts and hosts have no TLD), [ADR 0018](0018-where-configuration-lives.md)
- **Test plan:** [`docs/epp/PROTECTION_TEST_PLAN.md`](../epp/PROTECTION_TEST_PLAN.md), with the queue model in [`docs/epp/simulations/queue_simulation.py`](../epp/simulations/queue_simulation.py)

This ADR is **Proposed**, and like ADR 0035 it is a standard, not a build plan: nothing here is scheduled. Once accepted, a change that touches EPP limiting is reviewed against the guardrails below and builds the part of the target it touches. The decisions are **to be tested**: the test plan's acceptance cases decide whether each survives.

## Context

The EPP server already limits a registrar well (ADR 0019):

- session caps per registrar, login, family, source address and node, taken atomically in Redis;
- command rates per (registrar, class) and (family, class), a `check` costing a token per name;
- a daily create quota, a failed-create budget, and a per-node queue that lets waiting creates in one family or registrar at a time;
- a session runs one command at a time, so order within a session holds.

Two questions are not answered by it:

1. **Can one registrar's domain checks on TLD X disrupt another registrar's creates on X, or its own renewals on Y?** Rates are per registrar and class. No limit knows the TLD, and only creates have an in-flight bound.
2. **Can many registrars on X exhaust capacity for Y?** Each inside its own rate, together they reach the database. Nothing reserves capacity per TLD.

And there is no response to conditions: no tightening under pressure, no record of it, and no link between an RDAP incident and EPP's health.

### What a queue model shows

A model of queue admission, run offline ([`queue_simulation.py`](../epp/simulations/queue_simulation.py)), compares three ways of holding 240 queue slots in front of one worker, while one registrar's checks rise from 200 to 2,000 a second for ten seconds. Completed out of submitted during the burst, seed 42:

| Session | Shared FIFO | By registrar | By registrar, then TLD |
|---|---:|---:|---:|
| A checks X | 9,756 / 20,000 | 8,420 / 20,000 | 8,039 / 20,000 |
| A renews Y | 105 / 500 | 159 / 500 | 500 / 500 |
| B creates X | 277 / 1,000 | 1,000 / 1,000 | 1,000 / 1,000 |
| C renews Y | 101 / 500 | 500 / 500 | 500 / 500 |

- Isolation by registrar protected B and C.
- Separating A's work by TLD also protected A's renewals on Y, at the cost of fewer of its checks on X completing.
- Splitting the buffers also left A less burst space, so the two effects are mixed. Staging has to vary scheduling and queue limits independently.

The model is queue admission and completion only, with equal-cost commands and illustrative inputs. It does not exercise EPP, real writes, network filtering, the controller, sessions that mix TLDs, variable service times or production performance. It is a reason to run the experiment, not a result about the server.

## Decision

1. **EPP reuses ADR 0035's protection model, and is activated on its own.**
   - The controller, the four modes, the observability and the incident record are shared.
   - EPP and RDAP have independent activation and independent resource budgets.
   - An RDAP incident triggers EPP health checks. EPP's controls are tightened only when EPP, or a dependency it shares, is under pressure.

2. **Limits are enforced at five boundaries, each with an invariant.**

   | Boundary | Control | Invariant |
   |---|---|---|
   | Before authentication | Upstream network protection, the approved access policy, bounded TCP and TLS handshakes and login attempts | Existing sessions keep their capacity. Legitimate clients can still reconnect. |
   | After login | Sessions and in-flight work counted under the authenticated registrar, across endpoints and connections | Opening more sessions cannot multiply a registrar's entitlement. |
   | Command admission | Queued work bounded by registrar and TLD; aggregate TLD and platform demand capped; objects per check and measured command cost accounted for | Order within a session is preserved. Capacity is reserved for commands with no clear TLD, poll among them. |
   | Transaction execution | Database concurrency bounded; admitted transactions drained safely | A refusal before execution has no side effects. A connection failure never authorises blind replay of a write. |
   | Recovery | Restrictions released gradually, reconnects bounded, overrides expiring | New and existing sessions keep succeeding, with no unexplained gap in the ledger or the events. |

   "Registrar" means the registrar, or its family where the family is limited (ADR 0025).

3. **Only the head of a connection is schedulable.** On a pipelined connection the next command alone is considered; a renewal behind checks on the same connection waits its turn. Separate sessions and sessions that mix TLDs are tested as different cases.

4. **Allocation rules do not change by accident.** The rules for competing creates at launches and drops (the create queue's turns, the randomised release, ADR 0024) stand. The effect of any new queueing on allocation fairness is reviewed before it is enforced, and a rise in volume alone never activates emergency mode.

5. **The modes, for EPP.**

   | Mode | EPP behaviour |
   |---|---|
   | Normal | Established session limits enforced. Proposed command limits observed in shadow mode. |
   | Elevated | When sustained demand coincides with resource pressure, excess concurrency is limited at the affected scope. |
   | Scrubbing | Connection pressure filtered upstream. The registrar, TLD or command workload that is consuming capacity is restricted; other work keeps flowing. |
   | Emergency | Total new work is bounded before execution. In-flight transactions, controlled reconnects and recovery operations are preserved. The impact is escalated and recorded. |

6. **ICANN's probes and registrar 9997 get the rules a comparable registrar gets** (ADR 0035 guardrail 1). Specification 10 §§8.1–8.2 make one exception, for billing the test registrar's transactions. [1, 2] The agreement that applies to each TLD is reviewed.

7. **Every refusal reason has a documented answer and client retry behaviour, and is tested.** RFC 5730 defines 2502 for a session limit, with the connection closed; it is not repurposed for general command throttling. [4] What the server answers today:

   | Reason | Answer today | Source |
   |---|---|---|
   | Session cap (registrar, login, family) | 2502 at `<login>`, connection closed | ADR 0019 |
   | Source-address session cap | Connection closed before the greeting | ADR 0019 decision 5 |
   | Command rate, tokens more than 1s away | 2306 with `<extValue>` `rate-limit; class=…; scope=…; retry-after-ms=…`; nothing taken | ADR 0019 decision 9 |
   | A session refused 10 times in 10s | 2502, session closed | ADR 0019 decision 9 |
   | Daily create quota | 2308 | ADR 0019 decision 10 |
   | Failed-create strikes | Held, then 2502 and closed, then the login suspended | ADR 0019 decision 11 |
   | No create slot within `EPP_CREATE_QUEUE_WAIT` | 2400 with `<extValue>` `create-queue; waited-ms=…` | Phase 6b |

   A new refusal reason gets a row, and a test, before it is enforced.

8. **Acceptance is the test plan's.** The [acceptance cases](../epp/PROTECTION_TEST_PLAN.md#acceptance-cases) and the pilot gate define done for any control built under this ADR: zero unexpected failures in unaffected control traffic, zero ordering violations, zero duplicate charges, zero unreconciled writes and no manual reset, on the bounded fixture.

### Guardrails

These apply from acceptance, to any change under `internal/interface/epp`, `epppolicy` or the limiter, whether or not it builds part of the target. ADR 0035's guardrails apply as well.

1. **Order within a session is never changed by a limit.** A limit may hold or refuse the head command. It never lets a later command pass it.
2. **A write is never replayed blindly.** After a lost response, state is reconciled first: the object, the transaction record, the ledger and the downstream effects. `<domain:renew>`'s `curExpDate` check is the model: a repeat fails rather than renews twice.
3. **No new limit is shared first-in-first-out across registrars.** The model above is the reason: in a shared queue one registrar's burst fails everyone's work in proportion.
4. **A limit that could change who wins a name is reviewed as an allocation rule**, not as a rate limit.
5. **2502 closes a connection and is used only where the connection is the problem.** A refusal that a well-behaved client should wait out is not a 2502.

### Contract reference

The 2026 base agreement allows 864 minutes of EPP downtime a month. At least 90% of commands in each class must meet 4 s (session), 2 s (query) and 4 s (transform). Login includes TCP setup and logout includes teardown; queries and transforms are measured on established sessions. [1] A short staging exercise cannot establish monthly SLA compliance.

## Consequences

If accepted, and as parts are built:

- **The TLD becomes a dimension of EPP limiting.** Today no limit has one. Contacts, hosts, poll, login and hello have no TLD (ADR 0006 guardrail 2), which is why decision 2 reserves capacity for them.
- **In-flight work is bounded for every command class**, not only creates, and across nodes. The create queue is per node today.
- **The limiter gains a shadow mode.** It has none: a limit is enforced or absent.
- **Command cost is measured**, not assumed equal per class.
- **The test plan needs an isolated staging environment** with disposable TLDs, test registrars, a sandbox ledger and private DNS and RDAP destinations, which does not exist.
- Nothing changes for a registrar until a control is enforced, and each is observed first (ADR 0035 guardrail 5).

## Open

1. **Where a command's TLD comes from.** A `<domain:check>` can name domains in several TLDs. Is it charged to each, split, or refused?
2. **The 2502 after repeated rate refusals** (ADR 0019 decision 9) and after failed-create strikes (decision 11). Both close a session that ignores refusals, which is not a session limit. Do they stand under decision 7, with that reasoning recorded, or change?
3. **2400 for a full create queue.** ADR 0019 decision 9 rejected 2400 for rate limits because clients retry it at once. The queue answers 2400 for "busy, try again". Is that the agreed answer for work shed before execution in emergency mode?
4. **Queue or hold.** Today a command is held for at most 1s or refused; there is no queue except for creates. Decision 2 bounds "queued work". Does a queue per registrar and TLD replace the hold, or is the bound on in-flight work with no queue?
5. **Shared state under pressure.** Counting in-flight work across nodes needs Redis, and the limiter fails open to per-node counts without it (ADR 0013). What emergency mode means while degraded.
6. **Registrar 9997.** Which policy it is assigned. It is one of the special reserved registrars (`SpecialReservedGurIDs`, ADR 0011), permanently `Reserved`; nothing in the EPP limiter or the policies names it. Whether its reserved status changes how its sessions or commands are admitted has to be confirmed.
7. **The health check an RDAP incident triggers**: what it measures, and what it may do beyond report.
8. **What the model leaves out**: variable service times, sessions mixing TLDs, more than one worker, and buffers that can borrow. Each is a staging case before a design is chosen.

## References

1. [ICANN 2026 Base Registry Agreement](https://itp.cdn.icann.org/en/files/registry-agreements/base-registry-agreement-12-03-2026-en.pdf#page=91) — Specification 10 §§2, 5 and 8.
2. [ICANN 2024 Base Registry Agreement](https://itp.cdn.icann.org/en/files/registry-agreements/base-registry-agreement-21-01-2024-en.html) — Specification 10 §§2, 5 and 8.
3. [RFC 5734 §2](https://www.rfc-editor.org/rfc/rfc5734.html#section-2) — EPP over TCP, connection management and command ordering.
4. [RFC 5730 §3](https://www.rfc-editor.org/rfc/rfc5730.html#section-3) — EPP response codes.
