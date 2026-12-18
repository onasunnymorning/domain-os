# ADR 0026 — Rights protection at launch: sunrise, claims and the trademark record

- **Status:** Accepted (2026-12-14). Every decision is in the domain layer. Of the evidence half (decisions 4, 6, 7), sunrise registration over EPP calls decisions 6 and 7 (below), and sunrise settles first (decision 4) is enforced on every registration and allocation; sunrise applications and claims are not called yet (roadmap 9c and 9d). The TMV certificate revocation list is fetched, stored and refreshed with the other TMCH data (`tmch_crl_entries`, `TMCH_CRL_URL`). The trademark record and a released name's coverage have their tables (`trademark_records`, `name_claims_coverage`), and a registrar's TMCH test date is set under `PUT /registrars/{clid}/tmch-tested`: roadmap 9b is complete. The domain reads a signed mark that an adapter has parsed. That adapter exists (`internal/infrastructure/tmch/smd.go`, roadmap 9c): it decodes an `<smd:encodedSignedMark>`, reads the ID, validity, labels and certificate from the signed `<smd:signedMark>` element and nowhere else, and checks the enveloped XML signature (RSA with SHA-256 or SHA-512; SHA-1 is refused). A `<launch:create>` in a sunrise that registers at once calls it: one `<smd:encodedSignedMark>`, verified for the name's label, and the domain is registered with its trademark record in the same transaction (`DomainService.RegisterDomainOnMark`)
- **Date:** 2026-12-13
- **Deciders:** Platform / Registry
- **Amends:** [ADR 0024](0024-launch-phases-and-epp-launch-extension.md) §1 (`claims` is no longer a launch mode; the mark settings freeze when a sunrise starts) and §4.2 (what the `LaunchVerifier` port is)
- **Relates to:** [ADR 0018](0018-where-configuration-lives.md) (typed tables), [ADR 0011](0011-reserved-domains-and-blocked-names.md) (blocked names and their release), [ADR 0016](0016-epp-schema-validation-in-go.md) (how an EPP extension is bound), [ADR 0015](0015-rst-conformance-test-suites.md) (conformance suites)

## Context

A TLD delegated under ICANN's 2026 Base Registry Agreement must run a Sunrise and a Trademark Claims period through the Trademark Clearinghouse (TMCH), unless its agreement exempts it. ADR 0024 gave launch phases a shape, put RFC 8334 on the wire and stored the TMCH data. It deferred sunrise and claims, and left them a place in the model: two launch modes and a `Claims` phase in `RegistrationContext`.

This record tests that place against the rules as ICANN published them and decides the model. It decides nothing about EPP commands, the TMDB upload or the UI; those are the phases listed at the end.

### The rules, and where they are written

Sources: the Trademark Clearinghouse Rights Protection Mechanism Requirements for the 2026 Base RA ("TMCH" below), the 2026 Base Registry Agreement approved by the ICANN Board on 12 March 2026 ("RA"), and RFC 9361, the TMCH functional specification.

| Rule | Source |
|---|---|
| A **Start-Date Sunrise** may allocate while it runs; it needs 30 days' notice and lasts at least 30 days. An **End-Date Sunrise** lasts at least 60 days and allocates nothing before it closes. | TMCH §2.1.1, §2.2.1 |
| "Allocate" includes earmarking a name for an applicant. | TMCH §2.1.1 |
| Nothing is allocated or registered to anyone else until every Sunrise Registration is. Exceptions: Launch Programs and the operator's own names. | TMCH §2.2.4, §2.4.4 |
| A started Sunrise is never shortened, and its policies and type do not change while it runs. | TMCH §2.1.3, §2.2.3 |
| **General Registration** begins on the first day after Sunrise on which every qualified registrant can register. That day need not be the day Sunrise ends: nothing requires the two to touch. | TMCH §2 |
| A **Limited Registration Period** (LRP) is a period in which the operator accepts registrations after Sunrise and before General Registration. It is optional, and its intake may overlap Sunrise. A stretch in which nothing is accepted is not an LRP. | TMCH §3.2.4 |
| **Claims Services** cover every LRP in full and at least the first 90 days of General Registration (the **Claims Period**). Sunrise and the Claims Period do not overlap; an LRP that overlaps Sunrise is still under Claims Services. A started Claims Period is never shortened. | TMCH §3.2.1, §3.2.3, §3.2.5 |
| A reserved name released after the Claims Period started is under Claims for 90 days from its own release. | TMCH §2.4.3 |
| A Sunrise registration needs a valid SMD for the label, checked in eight steps. | TMCH §2.4.1, RFC 9361 §5.2.2 |
| A claims registration needs an accepted notice: its ID with a checksum over the label, its expiry, and an acceptance time inside the window ICANN's policy sets. In the 2026 round the registry checks that acceptance is at most 12 months old. | RFC 9361 §5.3.2, TMCH §3.4.4 |
| A claims registration is refused from a registrar that has not completed TMCH integration testing. | TMCH §1.4 |
| Every Sunrise and Claims registration is reported to the TMDB within 26 hours (the LORDN). | RFC 9361 §5.2.3.3 |
| A qualifying .Brand, or a TLD exempt from the Code of Conduct, owes none of this until it implements any of it. | RA Specification 13 §4, Specification 9 §§6–7 |

Two cautions. RFC 9361 states the acceptance window as 48 hours, the 2012 round's policy; the figure depends on the agreement the TLD is under. And TMCH §2.4.1 requires the latest `draft-icann-tmch-func-spec-updates`, which at this date says only that the claims notice moves to a version 01 and gives no schema for it.

### Where the model of ADR 0024 does not fit

| # | Rule | The model today | Gap |
|---|---|---|---|
| G1 | Claims covers LRPs, the first 90 days of General Registration, and single released names | `claims` is a launch mode; `RegistrationContext.Claims` is the first active claims-mode phase | A phase cannot cover one name, and a claims-mode phase laid over GA needs prices of its own |
| G2 | Two sunrise types with different minimums and allocation rules | A sunrise has a registration model only; an application may be allocated at any time | No type, no minimum, no gate on allocation |
| G3 | Sunrise settles before anything else is allocated | Launch phases overlap freely and each admits by its own settings | No rule across phases |
| G4 | No shortening; sunrise policy frozen | A phase may be edited until it ends; mark settings too | Too loose |
| G5 | Duties depend on the agreement and the round | `TLD` records neither | Nowhere to say it |
| G6 | Evidence is verified, kept and reported | `Domain` and `LaunchApplication` hold no evidence | No record of why a registration was allowed |
| G7 | The TMV certificate's CRL is checked | The stored sets are the CA bundle, the SMD revocation list and the DNL list | The CRL is missing |
| G8 | Only TMCH-tested registrars | `Registrar` does not say | Missing |
| G9 | A released name has its own claims clock | A blocked name (`NNDN`) is deleted on release, leaving nothing | Missing |

What fits and stays: `Phase` and its `[starts, ends)` window, the GA and Launch types, the registration model, `LaunchApplication` and allocation by the operator, `TLD.RegistrationContextAt` as the one rule, `Domain.RegistrationPhaseName`, and the `tmch_*` tables.

## Decision

1. **Claims is coverage, not a phase.** `claims` is retired as a launch mode a phase can be stored with. A TLD has one **claims window**, and a released name has a window of its own. One rule in the domain answers whether a create needs a notice: the label is on the DNL list, **and** the TLD's window covers the instant **or** the name's own does. The rule asks one thing about the governing phase: a registration in a sunrise phase rests on a signed mark and never needs a notice. Otherwise the phase does not matter, so an LRP, an early-access phase and GA are covered alike.

   On the wire nothing is lost. `<launch:phase>claims</launch:phase>` remains what a registrar sends with a notice (RFC 8334 §2.3): it resolves to the phase in force, GA when no `name` is given and the launch phase named when one is. A create of a covered, listed label with no notice is refused, whatever extension it carries.

   **Each phase shows its coverage, and stores none.** An operator reads a launch phase by phase, so `TLD.ClaimsCoverageOf(phase)` answers for any phase of the TLD: covered throughout, covered partly (from an instant, until an instant, or both), or not covered. It is computed from the claims window and the phase's own window every time it is asked, and the API and the UI show it on the phase. A sunrise phase answers "not applicable". Nothing about claims is written on a phase, so two phases in force at the same instant can never disagree, and moving a phase boundary for a reason of price never changes what is covered.

2. **A TLD has a launch plan.** `entities.LaunchPlan` is one value per TLD, stored in typed columns (ADR 0018):

   | Field | Values | Meaning |
   |---|---|---|
   | `Basis` | `standard`, `exempt-brand`, `exempt-code-of-conduct`, `not-applicable` | Why the TLD owes rights protection, or does not. Exempt and not-applicable TLDs may still run sunrise and claims; `Check` then says what electing them triggers. |
   | `Ruleset` | `2012`, `2026` | Which round's requirements apply (decision 8). |
   | `SunriseType` | `start-date`, `end-date` | The filed sunrise type; governs every sunrise-mode phase of the TLD. |
   | `Claims` | a `[starts, ends)` window, or none | The claims window of decision 1. |

   General Registration is **derived, never stored**: the start of the TLD's first GA phase. A TLD with no plan owes nothing and behaves as it does today.

   **Phases need not touch.** A stretch with no phase in force is a quiet period: creates are refused as they are today (`ErrNoActivePhase`) and the plan has nothing to say about it. A quiet period between Sunrise and General Registration is allowed, and so is one between an LRP and General Registration. The plan never requires a phase to exist; it only checks the ones that do.

3. **The plan checks itself and cites its source.** `LaunchPlan.Check(tld, now)` returns findings, each naming the section it comes from. Two severities:

   - **Refusals**, which a write that would cause them is refused with: a sunrise shorter than its type's minimum; a claims window that ends less than 90 days after General Registration begins, or begins after it; a sunrise that runs past the start of General Registration; a Limited Registration Period (the time a non-sunrise launch phase spends between the start of the TLD's first sunrise and General Registration, whenever the phase opened) with any part outside the claims window; a started sunrise or claims window made shorter; an End-Date sunrise whose model is not `application`.
   - **Warnings**, shown and never enforced: the notice periods (30 days before a Start-Date sunrise, 10 days for a rescheduled one, 4 days for a claims or LRP change or an extension). ICANN may consent to less, and the registry cannot see what was filed.

   Each refusal is a MUST in the source and nothing else is refused. It is the time that counts, not the opening instant: a phase that opens before the sunrise and is still open once it starts is an LRP from then on, and owes claims from then. A launch phase that ends before the sunrise starts, or starts after General Registration has begun, is not an LRP and is not checked as one. The claims window may begin before General Registration, to cover an LRP, and may then overlap the sunrise; what may not overlap the sunrise is General Registration itself.

   The same findings are what the API and the UI will show, so the plan documents itself.

4. **Sunrise settles first.** While a sunrise of the TLD has started and has not closed, or has an application that is not final, no registration and no allocation is made in any phase of the TLD that is not a sunrise (`ErrSunriseUnsettled`). Sunrise phases do not gate each other: two that overlap each register and allocate under their own rules. The gate holds for both sunrise types: a first-come Start-Date sunrise has no applications to wait for, and a Sunrise Registration can still arrive until it closes. Intake is not gated: another phase may collect applications while the sunrise runs (TMCH §3.2.4). An End-Date sunrise allocates nothing before it closes (`ErrSunriseStillOpen`). The operator's own registrars (9998 and 9999) are exempt, as TMCH §2.2.4 exempts them. Launch Programs will be exempt when they exist.

5. **A started sunrise is fixed.** Its end may move later and never earlier. Its mark settings and its phase policy (who may register what) no longer change, amending ADR 0024 §1, which allowed both to change until the phase ended; its mode and registration model were already fixed at the start. The plan's `SunriseType` is fixed from the moment the TLD's first sunrise starts, so an End-Date sunrise cannot become a Start-Date one and lose its gate on allocation. A claims window that has started keeps its start, ends no earlier, and is not removed.

6. **Every rights-protected registration leaves a trademark record.** `entities.TrademarkRecord`, one per domain or application, holds the kind (`sunrise`, `claims`), the evidence (the SMD's ID and validity, or the notice's ID, expiry and acceptance time), when it was verified, and its reporting state toward the TMDB. It is the audit trail, the queue the LORDN upload reads, and the source for the UI and the metrics. The signed mark itself is kept only where the phase's `RetainMarks` says so.

7. **Verification is domain logic with named refusals.** `entities.SignedMark` runs the eight checks of RFC 9361 §5.2.2 in order and `entities.ClaimsNotice` the checks of §5.3.2, including the 24-hour grace for a label new to the DNL list. Each step that can fail has its own sentinel error in `pkg/domain/entities` (INV-09), so EPP, the UI and the documentation name the same reason. The `LaunchVerifier` port of ADR 0024 §4.2 shrinks to supplying the stored TMCH data (the trust anchors, the two revocation lists, the DNL entry for a label); it decides nothing.

8. **What differs by round lives in one type.** `entities.RPMRuleset` carries the acceptance window (48 hours for `2012`, 12 months for `2026`) and the claims notice version. No other code names those figures.

9. **Three smaller additions.** The TMV certificate revocation list becomes the fourth TMCH set, stored and refreshed as the others are. `Registrar` gains `TMCHTestedAt`. A released blocked name leaves a `NameClaimsCoverage` row (label, TLD, released at, covered until) when it is released inside or after the claims window.

### Alternative rejected

Keep `claims` as a phase mode and add a flag to each phase. It still cannot cover a single released name, it makes the 90 days a property of several phases that must agree, and it forces a GA phase roll on day 90 for no reason of price or policy.

## Consequences

- **A pre-v1 break.** A phase can no longer be stored as `claims`. No such phase holds a registration or an application today (they answer 2306), so nothing refers to one, and the migration deletes each with its prices and fees and logs its name and window. It does this itself because the API cannot: a phase that has started is never deleted there. It does not convert the phase into a claims window, since a window needs a plan, and the plan's basis is the operator's to state.
- The guide's own example becomes one sunrise phase, one launch phase for the LRP, GA phases for early access and standard pricing, and a single claims window. No phase exists only to carry claims.
- `RegistrationContext.Claims` changes from a phase to an answer about coverage. Nothing reads it today.
- The model lands before any behaviour: sunrise phases keep answering 2306 until the EPP phase below.
- A TLD with no plan is unchanged, so ccTLDs and second-level registries are untouched.
- Invariants: every refusal is declared in the domain (INV-09); entities import nothing inward (INV-14); no new workflow is introduced by the model (INV-06 untouched).

## Roadmap

The model is phase 1. The phases after it are named here and designed when they start; each is tracked as a row in [`docs/epp/ARCHITECTURE.md`](../epp/ARCHITECTURE.md).

| Phase | What it delivers |
|---|---|
| 1. The model | Decisions 1 to 9 in the domain layer and the database; no change in behaviour |
| 2. Sunrise over EPP | Signed-mark verification on create and on applications; sunrise phases stop answering 2306 |
| 3. Claims over EPP | The claims check form, notice verification, coverage enforced on every create |
| 4. LORDN reporting | Upload to the TMDB within 26 hours, its log, result codes onto the trademark record |
| 5. Launch plan API and admin UI | The plan, its findings, a timeline, the startup-information export |
| 6. Observability | Refusals by reason, reporting lag, list and CRL freshness; alerts and runbook |
| 7. Self-documentation for registrars | A launch page per TLD, an SMD inspector showing each check, policy-reference rows for every refusal |
| 8. Reserved-name release | The release action that starts a name's 90-day clock |
| 9. Trademark disputes | `serverHold` on a TMCH invalidity notice, then restore or delete (TMCH §2.3.7) |
| 10. Launch Programs and the operator allowance | The Qualified Launch Program with the Sunrise List, Approved Launch Programs, the 500-name count (RA Specification 5 §3.2) |
| 11. Variant sets under claims | Every label of a variant set checked against the DNL list (TMCH §4.1.3) |
| 12. TMDB integration testing and RST | The pilot-environment run and the conformance suite (ADR 0015) |
