package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenewalPricingValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		rp   RenewalPricing
		ok   bool
	}{
		{"the zero value is current", RenewalPricing{}, true},
		{"current", RenewalPricing{Mode: RenewalPricingCurrent}, true},
		{"current takes no lock settings", RenewalPricing{Mode: RenewalPricingCurrent, LockEnds: GFConditionTransfer}, false},
		{"current takes no lock years", RenewalPricing{Mode: RenewalPricingCurrent, LockYears: 2}, false},
		{"locked until transfer", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionTransfer}, true},
		{"locked for the domain's life", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDelete}, true},
		{"locked for three years", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDate, LockYears: 3}, true},
		{"locked needs an end", RenewalPricing{Mode: RenewalPricingLocked}, false},
		{"an unknown end", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: "never"}, false},
		{"a date needs years", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDate}, false},
		{"years are bounded", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDate, LockYears: MaxRenewalLockYears + 1}, false},
		{"years go with a date only", RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionTransfer, LockYears: 3}, false},
		{"an unknown mode", RenewalPricing{Mode: "frozen"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.rp.Validate()
			if tc.ok {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrInvalidRenewalPricing)
		})
	}
}

func TestPhaseSetRenewalPricing(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	ended := now.AddDate(0, 0, -1)
	locked := RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionTransfer}

	p := &Phase{Name: "ga", Type: PhaseTypeGA, Starts: now.AddDate(-1, 0, 0)}
	require.NoError(t, p.SetRenewalPricing(locked, now))
	assert.Equal(t, locked, p.RenewalPricing)

	require.NoError(t, p.SetRenewalPricing(RenewalPricing{}, now))
	assert.Equal(t, RenewalPricingCurrent, p.RenewalPricing.Mode, "an empty mode is stored as current")

	assert.ErrorIs(t, p.SetRenewalPricing(RenewalPricing{Mode: RenewalPricingLocked}, now), ErrInvalidRenewalPricing)
	assert.Equal(t, RenewalPricingCurrent, p.RenewalPricing.Mode, "a refused change leaves the phase as it was")

	historic := &Phase{Name: "old", Type: PhaseTypeGA, Starts: now.AddDate(-2, 0, 0), Ends: &ended}
	assert.ErrorIs(t, historic.SetRenewalPricing(locked, now), ErrUpdateHistoricPhase)
}

// lockingPhase is a phase in USD that renews at 15.00 and locks it as rp
// says.
func lockingPhase(rp RenewalPricing) *Phase {
	p := &Phase{Name: "founders", Type: PhaseTypeLaunch, Policy: NewPhasePolicy(), RenewalPricing: rp}
	p.Prices = []Price{{Currency: "USD", RegistrationAmount: 50000, RenewalAmount: 1500, TransferAmount: 1500, RestoreAmount: 8000}}
	return p
}

func TestLockRenewalPrice(t *testing.T) {
	created := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	newDomain := func() *Domain { return &Domain{Name: "gold.test", CreatedAt: created} }

	t.Run("a phase that does not lock leaves the domain alone", func(t *testing.T) {
		d := newDomain()
		require.NoError(t, d.LockRenewalPrice(lockingPhase(RenewalPricing{Mode: RenewalPricingCurrent}), nil))
		assert.Equal(t, DomainGrandFathering{}, d.GrandFathering)
		require.NoError(t, d.LockRenewalPrice(lockingPhase(RenewalPricing{}), nil))
		assert.False(t, d.IsGrandFatheredAt(created))
	})
	t.Run("the phase's renewal price, not the price paid", func(t *testing.T) {
		d := newDomain()
		require.NoError(t, d.LockRenewalPrice(lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionTransfer}), nil))
		assert.Equal(t, DomainGrandFathering{GFAmount: 1500, GFCurrency: "USD", GFExpiryCondition: GFConditionTransfer}, d.GrandFathering)
	})
	t.Run("a premium name locks the list's renewal price in the base currency", func(t *testing.T) {
		d := newDomain()
		premium := []*PremiumLabel{
			{Label: "golden", Currency: "USD", RenewalAmount: 1},  // another label the search also matched
			{Label: "gold", Currency: "EUR", RenewalAmount: 9000}, // not the base currency
			{Label: "gold", Currency: "USD", RenewalAmount: 10000},
		}
		require.NoError(t, d.LockRenewalPrice(lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDelete}), premium))
		assert.Equal(t, uint64(10000), d.GrandFathering.GFAmount)
		assert.Equal(t, "USD", d.GrandFathering.GFCurrency)
	})
	t.Run("a premium name with no price in the base currency is refused", func(t *testing.T) {
		d := newDomain()
		err := d.LockRenewalPrice(lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDelete}),
			[]*PremiumLabel{{Label: "gold", Currency: "EUR", RenewalAmount: 9000}})
		assert.ErrorIs(t, err, ErrRenewalPriceNotFound)
		assert.Equal(t, DomainGrandFathering{}, d.GrandFathering)
	})
	t.Run("a phase with no price in its base currency is refused", func(t *testing.T) {
		p := lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDelete})
		p.Prices = nil
		assert.ErrorIs(t, newDomain().LockRenewalPrice(p, nil), ErrRenewalPriceNotFound)
	})
	t.Run("a lock for years ends that long after registration", func(t *testing.T) {
		d := newDomain()
		require.NoError(t, d.LockRenewalPrice(lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDate, LockYears: 3}), nil))
		require.NotNil(t, d.GrandFathering.GFVoidDate)
		void := created.AddDate(3, 0, 0)
		assert.Equal(t, void, *d.GrandFathering.GFVoidDate)
		assert.True(t, d.IsGrandFatheredAt(void.Add(-time.Second)))
		assert.False(t, d.IsGrandFatheredAt(void), "the void date itself is outside the lock")
	})
	t.Run("a free renewal is still a lock", func(t *testing.T) {
		p := lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDelete})
		p.Prices[0].RenewalAmount = 0
		d := newDomain()
		require.NoError(t, d.LockRenewalPrice(p, nil))
		assert.True(t, d.IsGrandFatheredAt(created))
	})
}

// A locked domain renews at its lock under a GA phase that charges more,
// and at the GA price again once the lock's date has come.
func TestLockedRenewalIsPricedByTheLock(t *testing.T) {
	ga := Phase{Name: "ga", Type: PhaseTypeGA, Policy: NewPhasePolicy()}
	ga.Prices = []Price{{Currency: "USD", RegistrationAmount: 3000, RenewalAmount: 3000, TransferAmount: 3000, RestoreAmount: 8000}}
	fx := FX{BaseCurrency: "USD", TargetCurrency: "USD", Rate: 1}
	req := QuoteRequest{DomainName: "gold.test", TransactionType: TransactionTypeRenewal, Currency: "USD", Years: 2, ClID: "rar1"}

	d := &Domain{Name: "gold.test", CreatedAt: time.Now().UTC().AddDate(-1, 0, 0)}
	require.NoError(t, d.LockRenewalPrice(lockingPhase(RenewalPricing{Mode: RenewalPricingLocked, LockEnds: GFConditionDate, LockYears: 3}), nil))

	quote, err := NewPriceEngine(ga, *d, fx, nil).GetQuote(req)
	require.NoError(t, err)
	assert.Equal(t, int64(3000), quote.Price.Amount(), "two years at the locked 15.00")

	auto := req
	auto.TransactionType, auto.Years = TransactionTypeAutoRenewal, 1
	quote, err = NewPriceEngine(ga, *d, fx, nil).GetQuote(auto)
	require.NoError(t, err)
	assert.Equal(t, int64(1500), quote.Price.Amount(), "the expiry loop's renewal keeps the lock too")

	// The governing phase's fees are a registration's: no renewal adds
	// them, locked or not, and a registration does.
	ga.Fees = []Fee{{Name: "setup", Amount: 700, Currency: "USD"}}
	quote, err = NewPriceEngine(ga, *d, fx, nil).GetQuote(req)
	require.NoError(t, err)
	assert.Equal(t, int64(3000), quote.Price.Amount(), "a locked renewal adds no phase fee")
	for _, tx := range []TransactionType{TransactionTypeRenewal, TransactionTypeAutoRenewal, TransactionTypeTransfer, TransactionTypeRestore} {
		plain := req
		plain.TransactionType, plain.Years = tx, 1
		quote, err = NewPriceEngine(ga, Domain{Name: "plain.test"}, fx, nil).GetQuote(plain)
		require.NoError(t, err)
		assert.Empty(t, quote.Fees[:len(quote.Fees)-1], "%s adds no phase fee", tx)
	}
	reg := req
	reg.TransactionType, reg.Years = TransactionTypeRegistration, 1
	quote, err = NewPriceEngine(ga, Domain{Name: "new.test"}, fx, nil).GetQuote(reg)
	require.NoError(t, err)
	assert.Equal(t, int64(3700), quote.Price.Amount(), "the registration pays the price and the fee")
	ga.Fees = nil

	passed := time.Now().UTC().AddDate(0, 0, -1)
	d.GrandFathering.GFVoidDate = &passed
	quote, err = NewPriceEngine(ga, *d, fx, nil).GetQuote(req)
	require.NoError(t, err)
	assert.Equal(t, int64(6000), quote.Price.Amount(), "two years at the GA phase's 30.00 once the lock has ended")
}
