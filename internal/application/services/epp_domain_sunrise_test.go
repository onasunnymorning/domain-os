package services

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/memstore"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch/tmchtest"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// sunriseRegistry is objectRegistry with a sunrise that registers at once
// and one that collects applications, and the service set up for sunrise
// against trust.
func sunriseRegistry(t *testing.T, trust SMDTrustSource) (*EPPDomainService, *memstore.Registry) {
	t.Helper()
	_, reg, _ := objectRegistry(t)
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	reg.AddLaunchPhase("test", "sunrise", entities.LaunchSettings{Mode: entities.LaunchModeSunrise, Model: entities.RegistrationModelFirstCome, AcceptSignedMarks: true}, start, nil)
	reg.AddLaunchPhase("test", "sunrise-end-date", entities.LaunchSettings{Mode: entities.LaunchModeSunrise, Model: entities.RegistrationModelApplication, AcceptSignedMarks: true}, start, nil)
	reg.AddLaunchPhase("test", "sunrise-codes", entities.LaunchSettings{Mode: entities.LaunchModeSunrise, Model: entities.RegistrationModelFirstCome, AcceptCodeMarks: true}, start, nil)
	reg.AddLaunchPhase("test", "landrush", entities.LaunchSettings{Mode: entities.LaunchModeLandrush, Model: entities.RegistrationModelFirstCome, AcceptSignedMarks: true}, start, nil)
	svc := NewEPPDomainService(EPPDomainServiceDeps{
		Domains: reg.Domains(), NNDNs: reg.NNDNs(), TLDs: reg.TLDs(), Phases: reg.Phases(),
		Contacts: reg.Contacts(), Hosts: reg.Hosts(), Registrars: reg.Registrars(), Register: reg,
		Applications: reg.Applications(), Roids: NewRoidService(reg, "TEST"),
		SignedMarks: tmch.SignedMarkReader{}, Trust: trust,
	})
	return svc, reg
}

func sunriseCreate(name, phase string, marks ...string) commands.EPPCreateDomainCommand {
	cmd := validCreate(name)
	cmd.Launch = &commands.EPPLaunchCreate{Phase: commands.EPPLaunchPhase{Value: "sunrise", Name: phase}, Marks: len(marks), EncodedSignedMarks: marks}
	return cmd
}

func TestEPPDomainCreateInSunrise(t *testing.T) {
	ch := tmchtest.New(t, time.Now())
	svc, reg := sunriseRegistry(t, ch)
	ctx := context.Background()

	res, err := svc.Create(ctx, rar1, sunriseCreate("example.test", "sunrise", ch.Sign(t, "0000001-65535", "example")))
	require.NoError(t, err)
	require.NotNil(t, res.Domain)
	assert.Equal(t, entities.ClIDType("sunrise"), res.Domain.RegistrationPhaseName)
	require.Len(t, reg.TrademarkRecords, 1)
	rec := reg.TrademarkRecords[0]
	assert.Equal(t, entities.TrademarkRecordSunrise, rec.Kind)
	assert.Equal(t, "0000001-65535", rec.SMDID)
	assert.Equal(t, entities.DomainName("example.test"), rec.Name)
	assert.Equal(t, entities.ClIDType(rar1), rec.ClID)
	assert.Equal(t, entities.ClIDType("sunrise"), rec.PhaseName)
	assert.Equal(t, res.Domain.RoID, rec.DomainRoID)
	require.NotNil(t, rec.RegisteredAt)
	assert.Equal(t, entities.TrademarkReportingPending, rec.Reporting)
	assert.WithinDuration(t, time.Now(), rec.VerifiedAt, time.Minute)

	withCode := sunriseCreate("coded.test", "sunrise")
	withCode.Launch.Marks = 1 // a <launch:codeMark>
	withBoth := sunriseCreate("both.test", "sunrise", ch.Sign(t, "0000002-65535", "both"))
	withBoth.Launch.Marks = 2
	withNotice := sunriseCreate("noticed.test", "sunrise", ch.Sign(t, "0000003-65535", "noticed"))
	withNotice.Launch.Notices = 1
	asApplication := sunriseCreate("typed.test", "sunrise", ch.Sign(t, "0000004-65535", "typed"))
	asApplication.Launch.Type = "application"
	inLandrush := sunriseCreate("rushed.test", "landrush", ch.Sign(t, "0000005-65535", "rushed"))
	inLandrush.Launch.Phase.Value = "landrush"
	ch.Revoked["0000006-65535"] = true

	for _, tc := range []struct {
		name string
		cmd  commands.EPPCreateDomainCommand
		want error
	}{
		{"no mark", sunriseCreate("none.test", "sunrise"), entities.ErrSignedMarkRequired},
		{"two marks", sunriseCreate("two.test", "sunrise", ch.Sign(t, "0000007-65535", "two"), ch.Sign(t, "0000008-65535", "two")), entities.ErrSignedMarkRequired},
		{"a code mark", withCode, entities.ErrLaunchEvidenceUnsupported},
		{"a signed mark and a code mark", withBoth, entities.ErrLaunchEvidenceUnsupported},
		{"a signed mark and a notice", withNotice, entities.ErrLaunchEvidenceUnsupported},
		{"type=application", asApplication, entities.ErrLaunchCreateTypeMismatch},
		{"not a signed mark", sunriseCreate("junk.test", "sunrise", "QUJDRA=="), entities.ErrSMDMalformed},
		{"a mark for another label", sunriseCreate("other.test", "sunrise", ch.Sign(t, "0000009-65535", "example")), entities.ErrSMDLabelMismatch},
		{"a revoked mark", sunriseCreate("revoked.test", "sunrise", ch.Sign(t, "0000006-65535", "revoked")), entities.ErrSMDRevoked},
		{"a mark of another Clearinghouse", sunriseCreate("forged.test", "sunrise", tmchtest.New(t, time.Now()).Sign(t, "0000010-65535", "forged")), entities.ErrSMDCertificateUntrusted},
		{"a signed mark outside a sunrise", inLandrush, entities.ErrLaunchEvidenceUnsupported},
		{"a sunrise that collects applications", sunriseCreate("applied.test", "sunrise-end-date", ch.Sign(t, "0000011-65535", "applied")), entities.ErrLaunchModeUnsupported},
		{"a sunrise that takes code marks only", sunriseCreate("codes.test", "sunrise-codes", ch.Sign(t, "0000012-65535", "codes")), entities.ErrLaunchModeUnsupported},
		{"a name already registered", sunriseCreate("example.test", "sunrise", ch.Sign(t, "0000013-65535", "example")), entities.ErrDomainExists},
		{"a name already registered, whatever its mark: the mark is not read", sunriseCreate("example.test", "sunrise", "QUJDRA=="), entities.ErrDomainExists},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(ctx, rar1, tc.cmd)
			require.ErrorIs(t, err, tc.want)
		})
	}
	assert.Equal(t, []string{"example.test"}, reg.Registered, "the refused creates registered nothing")
	assert.Len(t, reg.TrademarkRecords, 1, "and left no record")

	t.Run("without the Clearinghouse's data nothing is admitted", func(t *testing.T) {
		ch.NeverFetched = true
		defer func() { ch.NeverFetched = false }()
		_, err := svc.Create(ctx, rar1, sunriseCreate("blind.test", "sunrise", ch.Sign(t, "0000014-65535", "blind")))
		require.ErrorIs(t, err, entities.ErrTMCHDataMissing)
	})
	t.Run("a revocation list too old to say admits nothing", func(t *testing.T) {
		ch.ListGeneratedAt = time.Now().Add(-entities.SMDRevocationListMaxAge - time.Minute)
		defer func() { ch.ListGeneratedAt = time.Time{} }()
		_, err := svc.Create(ctx, rar1, sunriseCreate("stale.test", "sunrise", ch.Sign(t, "0000016-65535", "stale")))
		require.ErrorIs(t, err, entities.ErrSMDRevocationListStale)
	})
	t.Run("a registry not set up for sunrise refuses, as its own failure", func(t *testing.T) {
		bare, _, _ := objectRegistry(t)
		bare.phases, bare.tlds = svc.phases, svc.tlds
		_, err := bare.Create(ctx, rar1, sunriseCreate("bare.test", "sunrise", ch.Sign(t, "0000015-65535", "bare")))
		require.ErrorIs(t, err, entities.ErrSunriseNotConfigured)
	})
}

// icannTrust is ICANN's pilot Clearinghouse data as a registry would have
// stored it: the files of internal/infrastructure/tmch/testdata/icann.
type icannTrust struct {
	certificates *entities.TMCHCertificates
	crl          *entities.TMVRevocationList
	smdrl        *entities.SMDRevocationList
}

func (i icannTrust) GetCertificates(context.Context) (*entities.TMCHCertificates, error) {
	return i.certificates, nil
}
func (i icannTrust) GetCRL(context.Context) (*entities.TMVRevocationList, error) { return i.crl, nil }
func (i icannTrust) IsSMDRevoked(_ context.Context, id string) (bool, error) {
	return i.smdrl.Revoked(id), nil
}
func (i icannTrust) Status(context.Context) (*entities.TMCHStatus, error) {
	status := i.smdrl.Status()
	return &entities.TMCHStatus{SMDRL: &status}, nil
}

// TestEPPDomainCreateInSunrise_ICANNTestMarks runs ICANN's own test signed
// marks through a sunrise create, with the clock inside their validity (the
// pilot revocation list runs to April 2027): what a registrar testing
// against this registry will send.
func TestEPPDomainCreateInSunrise_ICANNTestMarks(t *testing.T) {
	const dir = "../../infrastructure/tmch/testdata/icann/"
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	read := func(name string) []byte {
		b, err := os.ReadFile(dir + name)
		require.NoError(t, err)
		return b
	}
	var trust icannTrust
	var err error
	trust.certificates, err = entities.NewTMCHCertificates(read("tmch_pilot.crt"), "testdata", now)
	require.NoError(t, err)
	trust.crl, err = entities.NewTMVRevocationList(read("tmch_pilot.crl"), trust.certificates, "testdata", now)
	require.NoError(t, err)
	trust.smdrl, err = tmch.ParseSMDRL(strings.NewReader(string(read("smd-test-revocation-22nov22-en.csv"))), "testdata", now)
	require.NoError(t, err)
	// The published test list is of November 2022, and a list that old
	// verifies nothing: it stands here for the day's list.
	trust.smdrl.GeneratedAt = now.Add(-time.Hour)
	svc, reg := sunriseRegistry(t, trust)
	svc.now = func() time.Time { return now }

	// The file's base64 with its header lines, as a registrar would cut it
	// out: between the markers.
	encoded := func(name string) string {
		_, rest, ok := strings.Cut(string(read(name)), "-----BEGIN ENCODED SMD-----")
		require.True(t, ok)
		body, _, ok := strings.Cut(rest, "-----END ENCODED SMD-----")
		require.True(t, ok)
		return body
	}
	ctx := context.Background()
	for _, tc := range []struct {
		file string
		want error
	}{
		{"smd-revoked-22nov22-en.smd", entities.ErrSMDRevoked},
		{"smd-invalid-22nov22-en.smd", entities.ErrSMDSignatureInvalid},
		{"tmv-cert-revoked-22nov22-en.smd", entities.ErrSMDCertificateRevoked},
	} {
		_, err := svc.Create(ctx, rar1, sunriseCreate("test-validate.test", "sunrise", encoded(tc.file)))
		require.ErrorIs(t, err, tc.want, tc.file)
	}
	res, err := svc.Create(ctx, rar1, sunriseCreate("test-validate.test", "sunrise", encoded("smd-active-22nov22-en.smd")))
	require.NoError(t, err)
	require.Len(t, reg.TrademarkRecords, 1)
	assert.Equal(t, "000000851669081693741-65535", reg.TrademarkRecords[0].SMDID)
	assert.Equal(t, res.Domain.RoID, reg.TrademarkRecords[0].DomainRoID)
	assert.Equal(t, now, reg.TrademarkRecords[0].VerifiedAt)
}
