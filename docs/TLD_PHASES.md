# TLD phases

A **phase** is a window of time in a TLD's life with its own rules and its own prices. A TLD is a list of phases; at any moment the registry asks "which phase is in force?" and applies that phase's settings to the command in front of it. Decisions: [ADR 0023](adr/0023-configurable-domain-lifecycle.md) (lifecycle), [ADR 0024](adr/0024-launch-phases-and-epp-launch-extension.md) (launch phases), boundary semantics in [PHASE_CONTINUITY_SEMANTICS.md](PHASE_CONTINUITY_SEMANTICS.md).

## How phases work

- **Two types.** *GA* (general availability) phases are the TLD's steady state; they may not overlap, and the one active now governs every renewal, transfer, delete, restore and expiry, and a registration that names no launch phase. *Launch* phases (open, landrush, …) may overlap each other and GA. They govern how a name is *obtained*, never its later lifecycle.
- **Which phase takes a registration.** One rule (`TLD.RegistrationContextAt`): no phase named means the current GA phase; a launch phase may be named by its name, its mode, or both, and must be active. A mode that matches two active phases is ambiguous and the registrar must name one. GA is never named.
- **A window is `[starts, ends)`.** The start is inclusive, the end exclusive, so a phase can end at the exact instant the next begins with no gap and no overlap. `ends` may be empty (open-ended). A request at the boundary belongs to the next phase.
- **The phase at the moment of the event decides.** A domain registered under one phase is expired, renewed and purged under whichever phase is current then. Dates already written to a domain (`addPeriodEnd`, `redemptionPeriodEnd`, `purgeDate`) are absolute and are never recomputed when a phase changes.
- **Changing rules.** A phase can be edited until it has ended; a historic phase is immutable, and only a future phase can be deleted. The orderly way to change rules from a known instant is a **phase roll**: end the current GA phase and start a new one at that timestamp (`PUT /tlds/{tld}/phases/{phase}/end`, then `POST /tlds/{tld}/phases`).
- **A TLD with an active phase cannot be deleted.**

## What a phase envelops

| Group | What it holds | Governs |
|---|---|---|
| **Window** | `name` (unique per TLD), `type`, `starts`, `ends` | when the rest applies |
| **Launch settings** (launch phases only) | mode, registration model, mark options | how a name is obtained in the phase |
| **Phase policy** | label length, validation, base currency, contact data policy | who may register what, and how it is quoted |
| **Lifecycle policy** (by name) | grace periods, locks, redemption, restore, auto-renew, horizon | how long each period of a domain's life lasts |
| **Money** | prices, fees, premium list | what each transaction costs |

## Parameters

**Phase policy** (`PUT …/policy`; unset fields keep their value)

| Parameter | Default | Effect |
|---|---|---|
| `minLabelLength`, `maxLabelLength` | 1, 63 | labels outside the range are refused; min ≤ max, each 1–63 |
| `requiresValidation` | false | a new domain starts `pendingCreate` until validated |
| `baseCurrency` | USD | currency prices are stored in; others are converted by FX |
| `registrant/tech/admin/billingContactDataPolicy` | mandatory / mandatory / optional / optional | `mandatory` must be supplied, `prohibited` is cleared |

**Launch settings** (launch phases only; `PUT …/launch`; a new launch phase is `open` / `first-come`)

| Parameter | Values | Effect |
|---|---|---|
| `mode` | `open`, `landrush`, `custom`, `sunrise`, `claims` | the RFC 8334 phase a registrar names; fixed once the phase has started |
| `model` | `first-come`, `application` | register at once, or file an application the operator allocates later; fixed once the phase has started or has applications |
| `acceptSignedMarks`, `acceptCodeMarks`, `retainMarks` | bool | trademark evidence a sunrise accepts, and whether marks are kept with applications |

Sunrise and claims phases can be planned and priced, but registrations in them are refused (EPP 2306) until trademark verification lands.

**Lifecycle policy** (a named, platform-wide record; the phase names one, default `gtld-standard`; edit under `/lifecycle-policies`, permission `registry:policy:admin`; assign with `PUT …/lifecycle-policy`)

| Parameter | gtld-standard | Max | Effect |
|---|---|---|---|
| `registrationGP` | 5 d | 365 | delete after create is refunded and skips redemption |
| `renewalGP`, `autorenewalGP`, `transferGP` | 5, 45, 5 d | 365 | the same after a renew, auto-renew, transfer |
| `transferLockPeriod` | 60 d | 365 | no transfer after a create or transfer; 0 = no lock |
| `pendingTransferPeriod` | 5 d | 30 | losing registrar's window before the registry approves |
| `redemptionGP` | 30 d | 365 | deleted domain still restorable |
| `pendingdeleteGP` | 5 d | 90 | from end of redemption to purge |
| `pendingRestorePeriod` | 7 d | 30 | time to send the restore report |
| `restoreReportRequired` | true | | false restores on the request alone |
| `allowAutorenew` | true | | the expiry loop may auto-renew (the registrar must also have opted in) |
| `maxHorizon` | 10 y | 1–10 | furthest expiry a create, renew or transfer may reach |

Durations are whole days; unset means the default and `0` means zero days. Out-of-range values are refused, never clamped. A change to a named policy reaches every phase that names it at once.

**Money**

- **Prices** (`…/prices`): one row per currency, with registration, renewal, transfer and restore amounts in minor units. Auto-renew uses the renewal amount; a missing currency falls back to the base currency through FX.
- **Fees** (`…/fees`): named, per currency, flagged refundable; added to every quote on top of the price.
- **Premium list** (`POST …/premium-list/{name}`): a label found on the list is priced from it instead of from the phase price. A grandfathered domain's renewal uses its fixed price ahead of both.

## What is not configurable

States and transitions are code (EPP and RGP statuses). Exceptions are per domain (server and client prohibitions, `DropCatch`, `GrandFathering`) or per registrar (the `Autorenew` opt-in), never per phase. The expiry, purge and restore loops run hourly at :00, :30 and :45, so a transition lands within an hour of its due time. Every phase change publishes a `phase.updated` event with the previous and new values; there is no history table.
