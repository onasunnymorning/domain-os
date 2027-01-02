# ADR 0035 — Adaptive protection for public RDAP: scoped modes, isolated reads, and no separate treatment for SLA probes

- **Status:** Proposed
- **Date:** 2027-01-02
- **Deciders:** Platform / Registry, Compliance
- **Amends on acceptance:** [ADR 0022](0022-rdap-access-policies.md) decision 3, as far as it gives ICANN's SLA probes the `monitoring` policy (guardrail 1)
- **Departs from, as built, until a change replaces them:** [ADR 0022](0022-rdap-access-policies.md) decision 5 (limits that do not vary); [ADR 0020](0020-rdap-server-architecture.md) decision 1 (where RDAP reads from) and decision 7 (caching); possibly decision 3 (TLS on the node), see [Open](#open)
- **Companion:** [ADR 0036](0036-epp-overload-protection.md), which applies this model to EPP
- **Composes with:** [ADR 0006](0006-tenancy-model.md) (the operator side, reached through `TLD.RyID`), [ADR 0018](0018-where-configuration-lives.md) (policy is data, node limits are environment), [ADR 0019](0019-epp-policies.md) (the limiter), [ADR 0021](0021-rdap-publication-and-redaction.md) (what a response may contain)
- **Roadmap:** none, deliberately. See [How this ADR is used](#how-this-adr-is-used)

This ADR is **Proposed**, for engineering and compliance review. Nothing is built, and nothing is scheduled. The list under [Open](#open) has to be settled before it is accepted.

## How this ADR is used

It sets the standard for rate limiting and overload protection on the registry's protocol services, RDAP here and EPP in [ADR 0036](0036-epp-overload-protection.md). It is not a build plan.

- **The decisions are the target.** They describe where RDAP protection should end up. Accepting the ADR does not change the server, and the accepted decisions it departs from stand as built until a change replaces them.
- **The [guardrails](#guardrails) apply from acceptance.** A change that touches RDAP or EPP limiting is reviewed against them, whether or not it builds part of the target, so that no change moves further from it.
- **A change that touches limiting builds the part of the target it touches**, says which decision it implements, and updates `docs/rdap/ARCHITECTURE.md` or `docs/epp/ARCHITECTURE.md` in the same PR.
- **One thing changes on acceptance without any code:** ICANN's probe networks are not assigned the `monitoring` policy at go-live (guardrail 1). That assignment is a planned step (RDAP Phase 7b) and has not been made.

## Context

RDAP is public, and its availability, response time and update time are SLA terms. ADR 0022 limits each client by its network, and the node sheds work over `RDAP_MAX_IN_FLIGHT`. That bounds what one network can take. It does not cover a distributed attack:

- **Many clients, each inside its limit.** Per-network buckets do not bound total work. Nothing stops a flood of unique names, each a miss, from many addresses.
- **One TLD's traffic takes everyone's capacity.** The in-flight cap is per node, not per TLD. On a platform serving many TLDs, an attack on one is an outage for all.
- **Reads share the registry's database.** RDAP reads registry state through application services in-process (ADR 0020 decision 1), so RDAP demand can reach the resources EPP, DNS publication and billing need.
- **The limits do not change with conditions.** A policy is edited by an administrator and reloaded by polling. There is no tightening under attack, no record of when it happened and no step back down.

What success means for a shared registry platform: an occasional user can still look up a registration, unrelated TLDs keep their capacity, and RDAP demand cannot exhaust what EPP, DNS publication or billing need.

### The SLA probes

ADR 0022 decision 3 gives ICANN's SLA monitoring (SLAM) probes their own policy, `monitoring`, with limits 25 times those of `anonymous` and no aggregate limit. Its reasoning was that a throttled probe counts against the SLA.

Specification 10 §8.1 of both ICANN base agreements prohibits preferential treatment of measurement probes: the registry answers them as it would any other request. [1, 2] A mode, queue, quota or response that exists for the probes' addresses lets monitoring succeed while ordinary lookups fail, which is what the clause is there to prevent. The `monitoring` policy is that, for the probes.

### Service commitments and proposed targets

The baseline is the 2026 Base Registry Agreement, Specification 10 §§2 and 4. [2] The agreement and amendments that apply to each TLD have to be confirmed before rollout. The internal targets are proposals, to be validated.

| Measure | ICANN monthly requirement | Proposed internal target |
|---|---|---|
| Availability | At most 864 minutes of downtime (about 98%) | 99.99%, about 4.3 minutes in a 30-day month |
| Query round trip | At least 95% of queries within 4 seconds | 95th percentile at or below 500 ms |
| Update time | Within 60 minutes for at least 95% of probes | Within 60 seconds for at least 95% of independent probes |

An RDAP test for an existing object has to return the right data, so a fast 429 is not a successful lookup. Correctness, latency and freshness are measured separately, and the internal availability target is tracked apart from ICANN's own method.

## Decision

1. **Measurement probes are admitted by the same rules as any comparable public request, in every mode.** There is no SLAM-only mode, queue, quota exemption or response. The built-in `monitoring` policy stops being a home for ICANN's probes. A named policy for a network (ADR 0022 decision 2) remains available to any client whose use justifies it; being a measurement probe is not a justification.

2. **Traffic is filtered before it reaches the service.** Upstream network protection and an edge able to absorb connection and HTTP floods sit in front of `cmd/rdap`, and the origin accepts traffic only from that path. The endpoint stays usable by automated RDAP clients: no JavaScript or CAPTCHA challenge. This is deployment, not code in this repository, except for what the server trusts (`RDAP_PROXY_TRUSTED_CIDRS` today).

3. **RDAP reads from a store of its own.**
   - Lookups are served from a dedicated read store, fed by registry change events (the transactional outbox).
   - Updates have their own capacity, so heavy reads cannot starve publication.
   - An overloaded read store is never a reason to fall back to the transactional database.

4. **Public responses are cached, with controlled freshness.**
   - Only eligible public responses are cached, partitioned by TLD and response variant. Authenticated or restricted data never enters the public cache.
   - The read store is updated before the affected entries are invalidated.
   - A cached response is a decided response (ADR 0021), so a change to a TLD's publication policy or assignment invalidates that TLD's entries as a registry change does. An entry whose disclosure status is uncertain is not served.
   - Event lag, purge failures and the age of served responses are metrics.

5. **Total work is bounded, and each TLD has a share.**
   - Concurrent origin requests and queue depth are limited per TLD and for the platform, whether or not each client is inside its own limit.
   - Each TLD has a reserved minimum share of origin capacity. A TLD may borrow capacity nobody is using and gives it back when demand returns.
   - Repeated queries and large volumes of unique misses are separate cases, and are tested separately.

6. **Protection has four modes, applied to the narrowest scope that works:** one TLD, one registry operator's TLDs (through `TLD.RyID`, ADR 0006 guardrail 1), or the platform.

   | Mode | Evidence for entering | Action | Operations |
   |---|---|---|---|
   | Normal | Traffic and service health within baseline | Short bursts allowed, standard limits | Metrics |
   | Elevated | A sustained change in traffic mix, with early signs of pressure | Tighter limits for heavy consumers, more filtering | The transition is recorded |
   | Scrubbing | Queues, latency or errors growing despite earlier controls | Stronger upstream filtering, work capped for the scope | On-call is paged and an incident opened |
   | Emergency | A shared resource about to be exhausted | Hard concurrency limits; excess work shed fairly, keeping public access where capacity permits | Escalation; outage obligations assessed |

   *Example.* If one TLD of 500 receives 150,000 requests a second, that TLD goes to emergency limits first. The other 499 stay in normal mode while shared capacity and independent lookup checks stay healthy.

7. **A mode is entered on combined evidence and left slowly.**
   - The inputs are traffic level, cache misses, lookup outcomes, queue depth, CPU, memory, connection pressure and external checks. A traffic spike alone may be a launch.
   - Escalation is quick when capacity is at risk. Recovery steps down one mode at a time after sustained recovery, with a cooldown so modes do not flap.
   - A manual override records who set it, its scope, the reason and when it expires.

8. **A mode selects limits; the limits are data.** Each mode names a set of client limits, on the limiter and policy model ADR 0022 already has. The figures below are inputs to test, not production values. Production limits come from observed demand and load tests, and emergency admission from measured safe capacity.

   | Setting to test | Normal | Elevated | Scrubbing |
   |---|---:|---:|---:|
   | Requests per address per minute | 120 | 60 | 10 |
   | Burst, requests | 30 | 15 | 3 |
   | Concurrent requests per address | 10 | 5 | 2 |
   | Public cache lifetime, seconds | 30 | 120 | 300 |
   | `Retry-After`, seconds | 30 | 60 | 120 |

   - IPv4 subnet, IPv6 prefix and network operator (ASN) patterns are supporting signals, not limits of their own.
   - The effect on shared networks, legitimate automation and high-volume research clients is checked before a limit is enforced.
   - A cache lifetime longer than the update target is allowed only where invalidation and its fallback keep freshness and disclosure within their requirements: 300 seconds exceeds the proposed 60-second update target if an invalidation is lost.

9. **A client's refusal stays a 429, and is reported apart from overload.** A request refused for its client's limit answers 429 with a meaningful `Retry-After` (ADR 0022 decision 6; RFC 7480 §5.5, RFC 7481 §3.4 [3, 4]). Work shed because the service is full, and packets dropped upstream, are counted separately. Upstream filtering is still needed: an abusive client ignores `Retry-After`.

10. **Operators see the mode and the service's health as two things.** A TLD can be in scrubbing while its lookups succeed.

    | Area | Measures |
    |---|---|
    | Public experience | Correct lookup rate, 95th-percentile round trip, timeouts and update lag, by region |
    | Traffic | Incoming, served, rate-limited and dropped requests by TLD, each labelled with where it was measured |
    | Isolation | Queue depth, origin saturation, effect on other TLDs, health of the registry core |
    | SLA and incidents | Monthly downtime, escalation status, current mode, start time and recovery timeline |

    - A registry operator sees only their own TLDs (ADR 0006).
    - Independent external checks run over the same public path, with no exemption (decision 1). They verify the data returned for known objects and how quickly a controlled registration change becomes visible, and they count failures as well as the latency of successes.

11. **Entering scrubbing or emergency opens an incident, with its evidence.**
    - It records UTC timestamps, scope, baseline and peak traffic, affected resources, policy versions, actions taken, public lookup outcomes, data freshness, estimated SLA impact and recovery.
    - Enough is kept to explain each decision. Access to raw client data is limited.
    - If the registry operator declares an outage, the ICANN notification procedure of Specification 10 §7.3 is followed. A suspension of emergency escalation is recorded apart from downtime accounting.
    - Specification 6 §3.2 covers extraordinary events beyond the operator's control. Each incident is assessed on its own with the registry operator and compliance. DDoS downtime is never excluded automatically. [1, 2]

### Guardrails

These are the rules a change is reviewed against. They apply to RDAP and to EPP; ADR 0036 adds EPP's own.

1. **Nothing is keyed to being a measurement probe.** No policy, queue, quota, mode or response exists for ICANN's SLA probes or its test registrar because of what they are. They are admitted as a comparable client is.
2. **A refusal happens before the work, and leaves nothing behind.** A refused request has read nothing from the registry's database and changed nothing.
3. **More handles do not mean more entitlement.** Spreading across addresses in an aggregate, connections, sessions, logins or the accreditations of a limited family does not multiply what a client may take.
4. **Every limit says what it isolates.** A new limit names its scope (client, registrar, TLD, operator, platform) and what it protects from whom. One TLD's demand does not take another's reserved share, and public lookups do not take what EPP, DNS publication or billing need.
5. **A limit is observed before it is enforced.** It runs in observation first, and who it would have refused is reviewed: shared networks, legitimate automation, high-volume research clients, and the probes.
6. **A refusal says why, and each reason has one answer.** A client over its limit, a service that is full and traffic dropped upstream are answered and counted as different things. On RDAP a client's limit is a 429 with `Retry-After` and never a 503.
7. **Limits are data; what protects a node is environment** (ADR 0018). A mode selects among limits that are data. A manual override records who, what scope, why and until when, and expires.
8. **A protected path never falls back to what it protects.** When the read store or the cache is overloaded, the answer is a refusal, not a read from the transactional database.
9. **A change to a limit ships with its evidence:** the metric that shows it acting, the alert and runbook entry if it can page, and a test of the isolation it claims.

### How traffic reaches registration data

```mermaid
flowchart TD
    A[Public RDAP clients] --> B[Upstream DDoS filtering]
    B --> C[Edge gateway and rate limits]
    C --> D[Public response cache]
    D -->|Miss| E[Per-TLD and global concurrency limits]
    E --> F[Dedicated RDAP read store]
    G[Registry core] -->|Change events| H[RDAP update worker]
    H -->|Update records| F
    H -->|Invalidate affected entries| D
    C --> I[Protection controller]
    F -->|Load and update lag| I
    I -->|Scoped policy| C
    I --> J[Incident log]
```

### Delivery

An order of work for when it is taken up, not a schedule.

| Priority | Scope | How to verify |
|---|---|---|
| P0 | Upstream filtering, origin limits, tenant isolation, public monitoring, and rate limits in observation mode | Replay representative demand in staging. Unaffected TLDs and EPP stay within agreed targets. Review which clients would have been throttled. |
| P1 | Adaptive modes, recovery controls, incident records, the RDAP read store and cache invalidation | Exercise mode changes, override expiry, delayed events and disclosure changes. A full incident timeline, and the same treatment for comparable clients. |
| P2 | Registry operator dashboard and historical anomaly detection | Dashboard counts reconcile with incident evidence; operators see only their own TLDs. |

**The first engineering decision** is which resource saturated first in recent incidents: upstream bandwidth, TLS connections, edge request volume, cache misses, origin queues or database load. That evidence picks the first control to deploy and its acceptance criteria. If public traffic can exhaust the transactional database, read isolation (decision 3) moves into P0.

## Consequences

On acceptance:

- **ICANN's probes are limited as `anonymous` clients are.** The starting limits have to carry probe traffic in every mode, which is a constraint on decision 8 (see Open 1). The `RDAPMonitoringThrottled` alert, the runbook's two `monitoring` sections, principle 4 of `docs/rdap/ARCHITECTURE.md` ("ICANN's probes and RST's clients have their own policy"), the Phase 7b item and the go-live checklist change with it.

As the target is built:

- **RDAP stops reading the transactional database**, which ADR 0020 decision 1 has it do through application services. The read store, its update worker and the lag between them are new things to run and to alert on. RDAP's answers become eventually consistent, inside the update target.
- **The server gains a response cache**, which ADR 0020 decision 7 rules out beyond an optional in-process cache of 30 seconds. `Cache-Control: max-age=60` already tells downstream caches 60 seconds, which is the whole of the proposed update target.
- **Limits depend on the mode and the TLD**, not only on the client's network. The limiter's buckets are keyed by network today.
- **Mode thresholds and per-mode limits are policy, so they are data** (ADR 0018), with the admin API, permission and outbox event that implies. Node limits stay environment settings.
- **A new operator-facing surface**, scoped by registry operator, and an incident record that holds client addresses, which are personal data.
- **Outside this repository:** upstream filtering and the edge are deployment. Asking ICANN, through the Registries Stakeholder Group, to clarify the evidence expected for exceptional DDoS incidents and how they are treated is worth doing, and is not a dependency.

## Open

1. **Do the limits carry probe traffic?** Limits counted per address across the platform may not: a probe that tests each of 500 TLDs every five minutes makes 100 requests a minute from one address, against 10 a minute in scrubbing. Either limits are counted per TLD, or the per-address figures are sized from the probes' real rate. Decision 1 cannot be accepted without an answer.
2. **RST's test clients.** `monitoring` also covers RST's `rdap.clientACL`. A conformance test is not Specification 10 measurement. Do those clients keep a policy for the length of a test run, under another name?
3. **An HTTP edge, or TLS on the node?** ADR 0020 decision 3 terminates TLS on the node behind an L4 load balancer, so that what rdap-91 checks is under test. An edge that absorbs HTTP floods terminates TLS. Either upstream filtering stays at L3/L4 and decision 3 stands, or it is amended and rdap-91 becomes operational.
4. **What the read store is, and how it is fed.** A read replica, a projection in Postgres, or another store; fed by the `domain_events` outbox (there is no message broker). Whether a replica alone meets decision 3.
5. **Where the cache is**: in-process, shared between nodes, or at the edge, and who can purge it.
6. **Where a scope's mode is kept, and how fast every node learns it.** Policy reaches nodes by polling every `RDAP_POLICY_REFRESH_INTERVAL`, which suits an edit and not an escalation.
7. **What "shed fairly" means in emergency**, and what the shed request is answered with. ADR 0022 (amendment of 2026-10-26) answers a full node with 503.
8. **The targets.** 99.99%, 500 ms and 60 seconds are unvalidated. The alerts and `docs/rdap` name 400 ms as the SLA's round trip; this ADR reads the agreement as 4 seconds. One of them is wrong, and the alert threshold should be named as an internal target either way.
9. **Which agreement applies to each TLD**, and what applies to a ccTLD, which has no Specification 10.
10. **The incident record**: where it is stored, who may read it, and how long raw client data is kept.

## References

1. [ICANN Base Registry Agreement, 21 January 2024](https://itp.cdn.icann.org/en/files/registry-agreements/base-registry-agreement-21-01-2024-en.html) — Specification 6 §3.2 and Specification 10 §§4, 7.3 and 8.1.
2. [ICANN Base Registry Agreement, approved 12 March 2026](https://itp.cdn.icann.org/en/files/registry-agreements/base-registry-agreement-12-03-2026-en.pdf) — Specification 6 §3.2 and Specification 10 §§2, 4, 7.3 and 8.1.
3. [RFC 7480 §5.5](https://www.rfc-editor.org/rfc/rfc7480.html#section-5.5) — RDAP rate limiting and client retry behaviour.
4. [RFC 7481 §3.4](https://www.rfc-editor.org/rfc/rfc7481.html#section-3.4) — Availability and HTTP throttling for RDAP.
