# TLD phases

A **phase** is a window of time in a TLD's life with its own rules and its own prices. A TLD is a list of phases; at any moment the registry asks "which phase is in force?" and applies that phase's settings to the command in front of it. Decisions: [ADR 0023](adr/0023-configurable-domain-lifecycle.md) (lifecycle), [ADR 0024](adr/0024-launch-phases-and-epp-launch-extension.md) (launch phases), [ADR 0026](adr/0026-rights-protection-at-launch.md) (the launch plan and claims), boundary semantics in [PHASE_CONTINUITY_SEMANTICS.md](PHASE_CONTINUITY_SEMANTICS.md).

## How phases work

- **Two types.** *GA* (general availability) phases are the TLD's steady state; they may not overlap, and the one active now governs every renewal, transfer, delete, restore, expiry and contact change, and a registration that names no launch phase. *Launch* phases (open, landrush, …) may overlap each other and GA. They govern how a name is *obtained*; a launch phase running beside GA never governs an existing name.
- **One phase governs an existing name** (`TLD.GoverningPhaseAt`, [ADR 0030](adr/0030-governing-phase-and-locked-renewal-pricing.md)): the GA phase in force, and when there is none (a sunrise before General Registration, a quiet period) the phase the name was registered in, even after that phase has ended. Contact policy, lifecycle and prices all come from that one phase.
- **Which phase takes a registration.** One rule (`TLD.RegistrationContextAt`): no phase named means the current GA phase; a launch phase may be named by its name, its mode, or both, and must be active. A mode that matches two active phases is ambiguous and the registrar must name one. GA is never named.
- **A window is `[starts, ends)`.** The start is inclusive, the end exclusive, so a phase can end at the exact instant the next begins with no gap and no overlap. `ends` may be empty (open-ended). A request at the boundary belongs to the next phase.
- **Phases need not touch.** A stretch with no phase in force is a quiet period: registrations are refused (`ErrNoActivePhase`) until the next phase starts. Names already registered stay governed by the phase they were registered in. Nothing requires a quiet period, and nothing forbids one.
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
| **Money** | prices, fees, premium list, renewal pricing | what each transaction costs, and whether a registration keeps its renewal price |

## Parameters

**Phase policy** (`PUT …/policy`; unset fields keep their value)

| Parameter | Default | Effect |
|---|---|---|
| `minLabelLength`, `maxLabelLength` | 1, 63 | labels outside the range are refused; min ≤ max, each 1–63 |
| `requiresValidation` | false | a new domain starts `pendingCreate` until validated |
| `baseCurrency` | USD | currency prices are stored in; others are converted by FX |
| `registrant/tech/admin/billingContactDataPolicy` | mandatory / mandatory / optional / optional | `mandatory` must be supplied, `prohibited` is cleared |

A registration is checked against the whole contact policy. An update is checked only for the contacts it changes, and refused only when it removes a required contact or sets a prohibited one (`ContactDataPolicy.CheckChange`): a name registered under another policy can still be updated, and nothing sweeps existing names when a policy changes.

**Launch settings** (launch phases only; `PUT …/launch`; a new launch phase is `open` / `first-come`)

| Parameter | Values | Effect |
|---|---|---|
| `mode` | `open`, `landrush`, `custom`, `sunrise` | the RFC 8334 phase a registrar names; fixed once the phase has started. `claims` is not a mode (see the launch plan below) |
| `model` | `first-come`, `application` | register at once, or file an application the operator allocates later; fixed once the phase has started or has applications |
| `acceptSignedMarks`, `acceptCodeMarks`, `retainMarks` | bool | trademark evidence a sunrise accepts, and whether marks are kept with applications; fixed once a sunrise has started |

A sunrise that registers at once takes registrations over EPP on a signed mark: a `<launch:create>` with one `<smd:encodedSignedMark>`, verified for the name's label, which leaves a trademark record ([policy reference](epp/POLICY_REFERENCE.md)). The admin API registers nothing in a sunrise, having no mark to show. A sunrise that collects applications, or accepts code marks only, can be planned and priced but still refuses (EPP 2306, roadmap 9c). A sunrise that has started is fixed: it ends no earlier than it was going to and its end cannot be unset, and its phase policy, like its mode, model and mark settings, no longer changes.

**Launch plan** (one per TLD, optional; [ADR 0026](adr/0026-rights-protection-at-launch.md)). The plan says what the TLD owes in rights protection at launch and holds the one thing about claims that is stored. A TLD with no plan owes nothing. It is in the model and the database; the API and the UI for it are roadmap 9f.

| Parameter | Values | Effect |
|---|---|---|
| `basis` | `standard`, `exempt-brand`, `exempt-code-of-conduct`, `not-applicable` | why the TLD owes a sunrise and a claims period, or does not |
| `ruleset` | `2012`, `2026` | which round's rules apply: how old a claims notice's acceptance may be (48 hours, 12 months) and the notice version |
| `sunriseType` | `start-date`, `end-date` | governs every sunrise phase: at least 30 days, or at least 60 days and by application; fixed once a sunrise has started |
| `claims` | a `[starts, ends)` window, or none | when registrations are under claims; once started it keeps its start and is never shortened, removed or, if it has an end, made open-ended |

- **Claims is coverage, not a phase.** A registration needs a claims notice when its label has been on the Clearinghouse's list for at least 24 hours and the claims window covers the instant (`TLD.ClaimsRequiredAt`), whichever phase governs. A sunrise registration rests on a signed mark and never needs one. Each phase *shows* its coverage (`TLD.ClaimsCoverageOf`: throughout, partly, none, or not applicable for a sunrise) and stores none.
- **General Registration** is derived, never stored: the start of the TLD's first GA phase.
- **Sunrise settles first** (`TLD.SunriseSettledFor`, enforced on every registration and allocation: EPP 2306, admin API 409). While a sunrise has started and not closed, or has an application that is not final, nothing is registered or allocated in another phase of a TLD with a plan. Other phases may still collect applications, and the operator's own registrars (9998, 9999) are exempt. An end-date sunrise allocates nothing before it closes.
- **The plan checks itself** (`LaunchPlan.Check`). A change to a phase or to the plan is refused when it would cause one of these, each a MUST of ICANN's TMCH Requirements: a sunrise shorter than its type's minimum; an end-date sunrise that registers first come; a sunrise still open when General Registration begins; a claims window that begins after General Registration or ends less than 90 days into it; a Limited Registration Period (the time a launch phase that is not a sunrise spends between the start of the sunrise and General Registration, whenever the phase opened) with a part outside the claims window. A refusal the TLD already has never blocks another change, so a plan can be mended one step at a time.
- **Warnings are never enforced**: the notice periods to ICANN (30 days before a start-date sunrise, 4 before a Limited Registration Period or the claims window), a `standard` TLD with no sunrise or no claims window yet, and an exempt TLD that plans either.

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
- **Fees** (`…/fees`): named, per currency, flagged refundable; added on top of the price of a registration in the phase, and of nothing else. A renewal, transfer or restore pays the price only ([ADR 0030](adr/0030-governing-phase-and-locked-renewal-pricing.md)).
- **Premium list** (`POST …/premium-list/{name}`): a label found on the list is priced from it instead of from the phase price. A grandfathered domain's renewal uses its fixed price ahead of both.
- **Renewal pricing** (`PUT …/renewal-pricing`; [ADR 0030](adr/0030-governing-phase-and-locked-renewal-pricing.md)): `current` (default) or `locked`. In a locked phase every registration keeps the phase's renewal price for the name (the premium list's if it is on it, in the base currency, never the price paid) as the domain's grandfathering, until `lockEnds`: `transfer`, `delete` (the domain's life) or `date` with `lockYears` (1–100, from registration). It is a copy taken at registration: later price changes do not reach the domain, and changing the setting reaches only later registrations.
- **Quotes** (`POST /domains/quote`): a phase may be named only for a registration and must not have ended. Every other transaction is priced by the phase that governs the domain.

## What is not configurable

States and transitions are code (EPP and RGP statuses). Exceptions are per domain (server and client prohibitions, `DropCatch`, `GrandFathering`) or per registrar (the `Autorenew` opt-in), never per phase. The expiry, purge and restore loops run hourly at :00, :30 and :45, so a transition lands within an hour of its due time. Every phase change publishes a `phase.updated` event with the previous and new values; there is no history table.
