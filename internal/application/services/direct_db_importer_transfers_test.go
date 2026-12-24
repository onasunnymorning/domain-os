package services

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// identityClID is the mapping the escrow workflow imports with: the staged
// database already holds ClIDs.
func identityClID(v string) (string, bool) { return v, true }

func pendingDomain(statuses ...func(*entities.DomainStatus)) *entities.Domain {
	d := &entities.Domain{RoID: "1_DOM-TEST", Name: "moving.example", ClID: "losing", ExpiryDate: time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)}
	d.Status.PendingTransfer = true
	for _, set := range statuses {
		set(&d.Status)
	}
	return d
}

var stagedPending = stagedTransfer{
	ReRr: "gaining", ReDate: "2026-10-08T15:05:43.0Z",
	AcRr: "losing", AcDate: "2026-10-13T15:05:43.0Z",
	ExDate: "2028-05-01T00:00:00.0Z",
}

func TestStagedTransfer_DepositTransfer(t *testing.T) {
	t.Run("registrars are mapped and dates read", func(t *testing.T) {
		clids := map[string]string{"E1": "gaining", "E2": "losing"}
		row := stagedPending
		row.ReRr, row.AcRr = " E1 ", "E2"

		b, err := row.depositTransfer(func(v string) (string, bool) { c, ok := clids[strings.TrimSpace(v)]; return c, ok })
		require.NoError(t, err)
		assert.Equal(t, entities.DepositTransfer{
			Status:         entities.TransferStatusPending,
			RequestingClID: "gaining", RequestedAt: time.Date(2026, 10, 8, 15, 5, 43, 0, time.UTC),
			ActingClID: "losing", ActionDate: time.Date(2026, 10, 13, 15, 5, 43, 0, time.UTC),
			ExpiryDate: time.Date(2028, 5, 1, 0, 0, 0, 0, time.UTC),
		}, b)
	})

	t.Run("an unmapped registrar is refused, naming it", func(t *testing.T) {
		_, err := stagedPending.depositTransfer(func(v string) (string, bool) { return "", v != "gaining" })
		require.ErrorIs(t, err, entities.ErrDepositTransferNotImportable)
		assert.Equal(t, `the requesting registrar "gaining" is not mapped`, transferReason(err))
	})

	t.Run("no expiry is a transfer that changes none; an unreadable one is refused", func(t *testing.T) {
		row := stagedPending
		row.ExDate = ""
		b, err := row.depositTransfer(identityClID)
		require.NoError(t, err)
		assert.True(t, b.ExpiryDate.IsZero())

		row.ExDate = "next year"
		_, err = row.depositTransfer(identityClID)
		require.ErrorIs(t, err, entities.ErrDepositTransferNotImportable)
	})

	t.Run("an unreadable action date is left for the domain to refuse", func(t *testing.T) {
		row := stagedPending
		row.AcDate = "soon"
		b, err := row.depositTransfer(identityClID)
		require.NoError(t, err)
		_, err = pendingDomain().PendingTransferFromDeposit(b)
		require.ErrorIs(t, err, entities.ErrDepositTransferNotImportable)
		assert.Equal(t, "no action date", transferReason(err))
	})
}

func TestPlanTransfer(t *testing.T) {
	t.Run("a pendingTransfer domain with a pending block gets its transfer", func(t *testing.T) {
		d, report := pendingDomain(), RunReport{}
		tr := planTransfer(d, stagedPending, true, identityClID, &report)
		require.NotNil(t, tr)
		assert.Equal(t, entities.ClIDType("gaining"), tr.RequestingClID)
		assert.Equal(t, entities.ClIDType("losing"), tr.LosingClID)
		assert.Equal(t, 1, tr.Years)
		assert.True(t, d.Status.PendingTransfer)
		assert.Empty(t, report.DroppedPendingTransfers)
		assert.Empty(t, report.SkippedTransfers)
	})

	t.Run("a pendingTransfer domain with no block loses the status and is reported", func(t *testing.T) {
		d, report := pendingDomain(), RunReport{}
		assert.Nil(t, planTransfer(d, stagedTransfer{}, false, identityClID, &report))
		assert.False(t, d.Status.PendingTransfer)
		assert.True(t, d.Status.OK, "nothing else is set on it")
		assert.Equal(t, []SkippedItem{{Name: "moving.example", Reason: "the deposit has no pending transfer for the domain"}}, report.DroppedPendingTransfers)
	})

	t.Run("the domain's other statuses stay when the status is dropped", func(t *testing.T) {
		d, report := pendingDomain(func(s *entities.DomainStatus) { s.ClientTransferProhibited = true }), RunReport{}
		assert.Nil(t, planTransfer(d, stagedTransfer{}, false, identityClID, &report))
		assert.False(t, d.Status.PendingTransfer)
		assert.True(t, d.Status.ClientTransferProhibited)
		assert.False(t, d.Status.OK)
	})

	t.Run("a block that is not a transfer of the domain drops the status, with the reason", func(t *testing.T) {
		row := stagedPending
		row.AcRr = "gaining"
		d, report := pendingDomain(), RunReport{}
		assert.Nil(t, planTransfer(d, row, true, identityClID, &report))
		assert.False(t, d.Status.PendingTransfer)
		assert.Equal(t, []SkippedItem{{Name: "moving.example", Reason: `the acting registrar "gaining" is not the domain's sponsor`}}, report.DroppedPendingTransfers)
	})

	t.Run("a pending block for a domain that is not pendingTransfer is skipped and reported", func(t *testing.T) {
		d, report := pendingDomain(), RunReport{}
		d.Status.PendingTransfer, d.Status.OK = false, true
		assert.Nil(t, planTransfer(d, stagedPending, true, identityClID, &report))
		assert.False(t, d.Status.PendingTransfer)
		assert.Equal(t, []SkippedItem{{Name: "moving.example", Reason: "the domain is not pendingTransfer"}}, report.SkippedTransfers)
		assert.Empty(t, report.DroppedPendingTransfers)
	})

	t.Run("a domain with neither is left alone", func(t *testing.T) {
		d, report := pendingDomain(), RunReport{}
		d.Status.PendingTransfer, d.Status.OK = false, true
		assert.Nil(t, planTransfer(d, stagedTransfer{}, false, identityClID, &report))
		assert.Equal(t, RunReport{}, report)
	})
}

func TestRunReportMerge_Transfers(t *testing.T) {
	r := RunReport{ImportedTransfers: 2, DroppedPendingTransfers: []SkippedItem{{Name: "a.example"}}}
	r.Merge(RunReport{ImportedTransfers: 3, CancelledTransfers: 1,
		DroppedPendingTransfers: []SkippedItem{{Name: "b.example"}}, SkippedTransfers: []SkippedItem{{Name: "c.example"}}})
	assert.Equal(t, int64(5), r.ImportedTransfers)
	assert.Equal(t, int64(1), r.CancelledTransfers)
	assert.Len(t, r.DroppedPendingTransfers, 2)
	assert.Len(t, r.SkippedTransfers, 1)
}
