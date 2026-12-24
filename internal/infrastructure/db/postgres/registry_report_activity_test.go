package postgres

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func activityFixture(t *testing.T, tld string, month entities.ReportMonth) []byte {
	t.Helper()
	body, err := os.ReadFile(fmt.Sprintf("../../reference/testdata/%s-activity-%s-en.csv", tld, month.Compact()))
	require.NoError(t, err)
	return body
}

func receiveActivity(t *testing.T, body []byte, tld string, month entities.ReportMonth) *entities.ReceivedRegistryReport {
	t.Helper()
	report, err := reference.ParseRegistryActivity(body, tld, month)
	require.NoError(t, err)
	received, err := entities.NewReceivedRegistryActivityReport(report, body,
		fmt.Sprintf("https://www.icann.org/sites/default/files/mrr/%s/%s-activity-%s-en.csv", tld, tld, month.Compact()),
		time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC), reference.RegistryActivityParserVersion)
	require.NoError(t, err)
	return received
}

// TestRegistryReportRepository_Activity stores the registry functions
// activity report next to the transactions report of the same TLD and
// month, against the migrated test database, inside a transaction that is
// rolled back.
func TestRegistryReportRepository_Activity(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewRegistryReportRepository(tx)
	for _, model := range []interface{}{&RegistryReportOriginalRecord{}, &RegistryReportActivityRecord{}, &RegistryReportFactRecord{}, &RegistryReportFileRecord{}} {
		require.NoError(t, deleteAll(tx, model))
	}
	at := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	const tld = "accountant"
	count := func(model interface{}) int64 {
		var n int64
		require.NoError(t, tx.Model(model).Count(&n).Error)
		return n
	}

	body := activityFixture(t, tld, reportAug)
	stored, err := repo.Store(ctx, receiveActivity(t, body, tld, reportAug), at)
	require.NoError(t, err)
	require.True(t, stored.Created)
	assert.Equal(t, entities.RegistryReportKindActivity, stored.File.Kind)
	assert.Equal(t, 1, stored.File.Version)
	assert.Equal(t, entities.RegistryReportFilePublished, stored.File.State)
	assert.Zero(t, stored.File.ReportedTotal)
	assert.EqualValues(t, 38, count(&RegistryReportActivityRecord{}), "one row per field of the report")
	assert.Zero(t, count(&RegistryReportFactRecord{}), "an activity report has no registrar rows")

	// The fields come back as the file has them, in its order.
	activity, err := repo.Activity(ctx, stored.File.ID)
	require.NoError(t, err)
	assert.Equal(t, tld, activity.TLD)
	assert.Equal(t, reportAug, activity.Month)
	require.Len(t, activity.Values, 38)
	assert.Equal(t, entities.RegistryActivityValue{Field: "operational-registrars", Value: 201}, activity.Values[0])
	assert.Equal(t, entities.RegistryActivityValue{Field: entities.RegistryActivityZFAField, Text: entities.RegistryActivityZFACentralized}, activity.Values[1])
	assert.Equal(t, entities.RegistryActivityValue{Field: "rdap-queries", Value: 613303}, activity.Values[37])
	original, err := repo.Original(ctx, stored.File.ID)
	require.NoError(t, err)
	assert.Equal(t, body, original)

	// The same bytes again write nothing.
	again, err := repo.Store(ctx, receiveActivity(t, body, tld, reportAug), at.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, again.Created)
	assert.Equal(t, stored.File.ID, again.File.ID)
	assert.EqualValues(t, 38, count(&RegistryReportActivityRecord{}))

	// The transactions report of the same TLD and month is another report:
	// its own version 1, published beside the activity report.
	transactions, err := repo.Store(ctx, receiveReport(t, reportFixture(t, tld, reportAug), tld, reportAug), at)
	require.NoError(t, err)
	require.True(t, transactions.Created)
	assert.Equal(t, 1, transactions.File.Version)
	assert.Equal(t, entities.RegistryReportFilePublished, transactions.File.State)
	assert.Nil(t, transactions.Superseded, "one kind does not supersede the other")
	_, err = repo.Activity(ctx, transactions.File.ID)
	assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound, "a transactions version has no activity fields")
	_, err = repo.Activity(ctx, 1<<40)
	assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound)

	// A restated activity report supersedes the activity version only.
	restated := bytes.Replace(body, []byte("201,CZDS"), []byte("202,CZDS"), 1)
	require.NotEqual(t, body, restated)
	second, err := repo.Store(ctx, receiveActivity(t, restated, tld, reportAug), at.Add(2*time.Hour))
	require.NoError(t, err)
	require.True(t, second.Created)
	assert.Equal(t, 2, second.File.Version)
	require.NotNil(t, second.Superseded)
	assert.Equal(t, stored.File.ID, second.Superseded.ID)
	assert.EqualValues(t, 76, count(&RegistryReportActivityRecord{}), "the superseded version keeps its fields")

	coverage, err := repo.Coverage(ctx, []string{tld})
	require.NoError(t, err)
	require.Len(t, coverage, 2, "one line per kind of the month")
	assert.Equal(t, entities.RegistryReportKindActivity, coverage[0].Kind)
	assert.Len(t, coverage[0].Versions, 2)
	require.NotNil(t, coverage[0].Published)
	assert.Equal(t, second.File.ID, coverage[0].Published.ID)
	assert.Equal(t, entities.RegistryReportKindTransactions, coverage[1].Kind)
	require.NotNil(t, coverage[1].Published)
	assert.Equal(t, transactions.File.ID, coverage[1].Published.ID)

	// Explore reads the transactions report only, whatever else is stored.
	published, err := repo.PublishedTransactionsReports(ctx, []string{tld}, reportAug)
	require.NoError(t, err)
	require.Len(t, published, 1)
	assert.Equal(t, transactions.File.ID, published[0].File.ID)

	// The overview sums the versions up per kind, without reading them.
	july := store2(t, repo, ctx, receiveReport(t, reportFixture(t, tld, reportJuly), tld, reportJuly), at)
	series, err := repo.Series(ctx)
	require.NoError(t, err)
	require.Len(t, series, 2)
	assert.Equal(t, entities.RegistryReportSeries{
		TLD: tld, Kind: entities.RegistryReportKindActivity, Months: 1, First: reportAug, Latest: reportAug,
		Versions: 2, Published: 1, Superseded: 1, LastRetrievedAt: second.File.RetrievedAt,
	}, series[0])
	assert.Equal(t, entities.RegistryReportKindTransactions, series[1].Kind)
	assert.Equal(t, 2, series[1].Months)
	assert.Equal(t, reportJuly, series[1].First)
	assert.Equal(t, reportAug, series[1].Latest)
	assert.Equal(t, 2, series[1].Published)

	// One version, with what was read from it.
	detail, err := repo.Detail(ctx, second.File.ID)
	require.NoError(t, err)
	assert.Equal(t, second.File.ID, detail.File.ID)
	assert.Empty(t, detail.Rows)
	require.Len(t, detail.Values, 38)
	assert.EqualValues(t, 202, detail.Values[0].Value)
	detail, err = repo.Detail(ctx, july.File.ID)
	require.NoError(t, err)
	assert.Empty(t, detail.Values)
	assert.Len(t, detail.Rows, 199, "the registrars of the July transactions report")
	assert.Equal(t, 1, detail.Rows[0].IANAID, "by IANA ID")
	version, err := repo.Version(ctx, july.File.ID)
	require.NoError(t, err)
	assert.Equal(t, july.File, *version)
	_, err = repo.Detail(ctx, 1<<40)
	assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound)
	_, err = repo.Version(ctx, 1<<40)
	assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound)

	// Withdrawing the restated version publishes the first one again.
	withdrawn, err := repo.Withdraw(ctx, second.File.ID, at.Add(3*time.Hour))
	require.NoError(t, err)
	require.NotNil(t, withdrawn.Republished)
	assert.Equal(t, stored.File.ID, withdrawn.Republished.ID)
	first, err := repo.Activity(ctx, stored.File.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 201, first.Values[0].Value)
}

func store2(t *testing.T, repo *RegistryReportRepository, ctx context.Context, received *entities.ReceivedRegistryReport, at time.Time) *entities.RegistryReportStored {
	t.Helper()
	stored, err := repo.Store(ctx, received, at)
	require.NoError(t, err)
	require.True(t, stored.Created)
	return stored
}
