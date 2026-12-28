package entities

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var exportNow = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

func newTestExport(t *testing.T) *Export {
	t.Helper()
	e, err := NewExport("e-1", ExportKindDomains, json.RawMessage(`{"TldEquals":"example"}`), []string{"TLD example"}, "auth0|admin", exportNow)
	require.NoError(t, err)
	return e
}

func TestNewExport(t *testing.T) {
	e := newTestExport(t)
	assert.Equal(t, ExportPending, e.State)
	assert.Equal(t, exportNow, e.CreatedAt)
	assert.Equal(t, "domains-20261226-100000.csv", e.FileName())

	_, err := NewExport(" ", ExportKindDomains, json.RawMessage(`{}`), nil, "", exportNow)
	require.ErrorIs(t, err, ErrExportInvalid)
	_, err = NewExport("e-1", ExportKind("phases"), json.RawMessage(`{}`), nil, "", exportNow)
	require.ErrorIs(t, err, ErrExportKindUnknown)
	_, err = NewExport("e-1", ExportKindDomains, json.RawMessage(`{`), nil, "", exportNow)
	require.ErrorIs(t, err, ErrExportInvalid)
}

func TestExportLifecycle(t *testing.T) {
	e := newTestExport(t)
	require.ErrorIs(t, e.Wrote(10, 64, ""), ErrExportTransition, "nothing is written before it begins")
	require.ErrorIs(t, e.Complete(exportNow), ErrExportTransition)
	require.ErrorIs(t, e.Fetchable(exportNow), ErrExportNotReady)

	require.NoError(t, e.Begin(exportNow))
	assert.True(t, e.PagesLeft(), "a new export has its first page to read")
	require.NoError(t, e.Wrote(1000, 64, "cursor-1"))
	assert.True(t, e.PagesLeft())

	// A retry begins again and keeps both the progress and the first start.
	require.NoError(t, e.Begin(exportNow.Add(time.Minute)))
	assert.Equal(t, exportNow, *e.StartedAt)
	assert.Equal(t, int64(1000), e.Rows)

	require.NoError(t, e.Wrote(12, 64, ""))
	assert.False(t, e.PagesLeft())
	assert.Equal(t, 2, e.Parts)
	assert.Equal(t, int64(1012), e.Rows)
	assert.Equal(t, int64(128), e.Bytes)

	done := exportNow.Add(2 * time.Minute)
	require.NoError(t, e.Complete(done))
	require.NoError(t, e.Fetchable(done))
	require.NoError(t, e.Fetchable(done.Add(ExportRetention-time.Second)))
	require.ErrorIs(t, e.Fetchable(done.Add(ExportRetention)), ErrExportExpired)

	require.ErrorIs(t, e.Fail("late", done), ErrExportTransition, "a completed export stays completed")
	require.ErrorIs(t, e.Begin(done), ErrExportTransition)
}

func TestExportWithNoRowsHasOnePart(t *testing.T) {
	e := newTestExport(t)
	require.NoError(t, e.Begin(exportNow))
	require.NoError(t, e.Wrote(0, 64, ""))
	assert.False(t, e.PagesLeft(), "an empty list is one part, the header")
}

func TestExportStopsAtTheMaximum(t *testing.T) {
	e := newTestExport(t)
	require.NoError(t, e.Begin(exportNow))
	e.Rows = ExportMaxRows - 5
	require.NoError(t, e.Wrote(5, 64, "c"))
	require.ErrorIs(t, e.Wrote(1, 64, "c"), ErrExportTooLarge)
	assert.Equal(t, int64(ExportMaxRows), e.Rows, "a refused part changes nothing")
}

func TestExportFail(t *testing.T) {
	e := newTestExport(t)
	require.NoError(t, e.Fail("the worker could not be reached", exportNow))
	assert.Equal(t, ExportFailed, e.State)
	assert.Equal(t, "the worker could not be reached", e.Error)
	require.ErrorIs(t, e.Begin(exportNow), ErrExportTransition, "a failed export is not picked up again")
}

func TestExportCell(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "",
		"example.com":       "example.com",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1":                "'+1",
		"-1":                "'-1",
		"@SUM(A1)":          "'@SUM(A1)",
		"\t=1":              "'\t=1",
		"\r=1":              "'\r=1",
		"a=b":               "a=b",
	} {
		assert.Equal(t, want, ExportCell(in), "%q", in)
	}
}

func TestExportNote(t *testing.T) {
	at := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC. Filters: none (the whole list)\n", ExportNote(ExportKindDomains, at, []string{}))
	assert.Equal(t, "# registrars export. Asked for 2026-12-26 10:00 UTC. Filters: TLD example | Status ok\n",
		ExportNote(ExportKindRegistrars, at, []string{"TLD example", "Status ok"}))
	// A searched name is the caller's text: it cannot start a row of its
	// own, nor a cell of its own when a spreadsheet opens the line.
	note := ExportNote(ExportKindDomains, at, []string{"Name contains a\r\n=cmd()\nb,=c();=d()\t=e()"})
	assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC. Filters: Name contains a =cmd() b =c() =d() =e()\n", note)
	assert.NotContains(t, note, ",")
	assert.NotContains(t, note, ";")
	// Nor can it end the line with a Unicode separator, or pass for another filter.
	assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC. Filters: Name contains x Status ok =f() | TLD co\n",
		ExportNote(ExportKindDomains, at, []string{"Name contains x | Status ok\u2028=f()\u2029", "TLD co"}))
	// Filters that are not known are not said to be none.
	assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC.\n", ExportNote(ExportKindDomains, at, nil))
}

func TestNewExportKeepsCriteria(t *testing.T) {
	e, err := NewExport("e-1", ExportKindDomains, json.RawMessage(`{}`), nil, "", exportNow)
	require.NoError(t, err)
	assert.Equal(t, []string{}, e.Criteria, "no criteria is an empty list, not null, in the API")
}
