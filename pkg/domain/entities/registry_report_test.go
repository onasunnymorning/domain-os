package entities

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportMonth(t *testing.T) {
	august := ReportMonth{Year: 2026, Month: time.August}

	for _, raw := range []string{"2026-08", "202608", " 2026-08 "} {
		m, err := ParseReportMonth(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, august, m, raw)
	}
	assert.Equal(t, "2026-08", august.String())
	assert.Equal(t, "202608", august.Compact(), "as ICANN writes it in a file name")

	for _, raw := range []string{"", "2026", "2026-8", "2026-13", "2026-00", "202613", "2026/08", "20260x", "2026-08-01", "1999-12", "-02608"} {
		_, err := ParseReportMonth(raw)
		assert.ErrorIs(t, err, ErrReportMonthInvalid, raw)
	}
	_, err := NewReportMonth(2026, 13)
	assert.ErrorIs(t, err, ErrReportMonthInvalid)
	assert.False(t, ReportMonth{}.Valid(), "the zero month is not a month")

	july := ReportMonth{Year: 2026, Month: time.July}
	assert.True(t, july.Before(august))
	assert.False(t, august.Before(july))
	assert.False(t, august.Before(august))
	assert.True(t, ReportMonth{Year: 2025, Month: time.December}.Before(july))

	t.Run("it is YYYY-MM in JSON, as a value and as a key", func(t *testing.T) {
		out, err := json.Marshal(struct {
			Month ReportMonth         `json:"month"`
			By    map[ReportMonth]int `json:"by"`
		}{august, map[ReportMonth]int{july: 1}})
		require.NoError(t, err)
		assert.JSONEq(t, `{"month":"2026-08","by":{"2026-07":1}}`, string(out))

		var in struct {
			Month ReportMonth `json:"month"`
		}
		require.NoError(t, json.Unmarshal([]byte(`{"month":"2026-08"}`), &in))
		assert.Equal(t, august, in.Month)
		assert.ErrorIs(t, json.Unmarshal([]byte(`{"month":"August"}`), &in), ErrReportMonthInvalid)
	})
}

func TestClassifyRegistryReportRow(t *testing.T) {
	for id, want := range map[int]RegistryReportRowClass{
		9994: RegistryReportRowRegistry,
		9995: RegistryReportRowTest,
		9996: RegistryReportRowTest,
		9997: RegistryReportRowMonitoring,
		9998: RegistryReportRowRegistry,
		9999: RegistryReportRowRegistry,
	} {
		assert.Equal(t, want, ClassifyRegistryReportRow(id, false), "%d", id)
		assert.Equal(t, want, ClassifyRegistryReportRow(id, true), "%d is reserved whatever a list says", id)
	}
	assert.Equal(t, RegistryReportRowSponsor, ClassifyRegistryReportRow(146, true))
	assert.Equal(t, RegistryReportRowUnidentified, ClassifyRegistryReportRow(146, false))
	assert.Equal(t, RegistryReportRowSponsor, ClassifyRegistryReportRow(10007, true), "an ID above the reserved block is a registrar like any other")

	t.Run("every reserved ID the platform seeds has a class of its own", func(t *testing.T) {
		for id := range SpecialReservedGurIDs {
			assert.NotEqual(t, RegistryReportRowSponsor, ClassifyRegistryReportRow(id, true), "%d", id)
		}
		for id := range TLDScopedReservedGurIDs {
			assert.Equal(t, RegistryReportRowRegistry, ClassifyRegistryReportRow(id, true), "%d", id)
		}
	})
}

func TestRegistryReportRegistrars(t *testing.T) {
	registrar := RegistryReportRegistrars([]*IANARegistrar{
		{GurID: 1, Name: "Reserved", Status: IANARegistrarStatusReserved},
		{GurID: 146, Name: "GoDaddy.com, LLC", Status: IANARegistrarStatusAccredited},
		{GurID: 1666, Name: "OpenTLD B.V.", Status: IANARegistrarStatusTerminated},
		{GurID: 8, Name: "Test Registrar", Status: "reserved"},
		{GurID: 472, Name: "Dynadot Inc", Status: " accredited "},
		{GurID: 5000, Name: "No status", Status: ""},
		{GurID: 5001, Name: "Unknown status", Status: IANARegistrarStatusUnknown},
		nil,
	})
	assert.True(t, registrar(146))
	assert.True(t, registrar(1666), "a registrar terminated since still sponsored what an older report gives it")
	assert.False(t, registrar(1), "a reserved ID was never a registrar")
	assert.False(t, registrar(4242), "an ID the list does not have")
	assert.False(t, registrar(8), "reserved, however the status is spelled")
	assert.True(t, registrar(472), "accredited, however the status is spelled")
	assert.False(t, registrar(5000), "an entry with no status is not taken for a registrar")
	assert.False(t, registrar(5001), "nor one whose status is not known")
}

func TestNewRegistryTransactionsReport(t *testing.T) {
	june := ReportMonth{Year: 2026, Month: time.June}
	known := func(id int) bool { return id >= 100 && id < 9000 }
	rows := func() []RegistryReportRow {
		return []RegistryReportRow{
			{IANAID: 9998, ReportedName: "Registry Operator acts as Registrar (9998)", TotalDomains: 7},
			{IANAID: 200, ReportedName: "  Registrar \t B ", TotalDomains: 30},
			{IANAID: 100, ReportedName: "Registrar A", TotalDomains: 50},
			{IANAID: 1, ReportedName: "Server", TotalDomains: 0},
		}
	}

	t.Run("a report that adds up", func(t *testing.T) {
		r, err := NewRegistryTransactionsReport(".PeerOne", june, 87, rows(), known)
		require.NoError(t, err)
		assert.Equal(t, "peerone", r.TLD, "the TLD is kept as an A-label")
		assert.Equal(t, june, r.Month)
		assert.Equal(t, int64(87), r.ReportedTotal)
		assert.Equal(t, int64(87), r.RowTotal)
		assert.True(t, r.Reconciles())
		assert.False(t, r.Quarantine())
		assert.Empty(t, r.Problems)
		assert.Equal(t, []RegistryReportRow{
			{IANAID: 1, ReportedName: "Server", TotalDomains: 0, Class: RegistryReportRowUnidentified},
			{IANAID: 100, ReportedName: "Registrar A", TotalDomains: 50, Class: RegistryReportRowSponsor},
			{IANAID: 200, ReportedName: "Registrar B", TotalDomains: 30, Class: RegistryReportRowSponsor},
			{IANAID: 9998, ReportedName: "Registry Operator acts as Registrar (9998)", TotalDomains: 7, Class: RegistryReportRowRegistry},
		}, r.Rows, "by IANA ID, classified, names tidied")
		assert.Equal(t, []RegistryReportRow{{IANAID: 1, ReportedName: "Server", Class: RegistryReportRowUnidentified}}, r.Flagged(),
			"an unidentified ID with no domains is kept and flagged, and holds nothing back")
	})

	t.Run("rows that do not add up to the reported total are quarantined, not refused", func(t *testing.T) {
		r, err := NewRegistryTransactionsReport("peerone", june, 90, rows(), known)
		require.NoError(t, err)
		assert.False(t, r.Reconciles())
		assert.True(t, r.Quarantine())
		assert.Equal(t, []string{"the rows add up to 87 domains, the Totals row reports 90"}, r.Problems)
	})

	t.Run("domains under an ID that is not a registrar are quarantined", func(t *testing.T) {
		in := append(rows(), RegistryReportRow{IANAID: 9100, ReportedName: "Nobody Known", TotalDomains: 3})
		r, err := NewRegistryTransactionsReport("peerone", june, 90, in, known)
		require.NoError(t, err)
		assert.True(t, r.Reconciles())
		assert.True(t, r.Quarantine())
		assert.Equal(t, []string{"IANA ID 9100 (Nobody Known) is not a registrar in IANA's list and has 3 domains"}, r.Problems)
		assert.Len(t, r.Flagged(), 1, "only the one with no domains is merely flagged")
	})

	t.Run("many unidentified IDs are described up to a limit and counted", func(t *testing.T) {
		var in []RegistryReportRow
		for id := 9000; id < 9012; id++ {
			in = append(in, RegistryReportRow{IANAID: id, ReportedName: "Unknown", TotalDomains: 1})
		}
		r, err := NewRegistryTransactionsReport("peerone", june, 12, in, known)
		require.NoError(t, err)
		require.Len(t, r.Problems, 11)
		assert.Equal(t, "and 2 more IDs that are not registrars in IANA's list", r.Problems[10])
	})

	t.Run("with no directory, no ID is a registrar", func(t *testing.T) {
		r, err := NewRegistryTransactionsReport("peerone", june, 87, rows(), nil)
		require.NoError(t, err)
		assert.True(t, r.Quarantine())
		assert.Equal(t, RegistryReportRowRegistry, r.Rows[3].Class, "a reserved ID needs no directory")
	})

	t.Run("a report with no rows and a total of 0 is a report", func(t *testing.T) {
		r, err := NewRegistryTransactionsReport("peerone", june, 0, nil, known)
		require.NoError(t, err)
		assert.False(t, r.Quarantine())
		assert.Empty(t, r.Rows)
	})

	t.Run("refused", func(t *testing.T) {
		_, err := NewRegistryTransactionsReport("co.uk", june, 87, rows(), known)
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid, "not a TLD")

		_, err = NewRegistryTransactionsReport("peerone", ReportMonth{}, 87, rows(), known)
		assert.ErrorIs(t, err, ErrReportMonthInvalid)

		_, err = NewRegistryTransactionsReport("peerone", june, -1, rows(), known)
		assert.ErrorIs(t, err, ErrRegistryReportRowInvalid, "a negative reported total")

		_, err = NewRegistryTransactionsReport("peerone", june, 87, append(rows(), RegistryReportRow{IANAID: 300, TotalDomains: -5}), known)
		assert.ErrorIs(t, err, ErrRegistryReportRowInvalid, "a negative count")

		_, err = NewRegistryTransactionsReport("peerone", june, 87, append(rows(), RegistryReportRow{IANAID: 300, ReportedName: "Foo\x00Bar"}), known)
		assert.ErrorIs(t, err, ErrRegistryReportRowInvalid, "a control character in a name")

		_, err = NewRegistryTransactionsReport("peerone", june, 87, append(rows(), RegistryReportRow{IANAID: 0}), known)
		assert.ErrorIs(t, err, ErrRegistryReportRowInvalid, "an IANA ID of 0")

		_, err = NewRegistryTransactionsReport("peerone", june, 87, append(rows(), RegistryReportRow{IANAID: 100, ReportedName: "Registrar A again"}), known)
		assert.ErrorIs(t, err, ErrRegistryReportDuplicateRegistrar)
	})
}
