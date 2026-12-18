package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch/tmchtest"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestSunriseSettlesFirstOverPostgres holds the registration and
// allocation paths to the rule that sunrise settles first (ADR 0026
// decision 4, TMCH Requirements §2.2.4), wired as cmd/epp and the admin API
// wire them: while a sunrise of a TLD with a launch plan is open, nothing
// is registered or allocated in another phase, except by the operator's
// own registrar; the sunrise itself registers, other phases still collect
// applications, and a TLD without a plan is not gated.
func TestSunriseSettlesFirstOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	db, ctx, tld, rar1 := f.db, context.Background(), f.tld, f.rar1
	phases := postgres.NewGormPhaseRepository(db)
	applications := postgres.NewLaunchApplicationRepository(db, "EPPTEST")
	rarRepo := postgres.NewGormRegistrarRepository(db)
	phaseService := NewPhaseService(phases, f.tldRepo, postgres.NewLifecyclePolicyRepository(db), applications, f.events)
	for _, p := range []commands.CreatePhaseCommand{
		{Name: "sunrise", Launch: &entities.LaunchSettings{Mode: entities.LaunchModeSunrise, Model: entities.RegistrationModelFirstCome, AcceptSignedMarks: true}},
		{Name: "auction", Launch: &entities.LaunchSettings{Mode: entities.LaunchModeLandrush, Model: entities.RegistrationModelApplication}},
	} {
		p.Type, p.Starts, p.TLDName = "Launch", time.Now().UTC().Add(-time.Hour), tld
		_, err := phaseService.CreatePhase(ctx, &p)
		require.NoError(t, err)
	}

	f.registry.SetTrademarkRecordRepo(postgres.NewTrademarkRecordRepository(db, "EPPTEST"))
	f.registry.SetSunriseApplications(applications)
	ch := tmchtest.New(t, time.Now())
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: f.domainRepo, NNDNs: postgres.NewGormNNDNRepository(db), TLDs: f.tldRepo, Phases: phases,
		Contacts: postgres.NewContactRepository(db, "EPPTEST"), Hosts: f.hostRepo, Registrars: rarRepo,
		Register: f.registry, Applications: applications, Roids: f.roids,
		SignedMarks: tmch.SignedMarkReader{}, Trust: ch,
	})
	allocation := NewLaunchAllocationService(applications, phases, f.tldRepo, postgres.NewContactRepository(db, "EPPTEST"), f.hostRepo, f.registry, postgres.NewTransactor(db), f.events)
	scope := entities.RegistrarClID(rar1)
	create := func(label string, launch *commands.EPPLaunchCreate) commands.EPPCreateDomainCommand {
		return commands.EPPCreateDomainCommand{
			Name: label + "." + tld, Period: 1, PeriodUnit: "y", RegistrantID: "c" + rar1,
			Contacts: []commands.EPPDomainContact{{Type: "tech", ID: "c" + rar1}}, AuthInfo: "Tr4nsf3r-C0de-Xq9#Lm2!", Launch: launch,
		}
	}
	registered := func(label string) bool {
		_, err := f.domainRepo.GetDomainByName(ctx, label+"."+tld, false)
		return err == nil
	}
	setPlan := func(plan *entities.LaunchPlan) {
		t.Helper()
		// Stored as it is: what the plan's own checks make of this TLD is
		// not what is tested here.
		stored, err := f.tldRepo.GetByName(ctx, tld, false)
		require.NoError(t, err)
		stored.LaunchPlan = plan
		require.NoError(t, f.tldRepo.Update(ctx, stored))
	}

	// Without a plan the TLD has no rights-protection duties: GA registers
	// beside the open sunrise, as before.
	_, err := svc.Create(ctx, scope, create("unplanned", nil))
	require.NoError(t, err)

	// An application filed while there is no plan, to allocate later.
	res, err := svc.Create(ctx, scope, create("bid", &commands.EPPLaunchCreate{Phase: commands.EPPLaunchPhase{Value: "landrush"}, Type: "application"}))
	require.NoError(t, err)
	early := res.Application

	setPlan(&entities.LaunchPlan{Basis: entities.RPMBasisStandard, Ruleset: entities.RPMRuleset2026, SunriseType: entities.SunriseTypeStartDate})

	t.Run("general availability registers nothing while the sunrise is open", func(t *testing.T) {
		_, err := svc.Create(ctx, scope, create("early", nil))
		require.ErrorIs(t, err, entities.ErrSunriseUnsettled)
		_, err = f.registry.RegisterDomain(ctx, &commands.RegisterDomainCommand{Name: "admin." + tld, ClID: rar1, RegistrantID: "c" + rar1, Years: 1})
		require.ErrorIs(t, err, entities.ErrSunriseUnsettled, "nor through the admin path")
		assert.False(t, registered("early"))
		assert.False(t, registered("admin"))
	})
	t.Run("the sunrise itself registers", func(t *testing.T) {
		_, err := svc.Create(ctx, scope, create("marked", &commands.EPPLaunchCreate{
			Phase: commands.EPPLaunchPhase{Value: "sunrise"}, Marks: 1, EncodedSignedMarks: []string{ch.Sign(t, "0000001-65535", "marked")},
		}))
		require.NoError(t, err)
	})
	t.Run("another phase still collects applications, and allocates none", func(t *testing.T) {
		res, err := svc.Create(ctx, scope, create("late", &commands.EPPLaunchCreate{Phase: commands.EPPLaunchPhase{Value: "landrush"}, Type: "application"}))
		require.NoError(t, err, "intake is not allocation")
		for _, app := range []*entities.LaunchApplication{early, res.Application} {
			_, err = allocation.Allocate(ctx, testPlatformScope, &commands.AllocateApplicationCommand{ApplicationID: app.ID.String()})
			require.ErrorIs(t, err, entities.ErrSunriseUnsettled)
			stored, err := applications.GetApplicationByID(ctx, app.ID)
			require.NoError(t, err)
			assert.Equal(t, entities.ApplicationStatusPendingAllocation, stored.Status, "the application still waits")
		}
		assert.False(t, registered("bid"))
	})
	t.Run("the operator's own registrar is exempt", func(t *testing.T) {
		operator, err := rarRepo.GetByClID(ctx, rar1, false)
		require.NoError(t, err)
		was := operator.GurID
		operator.GurID = 9999
		_, err = rarRepo.Update(ctx, operator)
		require.NoError(t, err)
		defer func() {
			operator.GurID = was
			_, err := rarRepo.Update(ctx, operator)
			require.NoError(t, err)
		}()
		_, err = svc.Create(ctx, scope, create("ours", nil))
		require.NoError(t, err)
	})
	t.Run("once the sunrise has closed, the other phases register and allocate", func(t *testing.T) {
		// Closed in storage: the plan would refuse to end a sunrise this
		// short, and a 30-day sunrise is not what is tested here.
		sunrise, err := phases.GetPhaseByTLDAndName(ctx, tld, "sunrise")
		require.NoError(t, err)
		require.NoError(t, db.Model(&postgres.Phase{}).Where("id = ?", sunrise.ID).Update("ends", time.Now().UTC().Add(-time.Minute)).Error)
		_, err = svc.Create(ctx, scope, create("early", nil))
		require.NoError(t, err)
		_, err = allocation.Allocate(ctx, testPlatformScope, &commands.AllocateApplicationCommand{ApplicationID: early.ID.String()})
		require.NoError(t, err)
		assert.True(t, registered("bid"))
	})
	t.Run("a closed sunrise with an application to decide is not settled", func(t *testing.T) {
		// Sunrise applications are not filed over EPP yet, so the phase
		// that holds the open application ("late") is made a closed
		// sunrise in storage.
		auction, err := phases.GetPhaseByTLDAndName(ctx, tld, "auction")
		require.NoError(t, err)
		require.NoError(t, db.Model(&postgres.Phase{}).Where("id = ?", auction.ID).
			Updates(map[string]any{"launch_mode": string(entities.LaunchModeSunrise), "ends": time.Now().UTC().Add(-time.Minute)}).Error)
		_, err = svc.Create(ctx, scope, create("waiting", nil))
		require.ErrorIs(t, err, entities.ErrSunriseUnsettled)

		f.registry.SetSunriseApplications(nil)
		_, err = svc.Create(ctx, scope, create("waiting", nil))
		require.ErrorIs(t, err, entities.ErrSunriseNotConfigured, "a process that cannot ask does not guess")
		f.registry.SetSunriseApplications(applications)

		late, err := applications.ListApplicationsByPhase(ctx, tld, "auction", entities.ApplicationStatusPendingAllocation, 10, "")
		require.NoError(t, err)
		require.Len(t, late, 1)
		_, err = allocation.Reject(ctx, testPlatformScope, &commands.RejectApplicationCommand{ApplicationID: late[0].ID.String(), Reason: "not the mark holder"})
		require.NoError(t, err)
		_, err = svc.Create(ctx, scope, create("waiting", nil))
		require.NoError(t, err, "decided, the sunrise is settled")
	})
}
