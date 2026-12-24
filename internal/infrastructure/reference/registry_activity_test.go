package reference

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func activityFixture(t *testing.T, tld string, month entities.ReportMonth) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", tld+"-activity-"+month.Compact()+"-en.csv"))
	require.NoError(t, err)
	return body
}

// The four files ICANN published for .accountant and .accountants, July and
// August 2026 (testdata/PROVENANCE.md).
func TestParseRegistryActivity_RealFiles(t *testing.T) {
	for _, tc := range []struct {
		tld   string
		month entities.ReportMonth
		// A few of the 38 fields, read from the file by eye.
		registrars, creates, checks, rdap int64
	}{
		{"accountant", transactionsJuly, 199, 59, 387686229, 653925},
		{"accountant", transactionsAugust, 201, 173, 355804608, 613303},
		{"accountants", transactionsJuly, 1652, 55, 2151268, 517071},
		{"accountants", transactionsAugust, 1657, 680, 2290792, 583256},
	} {
		name := tc.tld + " " + tc.month.String()
		report, err := ParseRegistryActivity(activityFixture(t, tc.tld, tc.month), tc.tld, tc.month)
		require.NoError(t, err, name)
		assert.Equal(t, tc.tld, report.TLD)
		assert.Equal(t, tc.month, report.Month)
		require.Len(t, report.Values, len(registryActivityHeader), name)
		for i, v := range report.Values {
			assert.Equal(t, registryActivityHeader[i], v.Field, "the fields keep the header's order")
		}
		for field, want := range map[string]int64{
			"operational-registrars": tc.registrars, "srs-dom-create": tc.creates, "srs-dom-check": tc.checks, "rdap-queries": tc.rdap,
		} {
			got, counted := report.Value(field)
			assert.True(t, counted, name+" "+field)
			assert.Equal(t, want, got, name+" "+field)
		}
		// Both registries give zone file access through CZDS and say so
		// where the passwords are counted.
		_, counted := report.Value(entities.RegistryActivityZFAField)
		assert.False(t, counted, name)
		assert.Equal(t, entities.RegistryActivityZFACentralized, report.Values[1].Text)
	}
}

// The layouts the report had before 2026 (testdata/PROVENANCE.md): 39
// columns in 2016, with the registrars ramping up and a count of zone file
// access passwords; 37 in 2020, before rdap-queries.
func TestParseRegistryActivity_OlderLayouts(t *testing.T) {
	early := entities.ReportMonth{Year: 2016, Month: 1}
	report, err := ParseRegistryActivity(activityFixture(t, "accountant", early), "accountant", early)
	require.NoError(t, err)
	require.Len(t, report.Values, 39)
	assert.Equal(t, "ramp-up-registrars", report.Values[1].Field)
	assert.Equal(t, "pre-ramp-up-registrars", report.Values[2].Field)
	for field, want := range map[string]int64{"operational-registrars": 138, "ramp-up-registrars": 138, "pre-ramp-up-registrars": 0, entities.RegistryActivityZFAField: 0, "whois-43-queries": 1530973} {
		got, counted := report.Value(field)
		assert.True(t, counted, field)
		assert.Equal(t, want, got, field)
	}
	_, has := report.Value("rdap-queries")
	assert.False(t, has, "the report did not count RDAP queries yet")

	middle := entities.ReportMonth{Year: 2020, Month: 1}
	report, err = ParseRegistryActivity(activityFixture(t, "accountant", middle), "accountant", middle)
	require.NoError(t, err)
	require.Len(t, report.Values, 37)
	n, counted := report.Value("operational-registrars")
	assert.True(t, counted)
	assert.EqualValues(t, 91, n)
	assert.Equal(t, entities.RegistryActivityZFACentralized, report.Values[1].Text)
	assert.Equal(t, "srs-cont-update", report.Values[36].Field)

	// A row is read against its own file's layout: the 2026 row under the
	// 2020 header has a field too many.
	header := strings.Join(registryActivityHeaders[1], ",") + "\r\n"
	_, err = ParseRegistryActivity([]byte(header+strings.Join(activityRow(nil), ",")), "accountant", middle)
	assert.ErrorIs(t, err, entities.ErrRegistryReportRowInvalid)
}

func activityFile(row ...string) []byte {
	out := strings.Join(registryActivityHeader, ",") + "\r\n"
	if len(row) > 0 {
		out += strings.Join(row, ",")
	}
	return []byte(out)
}

func activityRow(change func(row []string)) []string {
	row := make([]string, len(registryActivityHeader))
	for i := range row {
		row[i] = "0"
	}
	if change != nil {
		change(row)
	}
	return row
}

func TestParseRegistryActivity(t *testing.T) {
	august := transactionsAugust

	// A registry that counts its zone file access passwords, with a byte
	// order mark and a line end after the row.
	body := append(append([]byte{0xEF, 0xBB, 0xBF}, activityFile(activityRow(func(row []string) { row[0], row[1] = "12", "3" })...)...), '\r', '\n')
	report, err := ParseRegistryActivity(body, "gym", august)
	require.NoError(t, err)
	n, counted := report.Value(entities.RegistryActivityZFAField)
	assert.True(t, counted)
	assert.EqualValues(t, 3, n)

	// "czds" in another case is the same statement.
	report, err = ParseRegistryActivity(activityFile(activityRow(func(row []string) { row[1] = " czds " })...), "gym", august)
	require.NoError(t, err)
	assert.Equal(t, entities.RegistryActivityZFACentralized, report.Values[1].Text)

	for name, tc := range map[string]struct {
		body []byte
		want error
	}{
		"empty":                    {nil, entities.ErrRegistryReportHeader},
		"a transactions report":    {transactionsFixture(t, "accountant", transactionsJuly), entities.ErrRegistryReportHeader},
		"a column short":           {[]byte(strings.Join(registryActivityHeader[1:], ",") + "\r\n0"), entities.ErrRegistryReportHeader},
		"a column renamed":         {bytes.Replace(activityFile(activityRow(nil)...), []byte("rdap-queries"), []byte("rdap-lookups"), 1), entities.ErrRegistryReportHeader},
		"an error page":            {[]byte("<html><body>Not here</body></html>"), entities.ErrRegistryReportHeader},
		"no row":                   {activityFile(), entities.ErrRegistryReportRowInvalid},
		"two rows":                 {append(append(activityFile(activityRow(nil)...), '\r', '\n'), []byte(strings.Join(activityRow(nil), ","))...), entities.ErrRegistryReportRowInvalid},
		"a short row":              {activityFile(activityRow(nil)[1:]...), entities.ErrRegistryReportRowInvalid},
		"a negative count":         {activityFile(activityRow(func(row []string) { row[10] = "-1" })...), entities.ErrRegistryReportRowInvalid},
		"a fraction":               {activityFile(activityRow(func(row []string) { row[10] = "1.5" })...), entities.ErrRegistryReportRowInvalid},
		"an empty field":           {activityFile(activityRow(func(row []string) { row[10] = "" })...), entities.ErrRegistryReportRowInvalid},
		"CZDS where a count goes":  {activityFile(activityRow(func(row []string) { row[0] = "CZDS" })...), entities.ErrRegistryReportRowInvalid},
		"other text for passwords": {activityFile(activityRow(func(row []string) { row[1] = "n/a" })...), entities.ErrRegistryReportRowInvalid},
		"not UTF-8":                {append(activityFile(activityRow(nil)...), 0xff), entities.ErrReferenceMalformed},
		"an unclosed quote":        {append(activityFile(), []byte(`"1,2`)...), entities.ErrReferenceMalformed},
		"too large":                {make([]byte, entities.RegistryReportMaxBytes+1), entities.ErrReferenceResponseLarge},
	} {
		_, err := ParseRegistryActivity(tc.body, "gym", august)
		assert.ErrorIs(t, err, tc.want, name)
	}

	_, err = ParseRegistryActivity(activityFile(activityRow(nil)...), "example.com", august)
	assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
}
