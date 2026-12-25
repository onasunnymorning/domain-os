package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// A domain that does not meet the contact policy now in force (registered
// under a looser one) can still be updated: only what an update changes is
// checked, and only a change for the worse is refused (ADR 0030).
func TestEPPDomainUpdateChecksOnlyTheContactsItChanges(t *testing.T) {
	svc, reg, _ := objectRegistry(t)
	ctx := context.Background()
	reg.SetPolicy("test", func(p *entities.PhasePolicy) {
		p.ContactDataPolicy.TechContactDataPolicy = entities.ContactDataPolicyTypeOptional
		p.ContactDataPolicy.BillingContactDataPolicy = entities.ContactDataPolicyTypeOptional
	})
	cmd := validCreate("loose.test")
	cmd.Contacts = []commands.EPPDomainContact{{Type: "billing", ID: "rar-one-c"}} // no tech, a billing contact
	_, err := svc.Create(ctx, rar1, cmd)
	require.NoError(t, err)

	// The policy tightens: tech is now required and billing not accepted.
	reg.SetPolicy("test", func(p *entities.PhasePolicy) {
		p.ContactDataPolicy.TechContactDataPolicy = entities.ContactDataPolicyTypeMandatory
		p.ContactDataPolicy.BillingContactDataPolicy = entities.ContactDataPolicyTypeProhibited
	})

	t.Run("an update that changes no contact goes through", func(t *testing.T) {
		_, err := svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{Name: "loose.test", AddStatuses: []string{entities.DomainStatusClientHold}})
		require.NoError(t, err)
		_, err = svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{Name: "loose.test", RemoveHostNames: []string{"ns1.rar-one.net"}})
		require.NoError(t, err)
	})
	t.Run("a change for the worse is refused", func(t *testing.T) {
		none := ""
		_, err := svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{Name: "loose.test", Registrant: &none})
		require.ErrorIs(t, err, entities.ErrEPPContactRequired)
		assert.ErrorContains(t, err, "registrant")
	})
	t.Run("a change of one role does not answer for the others", func(t *testing.T) {
		_, err := svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{
			Name: "loose.test", AddContacts: []commands.EPPDomainContact{{Type: "admin", ID: "rar-one-c"}},
		})
		require.NoError(t, err, "admin is optional; the missing tech contact is not this update's doing")
	})
	t.Run("the domain is brought to the policy one role at a time", func(t *testing.T) {
		_, err := svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{
			Name: "loose.test", AddContacts: []commands.EPPDomainContact{{Type: "tech", ID: "rar-one-c"}},
		})
		require.NoError(t, err)
		_, err = svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{
			Name: "loose.test", RemoveContacts: []commands.EPPDomainContact{{Type: "billing", ID: "rar-one-c"}},
		})
		require.NoError(t, err)
		d := reg.Domain("loose.test")
		assert.Equal(t, entities.ClIDType("rar-one-c"), d.TechID)
		assert.Empty(t, d.BillingID)

		_, err = svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{
			Name: "loose.test", AddContacts: []commands.EPPDomainContact{{Type: "billing", ID: "rar-one-c"}},
		})
		require.ErrorIs(t, err, entities.ErrEPPContactProhibited, "once removed, a prohibited contact does not come back")
	})
}

// Before General Registration a TLD has no GA phase: a name taken in a
// launch phase is governed by that phase, so it can be deleted, and its
// contact policy still applies (ADR 0030).
func TestEPPDomainBeforeGAIsGovernedByItsRegistrationPhase(t *testing.T) {
	svc, reg, _ := objectRegistry(t)
	ctx := context.Background()
	now := time.Now().UTC()
	// .closed has no GA phase; a landrush opens it.
	reg.AddLaunchPhase("closed", "landrush", entities.LaunchSettings{Mode: entities.LaunchModeLandrush, Model: entities.RegistrationModelFirstCome}, now.Add(-time.Hour), nil)

	cmd := validCreate("early.closed")
	cmd.Launch = &commands.EPPLaunchCreate{Phase: commands.EPPLaunchPhase{Value: "landrush"}, Type: "registration"}
	res, err := svc.Create(ctx, rar1, cmd)
	require.NoError(t, err)
	require.Equal(t, entities.ClIDType("landrush"), res.Domain.RegistrationPhaseName)

	t.Run("the launch phase's contact policy applies to an update", func(t *testing.T) {
		none := ""
		_, err := svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{Name: "early.closed", Registrant: &none})
		require.ErrorIs(t, err, entities.ErrEPPContactRequired, "the registrant is mandatory in the landrush")
	})
	t.Run("it renews under the launch phase", func(t *testing.T) {
		d := reg.Domain("early.closed")
		renewed, err := svc.Renew(ctx, rar1, commands.EPPRenewDomainCommand{Name: "early.closed", CurExpDate: d.ExpiryDate.UTC().Format("2006-01-02"), Period: 1, PeriodUnit: "y"})
		require.NoError(t, err)
		assert.Equal(t, d.ExpiryDate.AddDate(1, 0, 0), renewed.ExpiryDate)
	})
	t.Run("it can be deleted", func(t *testing.T) {
		_, err := svc.Update(ctx, rar1, commands.EPPUpdateDomainCommand{Name: "early.closed", RemoveHostNames: []string{"ns1.rar-one.net"}})
		require.NoError(t, err)
		_, err = svc.Delete(ctx, rar1, "early.closed")
		require.NoError(t, err, "no GA phase in force is no reason to refuse a delete")
	})
}
