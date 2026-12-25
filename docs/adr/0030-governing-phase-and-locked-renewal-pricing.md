# ADR 0030 — One phase governs an existing domain; a phase may lock its renewal price

- **Status:** Accepted
- **Date:** 2026-12-25
- **Deciders:** Platform / Registry
- **Relates to:** [ADR 0023](0023-configurable-domain-lifecycle.md) (the lifecycle a phase names), [ADR 0024](0024-launch-phases-and-epp-launch-extension.md) (which phase governs a *registration*; this ADR is the same question for everything after it), [ADR 0021](0021-rdap-publication-and-redaction.md) (RDAP publishes by the policy now in force), [ADR 0018](0018-where-configuration-lives.md) (typed columns for the new setting)

## Context

Launch phases may overlap each other and the GA phase, each with its own contact policy, lifecycle policy and prices. ADR 0024 settled which phase takes a registration. Nothing written down said which phase applies to the domain afterwards, and the code answered "the GA phase in force" in a dozen places, each on its own. That left four problems.

- **No GA phase, no answer.** A TLD in sunrise has no GA phase yet: the launch plan refuses a sunrise that is still open when General Registration begins ([ADR 0026](0026-rights-protection-at-launch.md)). Until then a name taken in the sunrise could not be deleted, renewed or transferred (`ErrNoActivePhase`), an EPP update applied no contact policy at all, and RDAP published no contacts. The same held in a quiet period between two phases.
- **Every EPP update re-checked all four contacts.** A name registered under a looser policy (a launch phase, or the GA phase before a phase roll) could not change its nameservers until its contacts met the policy now in force.
- **A quote could name any phase for any transaction.** A renewal quote that named a launch phase, even an ended one, returned a price no renewal is ever charged.
- **Launch-priced names renew at whatever GA charges.** A domain could keep a renewal price only if an administrator set its grandfathering by hand, and the `date` condition of that record was never enforced.

## Decision

1. **One phase governs an existing domain: `TLD.GoverningPhaseAt`.** It is the GA phase in force. GA phases do not overlap, so there is one at most, and a launch phase that runs beside it is never consulted. When no GA phase is in force, it is the phase the domain was registered in, whether or not that phase still runs. A domain that records no phase then has none (`ErrNoActivePhase`), as before.

2. **Every transaction on an existing domain asks that one function**: renew, auto-renew, expiry, delete, transfer, restore, the contact check on an update, the quote for any of them, and the contact policy RDAP publishes by. Contact policy, lifecycle and prices therefore always come from the same phase. Dates already written to a domain stay absolute (ADR 0023).

3. **A domain records the phase it was registered in, GA included.** `Domain.RegistrationPhaseName` was written for launch registrations only; `RegisterDomain` now writes it always. Domains registered in a GA phase before this ADR, and imported domains, have none; they are governed exactly as before, and nothing is backfilled.

4. **An update is checked only for the contacts it changes, and refused only when it makes things worse: `ContactDataPolicy.CheckChange`.** Removing a contact the policy requires, or setting one it prohibits, is refused. A role the update leaves alone is never looked at. A domain that does not meet the policy can therefore still be updated, and is brought to the policy one role at a time; nothing sweeps existing domains when a policy changes. A registration is still checked in full.

5. **A quote names a phase only for a registration: `TLD.QuotePhaseAt`.** The phase must be one of the TLD's and must not have ended; one yet to start may be quoted, so a launch can be priced before it opens. With no phase named, a registered domain is priced by the phase that governs it and an unregistered name by the GA phase in force. Inside the service, renew, auto-renew, transfer and restore are priced in the phase they already hold instead of looking one up by name.

6. **A phase may lock the renewal price of what is registered in it: `Phase.RenewalPricing`.** The mode is `current` (the default: a domain renews at what its governing phase charges at the time) or `locked`. In a locked phase every registration, an allocated application included, writes the domain's existing grandfathering record (`Domain.LockRenewalPrice`):
   - **the amount** is the phase's *renewal* price for the name in the phase's base currency, the premium list's if the name is on it, never the price paid;
   - **the end** is what the phase says: `transfer`, `delete` (for as long as the domain exists) or `date`, a number of years from registration;
   - **it is a copy.** Later changes to the phase's prices, its premium list or its renewal pricing do not reach the domain. A change to the setting reaches only registrations made after it, and a phase that has ended can no longer be changed.

   The lock applies to a renewal the registrar sends and to one the expiry loop makes alike. An application becomes a registration when it is allocated, so its lock is the phase's renewal price at allocation; only its registration price is kept from filing (ADR 0024 §3).

   A locked phase with no renewal price for the name in its base currency refuses the registration (`ErrRenewalPriceNotFound`): the promise could not be kept.

7. **A phase's fees are charged once, on the registration.** A fee is the phase's charge for taking a name in it, refundable or not with that registration. A renewal, auto-renewal, transfer or restore adds none, whether or not the domain's renewal price is locked. Before this ADR every quote added the fees of the phase it was priced in, so a name registered in a sunrise with a sunrise fee paid GA's fees again at every renewal.

8. **A grandfathering record's void date is enforced: `Domain.IsGrandFatheredAt`.** From that instant the domain renews at its governing phase's price again. A renewal is priced as a whole at the moment it is made, so one made before the void date keeps the price for every year it adds.

## Consequences

- A name taken in a sunrise or landrush before General Registration can be deleted in its add grace period, renewed and transferred, under the launch phase's lifecycle and prices, and its contact policy applies to updates. RDAP publishes its contacts by the launch phase's contact policy during that time, where it published none; the TLD's publication policy (ADR 0021) still decides which roles are shown at all.
- A phase roll that tightens the contact policy no longer blocks updates to the names already there. Nothing forces those names to comply; a registry that needs that has to ask its registrars.
- An API client that named a phase in a renewal, transfer or restore quote now gets a 400.
- A phase with fees bills less than it did on every renewal, transfer and restore: the price only. A registry that wants a recurring charge puts it in the renewal price.
- Locked renewal pricing can be used for a founders' or landrush phase that promises a renewal price, for premium names without keeping one premium list on every later GA phase, and for a price rise that spares existing names (roll to a new GA phase; the old one was locked).
- `phases` gains three columns (`renewal_pricing_mode`, `renewal_lock_ends`, `renewal_lock_years`); a phase from before them reads as `current`.

## Not decided here

- **No UI.** Renewal pricing is set through `PUT /tlds/{tld}/phases/{phase}/renewal-pricing`; the phase page does not show it yet.
- **GA-registered domains from before this ADR** are not governed in a quiet period. Backfilling their phase from the creation date is possible and was left out: no installation has a quiet period with such domains in it.
