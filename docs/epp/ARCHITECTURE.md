# EPP server: architecture

**Status:** target architecture plus a roadmap. Most of what this page describes **does not exist yet**. Each section says what holds today, and the [roadmap](#roadmap) says which phase builds the rest. Update this page in the same PR as each phase lands, so it never describes the system as intended rather than as built.

**Decisions:** [ADR 0013](../adr/0013-epp-server-architecture.md), with credential rotation amended by [ADR 0014](../adr/0014-epp-credential-rotation.md) and schema validation decided by [ADR 0016](../adr/0016-epp-schema-validation-in-go.md). Overload protection is [ADR 0036](../adr/0036-epp-overload-protection.md) (**Proposed, not accepted**; a target and guardrails, not a roadmap, with its acceptance cases in [PROTECTION_TEST_PLAN.md](PROTECTION_TEST_PLAN.md)). **Every setting, its default and how to change it:** [POLICY_REFERENCE.md](POLICY_REFERENCE.md). This page replaces `docs/EPP_PRODUCTION_ARCHITECTURE.md`, which described an aspirational design (anycast, Vault, RabbitMQ) and was removed rather than kept in sync.

**Code:** `cmd/epp` is the composition root. The server lives in `internal/interface/epp`. The server certificate source, the RFC 9325 cipher suites and the PROXY protocol listener live in `internal/infrastructure/tlsconfig`, shared with the RDAP server since RDAP Phase 1. The session registry is `internal/infrastructure/epp/sessionstore` and the lockout `internal/infrastructure/epp/lockout`, both in Redis.

---

## Where it stands today

Transport, sessions and identity are in place (Phases 1 to 3), and so are the command pipeline and the first domain commands (Phase 4). The command surface is still small:
- It binds `<hello>`, login, logout, poll, every domain command, and every host and contact command, all against the registry; the commands on sponsored objects enforce sponsorship and accreditation (ADR 0006). DNSSEC DS data is taken on domain create and update and returned on info; RGP statuses are reported on info, and a deleted domain is restored with RGP's request and report on update. Every other RFC 5730 command is answered 2101 (unimplemented).
- Every command is validated against the EPP schemas, checked against the services negotiated at login, passed through the policy hook, and recorded in the audit log (Phase 4a).
- Logins are authenticated (Phase 2): allowed network, pinned certificate and password, with a lockout per (login, source address).
- Sessions are leases in a cluster-wide registry with caps per source address, registrar and login, and operators can list and end them (Phase 3).

The Redis limiter this server started with was removed in Phase 3. Its connection counts drifted, its check-then-increment could overshoot, its per-registrar cap never fired, its rate check was never called, and its lockout let anyone who knew a clID lock a registrar out. Lease-based sessions (§3) and the per-(login, source) lockout (§2) replace it; command rates are Phase 5.

---

## Principles

1. **Defence in layers, cheapest check first:** network, then TLS, then identity, then session, then frame, then policy, then business logic. Reject as early as possible.
2. **Policy is data, not code.** Limits are versioned and tiered, overridable per registrar and per registrar *family*, and change without a restart.
3. **Every decision is observable:** every accept, reject, throttle and command is a metric and an audit record.
4. **Stateless nodes, shared counters.** Any node serves any registrar. Global limits live in an atomic shared store, and each node enforces local caps as a backstop.
5. **Transport policy here, business rules in the domain.** This layer caps *volume and shape* (how many names in a check, how many sessions). Whether a given name or contact is valid stays in entity constructors (INV-08).

## 1. Network & transport

- An L4 load balancer passes TCP through, so TLS terminates **on the EPP node** and the client certificate stays visible.
- The load balancer sends **PROXY protocol v2** so the real client IP survives. Without it, every per-IP cap is a global cap. The header is trusted only from configured load-balancer CIDRs.
- **Per-registrar source-IP allowlists.** A connection from an IP on no allowlist is dropped before the TLS handshake.
- TLS 1.2 minimum (1.3 preferred), offering only the RFC 9325 recommended TLS 1.2 cipher suites, and a handshake timeout. A server certificate that is out of date, or does not cover the EPP hostname, is refused.
- Each node caps total connections and concurrent handshakes.
- On SIGTERM the node stops accepting, finishes in-flight commands and closes sessions within a drain timeout.
- Health, readiness and `/metrics` are served on a separate ops port.

*Today:* everything in this section. Connections from outside every registrar's allowed networks are dropped before the TLS handshake. The server certificate comes from file and is hot-reloaded. PROXY protocol, the per-node connection and handshake caps, the handshake timeout, drain on SIGTERM and the ops port are all in place.

## 2. Identity & credentials

A login must pass three checks:
1. **Source IP** is in the registrar's allowlist.
2. **Client certificate** matches an active pin of the registrar.
3. **Password** matches one of the login's active passwords.

**Logins and passwords are different things.**
- A registrar can have **several EPP logins**. They separate *systems or purposes*, for example a production fleet and a read-only monitoring login. Each has a role (`transform` or `readonly`), its own session cap and its own audit trail. Every login maps to one registrar, and objects are always sponsored by the registrar's ClID, never by a login.
- A login can hold **several passwords** (2 active by default). They exist for *rotation*. Passwords are hashed with Argon2id.

**Every credential follows the same lifecycle:** a password, a certificate pin and an IP allowlist entry each move `active` → `retiring` (until a set time) → `retired`. Each records when it was created, when it was **last used** and from where, so it is visible when an old credential is safe to retire. Retiring comes in two kinds:
- **Normal retire:** new logins are refused. Sessions already authenticated with the credential run until they end.
- **Compromise retire:** additionally kills every live session that used the credential, immediately. This works because each session records the credential IDs it logged in with (§3).

**Rolling a password without disruption:**
1. Add a new password through the admin API (later, the registrar portal).
2. Both passwords work while the registrar's systems switch over.
3. Watch the old password's last-used time.
4. Retire it once it is no longer used.

`<newPW>` keeps its strict RFC 5730 meaning: the new password replaces the one used to log in, which stops working at once. That is what ICANN's RST tests exercise. Registrars who need an overlap use add-then-retire. RFC 8807 (login security) is a follow-up item.

**Client certificate pins:**
- A pin is the SPKI SHA-256 fingerprint of a certificate's public key.
- **Pins belong to the registrar**, optionally restricted to named logins. A registrar that uses one certificate on every connection rolls it once, not once per login.
- Up to 3 pins can be active per registrar (current, next and a spare for staggered multi-site rollouts).
- **Renewing a certificate on the same key changes nothing**, because the SPKI is unchanged. Only a key change needs a new pin.
- A pin can be uploaded before its certificate's `notBefore`, so it is ready the moment the registrar switches.
- A certificate is **rejected outside its validity window**, with no grace period after `notAfter`. Expiry alerts fire at 30 and 7 days.
- Each pin records when it was last used, and the session registry shows how many live sessions rely on it, so a registrar can watch the new pin take over before retiring the old one.
- Registrars may use a public-CA or self-signed certificate. We do not run a CA (ADR 0013).

**Credential changes are announced.** Adding, retiring or expiring a password, pin or allowlist entry notifies the registrar's technical contact and is recorded as a domain event through the outbox (INV-01). An unexpected credential change is how a compromise shows up.

**Lockout is keyed on (login, source IP)** with exponential backoff. It applies only after the IP and certificate checks have passed, so a stranger cannot lock a registrar out.

**Rolling our server certificate:**
- The certificate comes from a public CA, so clients that validate by chain are unaffected by a roll.
- It is loaded from file and hot-reloaded: new handshakes get the new certificate, and live sessions are untouched.
- Registrars who pin *our* certificate are told the new fingerprint a set number of days ahead (optionally also published as a DANE/TLSA record).

*Today:* all of this section is in place except the change notifications reaching the technical contact: changes are written to the outbox, but nothing yet delivers them. Logins, passwords (Argon2id), registrar-level pins and allowed networks have the retire lifecycle, the caps and an admin API ([POLICY_REFERENCE.md § Credentials](POLICY_REFERENCE.md#credentials-admin-api)). Each login is checked against the database, and a compromise retire ends the sessions that used the credential within the refresh interval ([§ Authentication](POLICY_REFERENCE.md#authentication)). The session cap per login is enforced with the session registry (Phase 3), and the `readonly` role by the policy engine (Phase 5a: 2201 for any change to the registry).

## 3. Session management

- **State machine:** CONNECTED → GREETED → AUTHENTICATED → CLOSED. A command before login, or a second login, is answered with 2002. A session runs one command at a time.
- **Timeouts:** a login timeout, an idle timeout, a maximum session lifetime and a per-frame read timeout.
- **Distributed session registry.** Each session is a lease in Redis, refreshed by heartbeat, carrying: session ID, clID, login, the IDs of the password and certificate pin it authenticated with, IP, node, connected-at, last-command-at and command count.
  - Counts are derived from live leases, not from counters, so they cannot drift.
  - A crashed node's sessions expire with their leases.
  - Acquiring a session slot is a single atomic operation, so concurrent connects cannot overshoot a cap.
- **Caps** apply per registrar, per login, per family, per source IP and per node. Over the cap, the server answers 2502 and closes.
- **Operators can list live sessions and kill one** through the admin API. They can also kill every session that authenticated with a given credential, which is the second half of a compromise retire (§2).

*Today:* all of this section except the per-node cap on sessions, which is the per-node connection cap of §1. The caps per registrar, login and family are the registrars' EPP policies' (Phase 5a, [ADR 0019](../adr/0019-epp-policies.md)); the source cap is a server setting.
- Every session is a lease in Redis, written by one atomic script at connect (source cap) and at login (registrar, login and family caps, from the registrar's policy and its family's; a login's own session cap overrides the policy's per-login cap). Over the source cap the connection closes before the greeting; over a registrar or login cap `<login>` is answered 2502.
- Each node renews its sessions every heartbeat, writing the command count and last command time, and puts back any the registry lost. So after a Redis outage the registry heals within one heartbeat, and a crashed node's sessions expire with their leases.
- If Redis cannot answer, the node applies the same caps to its own sessions (fail-open, ADR 0013) and sets `epp_policy_store_degraded{store="sessions"}`.
- The admin API lists sessions (`GET /epp/sessions`, filterable by registrar, login, source and credential) and ends them (`DELETE /epp/sessions/{id}`, or by filter, including by credential), over Redis pub/sub to whichever node holds the session. Each kill request is recorded as an `epp.session.kill_requested` event before it is sent. See [POLICY_REFERENCE.md § Sessions](POLICY_REFERENCE.md#sessions).

## 4. Frame & protocol hygiene

- A **maximum frame size** is enforced from the 4-byte length header, before the body is read.
- XML is hardened: `<!DOCTYPE` is rejected, and depth and element count are capped.
- **XSD validation** runs against the object and extension URIs negotiated at login. A schema failure returns 2001, and an extension that was not announced is rejected.
- **Per-command object caps** (names per check, nameservers, DS records). A breach returns 2306.
- `clTRID` is echoed. `svTRID` is globally unique and doubles as the correlation ID in logs and audit.

*Today:* all of this section. The check cap is the registrar's policy's (Phase 5a); the nameserver and DS caps are rules of the registry's data, the same for everyone (ADR 0019). Schema validation uses Go models of the XSDs, kept in agreement with xmllint by a differential test (ADR 0016). Commands that are not bound are answered 2000 (unknown) or 2101 (unimplemented), and the session continues. The pipeline and every answer are in [POLICY_REFERENCE.md § Command handling](POLICY_REFERENCE.md#command-handling).

## 5. Policy enforcement

A `PolicyEnforcer` sits between parse and dispatch: `Decide(session, command)` returns allow, delay, reject(code) or close(2502). It checks, in order:
- **Command allowlist** for the login's role.
- **Per-command object caps.**
- **Token buckets (GCRA)** per (registrar, command class) and per (family, command class). The classes are `check`, `info`, `transform` and `poll`. A `check` costs one token **per name**, so the batch size is about efficiency, not capacity. Every other class costs one token per command.
- **Quotas,** such as daily creates for a probationary tier.

Policies are named sets of limits (built in: `default` and `probation`; any number custom), each registrar assigned one and each registrar family one, and are hot-reloaded by every node ([ADR 0019](../adr/0019-epp-policies.md)). If Redis is unavailable, enforcement **fails open** to node-local caps and buckets, and raises a metric and an alert.

### Anti-dropcatch and fairness

1. **Failed-create budget.** Count `domain:create` results of 2302 (object exists) per registrar and per family over a sliding window, and escalate: tarpit, then 2502, then temporary suspension of the login with an alert. Daily per-registrar counts are kept so that an excessive-activity fee can be added once the policy is published.
2. **Tarpitting before rejecting.** Response delay grows with the failure rate. This breaks tight loops without breaking legitimate clients.
3. **Family caps.** Dropcatchers operate many affiliated accreditations. Session and rate caps also apply to the corporate family, not only to each clID.
4. **Fair queueing on the create path.** A per-registrar concurrency limit stops one burst from starving others, and a per-node admission cap protects the database.
5. **Randomised release.** Names leaving pendingDelete are purged in random order, at an unpublished offset within a window.
6. **Check→create correlation.** Detect bursts of checks followed by an immediate create on the same name. This ships behind a flag and is enabled once we have data.

*Today (Phases 5a, 5b and 6a–6c, [ADR 0019](../adr/0019-epp-policies.md)):* policies are named sets of limits in the database, two built in (`default`, `probation`) and any number custom, assigned per registrar (no overrides), with registrar families assigned their own; every node reloads them with the credentials. At the hook between validation and dispatch, `epppolicy.Enforcer` applies, in order, the login's role (a `readonly` login cannot transform: 2201), the check cap (2306), the command rates, the failed-create budget and the daily create quota; session caps per registrar, login and family apply at login. The rates are GCRA buckets per (registrar, class) and (family, class) in Redis, taken together by one script, `check` costing a token per name: a command whose tokens are at most 1s away is held until then, one further away refused with 2306 and an `<extValue>` reason (`rate-limit; class=…; scope=…; retry-after-ms=…`), nothing taken; a session's 10th refusal within 10s is 2502 and closes it. The create quota (2308) counts only creates that succeed. Without Redis, buckets and quotas are kept per node (`epp_policy_store_degraded{store="rates"}`). The failed-create budget (anti-dropcatch measure 1) counts domain creates answered 2302 against those that created a domain, per registrar and family over 5 minutes in Redis; over budget, each create is a strike: the first 10 held 1s per strike, the next 10 closed (2502), the 21st suspends the login for 15 minutes (2502, its other sessions ended, logins refused with 2501, `epp_logins_suspended_total`); operators list suspensions (`GET /epp/suspensions`) and lift one early, which clears its strikes (`DELETE /registrars/{clid}/epp/logins/{login}/suspension`), and likewise lockouts (`GET /epp/lockouts`, `DELETE /registrars/{clid}/epp/logins/{login}/lockouts`). What the server decides on its own (lockouts, suspensions, sessions closed by the policy, the daily quota reached, certificates nearing expiry) is recorded as outbox events, once per change ([POLICY_REFERENCE.md § Events](POLICY_REFERENCE.md#events)); domain changes are written in one transaction with their events. Daily counts per registrar are kept in `epp_create_outcomes` for a future fee (`GET /registrars/{clid}/epp/create-outcomes`). Fair queueing (6b): each node runs at most `EPP_MAX_CREATES_IN_FLIGHT` domain creates at once, and when they queue a freed slot goes to the next registrar family (or registrar) in turn; a create with no slot within `EPP_CREATE_QUEUE_WAIT` is 2400. Randomised release (6c): the hourly purge waits a random offset within 45 minutes before it purges, and purges in a random order, both drawn by activities (`crypto/rand`) so the workflow stays deterministic; the earliest purge date follows from the RGP periods, but the moment of release cannot be known in advance. Check→create correlation is not scheduled. See [POLICY_REFERENCE.md § Policies](POLICY_REFERENCE.md#policies), [§ Command rates](POLICY_REFERENCE.md#command-rates) and [§ Failed creates](POLICY_REFERENCE.md#failed-creates).

## 6. Observability

- **Prometheus metrics:**
  - `epp_sessions_active{registrar,login,node}`
  - `epp_connections_total{outcome}`: accepted, or why a connection was refused or closed early (node cap, handshake cap, source address, source session cap, failed handshake, login timeout, draining)
  - `epp_logins_total{result}`
  - `epp_commands_total{registrar,command,object,code}`
  - `epp_command_duration_seconds`
  - `epp_frame_bytes`
  - `epp_policy_decisions_total{rule,action}`
  - `epp_logins_suspended_total{clid}`
  - `epp_client_cert_expiry_seconds{clid,login}`
  - `epp_policy_store_degraded{store}`
- **"Who is connected"** comes from the session registry through the admin API.
- **Alerts** cover cap saturation, failed-create spikes, lockout storms, certificate expiry and a degraded policy store.
- **Audit log** of every command and response, keyed by svTRID and clTRID, with `pw`, `newPW` and `authInfo` redacted. It is written durably (not telemetry, per INV-01) with configurable retention.
- **Structured `slog` only.**

*Today:* structured JSON `slog`, and `/metrics` on the ops port. The ops port serves `epp_connections_total` (including `rejected_source_ip`), `epp_sessions_active`, `epp_tls_handshakes_active`, `epp_logins_total`, `epp_login_failures_total{reason}`, `epp_client_cert_not_after_timestamp_seconds{clid,login}`, `epp_sessions_ended_total{reason}`, `epp_allowed_networks`, `epp_credentials_refreshed_timestamp_seconds`, `epp_credential_refresh_errors_total`, `epp_policy_store_degraded{store}` (lockout, sessions, rates, failed_creates), `epp_registrar_sessions{clid,login}`, `epp_session_registry_renewals_total{result}`, `epp_commands_total{clid,command,code}`, `epp_command_duration_seconds`, `epp_frame_bytes`, `epp_frames_rejected_total` (including `schema`), `epp_check_names`, `epp_policy_decisions_total{rule,action}`, `epp_policy_delay_seconds`, `epp_logins_suspended_total{clid}`, `epp_events_lost_total{event}`, `epp_creates_in_flight`, `epp_creates_waiting`, `epp_create_queue_wait_seconds`, `epp_create_queue_timeouts_total`, `epp_audit_errors_total{stage}`, `epp_server_cert_not_after_timestamp_seconds`, `epp_server_cert_reload_errors_total` and `epp_draining`. Who is connected, cluster-wide, is `GET /epp/sessions`. The audit log is the `epp_transactions` table, with redacted frames and configurable retention; there is no API to read it yet.

*Alerts and dashboards (Phase 7a):* [`prometheus/rules/epp.rules.yml`](../../prometheus/rules/epp.rules.yml) holds 21 alert rules in five groups (availability, registrars, stores, abuse, capacity), each linking to its section of the operator runbook, [RUNBOOK.md](RUNBOOK.md). Grafana provisions the *EPP server* dashboard ([`grafana/dashboards/epp.json`](../../grafana/dashboards/epp.json)) with the local stack. A test fails if a rule or a panel names a metric the server does not serve, or a rule links to a runbook section that does not exist; `make alerts-check` runs promtool over the rules and their unit tests.

---

## Conformance

ICANN's RST v2.0 StandardEPP catalogue is the acceptance test. The suite in `internal/interface/epp/rst_epp_test.go` mirrors it case by case ([ADR 0015](../adr/0015-rst-conformance-test-suites.md)). `make rst-epp` prints which requirements pass, which are pending and in which phase, and which are operational. Every phase below should move cases from pending to passing, and its PR should say which.

## Roadmap

Each phase is one or more PRs and can be shipped on its own.

| Phase | Scope | Status |
|---|---|---|
| 0 | This document, ADR 0013, policy reference skeleton. Server moved to `internal/interface/epp`. Typed config in `internal/config/epp.go`. `slog` throughout. One end-to-end TLS session test | **Done** |
| 1 | Server certificate from file with hot reload, PROXY protocol v2, per-node caps, session state machine, clTRID/svTRID, configurable frame size and XML hardening, graceful drain, ops port with base metrics, TLS integration test harness | **Done** |
| 2 | EPP logins with multiple passwords, registrar-level certificate pins and IP allowlists, all with the retire lifecycle and last-used tracking (domain, persistence, admin API). Real authentication. Lockout keyed on (login, IP). Credential-change notifications. Certificate-expiry metric | **Done**, except delivering change events to the technical contact |
| 3 | Lease-based distributed session registry (replaces the middleware limiter), recording the credential IDs each session used. Session caps, fail-open, admin list and kill, including kill-by-credential | **Done**, except the per-family cap, which moves to Phase 5 with families |
| 4a | Command pipeline: schema validation (ADR 0016), service negotiation at login, policy hook, in-process dispatch to application services, real domain check, audit log | **Done** |
| 4b | Domain info and create with sponsorship and accreditation checks (ADR 0006), host and contact existence, the nameserver cap, RGP (RFC 3915) statuses on info | **Done** |
| 4c | DNSSEC: DS records on the domain (validated, stored, published with the TLD's delegations, kept from escrow imports), RFC 5910 DS data on create and info, the accepted algorithms and digest types, and the DS cap | **Done**. RDAP and escrow export do not exist yet; they carry DS records when they are built |
| 4d | ROID repository ID from configuration (`ROID_REPOSITORY_ID`) instead of the code constant `APEX`: one per installation, appended to the stored number on read, recorded on first start and guarded against change; ROIDs always generated on create and import ([ADR 0017](../adr/0017-roid-repository-id.md)) | **Done**. Registering the ID with IANA is on the operator's RST checklist |
| 4e | Host commands (RFC 5732): check, info, create, update (addresses, client statuses, rename) and delete. Host objects belong to a registrar; only the sponsor of an internal host's superordinate domain creates or renames a host under it; only internal hosts have addresses, and they must be public unicast; a nameserver is not deleted, and an internal one keeps an address | **Done** |
| 4f | Contact commands (RFC 5733): check, info, create, update (statuses, partial postal addresses, phones, email, authorization information, disclosure) and delete. IDs unique in the registry; info, update and delete only for the sponsor; phone extensions refused, not stored; country codes checked against ISO 3166-1; a contact in use is not deleted | **Done** |
| 4g | Domain update (client statuses, nameservers, contacts and registrant, authorization information, DS records through `secDNS:update`), renew (current expiry date checked, maximum horizon, renew grace period) and delete (pendingDelete and the redemption period; refused while subordinate hosts exist). Every transform is written over the domain as read, with nameservers and DS records in one transaction | **Done**. RGP restore followed in 4i-2 |
| 4h-1 | RFC 9154 domain transfer codes: kept as salted SHA-256 hashes (NULL when unset, existing codes migrated), never returned, unset by an empty `<pw/>` or `<domain:null/>`, at least 128 bits of estimated entropy (2202), a limited `<domain:info>` for a non-sponsor with the right code (ADR 0006 amended), only whether a code is set in the admin API and UI | **Done**. Contact codes stay as they are until contact transfer |
| 4h-2 | Domain transfer (request, approve, reject, cancel, query) and the poll queue (req, ack); hosts under the domain move with it, external nameservers re-linked to the gaining registrar's hosts (created if missing), nameservers under other domains keep their links; contacts left in place; the code cleared on transfer; `transferPeriod`; a per-phase transfer lock that can be 0 and a pending transfer period | **Done**. RST epp-19 and epp-20 pass |
| 4i-1 | Transfer auto-approval at the end of the pending transfer period (`serverApproved`): the hourly `TransferApprovalLoop` workflow, poll messages to both registrars | **Done** |
| 4i-2 | RGP restore (RFC 3915) through `<domain:update>` with `<rgp:update>`: the request (pendingRestore, the EPP status still pendingDelete, a 7-day pending restore period) and the report (checked, kept on the event; the restore completes in the command, renewing until the expiry is in the future); two charges, the restore fee and the renewal; the `Restore` loop reverts lapsed requests instead of finalising; a per-phase pending restore period and an option to restore without a report; a poll message to the sponsor for a lapsed request; escrow imports start a deleted domain's RGP period in full, a pending restore's report due here; `xs:dateTime` and mixed content in the schema models | **Done** |
| 5a | Policy engine: named policies in the database (`default` and `probation` built in, custom ones), assigned per registrar; registrar families with their own policy and session cap; hot reload with the credentials; the `readonly` role enforced; the check cap and the registrar and login session caps moved from environment variables into the policies ([ADR 0019](../adr/0019-epp-policies.md)) | **Done** |
| 5b | Command rates: GCRA token buckets per (registrar, class) and (family, class) in Redis, `check` metered per name, held up to 1s, then refused (2306 with an `<extValue>` reason), then the session closed (2502) after 10 refusals in 10s, node-local buckets when Redis is down; the daily create quota (2308, successful creates only); rates and the quota are policy columns | **Done** |
| 6a | Anti-dropcatch: the failed-create budget per registrar and family (policy columns), escalated from a tarpit to closing the session to a 15-minute login suspension with an alert; daily create counts per registrar for a future fee, with an admin read | **Done** |
| 6b | Fair queueing on the create path: a per-node cap on domain creates in flight (`EPP_MAX_CREATES_IN_FLIGHT`), sized below the database pool; waiting creates let in one registrar family, or registrar, at a time in turn; 2400 after `EPP_CREATE_QUEUE_WAIT` | **Done** |
| 6c | Randomised release in `purgeLoop`: each scheduled run waits a random offset within its release window (45 minutes) and purges each batch in a random order, both drawn in activities so the workflow stays deterministic (INV-06) | **Done**. Check→create correlation (measure 6) is not scheduled: it waits for data |
| 7a | Alert rules (`prometheus/rules/epp.rules.yml`, with promtool unit tests), the Grafana *EPP server* dashboard, the operator runbook ([RUNBOOK.md](RUNBOOK.md)), and a test that keeps rules and panels to metrics the server serves | **Done** |
| 7b | Load and drop-time simulation (`cmd/tools/eppload`: `check`, `create` and `drop` scenarios with latency, result codes and refusal reasons, and who won each name in a drop); Go fuzz tests of the frame scanner and the whole command pipeline (`make fuzz-epp`) | **Done** |
| 7c | An OT&E run of ICANN's RST against a deployed environment | Planned: needs a deployment |
| 8a | Launch phases, the model ([ADR 0024](../adr/0024-launch-phases-and-epp-launch-extension.md) §1): `LaunchSettings` on a phase (mode, registration model, accepted marks), one rule for which phase governs a registration (`TLD.RegistrationContextAt`), the domain's registration phase, `PUT /tlds/{tld}/phases/{phase}/launch`; the admin API refuses an inactive or GA phase by name | **Done** (no EPP change yet) |
| 8b | `launch-1.0` over EPP for first-come phases ([ADR 0024](../adr/0024-launch-phases-and-epp-launch-extension.md) §2): the launch, mark, signedMark and XML Signature schemas pinned, the launch models (ADR 0016; a decoded signed mark and an inline mark are not modelled until 9b), the extURI in the greeting (RST epp-02/8 passes), `<launch:check type="avail">` answered in the plain `<domain:chkData>` under the phase named, `<domain:create>` with `<launch:create>` registering at once in a first-come launch phase; the claims and trademark check forms are 2102, and sunrise and claims phases, application phases, trademark evidence and `<launch:info>`/`update`/`delete` are 2306 until 8c and 9a–9c | **Done** |
| 8c | Applications: `<launch:create>` in an application phase (1001, a server-assigned `applicationID` in `<launch:creData>`), `<launch:info>`, `<launch:update>`, `<launch:delete>`; the `launch_applications` table with one open application per registrar, name and phase; a phase with applications keeps its registration model | **Done** |
| 8d | Allocation: admin API (`validate`, `allocate`, `reject`, under `registry:launch:admin`) registering the winner in the application's phase under the quote from filing and rejecting the rest in one transaction, with `<launch:infData>` poll messages to every applicant | **Done** |
| 8e | The admin UI: a launch phase's launch settings in the phase drawer and the create wizard (mode, model, marks), and the applications table with validate, allocate and reject for phases that collect applications; ADR 0024 accepted | **Done** |
| 9a | TMCH data ([ADR 0024](../adr/0024-launch-phases-and-epp-launch-extension.md) §4): the TMCH CA bundle, the SMD revocation list and the DNL list as platform-wide typed tables (`tmch_*`), each replaced whole with its outbox event by the `refresh-tmch` schedule (every `TMCH_REFRESH_INTERVAL`, 6h) from the feed in `TMCH_*`; freshness over `GET /tmch` and as `tmch_*` metrics on the admin API, alerts in `prometheus/rules/tmch.rules.yml`, runbook sections; `POST /tmch/refresh` by hand | **Done** |
| 9b | Rights protection, the model ([ADR 0026](../adr/0026-rights-protection-at-launch.md), decisions 1–9): the TLD's launch plan (basis, ruleset, sunrise type, claims window) and its self-check, claims as coverage rather than a launch mode, the sunrise-settles-first rule, `TrademarkRecord`, `SignedMark` and `ClaimsNotice` verification with a named refusal per step, the TMV CRL as a fourth TMCH set, `Registrar.TMCHTestedAt`; no change in behaviour | **Done.** In the domain layer: all nine decisions. The launch plan is stored on the TLD row and checked on every phase and plan write; claims is coverage (`TLD.ClaimsRequiredAt`, `TLD.ClaimsCoverageOf`) with the `claims` mode retired; a started sunrise is fixed; `ClaimsNotice.Verify`, `SignedMark.Verify` (the eight steps, on a mark an adapter has parsed), `TrademarkRecord`, the sunrise gate (`TLD.SunriseSettledFor`), `TMVRevocationList` and `Registrar.TMCHTestedAt` exist and nothing calls them yet. The TMV CRL is the fourth TMCH set: fetched from `TMCH_CRL_URL` by `refresh-tmch`, kept only if the stored CA bundle signed it and it is within its validity, stored in `tmch_crl_entries` with its issuer and `nextUpdate`, shown on `GET /tmch` and as `tmch_crl_next_update_timestamp_seconds`, with alerts two weeks before it expires and when it has. Trademark records and released-name coverage are stored (`trademark_records`, one per application or domain, kept when the domain is gone; `name_claims_coverage`, by name), each written in the caller's transaction; a registrar's TMCH test date is set and cleared under `/registrars/{clid}/tmch-tested` (`registry:policy:admin`) |
| 9c | Sunrise over EPP: signed-mark verification on `<launch:create>` and on applications, `includeMark` on `<launch:info>`, marks retained per phase; sunrise-mode phases stop answering 2306 | **Started.** Done: a signed mark file is read and its signature checked (`internal/infrastructure/tmch/smd.go`), proven against ICANN's test marks; a `<launch:create>` in a sunrise that registers at once carries one `<smd:encodedSignedMark>`, which the registry verifies for the name's label by the eight steps of RFC 9361 §5.2.2 against the stored TMCH data, and the domain is registered with its trademark record in one transaction (`DomainService.RegisterDomainOnMark`). Sunrise settles first is enforced where names are registered and allocated (`DomainService.sunriseSettled`): while a sunrise of a TLD with a launch plan is open, or has an application to decide, no other phase registers or allocates, except for the operator's own registrars, and an End-Date sunrise allocates nothing before it closes. To come: sunrise applications, `includeMark`, retention. A sunrise that collects applications still answers 2306 |
| 9d | Claims over EPP: `<launch:check type="claims">` from the stored DNL list, notice verification on `<launch:create>`, claims coverage enforced on every create of a listed name | Planned, after 9b |
| 9e | LORDN reporting: every sunrise and claims registration uploaded to the TMDB within 26 hours, the upload log read back, result codes onto the trademark record | Planned, after 9c and 9d |
| 9f | Launch plan API and admin UI: the plan, its findings and a timeline; the startup-information export | Planned |
| 9g | Observability: verification refusals by reason, reporting lag, list and CRL freshness; alerts and runbook sections | Planned |
| 9h | Self-documentation for registrars: a launch page per TLD, an SMD inspector showing each check, [POLICY_REFERENCE.md](POLICY_REFERENCE.md) rows for every refusal | Planned |
| 9i | Reserved-name release: the release action that starts a name's own 90 days of claims | Planned |
| 9j | Trademark disputes: `serverHold` on a TMCH invalidity notice, then restore or delete | Planned |
| 9k | Launch Programs and the operator allowance: the Qualified Launch Program with the Sunrise List, Approved Launch Programs, the 500-name count | Planned |
| 9l | Variant sets under claims: every label of a variant set checked against the DNL list | Planned |
| 9m | TMDB integration testing and the RST suite (ADR 0015) | Planned: needs the pilot environment |
