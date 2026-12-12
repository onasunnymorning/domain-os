# ADR 0025 — Registrar families: a registrar concept, limited on EPP only by choice

- **Status:** Accepted
- **Date:** 2026-12-12
- **Deciders:** Platform / Registry
- **Amends:** [ADR 0019](0019-epp-policies.md) decision 4 (what a family is, and when it is limited)
- **Relates to:** [ADR 0006](0006-tenancy-model.md) (the consumer side's "later, registrar groups"), [ADR 0018](0018-where-configuration-lives.md) (a family is data)

## Context

The registrar market is consolidated. A few groups hold a large share of the accreditations: one company may trade under dozens of brands, and a dropcatcher may hold hundreds of accreditations. Whoever runs a registry wants to see that: which registrars belong together, and what a group holds across them.

Families existed since ADR 0019, but only as an EPP limiter's device. A family lived under `/epp/families`, behind `epp:policy:admin`, and *being* a family meant being limited: a family with no policy took the `default` policy's family limits. Nothing outside the EPP server knew about families, and none shipped with the product.

Two things follow from making the family the general grouping. Grouping must not cost anything: recording that forty accreditations are one company's cannot, by itself, cap them at forty sessions between them. And who may record ownership is a different question from who may limit a registrar on EPP.

## Decision

1. **A family is a registrar concept.** `entities.RegistrarFamily` is the registrars one company holds: a name (the identifier), an optional display name, a description and its members. It is managed under `/registrar-families` by its own service and repository port, and shown wherever registrars are.
2. **Platform-wide, flat, current.** Who owns a registrar is a fact about the registrar, not a registry operator's view of it, so families are not tenant-scoped. A registrar is in at most one family and families are not nested: a holding company's structure is flattened to the group that controls the accreditation. Membership is the current state; the change events are its history.
3. **A family groups; a policy limits.** A family has an EPP policy or none. With none it only groups: its members are not counted together for sessions, command rates, the failed-create budget or the create queue. Assigned a policy, the policy's family limits apply to the members as one, as ADR 0019 describes. For a family, `default` is a policy like any other, not the absence of one.
4. **Two permissions.** Changing a family (its names and members) needs `registrar:families:admin`. Assigning or removing its EPP policy is `PUT /registrar-families/{name}/epp/policy` under `epp:policy:admin`, as a registrar's is `PUT /registrars/{clid}/epp/policy`. A save of the family never changes its policy, and a body that names one is refused. The members of a family that has a policy are limited together, so changing them, or deleting the family, changes who is limited and needs `epp:policy:admin` as well; its names are the family's to change. Reading families needs only a valid token: a family is shown on every registrar list.
5. **One lock.** Family changes and EPP policy changes are serialised together, by the lock ADR 0019 introduced, because they constrain each other (a policy a family is assigned cannot be deleted). One repository implements both ports.
6. **Families that exist keep their limits.** The migration gives every family stored before this ADR the policy it had by name, `default` where it had none, so no family stops being limited by an upgrade. It is additive ([ADR 0010](0010-database-migrations.md)): the policy is stored in a new column, `epp_policy`, each family is marked once migrated, and the legacy `policy` column stays for the previous release to run against. A rerun changes nothing, and after a rollback and a second deploy only the families the old release made are migrated. The legacy column is dropped in a later release (the contract step); until then its values are not kept up, and its foreign key is removed so that they cannot hold a policy. Two things keep the two releases consistent while both serve. A family the previous release writes after the migration ran is read with the policy that release gave it (`default` where it gave none) until the next start migrates it, so it is limited and guarded from the moment it exists; a write of this release to such a family makes it this release's, and the migration leaves it alone. And deleting a policy clears the legacy values that still name it, so the previous release can put its foreign key back after a rollback.
7. **A shipped catalogue, offered as suggestions.** The groups known to hold several accreditations ship with the product as a catalogue keyed by IANA registrar ID (`internal/application/registrarcatalogue/catalogue.json`, embedded in the binary). The catalogue never changes an installation by itself. What it would change is computed on demand, as the difference between it and the stored families for the registrars that exist here, and offered under `/registrar-family-suggestions` (`registrar:families:admin`) for an administrator to accept, one by one or all, or to dismiss:
   - *create a family* the catalogue has and the installation does not, with its registrars that are in no family;
   - *add* a registrar that is in no family to its catalogue family, which is also how a registrar created later (by the IANA sync, say) joins;
   - *move* a registrar that is in another family;
   - *remove* a member the catalogue no longer lists anywhere, also when it dropped the whole group, but only one that joined by an accepted suggestion. A member the catalogue now lists under another group is a move, not a removal, and the family of a dropped group stays, with the members made by hand. Each member records how it joined (`catalogue_members`), so a member added by hand is never suggested for removal, and a registrar already in the right family suggests nothing, however it got there.

   There is no seeding step: a new installation's first visit shows the suggestions, and "accept all" is the seed. A family the catalogue creates has no EPP policy (decision 3), and a suggestion that changes the members of a family that has one is skipped unless the caller may change EPP limits (decision 4). A dismissed suggestion does not return until dismissals are restored; dismissing a family's creation dismisses everything that would create it. Accepting is one transaction that recomputes what is due, so a suggestion that went stale is skipped, not failed.

   **Updating the catalogue** is a code change: edit `catalogue.json` and its `as_of` date, with the source for each change in the pull request, and release. The package's test refuses an invalid catalogue (a name twice, an IANA ID in two families). Only IDs whose ownership is evident from the registrar's name or stated by a citable source belong in it; when in doubt, leave it out, since an administrator can always add a member by hand.

8. **A report by family.** `GET /registrar-family-report` answers, for every family, its members, how many of them sponsor domains, the domains they sponsor together and their share of the domains counted, largest first, and the registrars in no family as one line. `tld`, `created_after` and `created_before` narrow the domains counted. It is one grouped pass over the domains, joined to membership as it is now: a registrar that changed family is counted where it is today, since membership has no history (decision 2). Like the families it is platform-wide and read by any authenticated caller; it is not scoped to a tenant, as the domain count is not.

### Deferred

- **Operator-owned groups.** A registry operator wanting its own grouping (for a promotion, a report) is a different, tenant-scoped concept. Nothing here stands in its way, and families are not to be overloaded for it.
- **Acting for a group.** One login acting for every member of a family touches the tenancy model (ADR 0006) and is not part of this.

## Consequences

- The API moved without an alias (the platform is before v1): `/epp/families` is gone; `policy` on a family is `epp_policy`, absent for none, and the family's `PUT` refuses it (400), as it does any field a family does not have.
- During a rolling deploy, and after a rollback, the previous release reads the legacy column: it sees the policies as they were when the migration ran, and what it changes on a family this release already migrated is not carried forward.
- A registrar's family is read where the registrar is: every item of `GET /registrars` carries `Family` (name and display name) when it is in one, the list filters on `family_equals` and `no_family`, and `GET /registrars/{clid}/family` answers with the family or 204. In the admin UI families are a tab of Registrars, not of EPP.
- The events are `registrar.family.saved` and `registrar.family.deleted` (were `epp.family.*`), and `epp.family.policy.assigned` for a family's policy.
- A new family is not limited until someone with `epp:policy:admin` assigns it a policy. An operator who relied on "making a family caps it" now takes that second step.
- An EPP node reads families as before, in the policy set it reloads; a family with no policy puts nothing in a session's family index.
