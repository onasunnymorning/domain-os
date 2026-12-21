# ADR 0028 — The IANA list is a directory; a registrar exists on demand and connects later

- **Status:** Accepted
- **Date:** 2026-12-21
- **Deciders:** Platform / Registry
- **Relates to:** [ADR 0027](0027-ecosystem-reference-data.md) (the IANA registrar list is fetched as a reference source), [ADR 0018](0018-where-configuration-lives.md) (where the new settings go), [ADR 0010](0010-database-migrations.md) (the migration), [ADR 0013](0013-epp-server-architecture.md) and [ADR 0014](0014-epp-credential-rotation.md) (who may log in over EPP), [ADR 0025](0025-registrar-families.md) (families group the registrars that exist here)

## Context

IANA publishes every registrar ICANN has accredited: about 4,500 records, some 3,300 of them accredited today. Until this ADR the first run of `SyncRegistrarsWorkflow` turned each of them into a platform registrar, enriched from a static CSV, and every later run copied IANA's status onto the platform's.

Three things are wrong with that.

- **Almost none of those registrars will ever connect.** A registry onboards the registrars it reaches out to and the ones that ask. The rest are rows that every list, report and family suggestion has to step around.
- **A registrar that exists says nothing about whether it is connected.** `Status` (ok, readonly, terminated) and `IANAStatus` do not record whether anyone holds credentials.
- **A fetched file changes what a registrar may do.** IANA's status is copied to the platform's, so a wrong or truncated file can stop registrars from transacting, and a genuine termination locks a registrar out without anyone having decided where its domains go ([INV-05](../INVARIANTS.md#inv-05--records-are-never-created-against-a-truncated-or-unreconciled-dataset), violation 4).

A fourth need comes from migrations. An escrow deposit names the sponsoring registrar of every domain. Moving a TLD onto the platform cannot wait until each of those registrars has been onboarded, so a registrar must be able to hold domains before anyone at that registrar can log in.

The platform carries no traffic yet, so this ADR changes the model without keeping the old behaviour alive beside it.

## Decision

1. **The IANA list is a directory.** `iana_registrars` is reference data: fetched from IANA, replaced whole, written by nothing else. It is the list of registrars that *could* be connected, and it is shown as that.

2. **A registrar exists because something needed it.** Nothing creates registrars in bulk. One operation, *provision from the directory by IANA ID*, creates a platform registrar from its directory entry. It is idempotent (a second call returns the registrar that exists), goes through the registrar service like any creation (validation, [INV-08](../INVARIANTS.md#inv-08--business-validation-lives-in-entity-constructors-not-at-the-edge); an event through the outbox, [INV-01](../INVARIANTS.md#inv-01--the-event-outbox-is-the-path-of-record-telemetry-is-never-load-bearing)), and has three callers:
   - an operator who onboards a registrar from the directory;
   - the escrow import, for a sponsor in the deposit that is in the directory and not yet on the platform;
   - a bulk transfer, for a gaining registrar that is not yet on the platform.

3. **A registrar without an IANA ID is created as before.** ccTLD and brand-TLD customers need not be accredited by ICANN, so the link to the directory is optional. The reserved IDs 9995 to 9999 (the registry's own and test registrars) are seeded explicitly, not taken from the list.

4. **A registrar has a connection state**, separate from `Status` and from `IANAStatus`:

   | State | Means | May |
   |---|---|---|
   | `provisioned` | A sponsor of record. No users, no EPP credentials, no policy assignment. | Hold domains; appear in RDAP and in escrow. |
   | `onboarding` | Contacts, credentials, accreditation per TLD and policy are being set up. | The same. |
   | `connected` | Onboarding is complete. | Log in over EPP and transact. |

   A login over EPP is refused unless the registrar is `connected`. Provisioning from the directory yields `provisioned`.

5. **A registrar that is not connected is treated in the registrant's favour, within bounds.**
   - *Auto-renewal* continues, the charge accruing to the registrar, for a limited time after provisioning and up to a number of renewals. Past either bound a renewal is held, and an event and an alert are raised, so that no domain expires unnoticed. The bounds are business settings in a typed table (ADR 0018); proposed defaults are 90 days and 500 renewals for one registrar. The platform keeps no account or balance for any registrar: a charge is the quote on a billable lifecycle event (`domain.auto_renewed` here), which billing reads downstream. A registrar that is not connected accrues in exactly that way, so nothing new records the charge, and what it owes at onboarding is those events. (An earlier draft pointed at [ADR 0002](0002-granular-access-control-and-accounting.md) for this; that ADR's accounting is the audit trail of the admin API, not money.)
   - *Poll messages* are queued from the day the registrar is provisioned and read once it connects. The queue's depth is a metric for each registrar, a threshold raises an event, and the EPP runbook says what to do about it. The metric is for monitoring only (INV-01).
   - *A transfer request for one of its domains* is approved at the end of the pending period by the existing `transfer-approval-loop`, since nobody can answer it. This is the intended outcome, not an accident of nobody being there.

6. **A migration with sponsors that are not connected is an informed decision.** The aim is that every sponsor is connected before migration day. The migration's QA report lists each sponsor that is not connected and each registrar the import provisioned, and going ahead with any of them needs an explicit acknowledgement in the migration project. An IANA ID that is in neither the platform nor the directory still fails the gate.

7. **The daily job reconciles; it does not create and it does not lock.** It refreshes the directory, guarded against an empty or shrunken file, and then compares each platform registrar that has an IANA ID with its directory entry:
   - `IANAStatus` is updated: it records what the source says.
   - `Status` is never changed by the job.
   - A changed name becomes a proposed change for an operator to accept.
   - A new termination raises an event and opens a termination case (decision 8).

   A registrar whose accreditation was terminated can therefore still transact until an operator acts. That was accepted: the alternative locks registrars out on the strength of a fetched file.

8. **A termination opens a case, and the case is closed when its domains have landed.**
   1. IANA's status becomes Terminated for a platform registrar. `RegistrarAccreditationTerminated` is raised through the outbox and a case is opened with the number of gTLD domains the registrar sponsors in each TLD. Nothing is locked and nothing moves.
   2. The case waits for a destination. ICANN names the gaining registrar on its [bulk transfers page](https://www.icann.org/en/contracted-parties/accredited-registrars/resources/bulk-transfers), sometimes a different one for different TLDs.
   3. An operator holding `registry:platform:admin` records the gaining registrar, for all the TLDs or for each set of them. `RegistrarTerminationDestinationSet` is raised, and the gaining registrar is provisioned from the directory if it is not on the platform.
   4. The domains are moved by the bulk-transfer workflow, which reconciles what it moved against the counts of step 1 and closes the case.

   The case covers gTLD domains. What happens to a terminated registrar's ccTLD domains is the operator's decision.

9. **The first sync, its CSV and its commands are removed.** With no bulk creation there is no bootstrap mode: `initdata/icannRegistrarList.csv`, the package that reads it, the commands that build registrars from it and the `init-sync-registrars` run go. Contact details are collected when a registrar is onboarded.

### Deferred

- **The bulk-transfer workflow** ([#577](https://github.com/onasunnymorning/domain-os/issues/577)). It is a workflow of its own, started from `RegistrarTerminationDestinationSet`, with an approval step by a holder of `registry:platform:admin`, a dry run that reports the same counts as the real run, the move of sponsorship through the outbox, poll messages for the gaining registrar, and a reconciliation against the case's counts that fails the run on a mismatch (INV-05). It must be safe to run again after a partial failure. Until it exists, a case with a destination stays open and visible, and an operator moves the domains by other means.
- **Proposing the destination from ICANN's page.** The page is an HTML table with no machine-readable form, and it gains about three entries a year. Recording the destination by hand is enough to start with; fetching the page to *propose* a destination for an operator to confirm can follow.
- **A limit on the poll queue of a registrar that never connects.** The threshold of decision 5 warns; it does not cap or expire anything.

## Consequences

- A new installation starts with the reserved registrars and a directory, and no others. The registrars page shows the directory with an action to onboard, and a queue of registrars that are provisioned and not yet connected, largest holder of domains first.
- The registrar list no longer equals the IANA list. Anything that assumed it did (the family suggestions of ADR 0025, the registrar counts on dashboards) now speaks about the registrars that exist here, which is what it meant.
- A bad fetch of the directory can raise proposals and open cases. It cannot create a registrar or change what one may do.
- Existing development databases hold thousands of registrars made by the old first sync. The migration that adds the connection state sets `provisioned` where a registrar has no EPP credentials and `connected` otherwise, and a one-off command deletes the registrars that have no domains, no credentials and no accreditations. There are no long-running environments to treat more carefully.
- `sync-registrars` is replaced by the reconcile job; the workflow type, its bootstrap path and the HTTP activities behind it are deleted, not kept for runs in flight.
- Until the bulk-transfer workflow exists, a termination is recorded and tracked but not acted on by the platform.

## What holds today

- **Decision 4, the connection state, holds.** A registrar carries `Connection` (`entities.RegistrarConnection`), is created `provisioned`, and moves through `PUT /registrars/{clid}/connection/{connection}`, under `epp:credentials:admin` because the state decides whether its logins work; the list filters on `connection_equals`. A login over EPP is refused unless its registrar is `connected` (`entities.ErrEPPRegistrarNotConnected`, reason `registrar_not_connected` in `epp_login_failures_total`); sessions already open are not ended when a registrar is taken out of `connected`. The migration gave the registrars that predate the state `connected` where they held an EPP login and `provisioned` otherwise.
- **Decision 2, provisioning from the directory, holds for the operator.** `POST /registrars/provision` takes an IANA ID and what the directory does not hold (an abuse contact email and one address are required; nothing is filled with placeholders) and answers 201 with the new registrar, or 200 with the one that already has the ID, untouched. The name, the IANA status and the RDAP base URL come from the directory (`IANARegistrar.Provision`); a name another registrar holds gets ` (IANA <id>)` appended. A terminated entry is provisioned with the status `terminated`, an unknown one `readonly`. A reserved ID is refused (`entities.ErrDirectoryRegistrarReserved`, 409) and an ID the directory does not list is a 404 (`entities.ErrDirectoryRegistrarNotFound`). The caller may ask for `onboarding`; `connected` is refused here, so connecting a registrar always goes through the route above and its scope. Each registrar created raises `registrar.provisioned`. In the admin UI the directory has an Onboard action per row, the registrar's EPP tab has the connection control, and the registrars list filters on the connection state, which with its default order (domains held, largest first) is the queue of registrars still to connect. The termination case calls it for a gaining registrar that is not here (below).
- **Decision 7, the reconcile job, holds.** `reconcile-registrars` runs the `ReconcileRegistrars` workflow daily: one activity on the worker's own database connection refreshes the directory and compares each registrar that has an IANA ID with its entry (`entities.ReconcileRegistrar`). `IANAStatus` is recorded with a `registrar.iana_status_updated` event; a different name is a proposal in the run's result and nothing is renamed; `Status` is never written. An operator accepts a proposal by updating the registrar's name; there is no screen for proposals yet, they are read from the run's result. A refresh that fails, or a list the guard refuses, fails the run after the comparison has run against the stored directory.
- **Decision 8, steps 1 and 2, hold.** A status that becomes Terminated opens a `RegistrarTerminationCase` (table `registrar_termination_cases`) with the registrar's gTLD domains counted per TLD and raises `registrar.accreditation_terminated`, in the transaction that records the status. A registrar has one open case. `GET /registrar-termination-cases` lists them. Nothing closes a case yet.

- **Decision 8, step 3, holds.** `PUT /registrar-termination-cases/{id}/destination`, under `registry:platform:admin`, records the gaining registrar by IANA ID on an open case (`RegistrarTerminationCase.SetDestinations`): one registrar for every gTLD of the case, or one per set of TLDs, which between them must cover each of the case's gTLDs exactly once and name no other. The terminated registrar itself, and a registrar that is terminated, gain nothing. The case, and `registrar.termination_destination_set` with the case before and after, are one transaction. A destination can be recorded again until the domains move; the later one replaces the earlier and raises the event again, so whatever starts from the event must read the case as it stands. A gaining registrar that is not on the platform is provisioned from the directory in the same transaction when the request carries what the directory does not hold (`Provision`: the abuse contact email and an address, as for decision 2); without it the request is refused with 409 (`entities.ErrTerminationDestinationNotOnPlatform`) and the admin UI links to the registrar's onboarding page. Recording a destination moves no domain, closes nothing and changes no registrar's status. In the admin UI the registrars page has a Terminations tab: the open cases with their domains per TLD, the destination recorded, a form to record or change it, and the link to ICANN's bulk transfers page.
- **Decision 9 holds.** `SyncRegistrarsWorkflow`, its bootstrap path, `initdata/icannRegistrarList.csv`, the `icannregistrars` package, `cmd/cli/import`, `cmd/cli/sync`, the "Pre-populate registrars" button and the registrar activities that called the admin API over HTTP are deleted. `init-registrars` no longer starts a workflow: it makes the three reserved registrars (9995 to 9997) exist and reaches no network. The Spec 5 refresh runs on the worker's database connection too.
- **The one-off clean-up.** `ryAdminAPI prune-registrars` lists the registrars the old first sync made that nothing uses, and deletes them with `--apply`. A registrar is taken only if it has an IANA ID, is not a reserved account, is still `provisioned`, and no domain, contact, host, EPP credential or policy, accreditation, family, poll message or termination case names it.
- **Decision 2 holds for the escrow import, and decision 6 holds.** The import's registrar-mapping step provisions a sponsor whose IANA ID no registrar has, when the directory lists it and the deposit holds an email and an address for it; an ID the directory does not list stays unmapped and still fails QA. It goes through `POST /registrars/provision`, as the rest of that step goes through the admin API. QA has two checks of a new severity, `acknowledge`, that do not fail the gate: the registrars the import provisioned (with the name the deposit gives each) and the sponsors that are not connected. When either finds something, the workflow waits in `pending_acknowledgement` for the `AcknowledgeRegistrarReadiness` signal before the import can be confirmed; the decision is in the workflow's history and result. A registrar provisioned in an attempt of the mapping step that then failed is found by its IANA ID on the retry and is not marked as provisioned by the import; it is still listed as not connected.
- **Decision 5 holds.** The bounds are one row of `unconnected_registrar_rules` (`entities.UnconnectedRegistrarRules`; defaults 90 days, 500 auto-renewals, warning at 1000 poll messages), read with `GET /unconnected-registrar-rules` and set with `PUT` under `registry:policy:admin`.
  - *Auto-renewal.* The registrar's own `autorenew` setting still decides whether its domains renew at all; the bounds apply on top while it is not connected. The time bound runs from the day the registrar was created on the platform, so a registrar taken out of `connected` long after that is past it at once; one with no creation date on record is bound by the count alone. Each auto-renewal for such a registrar is counted in the renewal's transaction (`unconnected_registrar_states`). Past a bound the registrar's expiry processing is *held*: `registrar.auto_renew_held` is raised once, in the transaction that records the hold, and the expiry loop asks its listing to leave the registrar's domains out (`held=exclude`), so they are neither renewed nor expired and do not hold back other registrars' domains. `GET /domains/expiring` and its count list them by default, and `held=only` lists them alone. A hold ends when the registrar is connected (`SetConnection` releases it) or when the bounds are set, which releases every hold so the next run decides again. The count is never reset: a registrar that is connected and later taken out of `connected` continues from it. If the bounds or a registrar's state cannot be read, its domains fail in that run and are neither renewed nor expired.
  - *Poll messages.* The daily `reconcile-registrars` run raises `registrar.poll_queue_warning` for each registrar that is not connected and has at least the threshold waiting, every day while that holds, and lists them in its result.
  - *Monitoring.* The admin API serves `registrar_auto_renew_held{clid}`, `registrar_unconnected_poll_queue_depth{clid}` and the threshold as metrics read from the database on each scrape; `prometheus/rules/registrar.rules.yml` alerts on a hold and on a deep queue, and the EPP runbook has a section for each. `registrar_auto_renew_held_domains{clid}` counts the domains waiting. `GET /unconnected-registrar-rules/standing` shows the same to an operator.
  - *Transfers.* Nothing was changed: `transfer-approval-loop` approves a due transfer whatever the losing registrar's connection state, and a test now says so.
  - The single-domain `POST /domains/{name}/autorenew` answers 403 (`entities.ErrAutoRenewHeld`) for a registrar past a bound and records no hold; the expiry loop does. There is no screen for the bounds yet.
- **Not yet:** the bulk transfer that moves the domains and closes a case (decision 8, step 4; [#577](https://github.com/onasunnymorning/domain-os/issues/577)). Until it exists a case with a destination stays open. `PUT /sync/iana-registrars` still refreshes the directory by hand.
