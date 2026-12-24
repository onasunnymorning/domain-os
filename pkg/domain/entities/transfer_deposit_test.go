package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func depositTransferFixture() (*Domain, DepositTransfer) {
	expiry := time.Date(2027, 2, 23, 23, 59, 59, 0, time.UTC)
	d := &Domain{RoID: "123_DOM-TEST", Name: "moving.example", ClID: "losing", ExpiryDate: expiry}
	d.Status.PendingTransfer = true
	requested := time.Date(2026, 10, 8, 15, 5, 43, 0, time.UTC)
	return d, DepositTransfer{
		Status:         TransferStatusPending,
		RequestingClID: "gaining",
		RequestedAt:    requested,
		ActingClID:     "losing",
		ActionDate:     requested.AddDate(0, 0, 5),
		ExpiryDate:     expiry.AddDate(1, 0, 0),
	}
}

func TestPendingTransferFromDeposit(t *testing.T) {
	t.Run("a pending block becomes the domain's pending transfer", func(t *testing.T) {
		d, b := depositTransferFixture()
		before := *d

		tr, err := d.PendingTransferFromDeposit(b)
		require.NoError(t, err)

		assert.Equal(t, &DomainTransfer{
			DomainRoID: "123_DOM-TEST", DomainName: "moving.example", Status: TransferStatusPending,
			RequestingClID: "gaining", RequestedAt: b.RequestedAt,
			LosingClID: "losing", ActingClID: "losing", ActionDate: b.ActionDate,
			Years: 1, ExpiryDate: b.ExpiryDate,
		}, tr)
		assert.Equal(t, before, *d, "the domain is not changed")
	})

	t.Run("the period is read from the block's expiry", func(t *testing.T) {
		d, b := depositTransferFixture()
		for _, c := range []struct {
			name   string
			expiry time.Time
			years  int
			want   time.Time
		}{
			{"none: the transfer changes no expiry", time.Time{}, 0, d.ExpiryDate},
			{"the domain's own expiry", d.ExpiryDate, 0, d.ExpiryDate},
			{"two years on", d.ExpiryDate.AddDate(2, 0, 0), 2, d.ExpiryDate.AddDate(2, 0, 0)},
			{"a day short of a year", d.ExpiryDate.AddDate(1, 0, -1), 1, d.ExpiryDate.AddDate(1, 0, -1)},
			{"before the domain's expiry", d.ExpiryDate.AddDate(-1, 0, 0), 0, d.ExpiryDate.AddDate(-1, 0, 0)},
			{"further than any transfer goes", d.ExpiryDate.AddDate(30, 0, 0), 10, d.ExpiryDate.AddDate(30, 0, 0)},
		} {
			b.ExpiryDate = c.expiry
			tr, err := d.PendingTransferFromDeposit(b)
			require.NoError(t, err, c.name)
			assert.Equal(t, c.years, tr.Years, c.name)
			assert.Equal(t, c.want, tr.ExpiryDate, c.name)
		}
	})

	t.Run("what is not a pending transfer of the domain is refused", func(t *testing.T) {
		for name, change := range map[string]func(d *Domain, b *DepositTransfer){
			"the domain is not pendingTransfer":   func(d *Domain, _ *DepositTransfer) { d.Status.PendingTransfer = false },
			"the transfer was answered":           func(_ *Domain, b *DepositTransfer) { b.Status = TransferStatusClientApproved },
			"no status":                           func(_ *Domain, b *DepositTransfer) { b.Status = "" },
			"no requesting registrar":             func(_ *Domain, b *DepositTransfer) { b.RequestingClID = "" },
			"requested by the sponsor":            func(_ *Domain, b *DepositTransfer) { b.RequestingClID = "losing" },
			"the acting registrar is not sponsor": func(_ *Domain, b *DepositTransfer) { b.ActingClID = "gaining" },
			"no acting registrar":                 func(_ *Domain, b *DepositTransfer) { b.ActingClID = "" },
			"no request date":                     func(_ *Domain, b *DepositTransfer) { b.RequestedAt = time.Time{} },
			"no action date":                      func(_ *Domain, b *DepositTransfer) { b.ActionDate = time.Time{} },
		} {
			d, b := depositTransferFixture()
			change(d, &b)
			tr, err := d.PendingTransferFromDeposit(b)
			assert.ErrorIs(t, err, ErrDepositTransferNotImportable, name)
			assert.Nil(t, tr, name)
		}
	})

	// The registry approves an imported transfer the way it approves its own.
	t.Run("an imported transfer completes like one requested here", func(t *testing.T) {
		d, b := depositTransferFixture()
		tr, err := d.PendingTransferFromDeposit(b)
		require.NoError(t, err)
		now := b.ActionDate.Add(time.Hour)

		require.NoError(t, tr.Resolve(TransferStatusServerApproved, "", now))
		require.NoError(t, d.CompleteTransfer(tr, &Phase{}, now))

		assert.Equal(t, ClIDType("gaining"), d.ClID)
		assert.False(t, d.Status.PendingTransfer)
		assert.Equal(t, b.ExpiryDate, d.ExpiryDate)
		assert.Equal(t, ClIDType("losing"), tr.ActingClID)
	})
}
