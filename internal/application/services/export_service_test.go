package services

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var exportTestNow = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

// memExportRepo is an in-memory repositories.ExportRepository that holds
// the same rule as the real one: a part is stored only as the next one.
type memExportRepo struct {
	exports   map[string]entities.Export
	parts     map[string][][]byte
	appendErr error // returned once, by the next AppendPart
	deleted   int
}

func newMemExportRepo() *memExportRepo {
	return &memExportRepo{exports: map[string]entities.Export{}, parts: map[string][][]byte{}}
}

func (r *memExportRepo) Create(_ context.Context, e *entities.Export) error {
	r.exports[e.ID] = *e
	return nil
}

func (r *memExportRepo) Get(_ context.Context, id string) (*entities.Export, error) {
	e, ok := r.exports[id]
	if !ok {
		return nil, entities.ErrExportNotFound
	}
	return &e, nil
}

func (r *memExportRepo) ListByRequester(_ context.Context, requestedBy, _ string, _ int) ([]*entities.Export, string, error) {
	var out []*entities.Export
	for _, e := range r.exports {
		if e.RequestedBy == requestedBy {
			out = append(out, &e)
		}
	}
	return out, "", nil
}

func (r *memExportRepo) Save(_ context.Context, e *entities.Export) error {
	stored, ok := r.exports[e.ID]
	if !ok {
		return entities.ErrExportNotFound
	}
	stored.State, stored.Error = e.State, e.Error
	stored.StartedAt, stored.CompletedAt, stored.ExpiresAt = e.StartedAt, e.CompletedAt, e.ExpiresAt
	r.exports[e.ID] = stored
	return nil
}

func (r *memExportRepo) AppendPart(_ context.Context, e *entities.Export, data []byte) error {
	if r.appendErr != nil {
		err := r.appendErr
		r.appendErr = nil
		return err
	}
	stored := r.exports[e.ID]
	if stored.Parts != e.Parts-1 {
		return entities.ErrExportPartOutOfOrder
	}
	stored.Rows, stored.Bytes, stored.Parts, stored.Cursor = e.Rows, e.Bytes, e.Parts, e.Cursor
	r.exports[e.ID] = stored
	r.parts[e.ID] = append(r.parts[e.ID], data)
	return nil
}

func (r *memExportRepo) Part(_ context.Context, id string, seq int) ([]byte, error) {
	if seq >= len(r.parts[id]) {
		return nil, entities.ErrExportNotFound
	}
	return r.parts[id][seq], nil
}

func (r *memExportRepo) DeleteExpiredParts(context.Context, time.Time) (int64, error) {
	r.deleted++
	return 0, nil
}

// numberedSource is a list of n rows, "row-0" to "row-(n-1)", whose cursor
// is the index of the next row.
type numberedSource struct {
	n       int
	reads   int
	filters []string
	err     error
}

func (s *numberedSource) Kind() entities.ExportKind { return entities.ExportKindDomains }
func (s *numberedSource) Header() []string          { return []string{"Name", "N"} }

func (s *numberedSource) Page(_ context.Context, filter json.RawMessage, cursor string, size int) ([][]string, string, error) {
	s.reads++
	s.filters = append(s.filters, string(filter))
	if s.err != nil {
		return nil, "", s.err
	}
	start := 0
	if cursor != "" {
		start, _ = strconv.Atoi(cursor)
	}
	end := min(start+size, s.n)
	rows := make([][]string, 0, end-start)
	for i := start; i < end; i++ {
		rows = append(rows, []string{fmt.Sprintf("row-%d", i), strconv.Itoa(i)})
	}
	next := ""
	if end < s.n {
		next = strconv.Itoa(end)
	}
	return rows, next, nil
}

type fakeExportStarter struct {
	started []string
	err     error
}

func (f *fakeExportStarter) StartExport(_ context.Context, id string) error {
	f.started = append(f.started, id)
	return f.err
}

func exportService(repo *memExportRepo, src interfaces.ExportSource, starter interfaces.ExportStarter, directRows int) *ExportService {
	opts := []ExportOption{
		WithExportDirectRows(directRows),
		WithExportClock(func() time.Time { return exportTestNow }, func() string { return "e-1" }),
	}
	if starter != nil {
		opts = append(opts, WithExportStarter(starter))
	}
	return NewExportService(repo, []interfaces.ExportSource{src}, opts...)
}

func csvRecords(t *testing.T, body []byte) [][]string {
	t.Helper()
	r := csv.NewReader(bytes.NewReader(body))
	// The file's first line is its note (entities.ExportNote).
	r.Comment = '#'
	records, err := r.ReadAll()
	require.NoError(t, err)
	return records
}

// firstLine is the note a file starts with.
func firstLine(body []byte) string {
	line, _, _ := bytes.Cut(body, []byte("\n"))
	return string(line)
}

type exportTestFilter struct{ TLD string }

func (f exportTestFilter) Describe() []string { return []string{"TLD " + f.TLD} }

func TestExportRequestDirect(t *testing.T) {
	ctx := context.Background()

	t.Run("a list under the cutoff is the answer itself", func(t *testing.T) {
		repo, src, starter := newMemExportRepo(), &numberedSource{n: 2500}, &fakeExportStarter{}
		answer, err := exportService(repo, src, starter, 10_000).Request(ctx, entities.ExportKindDomains, exportTestFilter{TLD: "example"}, "admin")
		require.NoError(t, err)
		require.NotNil(t, answer.File)
		assert.Nil(t, answer.Export)
		assert.Equal(t, 2500, answer.File.Rows)
		assert.Equal(t, "domains-20261226-100000.csv", answer.File.Name)

		records := csvRecords(t, answer.File.Body)
		require.Len(t, records, 2501)
		assert.Equal(t, []string{"Name", "N"}, records[0])
		assert.Equal(t, []string{"row-0", "0"}, records[1])
		assert.Equal(t, []string{"row-2499", "2499"}, records[2500])
		assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC. Filters: TLD example", firstLine(answer.File.Body), "the file says what it was made with")

		assert.Equal(t, 3, src.reads)
		assert.Equal(t, `{"TLD":"example"}`, src.filters[0], "the source reads the filter that was asked with")
		assert.Empty(t, starter.started)
		assert.Empty(t, repo.exports, "a direct export leaves no record")
	})

	t.Run("exactly the cutoff is still direct", func(t *testing.T) {
		starter := &fakeExportStarter{}
		answer, err := exportService(newMemExportRepo(), &numberedSource{n: 2000}, starter, 2000).Request(ctx, entities.ExportKindDomains, nil, "admin")
		require.NoError(t, err)
		require.NotNil(t, answer.File)
		assert.Equal(t, 2000, answer.File.Rows)
		assert.Empty(t, starter.started)
	})

	t.Run("an empty list is a file with only the header", func(t *testing.T) {
		answer, err := exportService(newMemExportRepo(), &numberedSource{}, nil, 10).Request(ctx, entities.ExportKindDomains, nil, "admin")
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"Name", "N"}}, csvRecords(t, answer.File.Body))
		assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC. Filters: none (the whole list)", firstLine(answer.File.Body))
	})

	t.Run("a list with no source is refused", func(t *testing.T) {
		_, err := exportService(newMemExportRepo(), &numberedSource{}, nil, 10).Request(ctx, entities.ExportKindRegistrars, nil, "admin")
		require.ErrorIs(t, err, entities.ErrExportKindUnknown)
	})

	t.Run("a failed read is an error, not a short file", func(t *testing.T) {
		boom := errors.New("connection reset")
		_, err := exportService(newMemExportRepo(), &numberedSource{n: 5, err: boom}, nil, 10).Request(ctx, entities.ExportKindDomains, nil, "admin")
		require.ErrorIs(t, err, boom)
	})
}

func TestExportRequestBackground(t *testing.T) {
	ctx := context.Background()

	t.Run("a list over the cutoff is recorded and handed to the worker", func(t *testing.T) {
		repo, src, starter := newMemExportRepo(), &numberedSource{n: 2001}, &fakeExportStarter{}
		answer, err := exportService(repo, src, starter, 2000).Request(ctx, entities.ExportKindDomains, exportTestFilter{TLD: "example"}, "admin")
		require.NoError(t, err)
		assert.Nil(t, answer.File)
		require.NotNil(t, answer.Export)
		assert.Equal(t, entities.ExportPending, answer.Export.State)
		assert.Equal(t, "admin", answer.Export.RequestedBy)
		assert.JSONEq(t, `{"TLD":"example"}`, string(answer.Export.Filter))
		assert.Equal(t, []string{"TLD example"}, answer.Export.Criteria, "the filter is kept in words too")
		assert.Equal(t, []string{"e-1"}, starter.started)
		assert.Contains(t, repo.exports, "e-1")
		assert.Equal(t, 3, src.reads, "it stops reading at the page that passes the cutoff")
	})

	t.Run("an export that cannot be started is refused and kept as failed", func(t *testing.T) {
		repo, starter := newMemExportRepo(), &fakeExportStarter{err: errors.New("temporal unreachable")}
		_, err := exportService(repo, &numberedSource{n: 50}, starter, 10).Request(ctx, entities.ExportKindDomains, nil, "admin")
		require.ErrorIs(t, err, entities.ErrExportNotStarted)
		assert.Equal(t, entities.ExportFailed, repo.exports["e-1"].State)
	})

	t.Run("a process with no way to the worker refuses, and records nothing", func(t *testing.T) {
		repo := newMemExportRepo()
		_, err := exportService(repo, &numberedSource{n: 50}, nil, 10).Request(ctx, entities.ExportKindDomains, nil, "admin")
		require.ErrorIs(t, err, entities.ErrExportNotStarted)
		assert.Empty(t, repo.exports)
	})
}

func TestExportRunAndFetch(t *testing.T) {
	ctx := context.Background()
	repo, src := newMemExportRepo(), &numberedSource{n: 2300}
	svc := exportService(repo, src, &fakeExportStarter{}, 1000)
	_, err := svc.Request(ctx, entities.ExportKindDomains, exportTestFilter{TLD: "example"}, "admin")
	require.NoError(t, err)

	t.Run("the file cannot be fetched before it is written", func(t *testing.T) {
		require.ErrorIs(t, svc.WriteFile(ctx, "e-1", "admin", &bytes.Buffer{}), entities.ErrExportNotReady)
	})

	var beats []int64
	export, err := svc.Run(ctx, "e-1", func(rows int64) { beats = append(beats, rows) })
	require.NoError(t, err)
	assert.Equal(t, entities.ExportCompleted, export.State)
	assert.Equal(t, int64(2300), export.Rows)
	assert.Equal(t, 3, export.Parts)
	assert.Equal(t, []int64{1000, 2000, 2300}, beats)
	assert.Equal(t, 1, repo.deleted, "expired files are pruned when an export runs")

	t.Run("the file is the header once and every row in order", func(t *testing.T) {
		var file bytes.Buffer
		require.NoError(t, svc.WriteFile(ctx, "e-1", "admin", &file))
		assert.Equal(t, int64(file.Len()), export.Bytes, "the recorded size is the size of the file")
		records := csvRecords(t, file.Bytes())
		require.Len(t, records, 2301)
		assert.Equal(t, []string{"Name", "N"}, records[0])
		assert.Equal(t, "# domains export. Asked for 2026-12-26 10:00 UTC. Filters: TLD example", firstLine(file.Bytes()), "the note leads the file, once")
		assert.Equal(t, 1, bytes.Count(file.Bytes(), []byte("# domains export")))
		for i := 1; i <= 2300; i++ {
			require.Equal(t, strconv.Itoa(i-1), records[i][1])
		}
	})

	t.Run("running a completed export again writes nothing", func(t *testing.T) {
		before := src.reads
		again, err := svc.Run(ctx, "e-1", nil)
		require.NoError(t, err)
		assert.Equal(t, int64(2300), again.Rows)
		assert.Equal(t, before, src.reads)
	})

	t.Run("someone else's export does not exist", func(t *testing.T) {
		_, err := svc.Get(ctx, "e-1", "someone-else")
		require.ErrorIs(t, err, entities.ErrExportNotFound)
		var file bytes.Buffer
		require.ErrorIs(t, svc.WriteFile(ctx, "e-1", "someone-else", &file), entities.ErrExportNotFound)
		assert.Zero(t, file.Len())
	})

	t.Run("an expired file is refused", func(t *testing.T) {
		late := NewExportService(repo, []interfaces.ExportSource{src},
			WithExportClock(func() time.Time { return exportTestNow.Add(entities.ExportRetention) }, func() string { return "e-2" }))
		require.ErrorIs(t, late.WriteFile(ctx, "e-1", "admin", &bytes.Buffer{}), entities.ErrExportExpired)
	})
}

func TestExportRunResumes(t *testing.T) {
	ctx := context.Background()
	repo, src := newMemExportRepo(), &numberedSource{n: 3500}
	svc := exportService(repo, src, &fakeExportStarter{}, 1000)
	_, err := svc.Request(ctx, entities.ExportKindDomains, nil, "admin")
	require.NoError(t, err)

	// The first attempt stores one part, then the store fails.
	boom := errors.New("database went away")
	calls := 0
	_, err = svc.Run(ctx, "e-1", func(int64) {
		calls++
		if calls == 1 {
			repo.appendErr = boom
		}
	})
	require.ErrorIs(t, err, boom)
	assert.Equal(t, 1, repo.exports["e-1"].Parts)
	assert.Equal(t, entities.ExportRunning, repo.exports["e-1"].State)

	// The retry carries on after the stored part: no row twice, none missing.
	readsBefore := src.reads
	export, err := svc.Run(ctx, "e-1", nil)
	require.NoError(t, err)
	assert.Equal(t, int64(3500), export.Rows)
	assert.Equal(t, 3, src.reads-readsBefore, "the first page is not read again")

	var file bytes.Buffer
	require.NoError(t, svc.WriteFile(ctx, "e-1", "admin", &file))
	assert.Equal(t, int64(file.Len()), export.Bytes, "a retry neither loses nor doubles bytes")
	records := csvRecords(t, file.Bytes())
	require.Len(t, records, 3501)
	for i := 1; i <= 3500; i++ {
		require.Equal(t, strconv.Itoa(i-1), records[i][1])
	}
}

func TestExportFail(t *testing.T) {
	ctx := context.Background()
	repo := newMemExportRepo()
	svc := exportService(repo, &numberedSource{n: 50}, &fakeExportStarter{}, 10)
	_, err := svc.Request(ctx, entities.ExportKindDomains, nil, "admin")
	require.NoError(t, err)

	require.NoError(t, svc.Fail(ctx, "e-1", "the list could not be read"))
	export, err := svc.Get(ctx, "e-1", "admin")
	require.NoError(t, err)
	assert.Equal(t, entities.ExportFailed, export.State)
	assert.Equal(t, "the list could not be read", export.Error)

	_, err = svc.Run(ctx, "e-1", nil)
	require.ErrorIs(t, err, entities.ErrExportTransition, "a failed export is not written")
	require.ErrorIs(t, svc.Fail(ctx, "nope", "x"), entities.ErrExportNotFound)
}

func TestExportDirectRowsBounds(t *testing.T) {
	for in, want := range map[int]int{0: entities.ExportDirectRowsDefault, -1: entities.ExportDirectRowsDefault, 500: 500, 1_000_000: entities.ExportDirectRowsMax} {
		svc := NewExportService(newMemExportRepo(), nil, WithExportDirectRows(in))
		assert.Equal(t, want, svc.directRows, "%d", in)
	}
}

func TestExportCellsAreNeutralised(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, exportCSV(&out, "", []string{"Name"}, [][]string{{"=cmd|' /C calc'!A0"}, {"Example, Inc."}}))
	records := csvRecords(t, out.Bytes())
	assert.Equal(t, [][]string{{"Name"}, {"'=cmd|' /C calc'!A0"}, {"Example, Inc."}}, records)
}
