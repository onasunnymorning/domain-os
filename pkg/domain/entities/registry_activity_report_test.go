package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRegistryReportKind(t *testing.T) {
	for _, tc := range [][2]string{{"transactions", RegistryReportKindTransactions}, {" Activity ", RegistryReportKindActivity}} {
		got, err := ParseRegistryReportKind(tc[0])
		require.NoError(t, err, tc[0])
		assert.Equal(t, tc[1], got)
	}
	for _, raw := range []string{"", "zone", "transactions,activity"} {
		_, err := ParseRegistryReportKind(raw)
		assert.ErrorIs(t, err, ErrRegistryReportKindInvalid, raw)
	}
	assert.Equal(t, []string{"transactions", "activity"}, RegistryReportKinds())
}

func TestNewRegistryActivityReport(t *testing.T) {
	august := ReportMonth{2026, time.August}
	values := []RegistryActivityValue{
		{Field: "operational-registrars", Value: 201},
		{Field: RegistryActivityZFAField, Text: RegistryActivityZFACentralized},
		{Field: "srs-dom-create", Value: 173},
	}
	report, err := NewRegistryActivityReport("Accountant.", august, values)
	require.NoError(t, err)
	assert.Equal(t, "accountant", report.TLD)
	assert.Equal(t, values, report.Values, "in the order given")

	n, counted := report.Value("srs-dom-create")
	assert.True(t, counted)
	assert.EqualValues(t, 173, n)
	_, counted = report.Value(RegistryActivityZFAField)
	assert.False(t, counted, "CZDS is not a count")
	_, counted = report.Value("rdap-queries")
	assert.False(t, counted, "a field the report does not have")

	// A registry that counts its passwords reports a number there.
	_, err = NewRegistryActivityReport("gym", august, []RegistryActivityValue{{Field: RegistryActivityZFAField, Value: 3}})
	require.NoError(t, err)

	for name, tc := range map[string]struct {
		values []RegistryActivityValue
		want   error
	}{
		"no field":                  {nil, ErrRegistryReportRowInvalid},
		"a negative count":          {[]RegistryActivityValue{{Field: "srs-dom-create", Value: -1}}, ErrRegistryReportRowInvalid},
		"a field twice":             {[]RegistryActivityValue{{Field: "srs-dom-create"}, {Field: "srs-dom-create"}}, ErrRegistryReportRowInvalid},
		"a field with no name":      {[]RegistryActivityValue{{Field: ""}}, ErrRegistryReportRowInvalid},
		"a name that is not a name": {[]RegistryActivityValue{{Field: "srs dom create"}}, ErrRegistryReportRowInvalid},
		"an upper-case name":        {[]RegistryActivityValue{{Field: "SRS-dom-create"}}, ErrRegistryReportRowInvalid},
		"text under a count":        {[]RegistryActivityValue{{Field: "srs-dom-create", Text: "CZDS"}}, ErrRegistryReportRowInvalid},
		"other text under zfa":      {[]RegistryActivityValue{{Field: RegistryActivityZFAField, Text: "n/a"}}, ErrRegistryReportRowInvalid},
		"text and a count":          {[]RegistryActivityValue{{Field: RegistryActivityZFAField, Text: "CZDS", Value: 2}}, ErrRegistryReportRowInvalid},
	} {
		_, err := NewRegistryActivityReport("gym", august, tc.values)
		assert.ErrorIs(t, err, tc.want, name)
	}
	_, err = NewRegistryActivityReport("example.com", august, values)
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
	_, err = NewRegistryActivityReport("gym", ReportMonth{2026, 13}, values)
	assert.ErrorIs(t, err, ErrReportMonthInvalid)
	many := make([]RegistryActivityValue, registryActivityFieldsMax+1)
	for i := range many {
		many[i].Field = "f" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	_, err = NewRegistryActivityReport("gym", august, many)
	assert.ErrorIs(t, err, ErrRegistryReportRowInvalid)
}

func TestNewReceivedRegistryActivityReport(t *testing.T) {
	august := ReportMonth{2026, time.August}
	at := time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC)
	report, err := NewRegistryActivityReport("accountant", august, []RegistryActivityValue{{Field: "srs-dom-create", Value: 173}})
	require.NoError(t, err)
	body := []byte("srs-dom-create\r\n173")

	received, err := NewReceivedRegistryActivityReport(report, body, "https://reports.example/mrr/accountant/accountant-activity-202608-en.csv", at, "1")
	require.NoError(t, err)
	assert.Equal(t, RegistryReportKindActivity, received.File.Kind)
	assert.Equal(t, RegistryReportFilePublished, received.File.State, "an activity report is never quarantined")
	assert.Zero(t, received.File.ReportedTotal)
	assert.Zero(t, received.File.RowTotal)
	assert.Nil(t, received.Report)
	assert.EqualValues(t, len(body), received.File.ByteSize)
	require.NoError(t, received.Validate())

	_, err = NewReceivedRegistryActivityReport(nil, body, "https://reports.example/x", at, "1")
	assert.ErrorIs(t, err, ErrRegistryReportFileInvalid)
	_, err = NewReceivedRegistryActivityReport(report, nil, "https://reports.example/x", at, "1")
	assert.ErrorIs(t, err, ErrRegistryReportFileInvalid)
	_, err = NewReceivedRegistryActivityReport(report, body, "ftp://reports.example/x", at, "1")
	assert.ErrorIs(t, err, ErrRegistryReportFileInvalid)

	// A version put together by hand is refused before it is written.
	transactions, err := NewRegistryTransactionsReport("accountant", august, 0, nil, nil)
	require.NoError(t, err)
	for name, change := range map[string]func(r *ReceivedRegistryReport){
		"the other kind's name":  func(r *ReceivedRegistryReport) { r.File.Kind = RegistryReportKindTransactions },
		"a kind that is not one": func(r *ReceivedRegistryReport) { r.File.Kind = "zone" },
		"both reports":           func(r *ReceivedRegistryReport) { r.Report = transactions },
		"quarantined":            func(r *ReceivedRegistryReport) { r.File.State = RegistryReportFileQuarantined },
		"a total":                func(r *ReceivedRegistryReport) { r.File.ReportedTotal = 5 },
		"another month":          func(r *ReceivedRegistryReport) { r.File.Month = ReportMonth{2026, time.July} },
		"other bytes":            func(r *ReceivedRegistryReport) { r.Body = []byte("srs-dom-create\r\n174") },
		"no field in the report": func(r *ReceivedRegistryReport) {
			r.Activity = &RegistryActivityReport{TLD: "accountant", Month: august}
		},
		"stored already":           func(r *ReceivedRegistryReport) { r.File.ID = 4 },
		"no report of either kind": func(r *ReceivedRegistryReport) { r.Activity = nil },
	} {
		changed := *received
		change(&changed)
		assert.ErrorIs(t, changed.Validate(), ErrRegistryReportFileInvalid, name)
	}

	// And a transactions version cannot carry an activity report.
	tx, err := NewReceivedRegistryReport(transactions, []byte("x"), "https://reports.example/x", at, "1")
	require.NoError(t, err)
	require.NoError(t, tx.Validate())
	tx.Activity = report
	assert.ErrorIs(t, tx.Validate(), ErrRegistryReportFileInvalid)
}
