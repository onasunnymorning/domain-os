# EPP overload protection: test plan

**Status:** a plan. Nothing here has been run against the server; only the offline queue model has been run. It is the acceptance test for [ADR 0036](../adr/0036-epp-overload-protection.md) (Proposed), and is used when a change builds part of that ADR, not before.

**Decisions:** [ADR 0036](../adr/0036-epp-overload-protection.md) (EPP), [ADR 0035](../adr/0035-rdap-adaptive-protection.md) (the shared modes, controller, incident record and guardrails). **What the server limits today:** [POLICY_REFERENCE.md § Policies](POLICY_REFERENCE.md#policies).

## What is being tested

Two questions:

1. Can one registrar's domain checks on TLD X disrupt another registrar's creates on X, or its own renewals on Y?
2. Can many registrars on X exhaust capacity for Y?

## The offline experiment

Run locally with Python 3.9 or later. It needs no packages and no network.

```bash
python3 docs/epp/simulations/queue_simulation.py
```

The model:

- four separate sessions, and one simulated worker able to do 1,000 equal-cost commands a second;
- 240 queue slots in total in every configuration. The worker can use spare processing capacity across queues; the split buffers have fixed sizes;
- five seconds at 400 commands a second, then checks rise from 200 to 2,000 a second for ten seconds, then five seconds of recovery;
- arrivals are periodic, and simultaneous arrivals are shuffled.

These inputs are illustrative.

**Commands completed out of those submitted during the ten-second burst, including later completions, seed 42.** Reproduced on 2027-01-02.

| Simulated session | Shared FIFO | By registrar | By registrar, then TLD |
|---|---:|---:|---:|
| A checks X | 9,756 / 20,000 | 8,420 / 20,000 | 8,039 / 20,000 |
| A renews Y | 105 / 500 | 159 / 500 | 500 / 500 |
| B creates X | 277 / 1,000 | 1,000 / 1,000 | 1,000 / 1,000 |
| C renews Y | 101 / 500 | 500 / 500 | 500 / 500 |
| Additional refusals in recovery | 3 | 1 | 0 |

What it shows:

- Isolation by registrar protected B and C.
- Separating A's work by TLD also protected its renewals on Y, at the cost of completing fewer checks on X.
- Splitting the buffers also reduced the burst space available to A. To tell these effects apart in staging, vary scheduling and queue limits independently.

What it does not show. The script checks accounting, session order, normal demand and isolation across ten tie-breaking seeds. It models queue admission and completion only. It does not exercise EPP, actual writes, network filtering, the controller, sessions that mix TLDs, variable service times or production performance. An admitted simulated create counts as work completed, not as a registered domain.

## Staging protocol

1. **Isolate.** Use an isolated environment with disposable TLDs, test registrar accounts, synthetic objects, a sandbox ledger and private DNS and RDAP destinations. Disable production notifications, external billing and publication. Confirm the test can stop and reset cleanly.
2. **Baseline the traffic.** Capture an ordinary traffic mix from aggregate metrics. Measure session churn, commands and objects per second, outstanding commands, transaction durations and database wait time. Identify the first constrained resource. Use a reduced worker pool to reproduce pressure at modest, bounded traffic levels.
3. **Run three times against the same workload and initial state:** an unprotected baseline with the existing safety caps, then shadow mode, then candidate enforcement. Compare fixed and variable arrival patterns. Keep independent clients exercising login, check, info, create, renew, poll and logout throughout.
4. **Collect** client-side send and receive times, expected and actual result codes, session order, client and server transaction IDs, final object state, charges, poll messages and downstream events. Track refusals and timeouts separately from the latency of successes. Stop at once for an integrity failure, escaped test traffic or a breached environment safety limit.
5. **Recover.** Remove pressure, observe recovery, reconcile all pending outcomes, and compare runs. For the upstream path, arrange a separate controlled exercise with the mitigation provider on designated test infrastructure.

`cmd/tools/eppload` (the `check`, `create` and `drop` scenarios) is the existing load tool; these cases need scenarios it does not have.

## Acceptance cases

| Scenario | Pass condition |
|---|---|
| One registrar sends excess checks on X | Other registrars' valid controls on X and Y succeed. The same registrar can renew on Y through a separate session. |
| Many registrars concentrate on X | Y retains its agreed capacity. Session and poll operations remain usable. |
| Mixed pipelining and multiple sessions | No reordering within a session. More connections do not bypass the aggregate limit. |
| Legitimate launch or drop | No unexplained deviation from documented allocation rules. A volume rise alone does not activate emergency mode. |
| Reconnect after gateway restart | New sessions recover without starving existing sessions. Failed logins, retry rates and time to steady state are recorded. |
| Response lost after a billable renewal commits | Object expiry, transaction record, ledger and downstream effects are reconciled before retry. Exactly one intended extension and one charge. |
| Refusal before execution | No object change, charge, poll message or publication from refused work. |
| RDAP under pressure during EPP writes | EPP controls succeed, and committed changes appear in RDAP and DNS within applicable targets. |
| Recovery and policy parity | Restrictions expire without oscillation. Comparable mock registrar identities receive equivalent admission decisions when their labels are swapped. |

## Pilot gate

For the bounded fixture:

- zero unexpected failures in unaffected control traffic;
- zero ordering violations;
- zero duplicate charges;
- zero unreconciled writes;
- no manual reset.

Report end-to-end latency by registrar, TLD and command class. Set explicit recovery and latency regression tolerances against the staging baseline before wider rollout.

## Contract reference

The 2026 base agreement allows 864 minutes of EPP downtime a month. At least 90% of session, query and transform commands in each class must meet 4 s, 2 s and 4 s respectively. TCP setup is included for login and teardown for logout; queries and transforms are measured on established sessions. A short staging exercise cannot establish monthly SLA compliance.

## Sources

- [ICANN 2026 Base Registry Agreement](https://itp.cdn.icann.org/en/files/registry-agreements/base-registry-agreement-12-03-2026-en.pdf#page=91), Specification 10 §§2, 5 and 8.
- [ICANN 2024 Base Registry Agreement](https://itp.cdn.icann.org/en/files/registry-agreements/base-registry-agreement-21-01-2024-en.html), Specification 10 §§2, 5 and 8.
- [RFC 5734 §2](https://www.rfc-editor.org/rfc/rfc5734.html#section-2), EPP over TCP, connection management and command ordering.
- [RFC 5730 §3](https://www.rfc-editor.org/rfc/rfc5730.html#section-3), EPP response codes.
