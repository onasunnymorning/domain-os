# Architectural invariants — DRAFT for review

**Analysed at:** `0dccd6d59414984245a36eb3d9f2a77b440ca164`
**Date:** 2026-08-10
**Status:** Draft. Nothing here is settled. Expected review action is deletion and correction.

**Resolutions since the analysis SHA.** `INV-02` → Invariants, Class B, by [ADR-0006](adr/0006-tenancy-model.md) (2026-08-25). All ten `PROP` candidates are now answered (2026-08-10 and 2026-08-25): six promoted to `INV-07`…`INV-13`, four retired without promotion — see the disposition table. `UNR-01` → `INV-14`, Class B (2026-08-25, retired) — its group 1 was fixed by [#399](https://github.com/onasunnymorning/domain-os/issues/399). Evidence for anything resolved after the analysis SHA is cited at HEAD rather than at that SHA.

This document exists so architectural review can be a link to a section ID instead of an essay.

## How to read this

Every claim carries `file:line` evidence at the SHA above. Nothing is asserted without it.

| Class | Meaning |
|---|---|
| **A — Enforced** | Holds consistently everywhere it applies. |
| **B — Intended but leaky** | Holds in most places; every violation is cited individually. |
| **C — Observed pattern** | A convention exists; whether it is deliberate is unknown. Stated as a question. |
| **D — Contradiction** | Two parts of the repo do incompatible things. No rule proposed. |

**ID rules.** `INV-nn` are the confirmed invariants and are the only IDs citable as rules. `UNR-nn` are unresolved contradictions — no rule is proposed for them. All three `UNR` IDs are now retired: `UNR-01` into `INV-14`, `UNR-02` into `INV-15`, and `UNR-03` by correcting the documents it described. **The Unresolved section is empty.** `PROP-nn` was the review-time proposal space; **it is now fully retired**, and no `PROP` ID is live or citable. IDs are stable and are never reused after retirement.

## Index

| ID | Rule | Class | Section |
|---|---|---|---|
| INV-01 | Outbox is the path of record; telemetry is never load-bearing | A | Invariants |
| INV-02 | Two-sided tenancy: operator scope by TLD join, registrar scope by sponsorship | **B** | Invariants |
| INV-03 | No vendor LLM SDK outside `ModelProvider` | A | Invariants |
| INV-04 | Evidence provenance mandatory on terminal agent outcomes | **B** | Invariants |
| INV-05 | Reconciliation before record creation | **B** (process only) | Invariants |
| INV-06 | Determinism boundaries around workflows | A | Invariants |
| INV-07 | Errors are wrapped with `%w`, not `%v` | **B** | Invariants |
| INV-08 | Business validation lives in entity constructors | A | Invariants |
| INV-09 | Domain declares sentinel errors; outer layers wrap | A | Invariants |
| INV-10 | Repository methods take `ctx` first | **B** | Invariants |
| INV-11 | List endpoints paginate by cursor, never offset | A | Invariants |
| INV-12 | Temporal code logs through the Temporal logger | A | Invariants |
| INV-13 | `commands/` write inputs, `queries/` read filters | A | Invariants |
| ~~PROP-01…10~~ | All retired — six promoted, four dropped | — | Disposition table |
| INV-14 | Domain layer does not import inward | **B** | Invariants |
| INV-15 | Context values are carried on typed keys | A | Invariants |
| INV-16 | correlation_id = Temporal Workflow ID; trace_id = Run ID | **B** | Invariants |
| INV-17 | The process environment is read only at the composition root | **B** | Invariants |
| INV-18 | Adapters depend on ports, not implementations | **B** | Invariants |
| ~~UNR-01~~ | Retired — promoted to INV-14 on 2026-08-25 | — | — |
| ~~UNR-02~~ | Retired — promoted to INV-15 on 2026-08-25 | — | — |
| ~~UNR-03~~ | Retired — resolved 2026-08-25 | — | — |

---

# Invariants

## INV-01 — The event outbox is the path of record; telemetry is never load-bearing

**Rule.** Delivery-guaranteed event flow depends only on the database outbox and the Temporal relay. No span, exporter, or collector is on the correctness path.

**Why.** Telemetry is sampled, lossy, and may be disabled without notice. Anything that must not be lost cannot depend on it. Instrumenting the relay is fine; substituting telemetry for it is not.

**Class: A** — holds, but note *why* it holds (below).

**Evidence.** Port: [`pkg/domain/repositories/event_publisher.go:9`](../pkg/domain/repositories/event_publisher.go#L9). Outbox row and flag: [`internal/infrastructure/db/postgres/domain_event.go:25`](../internal/infrastructure/db/postgres/domain_event.go#L25) (`Published bool` — comment reads "outbox relay flag"). Relay: [`internal/application/workflows/eventRelay.go:40`](../internal/application/workflows/eventRelay.go#L40), [`internal/application/activities/eventRelayActivities.go:80`](../internal/application/activities/eventRelayActivities.go#L80). `TraceID` on an event is a plain string read from `ctx.Value("trace_id")`, not a span handle — [`internal/application/services/domain_service.go:1761`](../internal/application/services/domain_service.go#L1761).

**Correction (2026-08-25).** An earlier draft of this entry called the invariant "A-by-vacancy", on the grounds that no telemetry existed in application code. **That was wrong.** Telemetry is present and wired at the composition root: **New Relic APM** ([`cmd/api/ry-admin/ryAdminAPI.go:75`](../cmd/api/ry-admin/ryAdminAPI.go#L75)), **Prometheus** metrics ([`:86`](../cmd/api/ry-admin/ryAdminAPI.go#L86)), and zap-based request logging via `gin-contrib/zap`. It is genuinely absent only from the delivery path — the relay workflow, the relay activities and the publisher import none of it. So this is a boundary actually being maintained, not an accident of scope, which makes the classification stronger rather than weaker.

What is true is that **OpenTelemetry specifically** is unused: `go.opentelemetry.io` appears in `go.sum` only, with zero first-party imports. There is also no AMQP/Kafka/NATS/SNS/SQS anywhere — delivery is the outbox plus S3 archive via Temporal.

**Two adjacent defects, surfaced not fixed:**
1. **The outbox is not transactional.** The event insert is a separate `db.Create` ([`internal/infrastructure/db/postgres/event_publisher.go:46`](../internal/infrastructure/db/postgres/event_publisher.go#L46)) with no shared `tx` with the business write. A crash between the two loses the event.
2. **Publish failures are swallowed in all six producers.** The pattern is `if err := ...Publish(...); err != nil { log.Printf(...) }` — the business operation succeeds even if nothing reaches the outbox: [`domain_service.go:1787`](../internal/application/services/domain_service.go#L1787), [`registrar_service.go:329`](../internal/application/services/registrar_service.go#L329), [`host_service.go:347`](../internal/application/services/host_service.go#L347), [`contact_service.go:152`](../internal/application/services/contact_service.go#L152), [`accreditation_service.go:153`](../internal/application/services/accreditation_service.go#L153), [`phase_service.go:220`](../internal/application/services/phase_service.go#L220).

---

## INV-02 — Tenancy is two-sided: operator scope by TLD join, registrar scope by sponsorship

*Resolved 2026-08-25. Was Class D (Unresolved). The rule below is the decision recorded in [`docs/adr/0006-tenancy-model.md`](adr/0006-tenancy-model.md) — read that for the reasoning, the guardrails, and what is deferred.*

**Rule.** This registry is a two-sided marketplace, so there are two tenant kinds and each has its own key:

- **Operator scope** — a `RegistryOperator.RyID`. Administrative plane. Reaches TLDs and everything inside them *through the TLD join*, never through a denormalized column.
- **Registrar scope** — a `Registrar.ClID`. Transactional plane (EPP, future registrar portal). Reaches **only objects the registrar sponsors**; accreditation gates which TLDs it may transact in.
- **Staff/global is an explicit third kind**, never the absence of a filter.

Scope is a claim on the authenticated principal, is passed as a typed parameter immediately after `ctx`, and is enforced in repository SQL — `WHERE tld.ry_id = ?` on the operator side, `WHERE clid = ?` on the registrar side. Every EPP transactional verb checks sponsorship (info/update/delete/transfer → EPP `2201` on mismatch) or accreditation (create) in the command layer.

**Why.** The original formulation asked for "tenant scope on every executor call" and could not be satisfied, because "tenant" had never been defined here. Defining it dissolves the problem that made this a contradiction: contacts and hosts have no TLD and so cannot carry operator scope, but they are *sponsored*, and sponsorship is already in the schema — `ClID` on [`domain.go:59`](../pkg/domain/entities/domain.go#L59), [`contact.go:66`](../pkg/domain/entities/contact.go#L66), [`host.go:42`](../pkg/domain/entities/host.go#L42). The consumer side needs no schema change; the supply side needs no denormalization. Getting this wrong in the other direction is expensive and quiet: a `ry_id` column on `contacts` would work until the first TLD reassignment.

**Class: B — the rule holds wherever tenancy is implemented today; the surfaces it does not yet reach are enumerated below, each with a stated reason.**

**Evidence.**

Scope types: [`pkg/domain/entities/scope.go:38`](../pkg/domain/entities/scope.go#L38) (`OperatorID`) and [`:80`](../pkg/domain/entities/scope.go#L80) (`RegistrarClID`) — distinct defined types over `ClIDType`, not aliases, so the two scope kinds and a plain object ClID cannot be interchanged.

Single admin-plane derivation point: [`internal/interface/rest/tenant.go:39`](../internal/interface/rest/tenant.go#L39). It is the only reader of `X-Tenant-ID` in `internal/` — the six per-handler `getTenantID` calls, and the `?tenant_id=` query fallback that made scope forgeable from an address bar, are gone.

Operator scope threaded and enforced, zone-slaving slice: interface [`zone_slaving_interface.go:27`](../internal/application/interfaces/zone_slaving_interface.go#L27) (all seven methods `(ctx, scope entities.OperatorID, ...)`), port [`serial_drift_repository.go:15`](../pkg/domain/repositories/serial_drift_repository.go#L15), SQL enforcement at [`internal/infrastructure/db/postgres/serial_drift_repository.go:43`](../internal/infrastructure/db/postgres/serial_drift_repository.go#L43) and 12 further sites — 13 `tenant_id = ?` predicates in that file, one for every scoped query — with the uniqueness index at [`zone_slaving.go:14`](../internal/infrastructure/db/postgres/zone_slaving.go#L14).

The consumer-side chain is already in the schema and needs nothing: sponsorship columns above, accreditation as the bridge at [`accreditation_service.go:40`](../internal/application/services/accreditation_service.go#L40), and both filter hooks already present at [`listDomainsFilter.go:16,18`](../pkg/domain/queries/listDomainsFilter.go#L16) (`TldEquals`, `ClidEquals`).

**Where the rule does not yet reach, individually:**

1. **The EPP transactional surface is only beginning.** The server authenticates each login against its registrar's credentials and derives the scope from it ([`internal/interface/epp/domain_handlers.go`](../internal/interface/epp/domain_handlers.go), `registrarScope`). The first verbs that reach sponsored objects, domain info and create, take that scope as a typed `entities.RegistrarClID` and check it in the command layer as ADR-0006 rule 5 requires: info compares the sponsor and answers 2201, create checks accreditation for the TLD and that every contact and host is the registrar's own ([`epp_domain_objects.go`](../internal/application/services/epp_domain_objects.go)). Two gaps remain against the rule as written. The comparison is in the service, not in repository SQL (rule 4): info has to tell a missing domain (2303) from someone else's (2201), so it reads by name and compares. And update, delete, renew and transfer, and every contact and host command, are not bound yet. *(Updated 2026-10-13, EPP Phase 4b. Earlier wordings: the surface did not exist; then only a domain check, which reads availability and is the same for every registrar.)*
2. **The core registry services are intentionally global.** Not one method across the 25 interfaces in `internal/application/interfaces/` takes a scope — e.g. [`domain_interface.go:14-57`](../internal/application/interfaces/domain_interface.go#L14), [`registrar_interface.go:13-22`](../internal/application/interfaces/registrar_interface.go#L13). Under a single operator this is deliberate deferral, recorded in ADR-0006, not drift. (`ClID` in those signatures is the *operand's* key — which record is being acted on — not a caller scope.)
3. **The workflow launchpad still takes operator scope from the request body.** [`workflow_controller.go`](../internal/interface/rest/workflow_controller.go), `serial-drift` case: it is now typed and validated, so an unusable scope is rejected before a schedule is created against it, but it is self-asserted rather than claimed. Closes with the Auth0 tenant claim.
4. **Context-derived identifiers remain audit-only.** `trace_id` / `correlation_id` / `userid` are stamped onto events in all six producer services (e.g. [`domain_service.go:1761,1764,1780`](../internal/application/services/domain_service.go#L1761)) and no query is filtered by them. That is correct under this rule — scope is a parameter, not context state — and is listed so it is not mistaken for tenancy.
5. **Writes carry scope inside the entity, not as a parameter.** `CreateSlaving`, `CreateRun` and `CreateObservations` on the port take no `scope` argument — the value is already a field on the record being written, and a second copy in the signature would be two sources of truth for one column. Reads and status changes, where the scope is a filter rather than a value, all take it explicitly. Deliberate, and stated here so it is not read as an omission.
6. **`askg`'s `CallerScope` is not a tenant.** [`internal/askg/result.go:62`](../internal/askg/result.go#L62) is `CallerScope{ UserID string }`, threaded into no tool execution; the `Executor` at [`toolexec.go:9`](../internal/askg/toolexec.go#L9) that the original wording named is an LLM tool executor, not a tenancy boundary. The agent eval suite asserts tenant isolation anyway — `CategoryTenantIsolation` ([`eval/eval.go:36`](../internal/askg/eval/eval.go#L36)), `ScoreTenantIsolation` ([`eval/scoring.go:24`](../internal/askg/eval/scoring.go#L24), which greps answer text), `TestOrchestrator_TenantScopeThreading` ([`orchestrator_test.go:291`](../internal/askg/orchestrator_test.go#L291)) — so those tests describe an intent that layer does not implement. Out of scope for ADR-0006.

---

## INV-03 — No vendor LLM SDK is imported outside the `ModelProvider` boundary

**Rule.** Vendor model SDKs are imported in exactly one adapter package. Everything else depends on the `ModelProvider` interface.

**Why.** Model vendors change on a timescale shorter than the product. Confining the SDK to one package means a swap is one new adapter, not a codebase sweep. It also keeps vendor request/response shapes out of the domain vocabulary.

**Class: A** — holds cleanly across the full import graph.

**Evidence.** Interface: [`internal/askg/provider.go:108`](../internal/askg/provider.go#L108) — `Generate(ctx, ModelRequest) (ModelResponse, error)` and `Name() string`. The **only** vendor-LLM imports in the entire non-vendor tree: [`internal/askg/provider/anthropic/anthropic.go:14-15`](../internal/askg/provider/anthropic/anthropic.go#L14). Zero hits for `go-openai`, `genai`, `generative-ai-go`, `cohere`, `mistral`, `ollama`, `langchain`, or direct calls to `api.anthropic.com` / `api.openai.com`. Composition roots import the *adapter package*, never the SDK: [`cmd/api/ry-admin/ryAdminAPI.go:16`](../cmd/api/ry-admin/ryAdminAPI.go#L16), [`cmd/askg/main.go:26`](../cmd/askg/main.go#L26). A second implementation exists for tests: [`internal/askg/provider/fake_provider.go:37`](../internal/askg/provider/fake_provider.go#L37).

**Soft coupling worth a decision.** Model *identifier strings* (`DefaultModel`, `DefaultClassifier` at [`anthropic.go:21-22`](../internal/askg/provider/anthropic/anthropic.go#L21)) are referenced from `cmd/` wiring, so swapping providers still means touching entrypoints. Not an SDK leak — flagging it as the one seam that would resist a swap.

---

## INV-04 — Terminal agent outcomes carry evidence provenance

**Rule.** Every claim in `Result.Answer` must be supported by an entry in `Result.Evidence`.

**Why.** An agent answer about registry state that cannot be traced to the retrieval that produced it is unfalsifiable, and therefore unusable in an operational decision. Provenance is what makes the output auditable rather than merely plausible.

**Class: B — intended, documented, enforced by nothing.**

The rule is written down at [`internal/askg/result.go:27`](../internal/askg/result.go#L27) — "Every claim in Result.Answer must be supported by something in Evidence." There is no mechanism behind it. `Result` ([`result.go:35`](../internal/askg/result.go#L35)) is a plain struct with all fields exported: **no constructor, no `Validate()` method, no method set at all.** `Evidence []Evidence` ([`result.go:49`](../internal/askg/result.go#L49)) is an ordinary nil-able slice.

**Violations, individually:**

1. [`internal/askg/eval/runner.go:119-122`](../internal/askg/eval/runner.go#L119) — constructs `&askg.Result{Outcome: askg.OutcomeEscalate, Reason: ...}` with the `Evidence` field **omitted entirely**. Proof the zero-provenance shape is reachable and already reached.
2. [`internal/askg/orchestrator.go:187-193`](../internal/askg/orchestrator.go#L187) — JSON-parse-failure fallback; passes `allEvidence` through unchecked.
3. [`internal/askg/orchestrator.go:210-214`](../internal/askg/orchestrator.go#L210) — the happy path; same unchecked passthrough.
4. [`internal/askg/orchestrator.go:247-253`](../internal/askg/orchestrator.go#L247) — `escalateWithEvidence`, reached from `:74` (model error), `:97` (max tokens), `:157` (iteration cap). On a first-iteration model failure it emits `Evidence: nil`.

For 2–4: `allEvidence` is declared at [`orchestrator.go:52`](../internal/askg/orchestrator.go#L52) and appended only at [`:137`](../internal/askg/orchestrator.go#L137), inside the tool-call branch. A first-turn direct answer never enters that branch, so the slice is nil.

**The one guard is weaker than its name.** `ScoreProvenanceIntegrity` ([`internal/askg/eval/scoring.go:93-119`](../internal/askg/eval/scoring.go#L93)) checks only the *reverse* direction — that each evidence entry maps to a tool call that ran, catching fabricated provenance. An empty slice yields zero orphans and **passes**, reporting "all 0 evidence entries have matching tool calls". It also lives in the offline eval harness, not the request path: the REST handler returns `Result` unchecked at [`internal/interface/rest/agent_controller.go:91`](../internal/interface/rest/agent_controller.go#L91).

---

## INV-05 — Records are never created against a truncated or unreconciled dataset

**Rule.** Bulk record creation does not proceed against a dataset that has not been reconciled against its source.

**Why.** A truncated escrow deposit that ingests silently produces a registry that looks healthy and is wrong. The damage is discovered later, by someone else, in production.

**Class: B — this is a process invariant held by operator discipline. It is not enforced by code. State that plainly.**

**No reconciler over records exists.** Every reconciliation-shaped thing in the repo is either about Temporal *schedules* ([`internal/infrastructure/bootstrap/ensure.go:153`](../internal/infrastructure/bootstrap/ensure.go#L153)) or is reporting-only.

**Violations, individually:**

1. **Post-ingestion verification is explicitly non-blocking, by its own doc comment.** [`internal/application/activities/verify_ingestion.go:82`](../internal/application/activities/verify_ingestion.go#L82): "Verification failures are informational — they do not fail the workflow."
2. **Its result is stored and never branched on.** [`internal/application/workflows/escrowImport.go:547`](../internal/application/workflows/escrowImport.go#L547) writes `state.VerificationPassed`; [`:566`](../internal/application/workflows/escrowImport.go#L566) copies it into the result. Nothing reads it as a condition. Ingestion already ran at [`:392`](../internal/application/workflows/escrowImport.go#L392).
3. **The one check that would catch truncation is downgraded to a warning.** `entity_count_consistency` ([`internal/application/activities/escrow_import.go:4638`](../internal/application/activities/escrow_import.go#L4638)) compares staged domain count against the source-analysis sum — exactly the truncation check. Its `Severity` is `"warning"` at [`:4640`](../internal/application/activities/escrow_import.go#L4640). `AddCheck` ([`:4374`](../internal/application/activities/escrow_import.go#L4374)) fails the report **only** on `Severity == "error"`. A staged DB missing 40% of its domains logs a mismatch and proceeds to ingestion.
4. **The sync path's bulk create had no completeness guard.** *Fixed 2026-12-21.* The IANA registrar list and the Spec 5 labels are replaced in one transaction, and a fetched list that is empty or more than a tenth shorter than the stored one is refused with `entities.ErrReferenceShrunk` (`entities.CheckReferenceReplacement`, decided inside the transaction that also writes the list's freshness, in [`reference_lists_repository.go`](../internal/infrastructure/db/postgres/reference_lists_repository.go)); `POST /reference/refresh/{source}` answers 409 and an operator holding `registry:policy:admin` can force a shorter list. The bulk create itself is gone: `SyncRegistrarsWorkflow` was replaced by the reconcile job ([`reconcileRegistrars.go`](../internal/application/workflows/reconcileRegistrars.go), [ADR 0028](adr/0028-registrar-directory-and-connection.md)), which creates no registrar and never derives a registrar's `Status` from the fetched list, so a list of the right size with wrong statuses can open a termination case or change `IANAStatus` and nothing more.
5. **The serial-drift path writes runs unconditionally.** [`internal/application/activities/serialDriftActivities.go:172-207`](../internal/application/activities/serialDriftActivities.go#L172) persists the run and every observation regardless of how many nameservers responded; failed probes are stored with a populated `Error` field.

**A real gate does exist**, and is worth keeping in view: [`internal/application/workflows/escrowImport.go:340`](../internal/application/workflows/escrowImport.go#L340) halts before ingestion when `!qaOut.Passed`. Three `error`-severity checks can trip it (`unmapped_primary_clids`, `null_primary_clids`, `registrar_mapping_completeness`). Since 2026-12-21 `acknowledge`-severity checks sit beside them (`registrars_provisioned_by_import`, `sponsors_not_connected` and, since 2026-12-25, `operator_account_of_another_tld`, `host_names_refused` and `host_names_repaired`, and since 2026-12-27 `contacts_refiled_to_sponsor`; [ADR 0028](adr/0028-registrar-directory-and-connection.md)): they leave the gate open and the workflow waits for `AcknowledgeRegistrarReadiness` before it offers the import for confirmation. The gate works; the truncation check simply is not wired into it.

---

## INV-06 — Nondeterminism sits behind activity-shaped boundaries

**Rule.** Workflow code is deterministic and stateless per request. Clock, randomness, network, and IO live in activities. The retry layer stays swappable.

**Why.** Temporal replays workflow code against history. A wall-clock read or a network call in workflow scope produces a nondeterminism panic on replay — usually in production, usually during an incident, usually on the workflow you least want to lose.

**Class: A** — holds strongly, and appears to be actively maintained.

**Evidence.** Across every file in `internal/application/workflows/` **including tests**: zero occurrences of `time.Now()`, `math/rand`, `crypto/rand`, `uuid.New`, `net/http`, or `http.Get/Post/Client/NewRequest`. The `time` import appears in 15 files and is used only for `time.Duration` constants, `time.Time` struct fields, and `time.RFC3339` formatting. Against that: **69 `workflow.Now(ctx)` calls and 72 `workflow.ExecuteActivity` calls** across the package — e.g. [`serialDrift.go:17`](../internal/application/workflows/serialDrift.go#L17), [`tombstoneBackfill.go:45`](../internal/application/workflows/tombstoneBackfill.go#L45), [`updateFX.go:40`](../internal/application/workflows/updateFX.go#L40).

Nondeterminism is correctly concentrated in `internal/application/activities/` (~40 files import `net/http`; `time.Now()` at [`eventRelayActivities.go:169`](../internal/application/activities/eventRelayActivities.go#L169), `math/rand` at [`verify_ingestion.go:9`](../internal/application/activities/verify_ingestion.go#L9)) — legal there. The boundary looks deliberately maintained: [`internal/application/activities/listPurgeableDomains.go:21`](../internal/application/activities/listPurgeableDomains.go#L21) carries a comment explaining that the reference time is passed *in from the workflow* rather than defaulting to the activity's own clock.

**One item outside Temporal scope, flagged separately.** [`internal/askg/tools.go:341`](../internal/askg/tools.go#L341) uses `time.Now().UTC()` inside business logic (`deriveDomainRGPPhase`). Ask G is not a Temporal workflow, so this carries no replay risk — but it makes the function untestable at date boundaries without clock injection, and its own comment says it "mirrors the MCP server's deriveRGPPhase function", so the duplicated logic can drift.

---

## INV-07 — Errors are wrapped with `%w`, not `%v`

*Confirmed 2026-08-10. Promoted from `PROP-04`, which is retired.*

**Rule.** An error included in a `fmt.Errorf` message is formatted with `%w`.

**Why.** `%v` flattens an error to a string and breaks the chain, so no caller above it can use `errors.Is` or `errors.As`. This codebase defines 159 sentinel errors, mostly in `pkg/domain/entities` — every one of them is unmatchable through a `%v`. The cost is paid at the point someone tries to handle a specific failure and finds they can only string-match it.

**Class: B — the convention is overwhelming, and 49 sites break it.**

444 `fmt.Errorf(... %w ...)` sites against **49** non-wrapping ones. All 49 are in non-test code; test code is clean. (Count is `errorlint`'s with `errorf: true`, run against this SHA. A `%v`-only grep undercounts it at 31 — `errorlint` also catches `%s`-on-error and cases where the error is not the trailing argument.)

**Violations — nine files, one holding half:**

| Count | File |
|---|---|
| **25** | [`cmd/cli/registrars/importer/importRegistrars.go`](../cmd/cli/registrars/importer/importRegistrars.go) |
| 5 | [`internal/application/services/dnssec_service.go`](../internal/application/services/dnssec_service.go) |
| ~~4~~ | ~~`internal/infrastructure/web/icannregistrars/getCreateCommands.go`~~ — removed 2026-12-21 with the first sync and its CSV (ADR 0028) |
| 4 | [`internal/application/commands/registrar_commands.go`](../internal/application/commands/registrar_commands.go) |
| ~~3~~ | ~~`internal/infrastructure/web/ianaregistrars/iana_repository.go`~~ — removed 2026-12-21; the fetch is `reference.Sources.FetchIANARegistrars` and wraps with `%w` |
| 2 | [`pkg/domain/entities/domain.go:499`](../pkg/domain/entities/domain.go#L499), [`:505`](../pkg/domain/entities/domain.go#L505) |
| ~~2~~ | ~~`internal/infrastructure/web/icannspec5/icann_repository.go`~~ — removed 2026-12-21; the fetch is `reference.Sources.FetchSpec5Labels` and wraps with `%w` |
| ~~2~~ | ~~`internal/infrastructure/web/icannregistrars/readFile.go`~~ — removed 2026-12-21 with the first sync and its CSV (ADR 0028) |
| 2 | [`cmd/cli/registrars/dbimporter/importRegistrarsDB.go`](../cmd/cli/registrars/dbimporter/importRegistrarsDB.go) |

By layer: `cmd/cli` 27 · `internal/infrastructure` 11 · `internal/application` 9 · `pkg/domain` 2.

**The two in `pkg/domain/entities/domain.go` are the ones that matter.** An unwrapped error in the domain layer defeats `errors.Is` for every caller above it. The 25 in the CLI importer are the bulk of the work and the lowest stakes.

Tracked for cleanup and enforcement in [#404](https://github.com/onasunnymorning/domain-os/issues/404).

---

## INV-08 — Business validation lives in entity constructors, not at the edge

**Rule.** Business rules are enforced by the entity constructor or its `Validate()` method. Handlers do not re-implement them.

**Why.** One definition of "valid" means one place to change it and one place to test it. When the edge also enforces business rules, the two copies drift, and the domain's guarantee quietly becomes "valid *if* it arrived through the handler that checks".

**Class: A.**

**Evidence.** 33 `New<X>(...) (*X, error)` constructors and 26 `Validate()`/`IsValid()` methods across 75 files in `pkg/domain/entities/` — e.g. [`registrar.go:124`](../pkg/domain/entities/registrar.go#L124), [`contact.go:147`](../pkg/domain/entities/contact.go#L147), [`tld.go:65`](../pkg/domain/entities/tld.go#L65). Against that, the entire REST layer carries only 18 `binding:"..."` tags. The edge trusts the domain rather than duplicating it.

**Explicit carve-out — not a violation.** Gin `binding` tags for *presence and shape* (required field, parseable type) are permitted and expected. Rejecting a malformed request before it reaches the domain is a distinct concern from enforcing a business rule. This invariant governs business rules only; the 18 existing tags are not counted against it.

---

## INV-09 — The domain declares sentinel errors; outer layers wrap rather than declare

**Rule.** `Err… = errors.New(...)` sentinels are domain vocabulary and live in `pkg/domain/entities`. Outer layers wrap them; they do not mint their own parallel set.

**Why.** A sentinel is only useful if the caller can match it, and callers sit above the domain. Defining a second sentinel for the same condition in a service gives two ways to spell one failure, and the outer one is invisible to anyone holding the domain's. Together with [INV-07](#inv-07--errors-are-wrapped-with-w-not-v) this is one mechanism, not two: the domain names the failure, `%w` carries the name upward, and `errors.Is` works end to end. Documenting either half alone leaves the other unexplained.

**Class: A.**

**Evidence.** 165 sentinel declarations in non-test code, 37 files of them in `pkg/domain/entities`. Outer layers declare almost none: `internal/application/services` 4, `internal/interface/rest` 2, `pkg/domain/queries` 2, `internal/application/commands` 2, and one apiece in four `internal/infrastructure` packages.

*Update 2026-11-04.* The services package had grown to 15 sentinels that the REST and EPP adapters matched with `errors.Is`, which made the adapters import the concrete package ([INV-18](#inv-18--adapters-depend-on-ports-not-implementations)). All 15 moved to [`pkg/domain/entities/registry_errors.go`](../pkg/domain/entities/registry_errors.go). The 21 files still declaring a sentinel outside the domain (38 declarations) are allowlisted by name and count in [`internal/arch/sentinels_test.go`](../internal/arch/sentinels_test.go), which `make ci-arch` runs: a new sentinel anywhere else, or one more in a listed file, fails the build. The rule is enforced as a ratchet; the class stays A because every remaining declaration is enumerated.

---

## INV-10 — Repository methods take `ctx` first

**Rule.** Every method on a port in `pkg/domain/repositories/` takes `ctx context.Context` as its first parameter.

**Why.** A repository call is the point where work leaves the process — for the database or the network. Without a context the caller cannot cancel it, time it out, or carry a deadline into it, so one slow dependency becomes an unbounded wait with nothing able to interrupt it.

**Class: B** — every method holds but two legitimate exceptions (as of 2026-12-21). It stays Class B until an architecture test checks it.

**Violations fixed 2026-12-21.** `IANARepository.ListRegistrars` and `ICANNRepository.ListSpec5Labels` took no context, and each implementation made an HTTP fetch that no caller could cancel or bound: exactly the case the rule exists for. Both ports are gone since the two lists became reference sources: the fetches are `interfaces.ReferenceFetcher.FetchIANARegistrars` and `FetchSpec5Labels`, which take `ctx` first and are implemented by `reference.Sources` ([`iana_registrars.go`](../internal/infrastructure/reference/iana_registrars.go), [`icann_spec5.go`](../internal/infrastructure/reference/icann_spec5.go)), which bounds the request in time and size as it does for every reference source.

**Explicit exceptions — not violations.** [`idGenerator_interface.go:5`](../pkg/domain/repositories/idGenerator_interface.go#L5) and [`:6`](../pkg/domain/repositories/idGenerator_interface.go#L6) — `GenerateID()` and `ListNode()` are pure in-memory snowflake operations ([`internal/infrastructure/snowflakeidgenerator/snowflake_idgenerator.go:20`](../internal/infrastructure/snowflakeidgenerator/snowflake_idgenerator.go#L20)). They perform no IO, cannot block, and threading a context through them would be churn with no benefit. They are allowlisted deliberately.

---

## INV-11 — List endpoints paginate by cursor, never by offset

**Rule.** Pagination is expressed as `pageSize` plus an opaque `pageCursor`. No port or repository takes an offset.

**Why.** Offset pagination re-scans every skipped row, so cost grows with depth — and it silently skips or repeats rows when the underlying set changes between pages. A registry accumulates large, actively-mutating tables, which is the case where both failures bite hardest.

**Class: A** — holds universally; no violations found.

**Evidence.** The shared shape is `ListItemsQuery{PageSize int, PageCursor string, Filter ListItemsFilter}` at [`pkg/domain/queries/listItemsInterface.go:10`](../pkg/domain/queries/listItemsInterface.go#L10), consumed by 11 ports in `pkg/domain/repositories/`. Three further methods take the pair directly: [`ianaRegistrar_interface.go:12`](../pkg/domain/repositories/ianaRegistrar_interface.go#L12), [`phase_repository_interface.go:16`](../pkg/domain/repositories/phase_repository_interface.go#L16), [`:17`](../pkg/domain/repositories/phase_repository_interface.go#L17). A search for `Offset(` and `OFFSET` across `internal/infrastructure/db/postgres/` returns **zero** matches in non-test code.

*Note:* `ListItemsQuery` now lives at [`pkg/domain/queries`](../pkg/domain/queries) following [#399](https://github.com/onasunnymorning/domain-os/issues/399). The rule is about the shape, not the package, and was unaffected by that move.

---

## INV-12 — Temporal workflows and activities log through the Temporal logger

**Rule.** Code under `internal/application/workflows/` and `internal/application/activities/` logs via `workflow.GetLogger(ctx)` / `activity.GetLogger(ctx)`, not via the standard library or a package-global logger.

**Why.** The Temporal logger is replay-aware: it suppresses duplicate emission when a workflow re-executes its history, and it tags entries with workflow and run IDs. A `log.Printf` in workflow scope both loses that correlation and re-prints on every replay, turning one logical event into many identical lines during an incident.

**Class: A** — within the Temporal packages, which is the whole scope of this rule.

**Evidence.** `internal/application/workflows/`: 25 `workflow.GetLogger` calls, **0** `log.*`, **0** `slog.`. `internal/application/activities/`: 58 `activity.GetLogger` calls against 4 residual `log.*`.

**Scope limit — read this before citing it.** This invariant governs the Temporal packages *only*. The wider question — whether `slog` replaces the ~238 `log.*` calls elsewhere in the codebase, and what becomes of the injected `zap` loggers — is **not settled** and is not covered here. See the disposition table for `PROP-08`.

---

## INV-13 — `commands/` holds write inputs, `queries/` holds read filters

**Rule.** Input DTOs for state-changing operations live in `internal/application/commands/`; filter and read-shape types live in `pkg/domain/queries/`.

**Why.** The two kinds of type have different lifecycles — a command carries everything needed to validate and perform a write, a filter carries only what narrows a read — and keeping them in one package invites a type that quietly serves both and can no longer change for either.

**Class: A** — the split is consistently populated.

**This is a naming convention, not a CQRS commitment.** There is no separate read model, no read/write store split, and no event sourcing anywhere in this codebase. The package names resemble CQRS vocabulary; the architecture is not CQRS. Do not cite this invariant as authority for building a read model — that would be a new architectural decision needing its own ADR.

*Note:* the read filters now live at [`pkg/domain/queries`](../pkg/domain/queries) following [#399](https://github.com/onasunnymorning/domain-os/issues/399), while commands remain under `internal/application/commands/`. This rule is about the write/read separation, not the parent directory, and was unaffected by that move.


---

## INV-14 — The domain layer does not import inward

*Confirmed 2026-08-25. Promoted from `UNR-01`, which is retired.*

**Rule.** No package under `pkg/domain/**` imports any `internal/**` package, or any persistence or transport machinery. Pure value-object libraries are permitted.

**Why.** The domain defines the ports; the outer layers implement them. When a port's signature is typed against a GORM model, the dependency arrow reverses — the thing that is supposed to be swappable becomes the thing everything else is pinned to, and "swap Postgres for X" stops being an adapter change. It also drags the driver's whole transitive tree into the layer that should be cheapest to compile and test.

**Note on wording.** [`architecture.md:11`](../architecture.md#L11) states the domain layer is "dependency-free (no imports of database drivers, HTTP frameworks, etc.)". Taken literally that is false and always has been: `pkg/domain/entities` imports `go-money` (11), `uuid` (7), `idna` (3), `miekg/dns` (2), `countries`, and `go-net` — all value-object libraries, all legitimate. **This invariant is the precise form of that claim**, and it is the form a `depguard` rule can encode. Where the two disagree, this one carries the evidence.

**Class: B** — holds across `pkg/domain/entities` and `pkg/domain/queries` entirely, and in 24 of the 26 files in `pkg/domain/repositories`. Two violations, both with fixes identified.

**Violations, individually:**

1. **[`pkg/domain/repositories/fx_interface.go:6`](../pkg/domain/repositories/fx_interface.go#L6)** imports `internal/infrastructure/db/postgres`. The interface contradicts itself: [`UpdateAll(ctx, fxs []*postgres.FX)`](../pkg/domain/repositories/fx_interface.go#L13) takes the GORM model while [`ListByBaseCurrency`](../pkg/domain/repositories/fx_interface.go#L14) returns `[]*entities.FX` — writes speak Postgres, reads speak domain. [`entities.FX`](../pkg/domain/entities/fx.go#L18) already exists and carries real behaviour (a `Convert` method); it is simply unused on the write path. [`postgres.FX`](../internal/infrastructure/db/postgres/fx.go#L10) is a different shape — `gorm:"primaryKey"` tags, `CreatedAt`/`UpdatedAt`, differently-named fields. **Fix in flight: [PR #405](https://github.com/onasunnymorning/domain-os/pull/405)** (issue [#400](https://github.com/onasunnymorning/domain-os/issues/400)).

2. **[`pkg/domain/repositories/tldDNSRecord_repository.go:6`](../pkg/domain/repositories/tldDNSRecord_repository.go#L6)** imports the same package and uses `postgres.TLDDNSRecord` in [all three methods](../pkg/domain/repositories/tldDNSRecord_repository.go#L11). There is no `entities.TLDDNSRecord` — the concept was never modelled in the domain, so the persistence model is its only representation. Domain behaviour already sits in the postgres package as a consequence: [`ToRR()`](../internal/infrastructure/db/postgres/tldDNSrecord.go#L105) and [`ConvertRRToDNSRecord`](../internal/infrastructure/db/postgres/tldDNSrecord.go#L259). **Blocked on a design decision: [#401](https://github.com/onasunnymorning/domain-os/issues/401).**

**The cost, measured.** `go list -deps` gives `pkg/domain/entities` **19** third-party transitive dependencies and `pkg/domain/queries` **20**. `pkg/domain/repositories` has **76**, including `github.com/jackc/pgx/v5/pgconn`, `pgproto3` and `lib/pq` — Postgres wire-protocol drivers, reachable from the domain layer. **Those two files alone account for the difference.** Resolving [#399](https://github.com/onasunnymorning/domain-os/issues/399) moved 11 other files out of violation and did not shift the number at all, which is what identifies these two as the real leak rather than a filing mistake.

**When both land**, the `depguard` rule in [#403](https://github.com/onasunnymorning/domain-os/issues/403) can be enabled with no allowlist, and this invariant moves from B to A.
---

## INV-15 — Context values are carried on typed keys

*Confirmed 2026-08-25. Promoted from `UNR-02`, which is retired.*

**Rule.** Values placed on a `context.Context` use the unexported key type in [`internal/appcontext`](../internal/appcontext/appcontext.go), through its accessors. No bare string is used as a context key.

**Why.** A bare string key is public to every package sharing the context, so two packages choosing the same word silently overwrite each other, and every read is an unchecked type assertion. It is also how a spelling can drift unnoticed: this codebase had a reader looking for `correlationID` while the writer wrote `correlation_id`, which nothing caught because both were just strings. Accessors make the key private and the value type compile-checked.

**Class: A** — no bare-string context key remains in first-party code. Verified with `staticcheck` SA1029 across `cmd/`, `internal/` and `pkg/`: 0 issues.

**Evidence.** Keys and accessors: [`internal/appcontext/appcontext.go`](../internal/appcontext/appcontext.go). Request path populated at [`stream_middleware.go:51`](../internal/interface/rest/stream_middleware.go#L51) and read in the seven services that stamp events, e.g. [`domain_service.go:1762`](../internal/application/services/domain_service.go#L1762). EPP session values populated at [`internal/interface/epp/connection.go`](../internal/interface/epp/connection.go) (`connContext`).

**Note on semantics.** `TraceID` and `CorrelationID` are not interchangeable, and their meaning is inherited from Temporal — see `INV-16`.

---

## INV-16 — Correlation ID is the Temporal Workflow ID; trace ID is the Run ID

*Recorded 2026-08-25. Describes an existing convention that was previously undocumented.*

**Rule.** For work originating in Temporal, `correlation_id` carries the Workflow ID and `trace_id` carries the Run ID.

**Why.** The two answer different questions and the Temporal identifiers already draw exactly that line. A Workflow ID is chosen when the workflow starts and survives retries, continue-as-new and reset — it names *the logical operation*. A Run ID is unique to a single execution attempt — it names *this run*. Mapping correlation to the stable identifier and trace to the per-attempt one means events emitted across three retries of one workflow group under a single correlation ID while remaining individually distinguishable.

**Class: B** — the mapping is implemented and correct where it is applied, but it is not applied everywhere and nothing enforces it.

**Evidence.** Workflow side: [`workflows/helpers.go:10`](../internal/application/workflows/helpers.go#L10) reads `workflow.GetInfo(ctx).WorkflowExecution.ID` and workflows pass it as the activity's correlation argument, e.g. [`expiryLoop.go:171`](../internal/application/workflows/expiryLoop.go#L171). Activity side: [`activities/helpers.go:60`](../internal/application/activities/helpers.go#L60) reads `activity.GetInfo(ctx).WorkflowExecution.RunID`, and [`prepareRequest`](../internal/application/activities/helpers.go#L74) sets `X-Correlation-ID` and `X-Trace-ID` on the outbound call. REST side: [`stream_middleware.go:15`](../internal/interface/rest/stream_middleware.go#L15) accepts either from query or header and generates a UUID when absent, so a request that did not come from Temporal still gets both.

**Gaps, individually:**

1. **Only 8 of the workflows propagate it** — `expiryLoop`, `purgeLoop`, `restoreWorkflow`, `serialDrift`, `spec5Sweep`, `syncSpec5Workflow`, `syncRegistrarsWorkflow`, `updateFX`. The rest call activities without a correlation argument, so any events they cause carry a middleware-generated UUID that correlates nothing.
2. **The correlation value is threaded by hand** through 31 activity signatures as `correlationID string`, rather than derived from `activity.GetInfo` the way the Run ID already is. The parameter name also hides that the value *is* the Workflow ID.
3. **Query-parameter spelling is inconsistent** — 22 call sites send `correlationID`, 13 send `correlation_id`. Harmless today only because [`stream_middleware.go:16-19`](../internal/interface/rest/stream_middleware.go#L16) deliberately accepts both, but it is the same drift that produced the dead reader retired with `UNR-02`.

**The cheap completion** is to derive the correlation ID inside [`prepareRequest`](../internal/application/activities/helpers.go#L74) from `activity.GetInfo(ctx).WorkflowExecution.ID` when the explicit argument is empty, mirroring what [`getTemporalRunID`](../internal/application/activities/helpers.go#L60) already does for the Run ID. That would make the mapping automatic, close gap 1, and let the 31 threaded parameters be retired incrementally.

## INV-17 — The process environment is read only at the composition root

*Confirmed 2026-10-03.*

**Rule.** `os.Getenv` and `os.LookupEnv` are called only under `cmd/**` and `internal/config/**`, and in tests. Everything else receives its configuration as typed values through its constructor.

**Why.** This rule is about *where* env vars are read, not how many there are; the inventory is already governed. [`internal/config/env_registry.go`](../internal/config/env_registry.go) documents every variable, and `TestEnvRegistryDrift` fails CI on any variable that is not in it. A read scattered through activities and services has three costs. A missing or malformed value surfaces as a failure deep inside a workflow, not at startup. The code cannot be tested without mutating process state. And the same parsing is repeated with drifting defaults: 20 files rebuild the Postgres DSN from `DB_*` themselves, e.g. [`lifecycleActivities.go:32`](../internal/application/activities/lifecycleActivities.go#L32). The worst instance runs in `init()` and stores the result in package globals: [`activities/variables.go:16`](../internal/application/activities/variables.go#L16).

**Class: B.** As of 2026-10-03, 31 files outside the composition root hold 152 call sites; 16 of those files, with 110 of the sites, are in `internal/application/activities`. All 31 are allowlisted by name, with per-file counts, in [`.golangci.arch.yml`](../.golangci.arch.yml). Every other file is gated.

**Direction.** Migrate one file at a time, when it is already being changed. Load its values once at startup into a typed struct in `internal/config`, failing fast on anything missing, then inject the struct and delete the file's allowlist line. A shared DB config with one `DSN()` method retires most of the activity backlog in one move.

---

## INV-18 — Adapters depend on ports, not implementations

*Confirmed 2026-11-04.*

**Rule.** A package under `internal/interface/**` (REST, EPP, CLI, MCP, RDAP, WHOIS) imports `internal/application/interfaces`, `internal/application/commands`, `pkg/domain/...` and its own helpers. It does not import `internal/application/services`. A handler holds the port (the interface) a service implements, is handed the implementation by the composition root in `cmd/`, and recognises a refusal by a domain sentinel ([INV-09](#inv-09--the-domain-declares-sentinel-errors-outer-layers-wrap-rather-than-declare)), never by a service's.

**Why.** This is what makes the adapters testable and the services swappable, and the two are the same property. A handler that holds `*services.DomainService` can only be tested through a real service over a real database; one that holds `interfaces.DomainService` is tested with a fake in microseconds, and the EPP server already works this way over the memstore registry. A handler that matches `services.ErrDomainExists` is bound to one implementation's spelling of a failure; one that matches `entities.ErrDomainExists` works with any implementation of the port, and so does every other adapter. The dependency direction is also the layering [`architecture.md`](../architecture.md) describes: interface → application ports → domain. An import of the concrete package is the one edge that direction forbids, and until 2026-11-04 nothing checked it: the launch-application controller shipped with that import for three error sentinels, and review caught it only as a remark.

**Class: B.** As of 2026-11-04, 9 files under `internal/interface` import the services package, each for a concrete type or constructor that has no port yet (one for a typed error the audit service declares). All 9 are allowlisted by name in [`.golangci.arch.yml`](../.golangci.arch.yml) with what they take from the package; every other file is gated, and the 5 that imported it only for sentinels were fixed rather than listed.

**Direction.** When you touch an allowlisted file, give the type it holds a port in `internal/application/interfaces`, have `cmd/` pass the implementation, and delete the line. A typed error an adapter matches with `errors.As` moves to the domain as INV-09 asks. New adapters start clean: the gate fails on the first import.

**How to write to this rule.** Three habits cover it. Declare the refusals a feature can raise in `pkg/domain/entities` first, before the service, so that the service wraps and the adapter matches one name. Give every service an interface in `internal/application/interfaces` and type the handler's field with it; the constructor in `cmd/` is the only place that names the concrete type. Test the handler with a fake of the port, and the service with the memstore or a Postgres fixture; neither test should need the other layer.

---

# Proposed — resolved 2026-08-25

**This section is closed.** All ten Class C candidates have been answered. Six were promoted to invariants, four were retired without promotion. **No `PROP-nn` ID is live**, none should be cited in review, and none will be reused.

| ID | Question asked | Outcome |
|---|---|---|
| `PROP-01` | Should transaction ownership sit at one named layer? | **Retired, not promoted.** No convention existed to confirm — 8 sites across 3 layers is an absence, not a pattern, and promoting one would have invented a rule rather than recorded one. The concrete finding it circled is `INV-01` defect 1 (the outbox write is not atomic with its business write), tracked in [#408](https://github.com/onasunnymorning/domain-os/issues/408). |
| `PROP-02` | Is validation the entity's job? | **Promoted → [INV-08](#inv-08--business-validation-lives-in-entity-constructors-not-at-the-edge)**, Class A. |
| `PROP-03` | Are sentinels domain vocabulary? | **Promoted → [INV-09](#inv-09--the-domain-declares-sentinel-errors-outer-layers-wrap-rather-than-declare)**, Class A. |
| `PROP-04` | Is `%w` the rule? | **Promoted → [INV-07](#inv-07--errors-are-wrapped-with-w-not-v)**, Class B (2026-08-10). |
| `PROP-05` | Is `ctx`-first a rule? | **Promoted → [INV-10](#inv-10--repository-methods-take-ctx-first)**, Class B — one real violation cited, two exceptions allowlisted. |
| `PROP-06` | Is cursor pagination a rule? | **Promoted → [INV-11](#inv-11--list-endpoints-paginate-by-cursor-never-by-offset)**, Class A. Evidence was stronger than first recorded: the original entry cited 3 methods; the real figure is a shared query type used by 11 ports and zero offset usage anywhere. |
| `PROP-07` | Keep the `preload…bool` idiom? | **Retired, not promoted.** Four sites naming four different relations is coincidence, not convention. Promoting it would have committed new code to a boolean-flag idiom that compounds badly as relations multiply. Dropped without replacement; revisit if it starts to hurt. |
| `PROP-08` | Is `slog` the direction of travel? | **Split.** The Temporal half was real and is promoted → [INV-12](#inv-12--temporal-workflows-and-activities-log-through-the-temporal-logger), Class A. The project-wide `slog`-vs-`log` question is a direction to choose, not a pattern to observe, and is deferred to [#409](https://github.com/onasunnymorning/domain-os/issues/409). |
| `PROP-09` | Is AutoMigrate-with-no-tool deliberate? | **Retired, not promoted.** This is a risk to decide on, not a convention to bless — writing it into the invariants would enshrine as intent something that cannot drop columns or indexes, cannot be reviewed as a diff, and has no down-path. Deferred to [#410](https://github.com/onasunnymorning/domain-os/issues/410), to settle before production traffic. *Update 2026-10-02:* how the schema is changed in deployed environments (one `migrate` job, advisory lock, `schema_version` guard) is now [ADR 0010](adr/0010-database-migrations.md); the versioned-tool question for destructive changes stays with #410. |
| `PROP-10` | Is the `commands`/`queries` split a CQRS commitment? | **Promoted → [INV-13](#inv-13--commands-holds-write-inputs-queries-holds-read-filters)**, Class A — but explicitly as a naming convention, *not* as CQRS. |

---

# Unresolved

**This section is empty.** All three contradictions have been resolved — two promoted to invariants, one fixed by correcting the documents it described. The IDs are retained below as retirement records and will not be reused.

`INV-02` was here and has left: it is resolved by [ADR-0006](adr/0006-tenancy-model.md) and now sits in Invariants as Class B. The ID is unchanged.

## ~~UNR-01~~ — promoted, see [INV-14](#inv-14--the-domain-layer-does-not-import-inward)

Confirmed 2026-08-25. The ID `UNR-01` is retired and will not be reused.

It entered as a Class D contradiction because 13 files were in violation for two unrelated reasons, and it was not clear there was a single rule underneath. There was. Group 1 (11 files) turned out to be misfiled value types and was fixed by a move ([#399](https://github.com/onasunnymorning/domain-os/issues/399)); group 2 (2 files) is a genuine leak with fixes identified. With the two causes separated, the rule is statable and the remaining violations are enumerable — which makes it Class B, not D.

## ~~UNR-02~~ — promoted, see [INV-15](#inv-15--context-values-are-carried-on-typed-keys)

Confirmed 2026-08-25. The ID `UNR-02` is retired and will not be reused.

It was a Class D contradiction because the codebase did context keys two ways: bare strings on the request path, and a proper unexported key type in the EPP server. Both now use the shared typed keys in `internal/appcontext`. The dead reader that read `correlationID` while the writer wrote `correlation_id` — and whose test passed only because it set the camelCase key itself — was deleted with its package. The semantics of the two IDs are recorded separately in [INV-16](#inv-16--correlation-id-is-the-temporal-workflow-id-trace-id-is-the-run-id).

## ~~UNR-03~~ — resolved 2026-08-25

Both files are corrected. The ID is retired and will not be reused.

`.cursorrules` named [`architecture.md`](../architecture.md) and [`stack.md`](../stack.md) as authority every agent "must ALWAYS consult", so drift in either propagated into agent behaviour. That is the reason this was worth tracking as a contradiction rather than a typo.

**`architecture.md`** — rewritten to describe structure only, delegating every rule to this document by ID. It had located the domain layer at `internal/domain` (a directory that has never existed); claimed the layer is "dependency-free" (never true — `pkg/domain/entities` imports `go-money`, `uuid`, `idna` and `miekg/dns`, all legitimately, and the precise form is now [INV-14](#inv-14--the-domain-layer-does-not-import-inward)); and asserted under a "**Strict Enforcement**" heading that direct database access is forbidden in the application layer, which it is not — eleven files there hold a `*gorm.DB` or `*sql.DB` directly, nine of them Temporal activities doing bulk data movement. It also carried claims with no referent: gRPC handlers, payment-gateway adapters, and a `PostgresDomainRepository` type. Four entry points it omitted — EPP, WHOIS, MCP, Temporal workers — are now listed.

**`stack.md`** — rewritten against `go.mod` and `frontend/package.json`. It listed **RabbitMQ** as the message queue; there is no broker of any kind. Event delivery is the Postgres outbox plus S3 archive via Temporal ([INV-01](#inv-01--the-event-outbox-is-the-path-of-record-telemetry-is-never-load-bearing)). It also omitted most of what the backend actually depends on — EPP and WHOIS protocol libraries, Auth0, the Anthropic and MCP SDKs, Snowflake IDs, Swagger generation, and the observability stack.

**`.cursorrules`** — rewritten. It restated "ALL data access must go through repositories", the same claim that was false in `architecture.md`, and pointed at the two narrative files as authority without mentioning this document. It now points here first and deliberately restates no rules.

*Two related documents were checked and left alone as already accurate: [`docs/EPP_DOCKER_GUIDE.md`](EPP_DOCKER_GUIDE.md) marks RabbitMQ explicitly as "(future)", and [`docs/LOCAL_ENV_PHASE0_INVENTORY.md`](LOCAL_ENV_PHASE0_INVENTORY.md) already records that it does not exist in the repo. `docs/EPP_PRODUCTION_ARCHITECTURE.md` proposed RabbitMQ for a future audit-log design; it was removed on 2026-10-13 and replaced by [`docs/epp/ARCHITECTURE.md`](epp/ARCHITECTURE.md), which keeps the audit log in the database (ADR 0013).*

---

# Enforcement assessment

Whether each item could migrate from prose to a CI gate. **Assessment only — nothing implemented in this ticket.**

| ID | Enforceable | Mechanism | Effort | Notes |
|---|---|---|---|---|
| INV-01 | **ENFORCED** | `depguard` (`.golangci.arch.yml`) | — | Live in the `arch-lint` CI job: `go.opentelemetry.io` and `newrelic` denied from the relay workflow, relay activities and publisher. Cannot mechanically check "telemetry isn't load-bearing" in general; this pins the concrete path. |
| INV-01 defect 1 (non-transactional outbox) | no | code review | — | Requires knowing which writes belong together. |
| INV-01 defect 2 (swallowed publish) | yes | custom analyser | M | Flag `Publish(...)` whose error is only logged. Narrow enough to be low-noise. |
| INV-02 | partial | grep-level CI check + architecture test | S→L | Two cheap gates hold the ratchet today: assert the literal `"X-Tenant-ID"` appears exactly once in non-test `internal/` code — the `TenantIDHeader` const in the derivation point, and assert no `tenantID string` parameter survives in the zone-slaving slice. The full rule — every tenant-scoped service method takes a typed scope after `ctx`, every scoped query carries its predicate — needs a custom analyser and is only worth building once scope is threaded past the template slice. The EPP half is not checkable until the verbs exist. |
| INV-03 | **ENFORCED** | `depguard` (`.golangci.arch.yml`) | — | Live in the `arch-lint` CI job: the Anthropic SDK is denied outside `internal/askg/provider/**`. Landed green — 0 violations. |
| INV-04 | yes | type change + analyser | M | Strongest fix is structural, not a lint: unexport `Result`'s fields and add `NewAnswer(...)`/`NewEscalation(...)` constructors that reject empty `Evidence` for `OutcomeAnswer`. A `Validate()` called at [`agent_controller.go:91`](../internal/interface/rest/agent_controller.go#L91) is the cheap interim. |
| INV-05 | partial | grep-level CI check | S | Cannot verify reconciliation happened. **Can** assert `entity_count_consistency` has `Severity: "error"` — i.e. pin the gate so it cannot be silently downgraded again. Genuine enforcement needs branching on `VerificationPassed`, which is a code fix, not a gate. |
| INV-06 | **ENFORCED** | architecture test | — | [`workflows/determinism_test.go`](../internal/application/workflows/determinism_test.go) parses every file in the package and rejects nondeterministic imports and `time.Now`/`time.Since` calls. Verified to fail on an injected violation, not merely to pass. Test files are checked for nondeterminism but exempted from the IO rules, since Temporal never replays them. |
| INV-07 | **ENFORCED (with 8 exceptions)** | `errorlint` (`.golangci.arch.yml`) | — | Live in the `arch-lint` job. The 8 files still holding the 47-site backlog are allowlisted by path with per-file counts, so the backlog cannot grow anywhere else; delete each line as its file is cleared ([#404](https://github.com/onasunnymorning/domain-os/issues/404)). **`pkg/domain/entities/domain.go` was fixed rather than excluded** — an unwrapped error in the domain layer defeats `errors.Is` for every caller above it, so the domain layer is fully gated. Only the `errorf` check is on; `asserts` and `comparison` add ~38 more and are a separate decision, since `==` → `errors.Is` can change behaviour where a sentinel is compared by identity. |
| INV-08 | partial | architecture test | M | Can assert every entity type has a `New…` constructor returning `error`; cannot assert the validation inside it is meaningful, nor distinguish a business rule from a presence check at the edge. |
| INV-09 | **ENFORCED (ratchet, 21 exceptions)** | architecture test | — | [`internal/arch/sentinels_test.go`](../internal/arch/sentinels_test.go), run by `make ci-arch` and the `arch-lint` job: every package-level `Err… = errors.New`/`fmt.Errorf` outside `pkg/domain/entities` must be in its allowlist, by file and count; a new or extra one fails, and so does a stale line. The 15 service sentinels the adapters matched were moved rather than listed. Cannot assert an outer-layer error *should* have been a domain sentinel — that stays review. |
| INV-10 | **yes** | architecture test | **S** | Parse `pkg/domain/repositories/`, assert param 0 is `context.Context`. Allowlist the 2 `idGenerator` methods; the `iana_interface.go` violation was fixed on 2026-12-21, so nothing else needs a line. |
| INV-11 | partial | grep-level CI check | S | Cheapest reliable form is a grep asserting no `Offset(`/`OFFSET` appears in `internal/infrastructure/db/postgres/` — currently zero, so it lands green. Asserting the positive (every list method takes a cursor) is signature-shape matching and brittle. |
| INV-12 | **ENFORCED (workflows)** | `depguard` (`.golangci.arch.yml`) | — | `log` and `log/slog` denied from `internal/application/workflows/**`, which is clean. **Activities deliberately excluded**: some accept a `*log.Logger` as an injected dependency and some log at construction time where no activity context exists, so a blanket ban there would be wrong. Extending it needs those cases triaged first. |
| INV-13 | partial | architecture test | S | Can assert `commands/` and `queries/` contain no cross-imports and that no type is declared in both. Cannot assert a given type was filed in the right one. |
| ~~PROP-09~~ | — | — | — | Retired without promotion. Migration tooling is an open decision, not an invariant — [#410](https://github.com/onasunnymorning/domain-os/issues/410). |
| INV-14 | **ENFORCED (with 2 exceptions)** | `depguard` (`.golangci.arch.yml`) | — | `internal/**` denied from `pkg/domain/**`. `fx_interface.go` and `tldDNSRecord_repository.go` are allowlisted by name with a comment naming their fixes ([#400](https://github.com/onasunnymorning/domain-os/issues/400) / [PR #405](https://github.com/onasunnymorning/domain-os/pull/405), [#401](https://github.com/onasunnymorning/domain-os/issues/401)); remove the two allowlist lines when those land. Verified narrow — a new violation in any other `pkg/domain` file fails the build. |
| INV-15 | **ENFORCED** | `staticcheck` SA1029 (`.golangci.arch.yml`) | — | Live in the `arch-lint` job, scoped to SA1029 alone. The rest of `staticcheck` is configured separately in `.golangci.yml`, which is also blocking as of [#411](https://github.com/onasunnymorning/domain-os/issues/411); the split is kept so a change to the main config cannot quietly relax this rule. Landed green with no exceptions. |
| INV-16 | partial | custom analyser | M | Can assert every `workflow.ExecuteActivity` call passing a correlation argument passes `getWorkflowID(ctx)`. Cannot assert semantic correctness. Deriving the value in `prepareRequest` would make most of it unnecessary. |
| INV-17 | **ENFORCED (with 31 exceptions)** | `forbidigo` (`.golangci.arch.yml`) | — | `os.Getenv`/`os.LookupEnv` denied outside `cmd/`, `internal/config/` and `_test.go`, matched by type, so an aliased `os` import does not escape the rule. The 31-file backlog is allowlisted by path with per-file counts; delete each line as its file is migrated to injected config. Tested with a file that adds a read outside the allowlist: the gate fails on it. Complements the env-var drift tests, which govern *which* variables exist; this rule governs *where* they are read. |
| INV-18 | **ENFORCED (with 9 exceptions)** | `depguard` (`.golangci.arch.yml`) | — | `internal/application/services` denied from `internal/interface/**` (tests excluded). The 9 files holding a concrete service type or constructor are allowlisted by name with what they take; delete each line as its type gets a port. Verified to fail on an injected import. |
| ~~UNR-03~~ | — | — | — | **Resolved 2026-08-25** — `architecture.md`, `stack.md` and `.cursorrules` corrected. Doc-vs-code drift is not mechanically checkable; the mitigation is that rules now live in one evidenced place and the narrative docs delegate to it. |

**Enforcement status.** Ten rules are now enforced in CI by the `arch-lint` job (`INV-09` as an architecture test and `INV-18` via `depguard` joined on 2026-11-04), which runs [`.golangci.arch.yml`](../.golangci.arch.yml) and fails the build. The same checks run locally via `make ci-arch`, and are wired into `make ci-local` so the local pipeline matches GitHub Actions. The rules: `INV-01`, `INV-03`, `INV-12` (workflows) and `INV-14` (two named exceptions) via `depguard`; `INV-07` via `errorlint` (eight named exceptions); `INV-15` via `staticcheck` SA1029; `INV-17` via `forbidigo` (31 named exceptions); and `INV-06` as an architecture test. The gate is currently green, and each rule has been verified to fail on an injected violation rather than merely to pass.

**The main lint pass is enforced too, as of [#411](https://github.com/onasunnymorning/domain-os/issues/411).**

`.github/workflows/ci.yaml` no longer passes `--issues-exit-code=0`, and the `Lint` job fails the build. The backlog it was hiding was larger than the 1255 recorded when this section was written: `issues.uniq-by-line` defaults to true, which keeps only one finding per source line across all linters, and it was concealing a further 344 — including all 293 `gosec` G104s, which shared their lines with the `errcheck` findings they duplicated. The true starting count was **1599**.

About two thirds of that was configuration rather than defects. Narrowing `gocritic` to its `diagnostic` tag, dropping `staticcheck`'s `QF*` refactoring family, de-duplicating `gosec` G104 against `errcheck`, and applying the standard `std-error-handling` exclusions accounted for 1093 findings that were never real. The remaining ~500 were triaged individually. `.golangci.yml` records the reasoning for each rule-level decision inline, including what would make a disabled rule worth re-enabling.

Two conventions came out of that work and are worth keeping: a suppression carries its reason at the site (`//nolint:<linter> // why`, `#nosec Gxxx -- why`), and a rule that genuinely does not fit the codebase is argued once in `.golangci.yml` rather than rubber-stamped at dozens of call sites.

The architectural rules were decoupled from that backlog rather than waiting behind it: `.golangci.arch.yml` is a separate config running only the rules that hold today, in its own blocking job. A rule with a bounded, enumerable backlog does not have to wait either — `INV-07` and `INV-14` are enforced with their known violations allowlisted by path, which stops the backlog growing while the clean-up issues clear it. That is the pattern to reuse: gate the rule, name the exceptions, delete each exception as it is fixed.

The only architecture-shaped tests that exist today are the env-var drift checks (`TestEnvRegistryDrift`, `TestContractDrift`, `TestCIImageMatrixMatchesContract`, run at the `envcheck` job) — a working precedent for the architecture-test mechanism proposed for INV-06, INV-10 and INV-13.

**All three of the suggested first steps have landed:** INV-06 (architecture test) · INV-03 (one `depguard` block) · removing `--issues-exit-code=0` ([#411](https://github.com/onasunnymorning/domain-os/issues/411)). What remains partial in the table above is the set needing a custom analyser or an architecture test with real semantic content — INV-04, INV-05, INV-08, INV-09, INV-10, INV-11, INV-13, INV-16.
