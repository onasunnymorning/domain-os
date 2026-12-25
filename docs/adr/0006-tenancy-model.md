# ADR 0006 — Tenancy model: two sides, two scopes, one enforcement layer

- **Status:** Accepted
- **Date:** 2026-08-25
- **Deciders:** Platform / Registry
- **Supersedes:** none (composes with ADR 0002)
- **Resolves:** `INV-02` in `docs/INVARIANTS.md`

## Context

`INV-02` ("tenant scope required on every executor call") was filed as a
**Class D contradiction**: the rule as written did not map onto the codebase,
and three parts of the code did incompatible things. One vertical slice (zone
slaving / serial drift) threaded a `tenantID string` through service, port and
SQL; the entire core registry surface — 25 service interfaces in
`internal/application/interfaces/` — threaded nothing; and the one place
tenant scope *was* enforced was also the one place a caller could choose their
own tenant, via a self-asserted `X-Tenant-ID` header with a `?tenant_id=` query
fallback.

That contradiction is not resolvable by picking one of the three. It is
resolvable by writing down what a tenant *is* here, which had never been
recorded.

### This is a two-sided marketplace

domain-os is Airbnb-shaped, and the two sides are not variations of one tenant
kind — they are different tenants with different keys:

- **Registry Operators are the supply side.** They own TLDs.
  `RegistryOperator.RyID` (`pkg/domain/entities/registryOperator.go:18`) →
  `TLD.RyID` (`pkg/domain/entities/tld.go:49`) → `Domain.TLDName`
  (`pkg/domain/entities/domain.go:62`). Note what this chain does *not* do:
  `RyID` is never denormalized below TLD, so reassigning a TLD to a different
  operator is a one-row update.
- **Registrars are the consumer side.** They consume TLDs, sponsor domains, and
  create the contacts and hosts used on them. Later, registrar *groups*
  (as a grouping these are the platform-wide registrar families of
  [ADR 0025](0025-registrar-families.md); a group as a *tenant* is still later).

**Consumer-side tenancy already exists in the schema, and it is called
sponsorship.** `ClID` on `Domain` (`domain.go:59`), `Contact`
(`contact.go:66`), and `Host` (`host.go:42`) is not denormalization to be
regretted — it is ownership, mandated by the registry/EPP data model. Registrar
scoping therefore needs **zero schema change**.

This dissolves the trap that an operator-only reading of tenancy runs into.
Contacts and hosts have no TLD, so they cannot be scoped through the TLD join,
and adding an operator column to them would be exactly the denormalization the
supply chain avoids. Under the two-sided model the question does not arise:
their tenant is the sponsoring registrar. What remains is a *visibility*
question — whether an operator can read registrar-sponsored contact data
through domains in their TLDs — and that is policy, not schema.

**Accreditation is the bridge between the two sides**: registrar ⋈ TLD (⋈
operator via `TLD.RyID`) — `internal/application/services/accreditation_service.go:40`,
`Registrar.TLDs`.

### The launch state, and why the timing is lucky

Today there is **one operator**, and every admin-API caller presents the same
shared root token (`cmd/api/ry-admin/ryAdminAPI.go:91`). Enforcement machinery
would currently protect nothing from nobody.

But the EPP server already authenticates per registrar: `registrarIDKey` is
stamped into the session context at `cmd/epp/eppServer.go:319`, using the typed
context-key idiom (`eppServer.go:28`). And it implements only greeting, login,
logout, and domain-check (`eppServer.go:100-118`; contact-info is commented
out). The session's registrar identity is used **only for rate limiting**.

**The transactional verbs do not exist yet.** That is the whole reason to write
this ADR now: the invariant that governs those verbs can be established
*before* the surface it governs is built, which is the only time establishing
it is free.

The read side is likewise pre-fitted: `ListDomainsFilter` already carries both
scope hooks — `TldEquals` (operator side) and `ClidEquals` (registrar side) —
at `pkg/domain/queries/listDomainsFilter.go:16,18` (moved there from
`internal/application/queries` by #399; the hooks themselves are unchanged).

### Relationship to ADR 0002

ADR 0002 (Proposed) defines typed principals (`user` / `service` / `schedule`)
and names attribute rules as its escalation path. This ADR composes with it
rather than competing: registrar EPP sessions and operator API principals
become two principal flavours that *carry scope*. When ADR 0002's Auth0 work
lands, the tenant claim rides the same token, and the "only TLDs they operate"
attribute rule it anticipates is exactly the operator scope defined here.

## Decision

### The gold standard

1. **Two tenant kinds, one per side of the marketplace.**
   - **Operator scope (`RyID`)** — administrative plane. Sees their TLDs and
     everything within them, *derived via the TLD join*, never via
     denormalized columns.
   - **Registrar scope (`ClID`)** — transactional plane (EPP, future registrar
     portal). Sees and manages **only objects they sponsor**; the sponsorship
     columns are the enforcement key. Accreditation gates which TLDs they may
     transact in.
   - **Staff/global is an explicit third kind**, not the absence of a filter.
     "No scope" must never be spelled the same way as "all scopes".
     First implemented as `entities.PlatformScope` for the escrow key registry
     ([ADR-0009](0009-escrow-parties-keys-arrangements.md)); its zero value is
     invalid, and it sees only platform-owned records, never into operators.
2. **Scope is a claim on the authenticated principal** — an Auth0 claim or an
   EPP login — never a caller-supplied header or parameter.
3. **Tenant-scoped service methods are `(ctx, scope, ...)`** — ctx first, scope
   second, typed, never optional, never ambient (never fished out of
   `context.Context`).
4. **Enforcement lives in repository SQL.** Operator side: `WHERE tld.ry_id = ?`
   (join). Registrar side: `WHERE clid = ?` (sponsorship). A service that
   filters in Go is a service that will one day forget to.
5. **Every EPP transactional verb checks sponsorship — or accreditation, for
   creates — in the command layer.** Info / update / delete / transfer: the
   object's sponsor must equal the session registrar, EPP result code `2201`
   (authorization error) on mismatch. Create: the session registrar must be
   accredited for the TLD. This rule is established now, before those verbs are
   written.
   *Amended 2026-10-22:* a domain `<info>` from a registrar that gives the
   domain's transfer code is the one exception; see Amendments.
6. **Cross-side visibility is an explicit policy decision, deferred.** Whether
   an operator may read registrar-sponsored contact data through domains in
   their TLDs is undecided until a real second tenant exists on either side.
   Deferred means undecided, not permitted.
7. **Registrar groups (later) are a set of registrar ClIDs** — an
   admin/reporting concept resolved to the ClID set at scope-derivation time.
   Enforcement stays at ClID granularity. No schema change and no signature
   change is anticipated for groups.

### What ships in this pass

Deliberately not a service-surface migration. Decisions are cheap now and
expensive later; enforcement is the reverse — it scales in value with tenant
count, and today the count is one. So this pass ships the decision plus the
guardrails that keep the second tenant, on either side, a ratchet rather than a
rewrite:

- **`pkg/domain/entities/scope.go`** — `OperatorID` and `RegistrarClID`, both
  `ClIDType`-shaped, both **distinct defined types, not aliases**, with
  constructors that reuse `NewClIDType` validation. Being distinct is the point:
  an operator scope, a registrar scope, and a plain object ClID are three
  different meanings wearing the same shape, and the compiler is the cheapest
  place to keep them apart. `RegistrarClID` is defined and documented but not
  yet threaded — it exists so the EPP buildout starts typed.
- **`internal/interface/rest/tenant.go`** — `OperatorScopeFromRequest`, the
  single admin-plane derivation point.
- **The zone-slaving slice converts `tenantID string` → `entities.OperatorID`
  end to end**: application interface, service, port, Postgres adapter,
  Temporal params, activities, and controller. It is the template slice, so it
  is the one that must exhibit the target shape.

Nothing else moves. The core registry service surface is untouched, and no EPP
code is written — there, the invariant, not the implementation, is this pass's
deliverable.

### Guardrails

These are the rules a reviewer can cite, and the reason this ADR is worth more
than the code it ships with.

1. **Never denormalize `RyID` below TLD.** It keeps TLD→operator reassignment a
   one-row update, and it keeps the operator scope honest — derived, not
   copied.
2. **Never add operator-tenant columns to registrar-sponsored data.**
   Sponsorship (`ClID`) *is* the consumer-side tenancy key; accreditation is
   the bridge to the operator side. A `ry_id` column on `contacts` is the
   canonical wrong answer to a question this model has already answered.
3. **No EPP transactional verb ships without its sponsorship/accreditation
   check.** The check is part of the verb's definition of done, and it belongs
   in the command layer, not in a middleware that a future verb can forget to
   register.
4. **New tenant-aware code copies the zone-slaving signature shape** with the
   typed scope: `(ctx, scope entities.OperatorID, ...)` down to SQL.
5. **One derivation point per plane.** Admin API: reads of `X-Tenant-ID` are
   confined to `OperatorScopeFromRequest` — root-asserted for now, replaced by
   the Auth0 claim later, one function either way. EPP: scope comes only from
   the authenticated session key, never from command XML.
6. **Scope is a parameter, not context state.** Passing it through
   `context.Context` makes it optional at every call site and invisible in every
   signature, which is how the core surface ended up with no scope at all.

### Noted limitations

- **Events carry no tenant.** `entities.Event` has no scope field; tenant
  attribution for audit is derived at query time from the object referenced.
  Accepted — adding a scope column to the event stream would create a second
  copy of the tenancy key, which guardrail 1 exists to prevent.
- **The workflow launchpad supplies operator scope as a launch parameter**
  (`internal/interface/rest/workflow_controller.go`, `serial-drift` case)
  rather than deriving it from the caller. This is a second self-asserted
  source. It is now typed and validated, so an unusable scope is rejected
  before a schedule is created against it, but it is not yet a claim. Closing
  it is part of the Auth0 tenant-claim work.
- **`askg`'s `CallerScope`** (`internal/askg/result.go:62`) is a `UserID`, not a
  tenant, and is not threaded into tool execution. It is out of scope here and
  remains as `INV-02` described it.
- **The sFTP escrow intake takes operator scope from an object key**
  (`internal/application/activities/escrow_intake.go`). It does not come from a
  request principal. The `<RyID>` segment of `sftp/inbox/<RyID>/<tld>/` counts
  as an authenticated intake context, because the infrastructure gives the
  operator no way to choose it:
  - SFTPGo chroots each sFTP account to its own prefix;
  - each account writes as a per-operator IAM role;
  - the escrow bucket policy denies a write under that prefix to every other
    principal (alpaca-infra `docs/sftp-intake.md`).

  The scope is then used like any other: typed with `entities.NewOperatorID`,
  passed as a parameter, and re-checked by `BindDeposit` against TLD ownership.
  This rests on infrastructure this repository does not control. If those
  fences change, this source of scope must be re-examined.

## Explicitly deferred

Listed so that "not done" is on the record rather than inferred:

- Threading scope through the core registry services.
- SQL enforcement outside the zone-slaving slice.
- The Auth0 tenant claim (lands with ADR 0002).
- Operator ↔ registrar cross-visibility policy.
- Registrar groups.
- Row-level security and per-tenant encryption keys.
- EPP verb implementation (the *rule* for those verbs is decided here; the
  verbs are not).

## Consequences

**Easier:**

- The second tenant on either side is an additive change. The operator side has
  a signature shape and an enforcement layer to copy; the registrar side has a
  key that already exists in the schema.
- EPP verbs get their authorization requirement at design time instead of in a
  retrofit after the first cross-registrar data leak.
- Review has something to cite. "This violates ADR-0006 guardrail 2" is a link,
  not an argument.

**Harder:**

- Two scope types mean explicit conversions where a bare string used to flow.
  That friction is the mechanism, not a side effect.
- Every new tenant-aware method now owes a decision about which plane it is on.
  There is no default, by design — staff/global is a third explicit kind.

**Behaviour changes in this pass:**

- The `?tenant_id=` query-parameter fallback on `/zone-slavings*` is **removed**;
  the `X-Tenant-ID` header is the only source. The frontend already sends the
  header (`frontend/lib/api/zone-slavings.ts`), so no client change is needed.
- The operator scope is now validated as a `ClIDType` (3–16 ASCII characters)
  rather than merely non-empty, on both `/zone-slavings*` and the `serial-drift`
  launchpad path. Since the value is a `RegistryOperator.RyID` — itself a
  `ClIDType` — every legitimate value already passes.

## Amendments

### 2026-10-22: transfer codes and transfers (EPP Phase 4h)

**A correct transfer code shows a limited view to a non-sponsor.** RFC 9154
§5.3 lets a registrar that does not sponsor a domain check a transfer code with
`<domain:info>` before requesting the transfer. The registry follows it:

| The non-sponsor gives | Answer |
|---|---|
| No code | `2201`, as rule 5 says |
| The domain's code | `1000` with name, ROID, statuses, sponsor, crDate and exDate only: no contacts, nameservers, subordinate hosts, authorization information or extensions |
| A wrong code, or any code when none is set | `2202` |

The code is the registrant's consent, given to the registrar they chose, so
the view is the exception that consent covers and no more. It is decided in the
service (`EPPDomainService.Info`), not the handler, so the scope check and the
exception sit together. The code is checked against a salted hash
(`entities.AuthInfoHash`), and a wrong one is not told apart from an unset one.
Contacts and hosts have no such exception: their `<info>` stays sponsor-only.

**On a transfer, sponsorship moves with the domain, not with what it refers
to** (built in Phase 4h-2; the process is in `entities.DomainTransfer`):

- *Hosts* are per registrar, and a host belongs to its superordinate domain's
  sponsor (RFC 5732 §1.1). So, by where each nameserver lives:
  - the losing registrar's hosts **under the transferred domain** move with
    it to the gaining registrar, addresses and all, and other domains that use
    them keep using them;
  - an **external** nameserver is re-linked to the gaining registrar's host of
    the same name, created for it where missing; the losing registrar's stays;
  - a nameserver **under another domain of the registry** keeps its link. Only
    that domain's sponsor may hold a host under it (Phase 4e, RST epp-25 to
    27), and a copy would publish a second, diverging set of glue. Refined
    while building 4h-2: the plan had been to copy every nameserver.
    *Amended 2026-12-24:* a copy is allowed and yields no glue, and the
    transfer now gives the gaining registrar its own host of every
    nameserver. The three bullets above are superseded by "one host model"
    below.

  Hosts the losing registrar no longer uses stay its own; orphan cleanup is
  deferred.
- *Contacts* stay where they are: the domain keeps referring to the same
  contact objects, still sponsored by the losing registrar. The gaining
  registrar cannot `<info>` or `<update>` them (`2201`); it replaces them with
  its own, and the transfer's poll message says so. Copying them was rejected:
  it would duplicate registrant data the industry is moving away from holding.
  **Superseded by the amendment of 2026-12-25**: the contacts in mandatory
  roles are copied to the gaining registrar and the other roles are cleared.

### 2026-10-26: the public read plane (RDAP)

RDAP ([ADR 0020](0020-rdap-server-architecture.md)) is a third plane, alongside
the operator and registrar planes. **It is public and has no scope.** An
anonymous requester is not a tenant, and `PlatformScope` does not stand in for
one. What the plane may show is decided by publication policies that hang off
the TLD ([ADR 0021](0021-rdap-publication-and-redaction.md)). They belong to
the operator side and are reached through `TLD.RyID`, as guardrail 1 requires.
Contacts and hosts still have no TLD (guardrail 2). So a contact is served only
inside a domain's response, under that domain's TLD's policy, and never by a
direct lookup.

This does not settle rule 6. RDAP serves only what a TLD's policy publishes to
everyone, which is not one tenant reading another's data. A future
authenticated RDAP tier gives fields through grants (ADR 0021 decision 6),
and its requester scope will come from a claim on the authenticated principal
(rule 2), never from a header.

### 2026-12-24: one host model, glue restricted

Decided when a deposit of 3.4 million domains from a registry that keeps one
shared host object per name was imported: 104,090 hosts, nearly all under one
registrar, and 7.6 million links from a domain to a host of another sponsor.

**There is one host model, with no exception for where a host's name lies.** A
registrar's domains use that registrar's host objects only, and a registrar
may hold a host object of any name, a name under a domain another registrar
sponsors included. The amendment of 2026-10-22 made that case different: one
object, the superordinate domain's sponsor's, shared by link. Two kinds of
host, one per registrar and one shared, is a distinction every later change
to hosts has to remember, and the reason given for it, that a copy would
publish a second set of glue, falls away once glue is restricted:

**Glue is published only from the host object of the superordinate domain's
sponsor.** A host's addresses go into the zone only when the host is held by
the sponsor of the registered name it is at or below, and a delegated domain
uses it. A domain's nameservers are its sponsor's host objects, so another
registrar's host of the same name is a nameserver of that registrar's domains
only: it names a nameserver and publishes no address.

**A registrar's host under another registrar's domain holds no addresses.**
It cannot yield glue, and EPP does not let its registrar create it with
addresses (RST epp-25 and epp-26 require that refusal). Stored addresses would
be shown and never published, and would go stale when the superordinate
domain's sponsor changes its own.

**A host under a TLD this registry serves, with no registered domain above
it, holds no addresses.** Nothing delegates to it, so its addresses would be
records in the zone that no domain accounts for, and a way for a registrar to
put arbitrary A and AAAA records there.

**What an import leaves is what the registry needs, whatever the deposit
holds.** A host no domain of its own registrar uses is not imported, whatever
the deposit says of its status.

What follows it today, and what does not:

- **The escrow import follows it.** Every registrar with a domain that uses a
  name gets its own host of that name, and no other host is imported. A
  registrar's host under another registrar's domain is imported without
  addresses. After linking, every host a domain of the TLD uses is marked
  linked, and in-bailiwick as the domain repository marks it, so the stored
  flags say what the links say. The gate refuses a link to another sponsor's
  host, a staged host nobody uses, and a host with addresses and no
  superordinate domain
  (`internal/application/activities/escrow_import_hosts.go`,
  `DirectDBImporter.ReconcileHostFlags`).
- **Glue selection follows it.** `GetActiveDomainGlue` decides by name and
  by sponsor, not by the stored `in_bailiwick` flag: a host under the TLD,
  held by the sponsor of the registered name it is at or below, when that
  name is delegated and a delegated domain uses the host. That is wider than
  "a nameserver of the domain directly above it" in one way: a sponsor's
  host under its own domain yields glue when any of that sponsor's delegated
  domains uses it, the domain above it or another. No other registrar's
  host yields any.
- **The transfer follows it.** After an approval every nameserver of the
  transferred domain is a host object of the gaining registrar, and no domain
  the losing registrar keeps is left on a host the gaining registrar holds.
  `entities.PlanTransferHosts` decides it name by name, and the Postgres and
  in-memory stores both write what it decides:
  - *A nameserver outside the transferred domain*, under another domain of
    the registry or external: the gaining registrar's host of that name,
    used if it holds one and created without addresses if not. No address is
    copied. The losing registrar's host is left as it is.
  - *A host at or under the transferred domain* goes with the domain, whether
    the domain uses it or not, because its addresses are the domain's glue.
    If no other domain uses it and the gaining registrar has no host of that
    name, the object itself moves, with its ROID and addresses. If another
    domain uses it, the losing registrar keeps the object for those domains,
    without its addresses, and the addresses go to the gaining registrar's
    host of that name: one it already holds (whatever it held is replaced) or
    a new one.
  - *The losing registrar's other domains* therefore keep their links, to an
    object that is still the losing registrar's and now holds no addresses.
    Their NS records do not change. Moving the object and re-linking those
    domains to a new one was rejected: a registrar that transfers away the
    domain its nameservers live under may have any number of domains on
    them, and that is unbounded work inside one approval. The cost of the
    choice is that the host that carries the glue gets a new ROID in that
    case.

  The losing registrar is told which of its hosts lost their addresses: when
  the registry approves the transfer, its poll message names them
  (`entities.AddTransferHostNote`, added inside the write, where the plan is
  made, so both stores say the same). The hosts named are those an address
  was taken from, not every host the plan kept: a host that had none lost
  none. When the losing registrar approves the transfer itself it gets no
  poll message, for this as for anything else it did itself; it can read its
  hosts with `<host:info>`.

  A transfer is never refused because of the hosts it finds. What it leaves
  behind is deferred with orphan cleanup, as before: a losing registrar's
  host no domain uses any more, including one stripped of its addresses.
  Links that an earlier transfer or import left across sponsors are not
  repaired by a later transfer of another domain; a one-off check for them is
  not built.
- **`<domain:create>` follows it.** A create links the hosts it names only
  as it checked them. The write locks each host, after the domain's row and
  in ROID order, as `<domain:update>` and an approval do, and refuses a host
  whose version or sponsor changed since the check
  (`DomainRepository.Create`, `entities.ErrDomainChanged`); the command is
  then checked again. Before this a create by the losing registrar, naming a
  host under a domain whose transfer was approved in the same instant, could
  link a host that had just become the gaining registrar's: a link across
  sponsors that nothing repairs. Now either the approval commits first and
  the create is refused, then answered "no such host", or the create commits
  first and the approval finds the host used by another domain and leaves it
  with the losing registrar, without its addresses. The link also advances
  the host's version, as an update's does, so a host delete that read the
  host before it was linked is refused too. The in-memory store reads the
  host and links it under one lock, so it needed no change.
- **EPP still refuses a host under another registrar's domain**, created or
  renamed into it, with or without addresses (`EPPHostService`), and still
  refuses to rename a host other sponsors' domains use (RST epp-23). That has
  to stay. RST epp-25 requires a create with addresses to be refused, and
  says of a create without addresses that, if it succeeds, the host must be
  sponsored by the superordinate domain's sponsor, which a registrar's own
  host is not; epp-26 and epp-27 pass on the same refusal. So with hosts per
  registrar the only answer that passes is the refusal, and this amendment
  breaks none of those cases. The consequence is deliberate and has to be
  known: a registrar can use a nameserver under another registrar's domain
  only through a host an import or a transfer gave it. It can keep, use and
  delete that host; it cannot create it, and cannot create it again once it
  is deleted.
- **EPP `<update>` follows it.** An address added to a host whose
  superordinate domain the host's registrar does not sponsor, another
  registrar's domain or a name that is not registered, is refused
  (`entities.ErrEPPHostAddressNotSponsor`, 2306). Such a host is not asked to
  keep an address when it is a nameserver, since it yields no glue, so its
  holder can change its statuses, and can remove an address an older write
  left on it. A host under the registrar's own domain behaves as before.

### 2026-12-25: contacts on a transfer

This replaces the contact rule of the amendment of 2026-10-22 ("contacts stay
where they are"). Accepted and built.

**Why.** The amendment of 2026-12-24 removed the last case where a
registrar's domain uses another registrar's host. That left a transferred
domain's contacts as the only objects it referred to that its sponsor did not
hold, with these effects:

- The gaining registrar got 2201 on `<contact:info>` and `<contact:update>`
  for the contacts of its own domain, and was told by poll message to replace
  them.
- Until it did, the losing registrar could still update the contact, and
  RDAP reads that contact for the domain's response. The registrar that lost
  the domain decided what was published for it.
- The losing registrar could not delete the contact while the domain
  referred to it (`ErrEPPContactLinked`), so it kept data on a customer it
  had lost for as long as the gaining registrar did nothing.

**The rule.** After an approved transfer the domain refers only to contacts
the gaining registrar holds. `entities.Domain.PlanTransferContacts` decides
it, in the TLD's current GA phase, from the sponsor of each contact the
domain refers to:

1. Another registrar's contact **in a role the phase's `ContactDataPolicy`
   makes mandatory** is copied to the gaining registrar, and the domain
   refers to the copy. A contact in two mandatory roles is copied once.
2. **Every other role is cleared**, optional or prohibited.
3. A contact the gaining registrar already holds stays, in any role the
   policy does not prohibit. That is a domain coming back to a registrar
   whose contacts it still names.
4. A role whose contact is not stored is cleared, and a mandatory role the
   domain has no contact in stays empty. A transfer is never refused because
   of the contacts it finds.
5. The losing registrar's contacts are not changed. The domain no longer
   refers to them, so the losing registrar can delete them.

**What a copy is** (`entities.Contact.TransferCopy`). The source's postal
data, voice, fax, email and disclosure preferences as the approval finds
them, sponsored and created by the gaining registrar at the approval. Its
own:

- **ID**: `RY-` and the copy's ROID number in base 36
  (`entities.NewTransferContactID`). A contact ID is unique across the
  registry, so the copy cannot keep the source's. If a registrar already
  holds that ID, the approval is not written and is planned again under
  another.
- **Authorization code**: a new one the registry generates, never the
  source's. A contact cannot be updated without a valid code, so the copy
  cannot have none.
- **Statuses**: the registry's own prohibitions on the source are kept. No
  client status, and nothing refers back to the source.

The copies are written in the approval's transaction, before the domain's
row. The Postgres repository and the in-memory store both write what the
plan decides. The gaining registrar's poll message names each copy by role
and the roles cleared; the losing registrar's message says nothing of them.

**What was not chosen.**

| | Stay, the gaining registrar replaces them (2026-10-22) | Copy the mandatory roles (chosen) | Move to the gaining registrar |
|---|---|---|---|
| Tenancy | The domain refers to another tenant's contacts | A domain's contacts are its sponsor's | Breaks the losing registrar's other domains that use the same contact |
| RFC 5731 and 5733 | Conforms: a domain transfer says nothing about contacts | Conforms: the copies are new objects | RFC 5733 moves a contact by `<contact:transfer>` with the contact's own authorization, not as a side effect |
| Personal data | Nothing crosses tenants; the losing registrar keeps the record | The registry gives the gaining registrar what it holds about the registrant who chose that registrar | As the copy, with none left behind |
| RDAP | Publishes what the losing registrar last wrote | Publishes what the sponsor can correct | As the copy |

- **Not moved.** A contact is commonly used by many domains. Moving it
  leaves the losing registrar's other domains referring to the gaining
  registrar's object.
- **Not every role.** The registry cannot tell a registrant's own data from
  a handle the losing registrar or its reseller put on the domain: its
  support desk as the technical contact, its billing handle, its privacy
  service. Limiting the copy to mandatory roles does not remove that, since
  a mandatory technical contact can be such a handle, but it bounds it to
  what the domain cannot be without.
- **The objection of 2026-10-22 stands in part.** Copying does make one more
  record of the registrant. Against that, the old rule left the losing
  registrar's record linked and published indefinitely, and the gaining
  registrar added its own anyway.

**A TLD that must not hand contact data to the gaining registrar** makes the
contact roles optional or prohibited in its GA phase. Nothing is then
copied: the roles are cleared and the gaining registrar sets its own.

**Left open.**

- Domains transferred before this keep the losing registrar's contacts.
  Nothing repairs them.
- A registrar may create a contact whose ID begins with `RY-`. Nothing
  reserves the prefix; a clash only makes an approval plan again.
- No `contact.created` event is published for a copy; the
  `domain.transferred` event carries the domain as written, with the new
  IDs.
- `<contact:transfer>` (RFC 5733 §3.2.4) is still not implemented.

## Action Items

1. [ ] EPP transactional verbs enforce sponsorship/accreditation in the command
       layer. Open this as an issue on the "Architectural invariants" board so
       the rule lives where the EPP buildout works from, not only in this
       document.
2. [ ] Replace the root-asserted `X-Tenant-ID` read in
       `OperatorScopeFromRequest` with the Auth0 tenant claim, alongside ADR
       0002.
3. [ ] Derive the `serial-drift` launchpad's operator scope from the caller
       instead of the request body.
4. [ ] Decide operator ↔ registrar cross-visibility policy when a second tenant
       exists on either side.
5. [x] One host model (amendment of 2026-12-24): give the gaining registrar its
       own host of a nameserver under another domain on transfer; refuse
       addresses on a registrar's host under another registrar's domain in
       EPP `<update>`. Done: `entities.PlanTransferHosts`,
       `EPPHostService.update`. Also done: the losing registrar's poll
       message names its hosts that lost their addresses
       (`entities.AddTransferHostNote`), and `<domain:create>` locks the
       hosts it links (`DomainRepository.Create`).
6. [ ] One host model, left open: a check for cross-sponsor links and
       addresses that earlier transfers left in a live database; cleanup of
       hosts no domain uses.
7. [x] Contacts on a transfer (amendment of 2026-12-25): copy the contacts in
       mandatory roles to the gaining registrar, clear the others. Done:
       `entities.Domain.PlanTransferContacts`, `entities.Contact.TransferCopy`.
