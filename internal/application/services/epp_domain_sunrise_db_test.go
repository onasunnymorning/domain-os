package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch/tmchtest"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// failingTrademarkRecords stores nothing: the record's write fails after
// the domain's has succeeded in the same transaction.
type failingTrademarkRecords struct {
	repositories.TrademarkRecordRepository
}

func (failingTrademarkRecords) CreateTrademarkRecord(context.Context, *entities.TrademarkRecord) (*entities.TrademarkRecord, error) {
	return nil, errors.New("the record cannot be written")
}

// TestEPPSunriseCreateOverPostgres runs a sunrise create through the real
// registration path, wired as cmd/epp wires it: the domain and the record
// of the signed mark it rests on are written in one transaction, so there
// is neither without the other.
func TestEPPSunriseCreateOverPostgres(t *testing.T) {
	f := newEPPFixture(t)
	ctx := context.Background()
	phaseRepo := postgres.NewGormPhaseRepository(f.db)
	_, err := NewPhaseService(phaseRepo, f.tldRepo, postgres.NewLifecyclePolicyRepository(f.db), nil, f.events).CreatePhase(ctx, &commands.CreatePhaseCommand{
		Name: "sunrise", Type: "Launch", Starts: time.Now().UTC().Add(-time.Hour), TLDName: f.tld,
		Launch: &entities.LaunchSettings{Mode: entities.LaunchModeSunrise, Model: entities.RegistrationModelFirstCome, AcceptSignedMarks: true},
	})
	require.NoError(t, err)

	records := postgres.NewTrademarkRecordRepository(f.db, "EPPTEST")
	ch := tmchtest.New(t, time.Now())
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: f.domainRepo, NNDNs: postgres.NewGormNNDNRepository(f.db), TLDs: f.tldRepo, Phases: phaseRepo,
		Contacts: postgres.NewContactRepository(f.db, "EPPTEST"), Hosts: f.hostRepo,
		Registrars: postgres.NewGormRegistrarRepository(f.db), Register: f.registry,
		SignedMarks: tmch.SignedMarkReader{}, Trust: ch,
	})
	scope := entities.RegistrarClID(f.rar1)
	create := func(label, smdID string) commands.EPPCreateDomainCommand {
		return commands.EPPCreateDomainCommand{
			Name: label + "." + f.tld, Period: 1, PeriodUnit: "y", RegistrantID: "c" + f.rar1,
			Contacts: []commands.EPPDomainContact{{Type: "tech", ID: "c" + f.rar1}}, AuthInfo: "Tr4nsf3r-C0de-Xq9#Lm2!",
			Launch: &commands.EPPLaunchCreate{
				Phase: commands.EPPLaunchPhase{Value: "sunrise"}, Marks: 1,
				EncodedSignedMarks: []string{ch.Sign(t, smdID, label)},
			},
		}
	}

	t.Run("with nowhere to record the mark, nothing is registered", func(t *testing.T) {
		_, err := svc.Create(ctx, scope, create("unrecorded", "0000001-65535"))
		require.ErrorIs(t, err, entities.ErrLaunchModeUnsupported)
		_, err = f.domainRepo.GetDomainByName(ctx, "unrecorded."+f.tld, false)
		require.ErrorIs(t, err, entities.ErrDomainNotFound)
	})

	t.Run("a record that cannot be written takes the domain with it", func(t *testing.T) {
		f.registry.SetTrademarkRecordRepo(failingTrademarkRecords{})
		_, err := svc.Create(ctx, scope, create("rolledback", "0000002-65535"))
		require.Error(t, err)
		_, err = f.domainRepo.GetDomainByName(ctx, "rolledback."+f.tld, false)
		require.ErrorIs(t, err, entities.ErrDomainNotFound, "the registration was rolled back")
	})

	f.registry.SetTrademarkRecordRepo(records)
	res, err := svc.Create(ctx, scope, create("marked", "0000003-65535"))
	require.NoError(t, err)
	dom := res.Domain
	assert.Equal(t, entities.ClIDType("sunrise"), dom.RegistrationPhaseName)

	rec, err := records.GetTrademarkRecordByDomain(ctx, dom.RoID)
	require.NoError(t, err)
	assert.Equal(t, entities.TrademarkRecordSunrise, rec.Kind)
	assert.Equal(t, "0000003-65535", rec.SMDID)
	assert.Equal(t, dom.Name, rec.Name)
	assert.Equal(t, entities.ClIDType(f.rar1), rec.ClID)
	assert.Equal(t, entities.ClIDType("sunrise"), rec.PhaseName)
	assert.Equal(t, entities.TrademarkReportingPending, rec.Reporting)
	require.NotNil(t, rec.RegisteredAt)
	assert.WithinDuration(t, dom.CreatedAt, *rec.RegisteredAt, time.Second)

	t.Run("the admin path registers nothing in a sunrise: it has no mark", func(t *testing.T) {
		_, err := f.registry.RegisterDomain(ctx, &commands.RegisterDomainCommand{
			Name: "plain." + f.tld, ClID: f.rar1, RegistrantID: "c" + f.rar1, Years: 1, PhaseName: "sunrise",
		})
		require.ErrorIs(t, err, entities.ErrLaunchModeUnsupported)
	})
	t.Run("evidence verified for another name is not evidence for this one", func(t *testing.T) {
		other := *rec
		other.ID, other.DomainRoID, other.RegisteredAt, other.Reporting = 0, "", nil, entities.TrademarkReportingWaiting
		_, err := f.registry.RegisterDomainOnMark(ctx, &commands.RegisterDomainCommand{
			Name: "borrowed." + f.tld, ClID: f.rar1, RegistrantID: "c" + f.rar1, Years: 1, PhaseName: "sunrise",
		}, &other)
		require.ErrorIs(t, err, entities.ErrInvalidTrademarkRecord)
	})
}
