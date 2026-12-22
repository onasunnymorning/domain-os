package postgres_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/public"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

var _ repositories.ExploreRepository = (*postgres.ExploreRepository)(nil)

// Explore's public API, from the HTTP route to the tables and back, on the
// fixtures of internal/infrastructure/reference/testdata: the four real
// registry reports, the pilot peer file, the excerpt of the 2026 round
// applications and the excerpt of gtlds.json.
//
// Two things the demonstration needs are in neither excerpt, and are added
// here from the planning pass, which read them in ICANN's files on
// 2026-12-19 and 2026-12-20: the application for .accounting and the
// gtlds.json entries of its two peers. Their values are not re-checked by
// this test; the reports and the peer file are the real ones.

const (
	exploreDemoApplication = `"",accounting,,,FALSE,FALSE,FALSE,FALSE,FALSE,GEL2647T-T42189,"Glass Emotion, LLC",New gTLD,Active,String Evaluation Processing,` +
		`FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,,`
	exploreDemoID = "GEL2647T-T42189"
)

var exploreDemoPeers = []map[string]any{
	{"gTLD": "accountants", "registryOperator": "Binky Moon, LLC", "delegationDate": "2014-05-07", "contractTerminated": false},
	{"gTLD": "accountant", "registryOperator": "dot Accountant Limited", "delegationDate": "2015-03-25", "contractTerminated": false},
}

var exploreLoadedAt = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(reportTestdata, name))
	require.NoError(t, err)
	return body
}

// exploreDirectory is a registrar directory for the four reports: every
// IANA ID they name, under the name the first report that has it writes.
// IANA has ID 1 and the 999x IDs as Reserved.
func exploreDirectory(t *testing.T) []*entities.IANARegistrar {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(reportTestdata, "*-transactions-*-en.csv"))
	require.NoError(t, err)
	require.Len(t, files, 4)
	sort.Strings(files)
	names := map[int]string{}
	for _, file := range files {
		f, err := os.Open(file)
		require.NoError(t, err)
		rows, err := csv.NewReader(f).ReadAll()
		require.NoError(t, f.Close())
		require.NoError(t, err)
		for _, row := range rows[1:] {
			if id, err := strconv.Atoi(strings.TrimSpace(row[1])); err == nil && names[id] == "" {
				names[id] = strings.TrimSpace(row[0])
			}
		}
	}
	out := make([]*entities.IANARegistrar, 0, len(names))
	for id, name := range names {
		status := entities.IANARegistrarStatusAccredited
		if id == 1 || (id >= 9994 && id <= 9999) {
			status = entities.IANARegistrarStatusReserved
		}
		out = append(out, &entities.IANARegistrar{GurID: id, Name: name, Status: status})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GurID < out[j].GurID })
	return out
}

// exploreStack loads the fixtures through the repositories that store them
// in production, inside a transaction that is rolled back, and returns the
// public API on that transaction with the service's real stores.
func exploreStack(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()
	tx := backfillDB(t).Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { tx.Rollback() })
	ctx := context.Background()
	for _, table := range []string{
		"reference_registrar_month_facts", "reference_registry_report_originals", "reference_registry_report_files",
		"reference_peer_links", "reference_gtld_application_observations", "reference_gtld_applications",
		"reference_gtld_contracts", "reference_root_tlds", "iana_registrar_names", "iana_registrars", "reference_sets",
	} {
		require.NoError(t, tx.Exec("DELETE FROM "+table).Error, table)
	}

	refs := postgres.NewReferenceRepository(tx)
	directory := exploreDirectory(t)
	require.NoError(t, refs.ReplaceIANARegistrars(ctx, &entities.IANARegistrarSet{
		Registrars: directory, GeneratedAt: exploreLoadedAt, FetchedAt: exploreLoadedAt, URL: "https://www.iana.org/assignments/registrar-ids/registrar-ids.xml",
	}, true))

	var gtlds map[string]any
	require.NoError(t, json.Unmarshal(readTestdata(t, "gtlds.json"), &gtlds))
	entries := gtlds["gTLDs"].([]any)
	for _, peer := range exploreDemoPeers {
		entries = append(entries, peer)
	}
	gtlds["gTLDs"] = entries
	body, err := json.Marshal(gtlds)
	require.NoError(t, err)
	contracts, err := reference.ParseGTLDs(body, "https://www.icann.org/resources/registries/gtlds/v2/gtlds.json", exploreLoadedAt)
	require.NoError(t, err)
	require.NoError(t, refs.ReplaceGTLDContracts(ctx, contracts))
	root, err := entities.NewRootTLD("accountant")
	require.NoError(t, err)
	list := &entities.RootTLDList{TLDs: []entities.RootTLD{*root}, GeneratedAt: exploreLoadedAt, FetchedAt: exploreLoadedAt, URL: "https://data.iana.org/TLD/tlds-alpha-by-domain.txt"}
	require.NoError(t, refs.ReplaceRootTLDList(ctx, list))
	require.NoError(t, refs.SaveRootTLDRecord(ctx, &entities.RootTLDRecord{
		Name: "accountant", Manager: "dot Accountant Limited", FetchedAt: exploreLoadedAt,
		Administrative: &entities.RootTLDContact{Name: "Not Public", Email: "not-public@example.test"},
		Nameservers:    []string{}, DSRecords: []entities.RootDSRecord{},
	}))

	applications := strings.TrimRight(string(readTestdata(t, "gtld-applications.csv")), "\r\n") + "\n" + exploreDemoApplication + "\n"
	set, err := reference.ParseGTLDApplicationsCSV([]byte(applications), "applications.csv", exploreLoadedAt)
	require.NoError(t, err)
	require.Zero(t, set.Rejected, set.Problems)
	require.NoError(t, refs.ReplaceGTLDApplications(ctx, set))

	reports := postgres.NewRegistryReportRepository(tx)
	registrar := entities.RegistryReportRegistrars(directory)
	for _, tld := range []string{"accountants", "accountant"} {
		for _, month := range []entities.ReportMonth{{Year: 2026, Month: 7}, {Year: 2026, Month: 8}} {
			file := readTestdata(t, tld+"-transactions-"+month.Compact()+"-en.csv")
			report, err := reference.ParseRegistryTransactions(file, tld, month, registrar)
			require.NoError(t, err)
			received, err := entities.NewReceivedRegistryReport(report, file,
				"https://www.icann.org/sites/default/files/mrr/"+tld+"/"+tld+"-transactions-"+month.Compact()+"-en.csv",
				exploreLoadedAt, reference.RegistryTransactionsParserVersion)
			require.NoError(t, err)
			stored, err := reports.Store(ctx, received, exploreLoadedAt)
			require.NoError(t, err)
			require.Equal(t, entities.RegistryReportFilePublished, stored.File.State, "%s %s", tld, month)
		}
	}

	peers := postgres.NewPeerLinkRepository(tx)
	pilot, err := reference.ParsePeerLinkFile(readTestdata(t, "explore-peer-links-pilot.json"), exploreLoadedAt)
	require.NoError(t, err)
	_, err = peers.ReplaceReviewed(ctx, pilot.Subjects)
	require.NoError(t, err)

	return exploreAPI(t, postgres.WithoutStatementLog(tx)), tx
}

// exploreAPI is the public API reading through db, wired as cmd/api/explore
// wires it.
func exploreAPI(t *testing.T, db *gorm.DB) http.Handler {
	t.Helper()
	service, err := services.NewExploreService(services.ExploreServiceDeps{
		Explore: postgres.NewExploreRepository(db), Reference: postgres.NewReferenceRepository(db),
		Registrars: postgres.NewIANARegistrarRepository(db), Reports: postgres.NewRegistryReportRepository(db), Peers: postgres.NewPeerLinkRepository(db),
	})
	require.NoError(t, err)
	server, err := public.NewServer(public.Options{
		Config: config.Explore{CacheMaxAge: 5 * time.Minute}, Explore: service,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)
	return server.Handler()
}

// statementLog is a GORM logger that keeps every statement it is shown,
// with its values, as GORM's own logger prints them.
type statementLog struct {
	mu         sync.Mutex
	statements []string
}

func (l *statementLog) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }
func (l *statementLog) Info(context.Context, string, ...any)             {}
func (l *statementLog) Warn(context.Context, string, ...any)             {}
func (l *statementLog) Error(context.Context, string, ...any)            {}
func (l *statementLog) Trace(_ context.Context, _ time.Time, statement func() (string, int64), _ error) {
	sql, _ := statement()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.statements = append(l.statements, sql)
}

func (l *statementLog) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.statements, "\n")
}

// TestExploreLogsNoStatement is the other half of the proof that a search
// is logged nowhere (the request log's half is in the public package). A
// search reads through repositories written before Explore, whose
// statements GORM would print with what was typed in them: opened as the
// binary opens it, the database shows its logger no statement at all.
func TestExploreLogsNoStatement(t *testing.T) {
	_, tx := exploreStack(t)
	const typed = "zebra-secret-brand"
	walk := func(h http.Handler) {
		for _, path := range []string{
			"/search?q=" + typed, "/search?q=." + typed, "/search?q=472", "/search?q=" + exploreDemoID,
			"/applications/" + exploreDemoID, "/tlds/accountant", "/registrars/472",
			"/comparison?tlds=accountants,accountant&month=2026-08",
		} {
			exploreOK(t, h, path)
		}
	}

	// The control: without it, the search is in the statements.
	loud := &statementLog{}
	walk(exploreAPI(t, tx.Session(&gorm.Session{Logger: loud})))
	require.Contains(t, loud.all(), typed, "the control must see what it is there to catch")

	quiet := &statementLog{}
	walk(exploreAPI(t, postgres.WithoutStatementLog(tx.Session(&gorm.Session{Logger: quiet}))))
	assert.Empty(t, quiet.all())
}

// exploreGet asks the public API and returns the status and the body as
// decoded JSON.
func exploreGet(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, public.Prefix+path, nil))
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return rec.Code, body
}

func exploreOK(t *testing.T, h http.Handler, path string) map[string]any {
	t.Helper()
	status, body := exploreGet(t, h, path)
	require.Equal(t, http.StatusOK, status, "%s: %v", path, body)
	return body
}

// at walks decoded JSON by keys and indexes.
func at(t *testing.T, v any, steps ...any) any {
	t.Helper()
	for _, step := range steps {
		switch s := step.(type) {
		case string:
			m, ok := v.(map[string]any)
			require.True(t, ok, "%v is not an object at %v", v, step)
			v = m[s]
		case int:
			l, ok := v.([]any)
			require.True(t, ok, "%v is not a list at %v", v, step)
			require.Greater(t, len(l), s)
			v = l[s]
		}
	}
	return v
}

func list(t *testing.T, v any, steps ...any) []any {
	t.Helper()
	l, ok := at(t, v, steps...).([]any)
	require.True(t, ok, "not a list at %v", steps)
	return l
}

// rowOf finds a registrar's row in a comparison.
func rowOf(t *testing.T, comparison map[string]any, ianaID int) map[string]any {
	t.Helper()
	for _, row := range list(t, comparison, "rows") {
		if at(t, row, "ianaId") == float64(ianaID) {
			return row.(map[string]any)
		}
	}
	t.Fatalf("no row for IANA ID %d", ianaID)
	return nil
}

// TestExploreDemonstration is the first demonstration of ADR 0029, as its
// plan scripts it: .accounting, its two peers, and their comparison for
// August and July 2026.
func TestExploreDemonstration(t *testing.T) {
	h, _ := exploreStack(t)

	// 1. Search "accounting": one application.
	found := exploreOK(t, h, "/search?q=accounting")
	require.Len(t, list(t, found, "applications"), 1)
	assert.Equal(t, exploreDemoID, at(t, found, "applications", 0, "application", "applicationId"))
	assert.Equal(t, "label", at(t, found, "applications", 0, "match"))

	// 2. The application: applicant, status, when observed, two peers with
	// what matches and what differs.
	application := exploreOK(t, h, "/applications/"+exploreDemoID)
	assert.Equal(t, "Glass Emotion, LLC", at(t, application, "application", "applicant"))
	assert.Equal(t, "Active", at(t, application, "application", "status"))
	assert.Equal(t, "String Evaluation Processing", at(t, application, "application", "processingStage"))
	assert.Equal(t, true, at(t, application, "listed"))
	assert.Equal(t, "2026-12-21T12:00:00Z", at(t, application, "listAsOf"))
	require.Len(t, list(t, application, "observations"), 1)
	assert.Equal(t, "2026-12-21T12:00:00Z", at(t, application, "observations", 0, "observedAt"))
	peers := list(t, application, "peers")
	require.Len(t, peers, 2)
	assert.Equal(t, "accountant", at(t, peers[0], "tld", "name"))
	assert.Equal(t, "dot Accountant Limited", at(t, peers[0], "tld", "registryOperator"))
	assert.Equal(t, "2015-03-25T00:00:00Z", at(t, peers[0], "tld", "delegatedOn"))
	assert.Equal(t, "accountants", at(t, peers[1], "tld", "name"))
	assert.Equal(t, "Binky Moon, LLC", at(t, peers[1], "tld", "registryOperator"))
	for _, peer := range peers {
		assert.NotEmpty(t, list(t, peer, "matching"))
		assert.NotEmpty(t, list(t, peer, "differences"))
		assert.Equal(t, true, at(t, peer, "reviewed"))
		assert.Equal(t, "application", at(t, peer, "basis"))
		assert.Equal(t, "2026-08", at(t, peer, "latestMonth"))
		// Not public: who reviewed, when, and the evidence text.
		for _, private := range []string{"evidence", "reviewedBy", "reviewedAt", "origin", "reviewState"} {
			assert.NotContains(t, peer, private)
		}
	}
	assert.Equal(t, "2026-08", at(t, application, "comparison", "month"))
	suggested := list(t, application, "comparison", "tlds")

	// 3. The comparison for August 2026, opened as the application
	// suggests it.
	names := make([]string, 0, len(suggested))
	for _, tld := range suggested {
		names = append(names, tld.(string))
	}
	august := exploreOK(t, h, "/comparison?tlds="+strings.Join(names, ",")+"&month=2026-08")
	assert.Equal(t, "complete", at(t, august, "status"))
	assert.Equal(t, "2026-08", at(t, august, "month"))
	assert.Equal(t, []any{"accountant", "accountants"}, at(t, august, "selection"))
	// ICANN's reported totals: 1,621 and 1,807, 3,428 together.
	assert.Equal(t, float64(1621), at(t, august, "coverage", 0, "reportedTotal"))
	assert.Equal(t, float64(1807), at(t, august, "coverage", 1, "reportedTotal"))
	assert.Equal(t, float64(3428), at(t, august, "reconciliation", "reportedTotal"))
	assert.Equal(t, true, at(t, august, "reconciliation", "reconciles"))
	eligible := at(t, august, "reconciliation", "eligible").(float64)
	excluded := at(t, august, "reconciliation", "excluded").(float64)
	assert.Equal(t, float64(3428), eligible+excluded, "eligible plus excluded is what was reported")
	assert.Equal(t, eligible, at(t, august, "totals", "sponsoredDomains"))
	// The registry's own block in .accountant, 97 domains under 9998, is
	// left out and shown as left out.
	var registry map[string]any
	for _, e := range list(t, august, "excluded") {
		if at(t, e, "class") == "registry" {
			registry = e.(map[string]any)
		}
	}
	require.NotNil(t, registry)
	assert.GreaterOrEqual(t, registry["domains"].(float64), float64(97))
	// Dynadot (472) has 211 domains in .accountant in August.
	dynadot := rowOf(t, august, 472)
	assert.Equal(t, "Dynadot Inc", dynadot["name"])
	assert.Equal(t, float64(211), at(t, dynadot, "perTld", "accountant", "domains"))
	assert.Equal(t, true, at(t, dynadot, "share", "available"))
	assert.Equal(t, eligible, at(t, dynadot, "share", "denominator"))
	assert.Equal(t, dynadot["combined"], at(t, dynadot, "share", "numerator"))
	assert.Regexp(t, `^\d+\.\d\d%$`, at(t, dynadot, "share", "percent"))
	// The rows are the sponsoring registrars, ranked from 1.
	rows := list(t, august, "rows")
	assert.Equal(t, at(t, august, "totals", "sponsoringRegistrars"), float64(len(rows)))
	for i, row := range rows {
		assert.Equal(t, float64(i+1), at(t, row, "rank"))
		assert.Positive(t, at(t, row, "combined"))
		assert.NotEqual(t, float64(9998), at(t, row, "ianaId"), "a registry's own ID is never ranked")
	}
	leader := rows[0].(map[string]any)
	// Every number names its file.
	assert.Equal(t, "https://www.icann.org/sites/default/files/mrr/accountant/accountant-transactions-202608-en.csv", at(t, august, "coverage", 0, "source", "sourceUrl"))
	assert.Equal(t, float64(1), at(t, august, "coverage", 0, "source", "fileVersion"))
	assert.Equal(t, "explore-comparison/1", at(t, august, "method"))

	// 4. Without .accountant the ranking is another: the answer is of one
	// TLD, and Dynadot's 211 are not in it.
	alone := exploreOK(t, h, "/comparison?tlds=accountants&month=2026-08")
	assert.Equal(t, float64(1807), at(t, alone, "reconciliation", "reportedTotal"))
	assert.Less(t, at(t, rowOf(t, alone, 472), "combined").(float64), dynadot["combined"].(float64))

	// 5. July 2026: Dynadot's .accountant count is 60.
	july := exploreOK(t, h, "/comparison?tlds=accountants,accountant&month=2026-07")
	assert.Equal(t, float64(60), at(t, rowOf(t, july, 472), "perTld", "accountant", "domains"))
	assert.Equal(t, float64(1796+1476), at(t, july, "reconciliation", "reportedTotal"))

	// 7. The leading registrar: its TLDs, each with its own month and file.
	registrar := exploreOK(t, h, "/registrars/"+strconv.Itoa(int(leader["ianaId"].(float64))))
	assert.Equal(t, leader["name"], at(t, registrar, "registrar", "name"))
	assert.NotEmpty(t, list(t, registrar, "tlds"))
	for _, tld := range list(t, registrar, "tlds") {
		assert.Equal(t, "2026-08", at(t, tld, "month"))
		assert.Contains(t, at(t, tld, "source", "sourceUrl"), "icann.org")
	}
	// And it leads back to the application whose peers it sells.
	related := list(t, registrar, "relatedApplications")
	require.Len(t, related, 1)
	assert.Equal(t, exploreDemoID, at(t, related[0], "application", "applicationId"))

	// Without a month, the latest one the peers share.
	latest := exploreOK(t, h, "/comparison?tlds=accountants,accountant")
	assert.Equal(t, "2026-08", at(t, latest, "month"))

	// September is not published: the answer says which month is, and
	// carries no number.
	september := exploreOK(t, h, "/comparison?tlds=accountants,accountant&month=2026-09")
	assert.Equal(t, "month_change_required", at(t, september, "status"))
	assert.Equal(t, "2026-09", at(t, september, "requestedMonth"))
	assert.Equal(t, "2026-08", at(t, september, "commonMonth"))
	assert.Equal(t, "not_published", at(t, september, "coverage", 0, "state"))
	assert.Equal(t, []any{"2026-07", "2026-08"}, at(t, september, "coverage", 0, "months"))
	for _, absent := range []string{"totals", "rows", "excluded", "reconciliation", "month"} {
		assert.NotContains(t, september, absent)
	}
	assert.NotContains(t, at(t, september, "coverage", 0), "reportedTotal")

	// A name that is no gTLD makes the selection unavailable.
	unknown := exploreOK(t, h, "/comparison?tlds=accountants,nosuchtld&month=2026-08")
	assert.Equal(t, "unavailable", at(t, unknown, "status"))
	assert.Equal(t, "unknown_tld", at(t, unknown, "reason"))
	assert.Equal(t, "unknown_tld", at(t, unknown, "coverage", 1, "state"))
	assert.NotContains(t, unknown, "rows")
}

// TestExploreSearchReachesDistinctProfiles is the ticket's acceptance: an
// exact ID, an ambiguous string, a name and an IDN each lead to the
// profile that was meant.
func TestExploreSearchReachesDistinctProfiles(t *testing.T) {
	h, _ := exploreStack(t)
	ids := func(found map[string]any) []string {
		var out []string
		for _, hit := range list(t, found, "applications") {
			out = append(out, at(t, hit, "application", "applicationId").(string))
		}
		return out
	}

	t.Run("an exact application ID, in any case", func(t *testing.T) {
		found := exploreOK(t, h, "/search?q=crri2564-t28613")
		assert.Equal(t, []string{"CRRI2564-T28613"}, ids(found))
		assert.Equal(t, "application_id", at(t, found, "applications", 0, "match"))
		profile := exploreOK(t, h, "/applications/CRRI2564-T28613")
		assert.Equal(t, "Charleston Road Registry Inc.", at(t, profile, "application", "applicant"))
		// The other four applications for .mcp are beside it, each its own.
		assert.Len(t, list(t, profile, "sameString"), 4)
	})

	t.Run("an ambiguous string: competing applications are separate results", func(t *testing.T) {
		found := exploreOK(t, h, "/search?q=.mcp")
		got := ids(found)
		assert.ElementsMatch(t, []string{"CRRI2564-T28613", "NA2626T-T80159", "OOL2614T-T45092", "RTIS2674T-T17682", "TCL2632T-T27609"}, got)
		applicants := map[string]bool{}
		for _, id := range got {
			profile := exploreOK(t, h, "/applications/"+id)
			assert.Equal(t, id, at(t, profile, "application", "applicationId"))
			applicants[at(t, profile, "application", "applicant").(string)] = true
		}
		assert.Len(t, applicants, 5, "five results, five profiles")
	})

	t.Run("deactivated applications and replacement strings are not found, and are reachable by ID", func(t *testing.T) {
		// .inn has five applications; four are deactivated.
		assert.Equal(t, []string{"XL2625T-T91340"}, ids(exploreOK(t, h, "/search?q=inn")))
		// .about has only replacement strings.
		about := exploreOK(t, h, "/search?q=about")
		assert.Empty(t, ids(about))
		assert.Empty(t, list(t, about, "applicants"), "their applicants are not found by name through them")
		assert.Empty(t, list(t, exploreOK(t, h, "/search?q=Suffix"), "applicants"))
		// By its ID a deactivated application is found and shown, labelled.
		byID := exploreOK(t, h, "/search?q=SI2639T-T10771-R")
		assert.Equal(t, []string{"SI2639T-T10771-R"}, ids(byID))
		profile := exploreOK(t, h, "/applications/SI2639T-T10771-R")
		assert.Equal(t, "Deactivated", at(t, profile, "application", "status"))
		assert.Equal(t, "Replacement String", at(t, profile, "application", "type"))
		assert.NotContains(t, at(t, profile, "application"), "applicantSlug")
	})

	t.Run("a name: an applicant, then its page", func(t *testing.T) {
		found := exploreOK(t, h, "/search?q=charleston")
		applicants := list(t, found, "applicants")
		require.Len(t, applicants, 1)
		assert.Equal(t, "Charleston Road Registry Inc.", at(t, applicants[0], "name"))
		assert.Equal(t, "prefix", at(t, applicants[0], "match"))
		page := exploreOK(t, h, "/organisations/"+at(t, applicants[0], "slug").(string))
		assert.Equal(t, "Charleston Road Registry Inc.", at(t, page, "name"))
		require.Len(t, list(t, page, "applications"), 1)
		assert.Equal(t, "mcp", at(t, page, "applications", 0, "application", "string"))
		assert.Equal(t, "applicant", at(t, page, "applications", 0, "role"))
		// The same exact name operates two gTLDs: they are in their own list.
		var operated []any
		for _, tld := range list(t, page, "tlds") {
			assert.Equal(t, "registry_operator", at(t, tld, "role"))
			operated = append(operated, at(t, tld, "tld", "name"))
		}
		assert.Equal(t, []any{"google", "youtube"}, operated)

		// Within a name: found, after anything that starts with the text.
		within := exploreOK(t, h, "/search?q=road")
		require.Len(t, list(t, within, "applicants"), 1)
		assert.Equal(t, "substring", at(t, within, "applicants", 0, "match"))
	})

	t.Run("a registry operator has its own page, with TLDs and applications apart", func(t *testing.T) {
		found := exploreOK(t, h, "/search?q=binky")
		require.Len(t, list(t, found, "operators"), 1)
		page := exploreOK(t, h, "/organisations/"+at(t, found, "operators", 0, "slug").(string))
		assert.Equal(t, "Binky Moon, LLC", at(t, page, "name"))
		require.Len(t, list(t, page, "tlds"), 1)
		assert.Equal(t, "accountants", at(t, page, "tlds", 0, "tld", "name"))
		assert.Equal(t, "registry_operator", at(t, page, "tlds", 0, "role"))
		assert.Empty(t, list(t, page, "applications"))
		// A name written differently is another organisation, or none.
		status, _ := exploreGet(t, h, "/organisations/"+entities.ExploreOrganisationSlug("Binky Moon LLC"))
		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run("an IDN, by U-label and by A-label", func(t *testing.T) {
		want := []string{"HERI2445-T27601", "IDOL2621T-T27980", "KCL2693T-T23960"}
		byU := exploreOK(t, h, "/search?q="+url.QueryEscape("官网"))
		assert.ElementsMatch(t, want, ids(byU))
		assert.Equal(t, "官网", at(t, byU, "applications", 0, "application", "uLabel"))
		assert.ElementsMatch(t, want, ids(exploreOK(t, h, "/search?q=xn--kbt444f")))
		// Another IDN is another profile.
		quebec := exploreOK(t, h, "/search?q="+url.QueryEscape("Québec"))
		assert.Equal(t, []string{"NA2646T-T24210"}, ids(quebec))
		assert.Equal(t, "xn--qubec-csa", at(t, exploreOK(t, h, "/applications/NA2646T-T24210"), "application", "string"))
		// A delegated IDN gTLD is found as a TLD, and has its page.
		online := exploreOK(t, h, "/search?q="+url.QueryEscape("在线"))
		require.Len(t, list(t, online, "tlds"), 1)
		assert.Equal(t, "xn--3ds443g", at(t, online, "tlds", 0, "tld", "name"))
		assert.Equal(t, "xn--3ds443g", at(t, exploreOK(t, h, "/tlds/"+url.PathEscape("在线")), "tld", "name"))
	})

	t.Run("an exact IANA ID, and a registrar by name", func(t *testing.T) {
		byID := exploreOK(t, h, "/search?q=472")
		require.NotEmpty(t, list(t, byID, "registrars"))
		assert.Equal(t, float64(472), at(t, byID, "registrars", 0, "registrar", "ianaId"))
		assert.Equal(t, "iana_id", at(t, byID, "registrars", 0, "match"))
		byName := exploreOK(t, h, "/search?q=dynadot+inc")
		assert.Equal(t, float64(472), at(t, byName, "registrars", 0, "registrar", "ianaId"))
		assert.Equal(t, "prefix", at(t, byName, "registrars", 0, "match"))
	})

	t.Run("every group is bounded, and says when there is more", func(t *testing.T) {
		found := exploreOK(t, h, "/search?q=inc")
		assert.Len(t, list(t, found, "registrars"), entities.ExploreSearchGroupMax)
		assert.Contains(t, list(t, found, "more"), "registrars")
		// A wildcard is a character, not a pattern.
		assert.Empty(t, list(t, exploreOK(t, h, "/search?q="+url.QueryEscape("%%")), "registrars"))
		assert.Empty(t, list(t, exploreOK(t, h, "/search?q=__"), "registrars"))
	})
}

// TestExploreProfiles covers what the demonstration does not: a TLD's
// page, what is not public, links nobody approved, and a month that is
// withheld.
func TestExploreProfiles(t *testing.T) {
	h, tx := exploreStack(t)
	ctx := context.Background()

	t.Run("a TLD: operator, IANA manager, months and leading registrars", func(t *testing.T) {
		page := exploreOK(t, h, "/tlds/.Accountant")
		assert.Equal(t, "accountant", at(t, page, "tld", "name"))
		assert.Equal(t, "dot Accountant Limited", at(t, page, "tld", "registryOperator"))
		assert.Equal(t, "dot Accountant Limited", at(t, page, "ianaManager"))
		assert.Equal(t, []any{"2026-07", "2026-08"}, at(t, page, "months"))
		assert.Equal(t, "2026-08", at(t, page, "latestMonth"))
		rows := list(t, page, "leading", "rows")
		assert.Len(t, rows, entities.ExploreLeadingRegistrars)
		assert.Equal(t, true, at(t, page, "leading", "moreRows"))
		assert.Equal(t, float64(472), at(t, rows[0], "ianaId"))
		assert.Equal(t, float64(211), at(t, rows[0], "combined"))
		assert.Equal(t, float64(1621), at(t, page, "leading", "reconciliation", "reportedTotal"))
		// IANA's contacts for the TLD are stored and are not public.
		raw, err := json.Marshal(page)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "not-public@example.test")
		assert.NotContains(t, string(raw), "Not Public")

		// A gTLD with no report has a page and no numbers.
		amsterdam := exploreOK(t, h, "/tlds/amsterdam")
		assert.Empty(t, list(t, amsterdam, "months"))
		assert.NotContains(t, amsterdam, "leading")
		status, _ := exploreGet(t, h, "/tlds/nosuchtld")
		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run("a registrar the registry itself is: its block is shown and leads nowhere", func(t *testing.T) {
		page := exploreOK(t, h, "/registrars/9998")
		assert.Equal(t, "Reserved", at(t, page, "registrar", "status"))
		tlds := list(t, page, "tlds")
		require.NotEmpty(t, tlds)
		assert.Equal(t, "registry", at(t, tlds[0], "class"))
		assert.Empty(t, list(t, page, "relatedApplications"))
		status, _ := exploreGet(t, h, "/registrars/123456789")
		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run("only approved peer links are shown, and a string's links reach its applications", func(t *testing.T) {
		peers := postgres.NewPeerLinkRepository(tx)
		reviewed := entities.PeerLinkReview{State: entities.PeerLinkRejected, By: "A. Reviewer", At: exploreLoadedAt}
		application, err := entities.NewPeerLinkSubject("application", "CRRI2564-T28613")
		require.NoError(t, err)
		rejected, err := entities.NewReviewedPeerLink(application, "accountants", nil, []string{"Nothing in common"}, "Looked at and refused.", reviewed)
		require.NoError(t, err)
		byApplication, err := entities.NewReviewedPeerLinks(application, []entities.PeerLink{rejected})
		require.NoError(t, err)
		mcp, err := entities.NewPeerLinkSubject("string", "mcp")
		require.NoError(t, err)
		reviewed.State = entities.PeerLinkApproved
		approved, err := entities.NewReviewedPeerLink(mcp, "accountant", []string{"A short English word"}, []string{"Another subject"}, "Internal note, not for a visitor.", reviewed)
		require.NoError(t, err)
		byString, err := entities.NewReviewedPeerLinks(mcp, []entities.PeerLink{approved})
		require.NoError(t, err)
		_, err = peers.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{byApplication, byString})
		require.NoError(t, err)

		page := exploreOK(t, h, "/applications/CRRI2564-T28613")
		shown := list(t, page, "peers")
		require.Len(t, shown, 1, "the rejected link is not shown")
		assert.Equal(t, "accountant", at(t, shown[0], "tld", "name"))
		assert.Equal(t, "string", at(t, shown[0], "basis"))
		raw, err := json.Marshal(page)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "A. Reviewer")
		assert.NotContains(t, string(raw), "Internal note")

		// Dynadot sells .accountant, a peer of .accounting and now of every
		// application for .mcp that a search finds.
		related := list(t, exploreOK(t, h, "/registrars/472"), "relatedApplications")
		assert.Len(t, related, 6)
	})

	t.Run("a withdrawn month is no longer compared", func(t *testing.T) {
		reports := postgres.NewRegistryReportRepository(tx)
		published, err := reports.PublishedTransactionsReports(ctx, []string{"accountant"}, entities.ReportMonth{Year: 2026, Month: 8})
		require.NoError(t, err)
		require.Len(t, published, 1)
		_, err = reports.Withdraw(ctx, published[0].File.ID, exploreLoadedAt.Add(time.Hour))
		require.NoError(t, err)

		answer := exploreOK(t, h, "/comparison?tlds=accountants,accountant&month=2026-08")
		assert.Equal(t, "month_change_required", at(t, answer, "status"))
		assert.Equal(t, "2026-07", at(t, answer, "commonMonth"))
		assert.Equal(t, "withdrawn", at(t, answer, "coverage", 1, "state"))
		assert.NotContains(t, answer, "rows")
		// The TLD's own page falls back to the month it still has.
		assert.Equal(t, "2026-07", at(t, exploreOK(t, h, "/tlds/accountant"), "latestMonth"))
		// And the application's suggestion follows.
		assert.Equal(t, "2026-07", at(t, exploreOK(t, h, "/applications/"+exploreDemoID), "comparison", "month"))
	})
}
