package postgres_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

const reportTestdata = "../../reference/testdata"

// backfillDB is a connection of this test's own to the database the
// package's TestMain migrated.
func backfillDB(t *testing.T) *gorm.DB {
	t.Helper()
	host, port := os.Getenv("TEST_DB_HOST"), os.Getenv("TEST_DB_PORT")
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "5432"
	}
	db, err := gorm.Open(pgdriver.Open(fmt.Sprintf("postgres://postgres:unittest@%s:%s/dos_unittests?sslmode=require", host, port)))
	require.NoError(t, err)
	t.Cleanup(func() {
		if pool, err := db.DB(); err == nil {
			_ = pool.Close()
		}
	})
	return db
}

// reportDirectory is IANA's registrar list as the reports are read
// against: every IANA ID of the four files as an accredited registrar,
// and ID 1 as IANA has it, Reserved. It stands in for iana_registrars, a
// table other packages' tests replace whole while this one runs.
type reportDirectory struct{ registrars []*entities.IANARegistrar }

func newReportDirectory(t *testing.T) *reportDirectory {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(reportTestdata, "*-transactions-*-en.csv"))
	require.NoError(t, err)
	require.Len(t, files, 4)
	ids := map[int]bool{}
	for _, file := range files {
		f, err := os.Open(file)
		require.NoError(t, err)
		rows, err := csv.NewReader(f).ReadAll()
		require.NoError(t, f.Close())
		require.NoError(t, err)
		for _, row := range rows[1:] {
			if id, err := strconv.Atoi(strings.TrimSpace(row[1])); err == nil {
				ids[id] = true
			}
		}
	}
	d := &reportDirectory{}
	for id := range ids {
		status := entities.IANARegistrarStatusAccredited
		if id == 1 {
			status = entities.IANARegistrarStatusReserved
		}
		d.registrars = append(d.registrars, &entities.IANARegistrar{GurID: id, Name: "Registrar " + strconv.Itoa(id), Status: status})
	}
	sort.Slice(d.registrars, func(i, j int) bool { return d.registrars[i].GurID < d.registrars[j].GurID })
	return d
}

// List pages by IANA ID as the repository does.
func (d *reportDirectory) List(_ context.Context, pageSize int, pageCursor, _, _ string) ([]*entities.IANARegistrar, error) {
	after, _ := strconv.Atoi(pageCursor)
	var page []*entities.IANARegistrar
	for _, r := range d.registrars {
		if r.GurID > after && len(page) < pageSize {
			page = append(page, r)
		}
	}
	return page, nil
}

func (d *reportDirectory) GetByGurID(context.Context, int) (*entities.IANARegistrar, error) {
	return nil, entities.ErrDirectoryRegistrarNotFound
}

func (d *reportDirectory) Count(context.Context) (int, error) { return len(d.registrars), nil }

// icannSite serves the four real files as ICANN does, 404 for any other
// month, and whatever a test puts in a file's place. It keeps the clock
// the fetcher reads: a pause moves it and nothing sleeps.
type icannSite struct {
	mu       sync.Mutex
	clock    time.Time
	asked    []time.Time
	paths    []string
	override map[string][]byte
	server   *httptest.Server
}

func newICANNSite(t *testing.T) *icannSite {
	t.Helper()
	s := &icannSite{clock: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), override: map[string][]byte{}}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, s.clock)
		s.paths = append(s.paths, r.URL.Path)
		body, replaced := s.override[path.Base(r.URL.Path)]
		s.mu.Unlock()
		if !replaced {
			var err error
			if body, err = os.ReadFile(filepath.Join(reportTestdata, path.Base(r.URL.Path))); err != nil {
				http.NotFound(w, r)
				return
			}
		}
		_, _ = w.Write(body) // #nosec G705 -- a test server writing a fixture file as CSV; nothing renders it
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *icannSite) now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clock
}

func (s *icannSite) wait(_ context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clock = s.clock.Add(d)
	return nil
}

func (s *icannSite) serve(file string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if body == nil {
		delete(s.override, file)
		return
	}
	s.override[file] = body
}

// TestRegistryReportBackfill is the acceptance test of the fetcher (ADR
// 0029 decision 8, plan ticket T4): the demo backfill against a server
// that answers as ICANN does, through the worker's activities, the
// service, the fetcher, the parser and the repository, into Postgres. It
// runs in a transaction that is rolled back. No request leaves the
// machine and nothing sleeps: the spacing is read off an injected clock.
func TestRegistryReportBackfill(t *testing.T) {
	tx := backfillDB(t).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	for _, table := range []string{"reference_registry_report_originals", "reference_registrar_month_facts", "reference_registry_month_activity", "reference_registry_report_files"} {
		require.NoError(t, tx.Exec("DELETE FROM "+table).Error)
	}
	versions := func() int64 {
		var n int64
		require.NoError(t, tx.Table("reference_registry_report_files").Count(&n).Error)
		return n
	}

	ctx := context.Background()
	site := newICANNSite(t)
	repo := postgres.NewRegistryReportRepository(tx)
	fetcher := reference.NewRegistryReports(reference.RegistryReportsConfig{BaseURL: site.server.URL + "/mrr"}, nil, reference.WithRegistryReportsClock(site.now, site.wait))
	svc := services.NewRegistryReportService(repo, newReportDirectory(t), fetcher, services.WithRegistryReportClock(site.now))
	acts := activities.NewRegistryReportActivitiesWithService(svc)

	// run is the workflow's loop: plan, then one report after the other.
	run := func(t *testing.T, selection queries.RegistryReportSelection) map[string]queries.RegistryReportRefresh {
		t.Helper()
		plan, err := acts.PlanRegistryReports(ctx, "test", selection)
		require.NoError(t, err)
		require.True(t, plan.Enabled)
		out := map[string]queries.RegistryReportRefresh{}
		for _, ref := range plan.Reports {
			fetched, err := acts.FetchRegistryReport(ctx, "test", ref)
			require.NoError(t, err, ref.String())
			out[ref.String()] = fetched
		}
		return out
	}
	demo := queries.RegistryReportSelection{TLDs: []string{"accountants", "accountant"}, From: "2026-07", To: "2026-08"}
	reported := map[string]int64{"accountants transactions 2026-07": 1796, "accountants transactions 2026-08": 1807, "accountant transactions 2026-07": 1476, "accountant transactions 2026-08": 1621}
	// operational-registrars of the four activity reports.
	operational := map[string]int64{"accountants activity 2026-07": 1652, "accountants activity 2026-08": 1657, "accountant activity 2026-07": 199, "accountant activity 2026-08": 201}
	july, august := entities.ReportMonth{Year: 2026, Month: time.July}, entities.ReportMonth{Year: 2026, Month: time.August}
	both := []string{"accountants", "accountant"}

	t.Run("the demo backfill stores both reports of each month, published, with ICANN's reported totals", func(t *testing.T) {
		got := run(t, demo)
		require.Len(t, got, 8)
		for key, registrars := range operational {
			assert.Equal(t, queries.RegistryReportPublished, got[key].Outcome, key)
			assert.Equal(t, entities.RegistryReportKindActivity, got[key].Kind, key)
			assert.Equal(t, 1, got[key].Version, key)
			activity, err := repo.Activity(ctx, got[key].FileID)
			require.NoError(t, err, key)
			n, counted := activity.Value("operational-registrars")
			assert.True(t, counted, key)
			assert.Equal(t, registrars, n, key)
		}
		for key, total := range reported {
			assert.Equal(t, queries.RegistryReportPublished, got[key].Outcome, key)
			assert.Equal(t, 1, got[key].Version, key)
			assert.Equal(t, entities.RegistryReportFilePublished, got[key].State, key)
			assert.Equal(t, total, got[key].ReportedTotal, key)
		}
		assert.EqualValues(t, 8, versions())

		for _, month := range []entities.ReportMonth{july, august} {
			published, err := repo.PublishedTransactionsReports(ctx, both, month)
			require.NoError(t, err)
			require.Len(t, published, 2)
			for _, p := range published {
				key := p.File.TLD + " transactions " + month.String()
				assert.Equal(t, reported[key], p.Report.ReportedTotal, key)
				assert.True(t, p.Report.Reconciles(), key)
				assert.Equal(t, site.server.URL+"/mrr/"+p.File.TLD+"/"+p.File.TLD+"-transactions-"+month.Compact()+"-en.csv", p.File.SourceURL)
				// The bytes kept are the file's.
				original, err := repo.Original(ctx, p.File.ID)
				require.NoError(t, err)
				file, err := os.ReadFile(filepath.Join(reportTestdata, p.File.TLD+"-transactions-"+month.Compact()+"-en.csv"))
				require.NoError(t, err)
				assert.Equal(t, file, original, key)
			}
		}

		// The comparison Explore will show reconciles to the reported
		// totals: 3,428 in August.
		published, err := repo.PublishedTransactionsReports(ctx, both, august)
		require.NoError(t, err)
		comparison, err := entities.NewExploreComparison(both, august, entities.RegistryReportsOf(published))
		require.NoError(t, err)
		require.Equal(t, entities.ExploreComparisonComplete, comparison.Status, comparison.Reason)
		assert.EqualValues(t, 3325, comparison.SponsoredDomains)
	})

	t.Run("ID 1, which IANA lists as Reserved, is unidentified and not a registrar", func(t *testing.T) {
		published, err := repo.PublishedTransactionsReports(ctx, []string{"accountant"}, august)
		require.NoError(t, err)
		require.Len(t, published, 1)
		found := false
		for _, row := range published[0].Report.Rows {
			if row.IANAID == 1 {
				found = true
				assert.Equal(t, entities.RegistryReportRowUnidentified, row.Class)
				assert.Zero(t, row.TotalDomains)
			}
		}
		assert.True(t, found, "the .accountant report lists ID 1")
	})

	t.Run("running it again makes the same requests and creates no version", func(t *testing.T) {
		before := versions()
		got := run(t, demo)
		require.Len(t, got, 8)
		for key := range operational {
			assert.Equal(t, queries.RegistryReportUnchanged, got[key].Outcome, key)
		}
		for key := range reported {
			assert.Equal(t, queries.RegistryReportUnchanged, got[key].Outcome, key)
			assert.Equal(t, 1, got[key].Version, key)
			assert.Equal(t, entities.RegistryReportFilePublished, got[key].State, key)
		}
		assert.Equal(t, before, versions(), "zero new versions")
		assert.EqualValues(t, 8, versions())
	})

	t.Run("a month ICANN does not have yet is recorded as not published and stores nothing", func(t *testing.T) {
		before := versions()
		got := run(t, queries.RegistryReportSelection{TLDs: []string{"accountant"}, From: "2026-09"})
		require.Len(t, got, 2, "one of each kind")
		for _, key := range []string{"accountant transactions 2026-09", "accountant activity 2026-09"} {
			september := got[key]
			assert.Equal(t, queries.RegistryReportNotPublished, september.Outcome, key)
			assert.Empty(t, september.Error, "not a failure")
			assert.Zero(t, september.FileID, key)
		}
		assert.Equal(t, before, versions())
	})

	augustFile := "accountant-transactions-202608-en.csv"
	stillPublished := func(t *testing.T) {
		t.Helper()
		published, err := repo.PublishedTransactionsReports(ctx, []string{"accountant"}, august)
		require.NoError(t, err)
		require.Len(t, published, 1)
		assert.Equal(t, 1, published[0].File.Version)
		assert.EqualValues(t, 1621, published[0].Report.ReportedTotal)
	}
	one := queries.RegistryReportSelection{TLDs: []string{"accountant"}, Kinds: []string{entities.RegistryReportKindTransactions}, From: "2026-08"}

	t.Run("an oversized body is refused and the published version stands", func(t *testing.T) {
		before := versions()
		site.serve(augustFile, make([]byte, entities.RegistryReportMaxBytes+1))
		defer site.serve(augustFile, nil)
		got := run(t, one)["accountant transactions 2026-08"]
		assert.Equal(t, queries.RegistryReportRefused, got.Outcome)
		assert.Contains(t, got.Error, entities.ErrReferenceResponseLarge.Error())
		assert.Equal(t, before, versions())
		stillPublished(t)
	})

	t.Run("a malformed body is refused and the published version stands", func(t *testing.T) {
		before := versions()
		for name, body := range map[string][]byte{
			"an error page": []byte("<html><body>Service unavailable</body></html>"),
			"a file cut short": func() []byte {
				whole, err := os.ReadFile(filepath.Join(reportTestdata, augustFile))
				require.NoError(t, err)
				return whole[:len(whole)/2]
			}(),
		} {
			site.serve(augustFile, body)
			got := run(t, one)["accountant transactions 2026-08"]
			assert.Equal(t, queries.RegistryReportRefused, got.Outcome, name)
			assert.NotEmpty(t, got.Error, name)
			assert.Equal(t, before, versions(), name)
			stillPublished(t)
		}
		site.serve(augustFile, nil)
	})

	t.Run("a file that does not add up is stored as quarantined and the published version stands", func(t *testing.T) {
		whole, err := os.ReadFile(filepath.Join(reportTestdata, augustFile))
		require.NoError(t, err)
		// The Totals row is the last line, and total-domains its third
		// field: report one domain more than the rows hold.
		text := string(whole)
		at := strings.LastIndex(text, "Totals")
		require.Positive(t, at)
		tampered := text[:at] + strings.Replace(text[at:], "1621", "1622", 1)
		require.NotEqual(t, text, tampered)
		site.serve(augustFile, []byte(tampered))
		defer site.serve(augustFile, nil)

		before := versions()
		got := run(t, one)["accountant transactions 2026-08"]
		assert.Equal(t, queries.RegistryReportQuarantined, got.Outcome)
		assert.Equal(t, 2, got.Version)
		assert.Equal(t, entities.RegistryReportFileQuarantined, got.State)
		assert.NotEmpty(t, got.Problems)
		assert.Equal(t, before+1, versions(), "what was received is kept")
		stillPublished(t)
	})

	t.Run("the scheduled run asks for the month after the latest one stored", func(t *testing.T) {
		// The clock stands in December 2026: September to November are
		// due for both TLDs, of both kinds, and ICANN has none of them
		// yet.
		plan, err := acts.PlanRegistryReports(ctx, "test", queries.RegistryReportSelection{})
		require.NoError(t, err)
		assert.True(t, plan.StopAtUnpublished)
		var due []string
		for _, ref := range plan.Reports {
			due = append(due, ref.String())
		}
		assert.Equal(t, []string{
			"accountant transactions 2026-09", "accountant transactions 2026-10", "accountant transactions 2026-11",
			"accountant activity 2026-09", "accountant activity 2026-10", "accountant activity 2026-11",
			"accountants transactions 2026-09", "accountants transactions 2026-10", "accountants transactions 2026-11",
			"accountants activity 2026-09", "accountants activity 2026-10", "accountants activity 2026-11",
		}, due)
	})

	t.Run("no two requests were less than ten seconds apart", func(t *testing.T) {
		site.mu.Lock()
		defer site.mu.Unlock()
		require.Greater(t, len(site.asked), 10)
		for i := 1; i < len(site.asked); i++ {
			assert.GreaterOrEqual(t, site.asked[i].Sub(site.asked[i-1]), entities.RegistryReportFetchSpacing, "requests %d (%s) and %d (%s)", i-1, site.paths[i-1], i, site.paths[i])
		}
	})
}

// An empty directory would make every registrar unidentified and every
// report quarantined, and bytes are read once: nothing is asked for.
func TestRegistryReportBackfill_EmptyDirectory(t *testing.T) {
	tx := backfillDB(t).Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	site := newICANNSite(t)
	fetcher := reference.NewRegistryReports(reference.RegistryReportsConfig{BaseURL: site.server.URL + "/mrr"}, nil, reference.WithRegistryReportsClock(site.now, site.wait))
	svc := services.NewRegistryReportService(postgres.NewRegistryReportRepository(tx), &reportDirectory{}, fetcher, services.WithRegistryReportClock(site.now))

	_, err := svc.Plan(context.Background(), queries.RegistryReportSelection{TLDs: []string{"accountant"}, From: "2026-08"})
	require.ErrorIs(t, err, entities.ErrRegistryReportDirectoryEmpty)
	_, err = svc.Refresh(context.Background(), entities.RegistryReportRef{TLD: "accountant", Month: entities.ReportMonth{Year: 2026, Month: time.August}})
	require.ErrorIs(t, err, entities.ErrRegistryReportDirectoryEmpty)
	assert.Empty(t, site.asked, "no request was made")
}
