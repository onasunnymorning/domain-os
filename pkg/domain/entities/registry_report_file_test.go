package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewReceivedRegistryReport(t *testing.T) {
	const source = "https://www.icann.org/sites/default/files/mrr/peertwo/peertwo-transactions-202606-en.csv"
	retrieved := time.Date(2026, 12, 21, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	body := []byte("the file as received")
	valid := explorePeerTwoJune(t, 35)

	t.Run("a report without problems is a published version of its bytes", func(t *testing.T) {
		received, err := NewReceivedRegistryReport(valid, body, " "+source+" ", retrieved, " 1 ")
		require.NoError(t, err)
		assert.Same(t, valid, received.Report)
		assert.Equal(t, body, received.Body)
		assert.Equal(t, RegistryReportFile{
			TLD: explorePeerTwo, Month: exploreJune, Kind: RegistryReportKindTransactions,
			SHA256: "9a1ed3f3bb2bcc0ee6a8a0d5ff9ee4c2c4a0c9c0d5c7c5f3a1fd1a2a3ab5ba63", ByteSize: 20,
			SourceURL: source, RetrievedAt: retrieved.UTC(), ParserVersion: "1",
			State: RegistryReportFilePublished, ReportedTotal: 40, RowTotal: 40,
		}.withSHA256(received.File.SHA256), received.File, "no ID and no version before it is stored")
		assert.Len(t, received.File.SHA256, 64)
		assert.Equal(t, strings.ToLower(received.File.SHA256), received.File.SHA256)
		assert.Equal(t, time.UTC, received.File.RetrievedAt.Location())
	})

	t.Run("the digest is of the bytes", func(t *testing.T) {
		a, err := NewReceivedRegistryReport(valid, []byte("abc"), source, retrieved, "1")
		require.NoError(t, err)
		assert.Equal(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", a.File.SHA256)
	})

	t.Run("a report with problems is a quarantined version that carries them", func(t *testing.T) {
		bad, err := NewRegistryTransactionsReport(explorePeerTwo, exploreJune, 41, []RegistryReportRow{exploreSponsor(exploreRegistrarB, 35)}, exploreKnown)
		require.NoError(t, err)
		received, err := NewReceivedRegistryReport(bad, body, source, retrieved, "1")
		require.NoError(t, err)
		assert.Equal(t, RegistryReportFileQuarantined, received.File.State)
		assert.Equal(t, bad.Problems, received.File.Problems)
		assert.Equal(t, int64(41), received.File.ReportedTotal)
		assert.Equal(t, int64(35), received.File.RowTotal)
	})

	t.Run("a report that does not add up and says nothing is quarantined all the same", func(t *testing.T) {
		silent := &RegistryTransactionsReport{TLD: explorePeerTwo, Month: exploreJune, ReportedTotal: 90, RowTotal: 87}
		received, err := NewReceivedRegistryReport(silent, body, source, retrieved, "1")
		require.NoError(t, err)
		assert.Equal(t, RegistryReportFileQuarantined, received.File.State)
		assert.Equal(t, []string{"the rows add up to 87 domains, the Totals row reports 90"}, received.File.Problems)
	})

	refused := map[string]struct {
		report *RegistryTransactionsReport
		body   []byte
		source string
		at     time.Time
		parser string
		want   error
	}{
		"no report":                  {nil, body, source, retrieved, "1", ErrRegistryReportFileInvalid},
		"no bytes":                   {valid, nil, source, retrieved, "1", ErrRegistryReportFileInvalid},
		"too many bytes":             {valid, make([]byte, RegistryReportMaxBytes+1), source, retrieved, "1", ErrRegistryReportFileInvalid},
		"no source":                  {valid, body, "", retrieved, "1", ErrRegistryReportFileInvalid},
		"a source that is a path":    {valid, body, "/tmp/report.csv", retrieved, "1", ErrRegistryReportFileInvalid},
		"a source that is not http":  {valid, body, "ftp://example.org/report.csv", retrieved, "1", ErrRegistryReportFileInvalid},
		"a source that is too long":  {valid, body, source + strings.Repeat("a", 512), retrieved, "1", ErrRegistryReportFileInvalid},
		"no parser version":          {valid, body, source, retrieved, " ", ErrRegistryReportFileInvalid},
		"a parser version too long":  {valid, body, source, retrieved, strings.Repeat("1", 33), ErrRegistryReportFileInvalid},
		"no retrieval time":          {valid, body, source, time.Time{}, "1", ErrRegistryReportFileInvalid},
		"a TLD that is not a label":  {&RegistryTransactionsReport{TLD: "a.b", Month: exploreJune}, body, source, retrieved, "1", ErrReferenceEntryInvalid},
		"a TLD that is not as keyed": {&RegistryTransactionsReport{TLD: "PeerTwo", Month: exploreJune}, body, source, retrieved, "1", ErrRegistryReportFileInvalid},
		"no month":                   {&RegistryTransactionsReport{TLD: explorePeerTwo}, body, source, retrieved, "1", ErrReportMonthInvalid},
	}
	for name, tc := range refused {
		t.Run("refused: "+name, func(t *testing.T) {
			received, err := NewReceivedRegistryReport(tc.report, tc.body, tc.source, tc.at, tc.parser)
			assert.ErrorIs(t, err, tc.want)
			assert.Nil(t, received)
		})
	}
}

// withSHA256 sets the digest, for a comparison that is not about it.
func (f RegistryReportFile) withSHA256(sum string) RegistryReportFile {
	f.SHA256 = sum
	return f
}

func TestRegistryReportFile_Transitions(t *testing.T) {
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	file := func(state RegistryReportFileState) *RegistryReportFile {
		by := int64(9)
		f := &RegistryReportFile{ID: 7, TLD: explorePeerTwo, Month: exploreJune, Kind: RegistryReportKindTransactions, Version: 1, State: state}
		if state == RegistryReportFileSuperseded {
			f.SupersededBy = &by
		}
		return f
	}
	all := []RegistryReportFileState{RegistryReportFilePublished, RegistryReportFileQuarantined, RegistryReportFileSuperseded, RegistryReportFileWithdrawn}

	// Every move, from every state: the three allowed ones and nothing else.
	moves := map[string]struct {
		move func(*RegistryReportFile) error
		from RegistryReportFileState
		to   RegistryReportFileState
	}{
		"supersede": {func(f *RegistryReportFile) error { return f.Supersede(8) }, RegistryReportFilePublished, RegistryReportFileSuperseded},
		"withdraw":  {func(f *RegistryReportFile) error { return f.Withdraw(at) }, RegistryReportFilePublished, RegistryReportFileWithdrawn},
		"republish": {func(f *RegistryReportFile) error { return f.Republish(at) }, RegistryReportFileSuperseded, RegistryReportFilePublished},
	}
	for name, m := range moves {
		for _, state := range all {
			t.Run(name+" from "+string(state), func(t *testing.T) {
				f := file(state)
				before := *f
				err := m.move(f)
				if state == m.from {
					require.NoError(t, err)
					assert.Equal(t, m.to, f.State)
					return
				}
				assert.ErrorIs(t, err, ErrRegistryReportFileTransition)
				assert.Equal(t, before, *f, "a refused move changes nothing")
			})
		}
	}

	t.Run("a superseded version names its successor", func(t *testing.T) {
		f := file(RegistryReportFilePublished)
		require.NoError(t, f.Supersede(8))
		require.NotNil(t, f.SupersededBy)
		assert.Equal(t, int64(8), *f.SupersededBy)
		for _, by := range []int64{0, -1, 7} {
			assert.ErrorIs(t, file(RegistryReportFilePublished).Supersede(by), ErrRegistryReportFileInvalid, "not by nothing and not by itself")
		}
	})
	t.Run("a withdrawn version says when, in UTC", func(t *testing.T) {
		f := file(RegistryReportFilePublished)
		require.NoError(t, f.Withdraw(at))
		require.NotNil(t, f.WithdrawnAt)
		assert.True(t, at.Equal(*f.WithdrawnAt))
		assert.Equal(t, time.UTC, f.WithdrawnAt.Location())
	})
	t.Run("a version published again has no successor and a new publication time", func(t *testing.T) {
		f := file(RegistryReportFileSuperseded)
		require.NoError(t, f.Republish(at))
		assert.Nil(t, f.SupersededBy)
		require.NotNil(t, f.PublishedAt)
		assert.True(t, at.Equal(*f.PublishedAt))
	})
}

func TestParseRegistryReportFileState(t *testing.T) {
	for _, s := range []string{"published", "quarantined", "superseded", "withdrawn"} {
		state, err := ParseRegistryReportFileState(s)
		require.NoError(t, err)
		assert.Equal(t, RegistryReportFileState(s), state)
	}
	for _, s := range []string{"", "Published", "failed", "deleted"} {
		_, err := ParseRegistryReportFileState(s)
		assert.ErrorIs(t, err, ErrRegistryReportFileState)
	}
}

func TestNewRegistryReportCoverage(t *testing.T) {
	v := func(tld string, month ReportMonth, version int, state RegistryReportFileState) RegistryReportFile {
		return RegistryReportFile{TLD: tld, Month: month, Kind: RegistryReportKindTransactions, Version: version, State: state}
	}
	t.Run("grouped by TLD and month, in order, whatever order they come in", func(t *testing.T) {
		coverage, err := NewRegistryReportCoverage([]RegistryReportFile{
			v(explorePeerTwo, exploreJune, 3, RegistryReportFileQuarantined),
			v(explorePeerTwo, exploreMay, 1, RegistryReportFilePublished),
			v(explorePeerOne, exploreJune, 1, RegistryReportFileWithdrawn),
			v(explorePeerTwo, exploreJune, 2, RegistryReportFilePublished),
			v(explorePeerTwo, exploreJune, 1, RegistryReportFileSuperseded),
			v(explorePeerOne, exploreJune, 2, RegistryReportFileQuarantined),
			v("peerthree", exploreJune, 1, RegistryReportFileQuarantined),
			v("peerthree", exploreJune, 2, RegistryReportFileWithdrawn),
		})
		require.NoError(t, err)
		require.Len(t, coverage, 4)

		one := coverage[0]
		assert.Equal(t, explorePeerOne, one.TLD)
		assert.Nil(t, one.Published)
		assert.Equal(t, RegistryReportFileQuarantined, one.State, "with none published, the latest version says why")
		assert.Len(t, one.Versions, 2)

		three := coverage[1]
		assert.Equal(t, "peerthree", three.TLD)
		assert.Equal(t, RegistryReportFileWithdrawn, three.State)

		may, june := coverage[2], coverage[3]
		assert.Equal(t, exploreMay, may.Month)
		assert.Equal(t, RegistryReportFilePublished, may.State)
		assert.Equal(t, exploreJune, june.Month)
		assert.Equal(t, RegistryReportFilePublished, june.State, "a later quarantined version does not hide the published one")
		require.NotNil(t, june.Published)
		assert.Equal(t, 2, june.Published.Version)
		assert.Equal(t, []int{1, 2, 3}, []int{june.Versions[0].Version, june.Versions[1].Version, june.Versions[2].Version})
	})
	t.Run("nothing stored is no coverage, not nil", func(t *testing.T) {
		coverage, err := NewRegistryReportCoverage(nil)
		require.NoError(t, err)
		assert.NotNil(t, coverage)
		assert.Empty(t, coverage)
	})
	t.Run("two published versions of one report are refused", func(t *testing.T) {
		_, err := NewRegistryReportCoverage([]RegistryReportFile{v(explorePeerTwo, exploreJune, 1, RegistryReportFilePublished), v(explorePeerTwo, exploreJune, 2, RegistryReportFilePublished)})
		assert.ErrorIs(t, err, ErrRegistryReportFileInvalid)
	})
	t.Run("an unknown state is refused", func(t *testing.T) {
		_, err := NewRegistryReportCoverage([]RegistryReportFile{v(explorePeerTwo, exploreJune, 1, "deleted")})
		assert.ErrorIs(t, err, ErrRegistryReportFileState)
	})
}

func TestReceivedRegistryReport_Validate(t *testing.T) {
	const source = "https://www.icann.org/sites/default/files/mrr/peertwo/peertwo-transactions-202606-en.csv"
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	receive := func(report *RegistryTransactionsReport) *ReceivedRegistryReport {
		received, err := NewReceivedRegistryReport(report, []byte("the file as received"), source, at, "1")
		require.NoError(t, err)
		return received
	}
	bad, err := NewRegistryTransactionsReport(explorePeerTwo, exploreJune, 41, []RegistryReportRow{exploreSponsor(exploreRegistrarB, 35)}, exploreKnown)
	require.NoError(t, err)

	require.NoError(t, receive(explorePeerTwoJune(t, 35)).Validate(), "as the constructor made it")
	require.NoError(t, receive(bad).Validate(), "a quarantined one too")
	assert.ErrorIs(t, (*ReceivedRegistryReport)(nil).Validate(), ErrRegistryReportFileInvalid)

	one := int64(1)
	changed := map[string]func(r *ReceivedRegistryReport){
		"no report":                    func(r *ReceivedRegistryReport) { r.Report = nil },
		"an ID":                        func(r *ReceivedRegistryReport) { r.File.ID = 4 },
		"a version":                    func(r *ReceivedRegistryReport) { r.File.Version = 2 },
		"another kind":                 func(r *ReceivedRegistryReport) { r.File.Kind = "activity" },
		"another TLD":                  func(r *ReceivedRegistryReport) { r.File.TLD = explorePeerOne },
		"another month":                func(r *ReceivedRegistryReport) { r.File.Month = exploreMay },
		"no bytes":                     func(r *ReceivedRegistryReport) { r.Body = nil },
		"other bytes of the same size": func(r *ReceivedRegistryReport) { r.Body = []byte("the file as RECEIVED") },
		"another size":                 func(r *ReceivedRegistryReport) { r.File.ByteSize++ },
		"no state":                     func(r *ReceivedRegistryReport) { r.File.State = "" },
		"superseded":                   func(r *ReceivedRegistryReport) { r.File.State = RegistryReportFileSuperseded },
		"withdrawn":                    func(r *ReceivedRegistryReport) { r.File.State = RegistryReportFileWithdrawn },
		"quarantined without cause":    func(r *ReceivedRegistryReport) { r.File.State = RegistryReportFileQuarantined },
		"another reported total":       func(r *ReceivedRegistryReport) { r.File.ReportedTotal++ },
		"another row total":            func(r *ReceivedRegistryReport) { r.File.RowTotal++ },
		"a publication time":           func(r *ReceivedRegistryReport) { r.File.PublishedAt = &at },
		"a successor":                  func(r *ReceivedRegistryReport) { r.File.SupersededBy = &one },
		"a withdrawal time":            func(r *ReceivedRegistryReport) { r.File.WithdrawnAt = &at },
	}
	for name, change := range changed {
		t.Run("refused: "+name, func(t *testing.T) {
			received := receive(explorePeerTwoJune(t, 35))
			change(received)
			assert.ErrorIs(t, received.Validate(), ErrRegistryReportFileInvalid)
		})
	}
	t.Run("refused: published though its report has problems", func(t *testing.T) {
		received := receive(bad)
		received.File.State = RegistryReportFilePublished
		assert.ErrorIs(t, received.Validate(), ErrRegistryReportFileInvalid)
	})
}

func TestRegistryReportsOf(t *testing.T) {
	one, two := explorePeerOneJune(t), explorePeerTwoJune(t, 35)
	assert.Equal(t, []*RegistryTransactionsReport{one, two}, RegistryReportsOf([]PublishedRegistryReport{{Report: one}, {Report: two}}))
	assert.Empty(t, RegistryReportsOf(nil))
	assert.NotNil(t, RegistryReportsOf(nil))
}
