package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// launchThenGA is a TLD whose sunrise ran, then nothing, then GA: at
// sunriseTime only the sunrise is in force, at quietTime nothing is, and
// at gaTime the GA phase is, beside a landrush that overlaps it.
func launchThenGA(t *testing.T) (tld *TLD, sunriseTime, quietTime, gaTime time.Time) {
	t.Helper()
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	end := func(d int) *time.Time { e := day(d); return &e }
	thin := NewPhasePolicy()
	thin.ContactDataPolicy.TechContactDataPolicy = ContactDataPolicyTypeOptional
	tld = &TLD{Phases: []Phase{
		{Name: "sunrise", Type: PhaseTypeLaunch, Starts: day(1), Ends: end(10), Policy: thin},
		{Name: "ga", Type: PhaseTypeGA, Starts: day(20), Policy: NewPhasePolicy()},
		{Name: "landrush", Type: PhaseTypeLaunch, Starts: day(20), Ends: end(25), Policy: thin},
	}}
	return tld, day(5), day(15), day(22)
}

func TestGoverningPhaseAt(t *testing.T) {
	tld, sunriseTime, quietTime, gaTime := launchThenGA(t)
	inSunrise := &Domain{Name: "a.test", RegistrationPhaseName: "sunrise"}
	inLandrush := &Domain{Name: "b.test", RegistrationPhaseName: "landrush"}
	imported := &Domain{Name: "c.test"}

	t.Run("the GA phase in force governs, whatever phase the name came from", func(t *testing.T) {
		for _, d := range []*Domain{inSunrise, inLandrush, imported} {
			phase, err := tld.GoverningPhaseAt(d, gaTime)
			require.NoError(t, err)
			assert.Equal(t, ClIDType("ga"), phase.Name, "a launch phase beside GA never competes")
		}
	})
	t.Run("with no GA phase, the phase the name was registered in", func(t *testing.T) {
		phase, err := tld.GoverningPhaseAt(inSunrise, sunriseTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("sunrise"), phase.Name)
	})
	t.Run("that phase keeps governing after it has ended", func(t *testing.T) {
		phase, err := tld.GoverningPhaseAt(inSunrise, quietTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("sunrise"), phase.Name)
	})
	t.Run("a domain that records no phase has none", func(t *testing.T) {
		_, err := tld.GoverningPhaseAt(imported, quietTime)
		assert.ErrorIs(t, err, ErrNoActivePhase)
		_, err = tld.GoverningPhaseAt(nil, quietTime)
		assert.ErrorIs(t, err, ErrNoActivePhase)
	})
	t.Run("a phase the TLD no longer has governs nothing", func(t *testing.T) {
		_, err := tld.GoverningPhaseAt(&Domain{Name: "d.test", RegistrationPhaseName: "gone"}, quietTime)
		assert.ErrorIs(t, err, ErrNoActivePhase)
	})
	t.Run("the phase returned is a copy", func(t *testing.T) {
		phase, err := tld.GoverningPhaseAt(inSunrise, quietTime)
		require.NoError(t, err)
		phase.Name = "changed"
		assert.Equal(t, ClIDType("sunrise"), tld.Phases[0].Name)
	})
}

func TestQuotePhaseAt(t *testing.T) {
	tld, sunriseTime, quietTime, gaTime := launchThenGA(t)
	registered := &Domain{Name: "a.test", RegistrationPhaseName: "sunrise"}
	bare := &Domain{Name: "new.test"}

	t.Run("no phase named: a registered domain is priced by the phase that governs it", func(t *testing.T) {
		phase, err := tld.QuotePhaseAt("", TransactionTypeRenewal, registered, true, gaTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("ga"), phase.Name)

		phase, err = tld.QuotePhaseAt("", TransactionTypeRenewal, registered, true, quietTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("sunrise"), phase.Name)
	})
	t.Run("no phase named: an unregistered name is priced by the GA phase in force", func(t *testing.T) {
		phase, err := tld.QuotePhaseAt("", TransactionTypeRegistration, bare, false, gaTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("ga"), phase.Name)

		_, err = tld.QuotePhaseAt("", TransactionTypeRegistration, bare, false, sunriseTime)
		assert.ErrorIs(t, err, ErrNoActivePhase)
	})
	t.Run("a phase is named only for a registration", func(t *testing.T) {
		for _, tx := range []TransactionType{TransactionTypeRenewal, TransactionTypeAutoRenewal, TransactionTypeTransfer, TransactionTypeRestore} {
			_, err := tld.QuotePhaseAt("landrush", tx, registered, true, gaTime)
			assert.ErrorIs(t, err, ErrQuotePhaseNotApplicable, tx)
		}
		phase, err := tld.QuotePhaseAt("landrush", TransactionTypeRegistration, bare, false, gaTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("landrush"), phase.Name)
	})
	t.Run("a phase yet to start may be quoted, one that has ended may not", func(t *testing.T) {
		phase, err := tld.QuotePhaseAt("landrush", TransactionTypeRegistration, bare, false, sunriseTime)
		require.NoError(t, err)
		assert.Equal(t, ClIDType("landrush"), phase.Name)

		_, err = tld.QuotePhaseAt("sunrise", TransactionTypeRegistration, bare, false, gaTime)
		assert.ErrorIs(t, err, ErrQuotePhaseEnded)
	})
	t.Run("an unknown phase", func(t *testing.T) {
		_, err := tld.QuotePhaseAt("nope", TransactionTypeRegistration, bare, false, gaTime)
		assert.ErrorIs(t, err, ErrPhaseNotFound)
	})
}

func TestContactDataPolicyCheckChange(t *testing.T) {
	policy := ContactDataPolicy{
		RegistrantContactDataPolicy: ContactDataPolicyTypeMandatory,
		TechContactDataPolicy:       ContactDataPolicyTypeMandatory,
		AdminContactDataPolicy:      ContactDataPolicyTypeOptional,
		BillingContactDataPolicy:    ContactDataPolicyTypeProhibited,
	}
	// A domain registered under another policy: no tech contact although
	// one is required, and a billing contact although none is accepted.
	off := DomainContacts{Registrant: "reg", Billing: "bil"}

	for _, tc := range []struct {
		name  string
		after DomainContacts
		want  error
	}{
		{"nothing changes: never refused, however far from the policy", off, nil},
		{"an optional contact is added", DomainContacts{Registrant: "reg", Admin: "adm", Billing: "bil"}, nil},
		{"the registrant changes to another", DomainContacts{Registrant: "reg2", Billing: "bil"}, nil},
		{"the missing required contact is added", DomainContacts{Registrant: "reg", Tech: "tec", Billing: "bil"}, nil},
		{"the prohibited contact is removed", DomainContacts{Registrant: "reg"}, nil},
		{"a required contact is removed", DomainContacts{Billing: "bil"}, ErrEPPContactRequired},
		{"a prohibited contact is replaced by another", DomainContacts{Registrant: "reg", Billing: "bil2"}, ErrEPPContactProhibited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := policy.CheckChange(off, tc.after)
			if tc.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tc.want)
		})
	}

	t.Run("a prohibited contact is not set on a domain that has none", func(t *testing.T) {
		err := policy.CheckChange(DomainContacts{Registrant: "reg", Tech: "tec"}, DomainContacts{Registrant: "reg", Tech: "tec", Billing: "bil"})
		assert.ErrorIs(t, err, ErrEPPContactProhibited)
	})
}
