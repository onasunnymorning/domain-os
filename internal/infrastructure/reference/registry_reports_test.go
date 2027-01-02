package reference

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// reportSite is ICANN's report directory as a test serves it: the four
// real files of testdata under /mrr/{tld}/{file}, 404 for anything else,
// and whatever a test puts in its way. It reads a clock it does not own:
// every request is stamped with the fetcher's time, never the machine's.
type reportSite struct {
	mu       sync.Mutex
	clock    time.Time
	waits    []time.Duration
	requests []reportRequest
	inFlight int
	overlap  bool
	// override answers a path instead of the file.
	override map[string]http.HandlerFunc
	server   *httptest.Server
}

type reportRequest struct {
	path, userAgent, accept string
	at                      time.Time
}

func newReportSite(t *testing.T) *reportSite {
	t.Helper()
	s := &reportSite{clock: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), override: map[string]http.HandlerFunc{}}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.inFlight++
		if s.inFlight > 1 {
			s.overlap = true
		}
		s.requests = append(s.requests, reportRequest{path: r.URL.Path, userAgent: r.Header.Get("User-Agent"), accept: r.Header.Get("Accept"), at: s.clock})
		handler := s.override[r.URL.Path]
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.inFlight--
			s.mu.Unlock()
		}()
		if handler != nil {
			handler(w, r)
			return
		}
		body, err := os.ReadFile(filepath.Join("testdata", path.Base(r.URL.Path)))
		if err != nil || !strings.HasPrefix(r.URL.Path, "/mrr/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(body) // #nosec G705 -- a test server writing a fixture file as CSV; nothing renders it
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *reportSite) now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clock
}

// wait is the fetcher's pause: it moves the clock and does not sleep.
func (s *reportSite) wait(_ context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waits = append(s.waits, d)
	s.clock = s.clock.Add(d)
	return nil
}

func (s *reportSite) fetcher(cfg RegistryReportsConfig, opts ...RegistryReportsOption) *RegistryReports {
	if cfg.BaseURL == "" {
		cfg.BaseURL = s.server.URL + "/mrr"
	}
	return NewRegistryReports(cfg, nil, append([]RegistryReportsOption{WithRegistryReportsClock(s.now, s.wait)}, opts...)...)
}

// gaps are the times between each request and the one before it.
func (s *reportSite) gaps() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []time.Duration
	for i := 1; i < len(s.requests); i++ {
		out = append(out, s.requests[i].at.Sub(s.requests[i-1].at))
	}
	return out
}

func TestRegistryReports_DemoFiles(t *testing.T) {
	site := newReportSite(t)
	f := site.fetcher(RegistryReportsConfig{Contact: "mailto:ops@registry.example"})
	require.True(t, f.Enabled())
	ctx := context.Background()

	for _, tc := range []struct {
		tld   string
		month entities.ReportMonth
		total int64
	}{
		{"accountants", transactionsJuly, 1796},
		{"accountants", transactionsAugust, 1807},
		{"accountant", transactionsJuly, 1476},
		{"accountant", transactionsAugust, 1621},
	} {
		received, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: tc.tld, Month: tc.month}, transactionsDirectory)
		require.NoError(t, err, "%s %s", tc.tld, tc.month)
		assert.Equal(t, tc.total, received.Report.ReportedTotal, "%s %s", tc.tld, tc.month)
		assert.Equal(t, entities.RegistryReportFilePublished, received.File.State)
		assert.Equal(t, RegistryTransactionsParserVersion, received.File.ParserVersion)

		// The bytes are the file's, untouched: they are the evidence.
		file := transactionsFixture(t, tc.tld, tc.month)
		sum := sha256.Sum256(file)
		assert.Equal(t, hex.EncodeToString(sum[:]), received.File.SHA256)
		assert.Equal(t, file, received.Body)
		assert.Equal(t, site.server.URL+"/mrr/"+tc.tld+"/"+tc.tld+"-transactions-"+tc.month.Compact()+"-en.csv", received.File.SourceURL)
		require.NoError(t, received.Validate())
	}

	// September is not published: the expected answer, and still a request
	// that the next one keeps its distance from.
	september := entities.ReportMonth{Year: 2026, Month: time.September}
	_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: september}, transactionsDirectory)
	require.ErrorIs(t, err, entities.ErrRegistryReportNotPublished)
	assert.NotErrorIs(t, err, entities.ErrReferenceFetch, "not published is not a failed fetch")
	_, err = f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
	require.NoError(t, err)

	require.Len(t, site.requests, 6)
	for i, gap := range site.gaps() {
		assert.Equal(t, entities.RegistryReportFetchSpacing, gap, "between requests %d and %d", i, i+1)
	}
	for _, r := range site.requests {
		assert.Equal(t, "domain-os-reference/1 (+mailto:ops@registry.example)", r.userAgent)
		assert.Equal(t, "text/csv", r.accept)
	}
	assert.Equal(t, "/mrr/accountant/accountant-transactions-202609-en.csv", site.requests[4].path)
	assert.False(t, site.overlap)
}

func TestRegistryReports_SpacingIsRaisedNeverLowered(t *testing.T) {
	for _, tc := range []struct{ set, want time.Duration }{
		{0, 10 * time.Second},
		{time.Second, 10 * time.Second},
		{-time.Minute, 10 * time.Second},
		{10 * time.Second, 10 * time.Second},
		{45 * time.Second, 45 * time.Second},
		{time.Hour, 5 * time.Minute},
	} {
		f := NewRegistryReports(RegistryReportsConfig{BaseURL: "https://reports.example/mrr", Spacing: tc.set}, nil)
		assert.Equal(t, tc.want, f.Spacing(), "configured %s", tc.set)
	}

	site := newReportSite(t)
	f := site.fetcher(RegistryReportsConfig{Spacing: 45 * time.Second})
	for range 3 {
		_, err := f.Fetch(context.Background(), entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.NoError(t, err)
	}
	assert.Equal(t, []time.Duration{45 * time.Second, 45 * time.Second}, site.gaps())
}

func TestRegistryReports_ConcurrentCallersAreSpaced(t *testing.T) {
	site := newReportSite(t)
	f := site.fetcher(RegistryReportsConfig{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.Fetch(context.Background(), entities.RegistryReportRef{TLD: "accountant", Month: transactionsJuly}, transactionsDirectory)
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	require.Len(t, site.requests, 8)
	assert.False(t, site.overlap, "two requests were in flight at once")
	for i, gap := range site.gaps() {
		assert.GreaterOrEqual(t, gap, entities.RegistryReportFetchSpacing, "between requests %d and %d", i, i+1)
	}
}

// orderedGate records when it is taken and given back.
type orderedGate struct {
	events *[]string
	err    error
}

func (g orderedGate) Acquire(context.Context) (func(), error) {
	if g.err != nil {
		return nil, g.err
	}
	*g.events = append(*g.events, "acquire")
	return func() { *g.events = append(*g.events, "release") }, nil
}

func TestRegistryReports_GateIsHeldThroughTheSpacing(t *testing.T) {
	site := newReportSite(t)
	var events []string
	site.override["/mrr/accountant/accountant-transactions-202608-en.csv"] = func(w http.ResponseWriter, _ *http.Request) {
		events = append(events, "request")
		http.Error(w, "down", http.StatusBadGateway)
	}
	f := NewRegistryReports(RegistryReportsConfig{BaseURL: site.server.URL + "/mrr"}, nil,
		WithRegistryReportsGate(orderedGate{events: &events}),
		WithRegistryReportsClock(site.now, func(ctx context.Context, d time.Duration) error {
			events = append(events, "wait "+d.String())
			// The pause outlives the caller: a cancelled context does not
			// let the next request through early.
			assert.NoError(t, ctx.Err())
			return nil
		}))

	ctx, cancel := context.WithCancel(context.Background())
	site.override["/mrr/accountant/accountant-transactions-202607-en.csv"] = func(w http.ResponseWriter, _ *http.Request) {
		events = append(events, "request")
		cancel()
		http.Error(w, "down", http.StatusBadGateway)
	}
	_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsJuly}, transactionsDirectory)
	require.ErrorIs(t, err, entities.ErrReferenceFetch)
	// A failed request is a request: the spacing is kept after it too.
	_, err = f.Fetch(context.Background(), entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
	require.ErrorIs(t, err, entities.ErrReferenceFetch)
	assert.Equal(t, []string{"acquire", "request", "wait 10s", "release", "acquire", "request", "wait 10s", "release"}, events)

	// A gate that cannot be had means no request at all.
	blocked := NewRegistryReports(RegistryReportsConfig{BaseURL: site.server.URL + "/mrr"}, nil, WithRegistryReportsGate(orderedGate{err: errors.New("no connection")}))
	before := len(site.requests)
	_, err = blocked.Fetch(context.Background(), entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
	require.ErrorIs(t, err, entities.ErrReferenceFetch)
	assert.Len(t, site.requests, before)
}

func TestRegistryReports_Refusals(t *testing.T) {
	site := newReportSite(t)
	f := site.fetcher(RegistryReportsConfig{})
	ctx := context.Background()
	const file = "/mrr/accountant/accountant-transactions-202608-en.csv"

	t.Run("a body over the limit is refused, not read", func(t *testing.T) {
		site.override[file] = func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(make([]byte, entities.RegistryReportMaxBytes+1))
		}
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrReferenceResponseLarge)
		assert.NotErrorIs(t, err, entities.ErrReferenceFetch)
	})
	t.Run("an error page served as a file is not a report", func(t *testing.T) {
		site.override[file] = func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html><body>Access denied</body></html>"))
		}
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrRegistryReportHeader)
	})
	t.Run("a file cut short has no Totals row", func(t *testing.T) {
		whole := transactionsFixture(t, "accountant", transactionsAugust)
		site.override[file] = func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(whole[:len(whole)/2])
		}
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.Error(t, err)
		assert.NotErrorIs(t, err, entities.ErrReferenceFetch)
		assert.NotErrorIs(t, err, entities.ErrRegistryReportNotPublished)
	})
	t.Run("any status but 200 and 404 is a failed fetch", func(t *testing.T) {
		for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
			site.override[file] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
			_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
			require.ErrorIs(t, err, entities.ErrReferenceFetch, "status %d", status)
			assert.NotErrorIs(t, err, entities.ErrRegistryReportNotPublished, "status %d", status)
		}
	})
	t.Run("a redirect to another host is not followed", func(t *testing.T) {
		elsewhere := newReportSite(t)
		site.override[file] = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.server.URL+file, http.StatusFound)
		}
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.Empty(t, elsewhere.requests)
	})
	t.Run("a name that is not a TLD or a month that is not one makes no request", func(t *testing.T) {
		before := len(site.requests)
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "../etc", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		_, err = f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: entities.ReportMonth{Year: 2026, Month: 13}}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrReportMonthInvalid)
		assert.Len(t, site.requests, before)
	})
	// Every request above, whatever it got, was followed by the spacing.
	for i, gap := range site.gaps() {
		assert.GreaterOrEqual(t, gap, entities.RegistryReportFetchSpacing, "between requests %d and %d", i, i+1)
	}
}

// A redirect is followed on the host first asked, within one spaced
// request.
func TestRegistryReports_Redirects(t *testing.T) {
	site := newReportSite(t)
	f := site.fetcher(RegistryReportsConfig{})
	ctx := context.Background()
	const file = "/mrr/accountant/accountant-transactions-202608-en.csv"

	t.Run("a month ICANN does not have is a redirect that ends in a 404", func(t *testing.T) {
		// ICANN sends a missing file to the same path under /en over plain
		// http, which leads back to https and a 404.
		const moved = "/en/mrr/accountant/accountant-transactions-202608-en.csv"
		site.override[file] = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, site.server.URL+moved, http.StatusMovedPermanently)
		}
		before := len(site.requests)
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrRegistryReportNotPublished)
		assert.NotErrorIs(t, err, entities.ErrReferenceFetch)
		require.Len(t, site.requests, before+2)
		assert.Equal(t, moved, site.requests[before+1].path)
	})
	t.Run("a redirect on the same host to a file is followed", func(t *testing.T) {
		site.override[file] = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/mrr/accountant/accountant-transactions-202607-en.csv", http.StatusFound)
		}
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.NoError(t, err, "the file the redirect led to was read")
	})
	t.Run("a redirect that never ends is a failed fetch", func(t *testing.T) {
		site.override[file] = func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, file, http.StatusFound) }
		before := len(site.requests)
		_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.Len(t, site.requests, before+registryReportRedirectsMax+1)
	})
	assert.Len(t, site.waits, 3, "one pause for each report asked for, however many hops it took")
}

func TestRegistryReports_Off(t *testing.T) {
	for _, base := range []string{"", "  ", "ftp://reports.example/mrr", "not a url"} {
		f := NewRegistryReports(RegistryReportsConfig{BaseURL: base}, nil)
		assert.False(t, f.Enabled(), "%q", base)
		_, err := f.Fetch(context.Background(), entities.RegistryReportRef{TLD: "accountant", Month: transactionsAugust}, transactionsDirectory)
		require.ErrorIs(t, err, entities.ErrReferenceSourceDisabled, "%q", base)
	}
}

func TestRegistryReports_UserAgentContact(t *testing.T) {
	for raw, want := range map[string]string{
		"":                             "domain-os-reference/1",
		"https://registry.example/bot": "domain-os-reference/1 (+https://registry.example/bot)",
		" ops@registry.example ":       "domain-os-reference/1 (+ops@registry.example)",
		"ops team":                     "domain-os-reference/1",
		"ops)\r\nX-Injected: 1":        "domain-os-reference/1",
		"(ops)":                        "domain-os-reference/1",
		"öps@registry.example":         "domain-os-reference/1",
		strings.Repeat("a", 201):       "domain-os-reference/1",
	} {
		f := NewRegistryReports(RegistryReportsConfig{BaseURL: "https://reports.example/mrr", Contact: raw}, nil)
		assert.Equal(t, want, f.userAgent(), "%q", raw)
	}
}

func TestRegistryReports_ActivityFiles(t *testing.T) {
	site := newReportSite(t)
	f := site.fetcher(RegistryReportsConfig{})
	ctx := context.Background()

	for _, tc := range []struct {
		tld        string
		month      entities.ReportMonth
		registrars int64
	}{
		{"accountants", transactionsJuly, 1652},
		{"accountant", transactionsAugust, 201},
	} {
		ref := entities.RegistryReportRef{TLD: tc.tld, Month: tc.month, Kind: entities.RegistryReportKindActivity}
		// No directory is passed: an activity report names no registrar.
		received, err := f.Fetch(ctx, ref, nil)
		require.NoError(t, err, ref.String())
		require.NoError(t, received.Validate())
		assert.Equal(t, entities.RegistryReportKindActivity, received.File.Kind)
		assert.Equal(t, entities.RegistryReportFilePublished, received.File.State)
		assert.Equal(t, RegistryActivityParserVersion, received.File.ParserVersion)
		assert.Nil(t, received.Report)
		require.NotNil(t, received.Activity)
		n, counted := received.Activity.Value("operational-registrars")
		assert.True(t, counted)
		assert.Equal(t, tc.registrars, n)
		want := activityFixture(t, tc.tld, tc.month)
		assert.Equal(t, want, received.Body, "the bytes are kept as received")
		assert.True(t, strings.HasSuffix(received.File.SourceURL, "/mrr/"+tc.tld+"/"+tc.tld+"-activity-"+tc.month.Compact()+"-en.csv"), received.File.SourceURL)
	}
	// Both kinds go through one spacing: the second request waited for the
	// first one's.
	assert.Equal(t, []time.Duration{entities.RegistryReportFetchSpacing}, site.gaps())

	// A transactions file served where an activity file is asked for is
	// refused by its header, not stored as the wrong report.
	site.override["/mrr/accountant/accountant-activity-202607-en.csv"] = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(transactionsFixture(t, "accountant", transactionsJuly))
	}
	_, err := f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsJuly, Kind: entities.RegistryReportKindActivity}, nil)
	assert.ErrorIs(t, err, entities.ErrRegistryReportHeader)

	_, err = f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: transactionsJuly, Kind: "zone"}, nil)
	assert.ErrorIs(t, err, entities.ErrRegistryReportKindInvalid)
	// A month ICANN does not have is not published, for this kind too.
	_, err = f.Fetch(ctx, entities.RegistryReportRef{TLD: "accountant", Month: entities.ReportMonth{Year: 2026, Month: time.September}, Kind: entities.RegistryReportKindActivity}, nil)
	assert.ErrorIs(t, err, entities.ErrRegistryReportNotPublished)
}
