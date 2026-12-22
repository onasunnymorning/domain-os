package public

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// stubExplore answers every route with an empty result, or with err, and
// remembers what it was asked.
type stubExplore struct {
	err      error
	searched []string
	tlds     []string
	month    string
	ianaID   int
	asked    string
}

func (s *stubExplore) Search(_ context.Context, text string) (*interfaces.ExploreSearchResults, error) {
	s.searched = append(s.searched, text)
	if s.err != nil {
		return nil, s.err
	}
	return &interfaces.ExploreSearchResults{}, nil
}

func (s *stubExplore) Application(_ context.Context, id string) (*interfaces.ExploreApplicationProfile, error) {
	s.asked = id
	if s.err != nil {
		return nil, s.err
	}
	return &interfaces.ExploreApplicationProfile{Application: entities.GTLDApplication{ApplicationID: id, Status: "Active"}}, nil
}

func (s *stubExplore) TLD(_ context.Context, name string) (*interfaces.ExploreTLDProfile, error) {
	s.asked = name
	if s.err != nil {
		return nil, s.err
	}
	return &interfaces.ExploreTLDProfile{}, nil
}

func (s *stubExplore) Organisation(_ context.Context, slug string) (*interfaces.ExploreOrganisationProfile, error) {
	s.asked = slug
	if s.err != nil {
		return nil, s.err
	}
	return &interfaces.ExploreOrganisationProfile{}, nil
}

func (s *stubExplore) Registrar(_ context.Context, ianaID int) (*interfaces.ExploreRegistrarProfile, error) {
	s.ianaID = ianaID
	if s.err != nil {
		return nil, s.err
	}
	return &interfaces.ExploreRegistrarProfile{}, nil
}

func (s *stubExplore) Comparison(_ context.Context, tlds []string, month string) (*interfaces.ExploreComparisonAnswer, error) {
	s.tlds, s.month = tlds, month
	if s.err != nil {
		return nil, s.err
	}
	return &interfaces.ExploreComparisonAnswer{Status: interfaces.ExploreAnswerUnavailable, Availability: &entities.ExploreAvailability{}}, nil
}

// stubLimiter refuses when over is set, naming the bucket that refused.
type stubLimiter struct {
	over     bool
	limiting int
	err      error
	buckets  []entities.EPPRateBucket
}

func (l *stubLimiter) Take(_ context.Context, buckets []entities.EPPRateBucket, _ int, _ time.Duration) (entities.EPPRateTake, error) {
	l.buckets = buckets
	if l.err != nil {
		return entities.EPPRateTake{}, l.err
	}
	if l.over {
		return entities.EPPRateTake{Wait: 1500 * time.Millisecond, Limiting: l.limiting}, nil
	}
	return entities.EPPRateTake{Taken: true}, nil
}

type fixture struct {
	server  *Server
	explore *stubExplore
	limiter *stubLimiter
	logs    *bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{explore: &stubExplore{}, limiter: &stubLimiter{}, logs: &bytes.Buffer{}}
	server, err := NewServer(Options{
		Config: config.Explore{
			CacheMaxAge:    5 * time.Minute,
			AllowedOrigins: []string{"https://explore.example"},
			Rates: config.ExploreRates{
				PerAddress:   config.ExploreRate{PerSecond: 5, Burst: 30},
				PerAggregate: config.ExploreRate{PerSecond: 20, Burst: 120},
			},
		},
		Explore: f.explore,
		Limiter: f.limiter,
		Logger:  slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	require.NoError(t, err)
	f.server = server
	return f
}

func (f *fixture) do(method, target string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = "192.0.2.7:40000"
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	f.server.Handler().ServeHTTP(rec, req)
	return rec
}

func (f *fixture) get(path string) *httptest.ResponseRecorder {
	return f.do(http.MethodGet, Prefix+path)
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body errorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body.Error.Code
}

func TestNewServerNeedsTheService(t *testing.T) {
	_, err := NewServer(Options{})
	require.Error(t, err)
}

func TestEveryRouteAnswers(t *testing.T) {
	for route, path := range map[string]string{
		routeSearch:       "/search?q=accounting",
		routeApplication:  "/applications/GEL2647T-T42189",
		routeTLD:          "/tlds/accountant",
		routeOrganisation: "/organisations/binky-moon-llc-0123456789",
		routeRegistrar:    "/registrars/472",
		routeComparison:   "/comparison?tlds=accountants,accountant&month=2026-08",
	} {
		t.Run(route, func(t *testing.T) {
			f := newFixture(t)
			rec := f.get(path)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
			assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
			assert.True(t, json.Valid(rec.Body.Bytes()))
			if route == routeSearch {
				assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"), "what was typed is no cache key")
			} else {
				assert.Equal(t, "public, max-age=300", rec.Header().Get("Cache-Control"))
			}

			// What the service refuses, by its sentinel.
			for sentinel, want := range map[error]int{
				entities.ErrExploreNotFound:         http.StatusNotFound,
				entities.ErrExploreSearchInvalid:    http.StatusBadRequest,
				entities.ErrExploreSelectionInvalid: http.StatusBadRequest,
				entities.ErrReportMonthInvalid:      http.StatusBadRequest,
				context.DeadlineExceeded:            http.StatusGatewayTimeout,
				errors.New("the database is away"):  http.StatusInternalServerError,
			} {
				f.explore.err = fmt.Errorf("wrapped: %w", sentinel)
				rec := f.get(path)
				assert.Equal(t, want, rec.Code, sentinel)
				assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"), "an error is never cached")
				assert.NotContains(t, rec.Body.String(), "the database is away", "an internal error is not shown")
			}
		})
	}
}

func TestPathsReachTheService(t *testing.T) {
	f := newFixture(t)
	f.get("/applications/GEL2647T-T42189")
	assert.Equal(t, "GEL2647T-T42189", f.explore.asked)
	f.get("/tlds/" + url.PathEscape("在线"))
	assert.Equal(t, "在线", f.explore.asked)
	f.get("/registrars/472")
	assert.Equal(t, 472, f.explore.ianaID)
	f.get("/comparison?tlds=accountants,accountant&month=2026-08")
	assert.Equal(t, []string{"accountants", "accountant"}, f.explore.tlds)
	assert.Equal(t, "2026-08", f.explore.month)
	f.get("/comparison")
	assert.Empty(t, f.explore.tlds, "no selection is the service's to refuse")

	// A selection longer than the limit reaches the rule that owns the
	// limit whole enough to be refused, and no longer than that.
	long := strings.TrimSuffix(strings.Repeat("a,", 50), ",")
	f.get("/comparison?tlds=" + long)
	assert.Len(t, f.explore.tlds, entities.ExploreSelectionMax+2)
}

func TestRequestsRefusedBeforeTheService(t *testing.T) {
	cases := []struct {
		name, method, path string
		status             int
		code               string
	}{
		{"a parameter the route does not have", http.MethodGet, "/search?q=mcp&limit=100000", http.StatusBadRequest, "invalid_request"},
		{"paging is not a parameter", http.MethodGet, "/comparison?tlds=a&offset=10", http.StatusBadRequest, "invalid_request"},
		{"a parameter given twice", http.MethodGet, "/search?q=mcp&q=inn", http.StatusBadRequest, "invalid_request"},
		{"a profile takes no parameter", http.MethodGet, "/tlds/accountant?expand=all", http.StatusBadRequest, "invalid_request"},
		{"a malformed query", http.MethodGet, "/search?q=%zz", http.StatusBadRequest, "invalid_request"},
		{"a registrar that is no number", http.MethodGet, "/registrars/dynadot", http.StatusNotFound, "not_found"},
		{"a registrar below one", http.MethodGet, "/registrars/0", http.StatusNotFound, "not_found"},
		{"a registrar number too long", http.MethodGet, "/registrars/1234567890", http.StatusNotFound, "not_found"},
		{"a list of everything is no route", http.MethodGet, "/applications", http.StatusNotFound, "not_found"},
		{"nor is a list of TLDs", http.MethodGet, "/tlds/", http.StatusNotFound, "not_found"},
		{"nor an export", http.MethodGet, "/export", http.StatusNotFound, "not_found"},
		{"POST", http.MethodPost, "/search?q=mcp", http.StatusMethodNotAllowed, "method_not_allowed"},
		{"DELETE", http.MethodDelete, "/applications/GEL2647T-T42189", http.StatusMethodNotAllowed, "method_not_allowed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.do(c.method, Prefix+c.path)
			assert.Equal(t, c.status, rec.Code, rec.Body.String())
			assert.Equal(t, c.code, errorCode(t, rec))
			assert.Empty(t, f.explore.searched)
			assert.Empty(t, f.explore.asked)
			assert.Zero(t, f.explore.ianaID)
			assert.NotContains(t, rec.Body.String(), "100000", "a refusal names the parameter and never a value")
			if c.status == http.StatusMethodNotAllowed {
				assert.Equal(t, "GET, HEAD", rec.Header().Get("Allow"))
			}
		})
	}

	t.Run("nothing outside the prefix", func(t *testing.T) {
		f := newFixture(t)
		for _, path := range []string{"/", "/reference/gtlds", "/public/v1/explore", "/healthz", "/metrics"} {
			assert.Equal(t, http.StatusNotFound, f.do(http.MethodGet, path).Code, path)
		}
	})
}

func TestCORS(t *testing.T) {
	f := newFixture(t)
	allowed := f.do(http.MethodGet, Prefix+"/tlds/accountant", "Origin", "https://explore.example")
	assert.Equal(t, "https://explore.example", allowed.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Origin", allowed.Header().Get("Vary"))

	other := f.do(http.MethodGet, Prefix+"/tlds/accountant", "Origin", "https://elsewhere.example")
	assert.Equal(t, http.StatusOK, other.Code, "CORS is the browser's rule, not an access check")
	assert.Empty(t, other.Header().Get("Access-Control-Allow-Origin"))

	preflight := f.do(http.MethodOptions, Prefix+"/search", "Origin", "https://explore.example")
	assert.Equal(t, http.StatusNoContent, preflight.Code)
	assert.Equal(t, "GET, HEAD", preflight.Header().Get("Access-Control-Allow-Methods"))
	assert.Empty(t, f.explore.searched)

	// A request without an Origin is answered the same way and may be
	// cached: it must say that the answer varies, or a shared cache serves
	// it, without the CORS header, to a browser.
	none := f.do(http.MethodGet, Prefix+"/tlds/accountant")
	assert.Equal(t, "Origin", none.Header().Get("Vary"))
	assert.Empty(t, none.Header().Get("Access-Control-Allow-Origin"))

	// With no origin allowed, nothing varies.
	f.server.origins = map[string]bool{}
	assert.Empty(t, f.do(http.MethodGet, Prefix+"/tlds/accountant", "Origin", "https://explore.example").Header().Get("Vary"))
}

func TestRateLimitIs429NeverA503(t *testing.T) {
	f := newFixture(t)
	require.Equal(t, http.StatusOK, f.get("/tlds/accountant").Code)
	// ADR 0022 decision 3: the address and its /24, each with its rate.
	require.Len(t, f.limiter.buckets, 2)
	assert.Equal(t, "addr:192.0.2.7/32", f.limiter.buckets[0].Key)
	assert.Equal(t, entities.EPPRate{PerSecond: 5, Burst: 30}, f.limiter.buckets[0].Rate)
	assert.Equal(t, "agg:192.0.2.0/24", f.limiter.buckets[1].Key)
	assert.Equal(t, entities.EPPRate{PerSecond: 20, Burst: 120}, f.limiter.buckets[1].Rate)

	f.limiter.over, f.limiter.limiting = true, 1
	f.explore.asked = ""
	rec := f.get("/tlds/accountant")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "2", rec.Header().Get("Retry-After"), "1.5 s, rounded up")
	assert.Equal(t, "rate_limited", errorCode(t, rec))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Empty(t, f.explore.asked, "a refused request reads nothing")
	assert.Contains(t, f.metricsText(t), `explore_rate_limited_total{scope="aggregate"} 1`)

	// A refused method and a preflight are limited like any request.
	assert.Equal(t, http.StatusTooManyRequests, f.do(http.MethodPost, Prefix+"/search?q=mcp").Code)
	assert.Equal(t, http.StatusTooManyRequests, f.do(http.MethodOptions, Prefix+"/search").Code)

	// A limiter that cannot answer admits (the shared one has already
	// fallen back to the node's own buckets).
	f.limiter.err = errors.New("redis is away")
	assert.Equal(t, http.StatusOK, f.get("/tlds/accountant").Code)

	// An IPv6 client is limited by its /64 and /48.
	f.limiter.err, f.limiter.over = nil, false
	req := httptest.NewRequest(http.MethodGet, Prefix+"/tlds/accountant", nil)
	req.RemoteAddr = "[2001:db8:1:2:3:4:5:6]:40000"
	f.server.Handler().ServeHTTP(httptest.NewRecorder(), req)
	assert.Equal(t, "addr:2001:db8:1:2::/64", f.limiter.buckets[0].Key)
	assert.Equal(t, "agg:2001:db8:1::/48", f.limiter.buckets[1].Key)
}

func (f *fixture) metricsText(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	f.server.OpsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	return rec.Body.String()
}

// TestASearchIsNeverLoggedOrCounted is the proof ADR 0029 asks for: what a
// visitor typed reaches the service and is in no log line and no metric of
// the process, whether the search is answered, refused or fails with an
// error that quotes it.
func TestASearchIsNeverLoggedOrCounted(t *testing.T) {
	const typed = "zebra-secret-brand"
	path := "/search?q=" + typed

	f := newFixture(t)
	require.Equal(t, http.StatusOK, f.get(path).Code)
	require.Equal(t, []string{typed}, f.explore.searched, "the search did reach the service")

	// A database error can repeat a value it was given.
	f.explore.err = fmt.Errorf(`pq: syntax error near "%s"`, typed)
	failed := f.get(path)
	require.Equal(t, http.StatusInternalServerError, failed.Code)
	assert.NotContains(t, failed.Body.String(), typed)

	f.explore.err = entities.ErrExploreSearchInvalid
	require.Equal(t, http.StatusBadRequest, f.get(path).Code)
	f.explore.err = nil

	// Refused before the service, by method, by parameter and by rate.
	require.Equal(t, http.StatusMethodNotAllowed, f.do(http.MethodPost, Prefix+path).Code)
	require.Equal(t, http.StatusBadRequest, f.get(path+"&q="+typed).Code)
	require.Equal(t, http.StatusBadRequest, f.get(path+"&"+typed+"=1").Code)
	f.limiter.over = true
	require.Equal(t, http.StatusTooManyRequests, f.get(path).Code)
	f.limiter.over = false
	// And as a path, where no route is.
	require.Equal(t, http.StatusNotFound, f.get("/"+typed).Code)

	logs := f.logs.String()
	require.Contains(t, logs, `"route":"search"`, "the requests were logged")
	require.Contains(t, logs, "explore request failed")
	assert.NotContains(t, logs, typed)
	assert.NotContains(t, logs, "192.0.2.7", "nor is the client's address")
	assert.NotContains(t, f.metricsText(t), typed)

	// Every log line has exactly these keys, so a later change that adds
	// the URL, the query or the address fails here.
	allowed := map[string]bool{"time": true, "level": true, "msg": true, "route": true, "method": true, "status": true, "duration_ms": true}
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry), line)
		for key := range entry {
			assert.True(t, allowed[key], "log key %q in %s", key, line)
		}
	}
}

func TestAProfileErrorIsLoggedWithItsCause(t *testing.T) {
	f := newFixture(t)
	f.explore.err = errors.New("the database is away")
	require.Equal(t, http.StatusInternalServerError, f.get("/tlds/accountant").Code)
	assert.Contains(t, f.logs.String(), "the database is away")
	assert.Contains(t, f.metricsText(t), `explore_request_failures_total{route="tld"} 1`)

	// A client that went away is no failure of the node.
	f.explore.err = context.Canceled
	f.get("/tlds/accountant")
	assert.Contains(t, f.metricsText(t), `explore_request_failures_total{route="tld"} 1`)
}

func TestOpsHandler(t *testing.T) {
	f := newFixture(t)
	ops := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		f.server.OpsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	assert.Equal(t, http.StatusOK, ops("/healthz").Code)
	assert.Equal(t, http.StatusServiceUnavailable, ops("/readyz").Code, "not serving yet")
	f.server.ReportRatesDegraded(true)
	assert.Contains(t, ops("/metrics").Body.String(), "explore_ratelimit_degraded 1")
	// The public handler has none of it.
	assert.Equal(t, http.StatusNotFound, f.do(http.MethodGet, "/metrics").Code)
}

// publicResponses are the bodies the six routes answer with.
var publicResponses = []any{
	searchResponse{}, applicationResponse{}, tldResponse{}, organisationResponse{},
	registrarResponse{}, comparisonResponse{}, errorResponse{},
}

// publicFields lists every field the public API can write, as
// "type.jsonName", by walking the response types.
func publicFields(t *testing.T) []string {
	t.Helper()
	seen := map[reflect.Type]bool{}
	var out []string
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Map || typ.Kind() == reflect.Array {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || typ == reflect.TypeOf(time.Time{}) || seen[typ] {
			return
		}
		seen[typ] = true
		// A type of another package is an entity or a service result
		// marshalled as it is: its fields would be published by whoever
		// adds one to it.
		require.Equal(t, reflect.TypeOf(searchResponse{}).PkgPath(), typ.PkgPath(), "%s is not a response type of this package", typ)
		for i := range typ.NumField() {
			field := typ.Field(i)
			require.False(t, field.Anonymous, "%s embeds %s: an embedded type publishes its fields unseen", typ.Name(), field.Name)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			require.NotEmpty(t, name, "%s.%s has no json name", typ.Name(), field.Name)
			if name == "-" {
				continue
			}
			out = append(out, typ.Name()+"."+name)
			walk(field.Type)
		}
	}
	for _, response := range publicResponses {
		walk(reflect.TypeOf(response))
	}
	sort.Strings(out)
	return out
}

// TestPublicFieldsAreAllowlisted fails when a response type gains, loses
// or renames a field without testdata/public_fields.txt saying so. That
// file is the public surface of ADR 0029 decision 2, one field a line: a
// change to it is a decision to publish something, and is reviewed as one.
func TestPublicFieldsAreAllowlisted(t *testing.T) {
	raw, err := os.ReadFile("testdata/public_fields.txt")
	require.NoError(t, err)
	var allowed []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			allowed = append(allowed, line)
		}
	}
	listed := map[string]bool{}
	for _, field := range allowed {
		listed[field] = true
	}
	got := publicFields(t)
	written := map[string]bool{}
	for _, field := range got {
		written[field] = true
		assert.True(t, listed[field], "%s is written by the public API and is not in testdata/public_fields.txt: publishing a field is a decision (ADR 0029 decision 2)", field)
	}
	for _, field := range allowed {
		assert.True(t, written[field], "%s is in testdata/public_fields.txt and no response has it: remove the line", field)
	}
	assert.True(t, sort.StringsAreSorted(allowed), "testdata/public_fields.txt is kept sorted")
}

// TestNoPublicFieldNamesWhatIsNotPublic refuses the names of what ADR 0029
// keeps inside: internal IDs, who reviewed a peer link and on what
// evidence, contact details, and the columns of the admin API.
func TestNoPublicFieldNamesWhatIsNotPublic(t *testing.T) {
	banned := []string{
		"id", "createdat", "updatedat", "reviewedby", "reviewedat", "reviewstate", "evidence", "origin",
		"email", "phone", "address", "contact", "sha256", "parserversion", "body", "raw",
	}
	for _, field := range publicFields(t) {
		_, name, _ := strings.Cut(field, ".")
		for _, word := range banned {
			assert.NotEqual(t, word, strings.ToLower(name), "%s", field)
		}
	}
}
