package reference

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

const icannRegistrarListURL = "https://www.icann.org/en/contracted-parties/accredited-registrars/list-of-accredited-registrars/csvdownload"

var registrarsNow = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

func accreditedRegistrarsFixture(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/accredited-registrars.csv")
	require.NoError(t, err)
	return body
}

func TestParseAccreditedRegistrarsCSV_Fixture(t *testing.T) {
	set, err := ParseAccreditedRegistrarsCSV(accreditedRegistrarsFixture(t), icannRegistrarListURL, registrarsNow)
	require.NoError(t, err)
	require.Len(t, set.Registrars, 12)
	assert.Zero(t, set.Rejected)
	assert.Equal(t, registrarsNow, set.GeneratedAt, "ICANN dates nothing: the list is as old as its fetch")
	assert.Equal(t, registrarsNow, set.FetchedAt)
	assert.Equal(t, icannRegistrarListURL, set.URL)

	byID := map[int]entities.AccreditedRegistrar{}
	last := 0
	for _, a := range set.Registrars {
		assert.Greater(t, a.GurID, last, "sorted by ID")
		last = a.GurID
		byID[a.GurID] = a
	}

	assert.Equal(t, entities.AccreditedRegistrar{
		GurID: 146, Name: "GoDaddy.com, LLC", Country: "United States of America", CountryCode: "US",
		ContactName: "Legal Department", ContactPhone: "+1 4805058800", ContactEmail: "legal@godaddy.com", URL: "http://www.godaddy.com",
	}, byID[146])

	t.Run("ICANN's own spellings of a country get their code", func(t *testing.T) {
		assert.Equal(t, "GB", byID[4549].CountryCode)
		assert.Equal(t, "HK", byID[1716].CountryCode)
		assert.Equal(t, "VN", byID[3837].CountryCode)
		assert.Equal(t, "TR", byID[1534].CountryCode)
		assert.Equal(t, "Çizgi Telekomunikasyon A.Ş.", byID[1534].Name)
	})

	t.Run("the phone is kept as published", func(t *testing.T) {
		assert.Equal(t, "+1 888 694 7448", byID[1730].ContactPhone)
		assert.Equal(t, "+972 +972-7600500", byID[10007].ContactPhone)
		assert.Equal(t, "Domain Name Manager 0. Link Ltd", byID[4549].ContactName)
	})

	t.Run("null is nothing", func(t *testing.T) {
		noPhone := byID[1291]
		assert.Equal(t, "Domain Manager", noPhone.ContactName)
		assert.Empty(t, noPhone.ContactPhone)
		assert.Equal(t, "registry@crazydomains.com", noPhone.ContactEmail)

		noContact := byID[1716]
		assert.Empty(t, noContact.ContactName+noContact.ContactPhone+noContact.ContactEmail)
		assert.Equal(t, "http://www.yuminghome.com", noContact.URL)

		assert.Equal(t, entities.AccreditedRegistrar{GurID: 9995, Name: "Pre-Delegation Testing Registrar #1"}, byID[9995])
	})
}

func TestParseAccreditedRegistrarsCSV_Rows(t *testing.T) {
	const header = `"Registrar Name","IANA Number","Country/Territory","Public Contact","Link"` + "\n"
	good := `"A Registrar",1,"France","Support +33 1 support@a.example","https://a.example"` + "\n"

	t.Run("a row that is not an entry is left out and counted", func(t *testing.T) {
		body := header + good +
			`"No number","n/a","France","Support +33 1 s@b.example","https://b.example"` + "\n" +
			`"Too short",3` + "\n" +
			`"",4,"France","Support +33 1 s@d.example","https://d.example"` + "\n" +
			`"Twice",1,"Germany","Support +49 1 s@e.example","https://e.example"` + "\n" +
			`"Another",5,"Germany","Support +49 1 s@f.example","https://f.example"` + "\n" +
			`"A third",6,"Germany","Support +49 1 s@g.example","https://g.example"` + "\n" +
			`"A fourth",7,"Germany","Support +49 1 s@h.example","https://h.example"` + "\n"
		set, err := ParseAccreditedRegistrarsCSV([]byte(body), "u", registrarsNow)
		require.NoError(t, err)
		assert.Len(t, set.Registrars, 4)
		assert.Equal(t, 4, set.Rejected)
		assert.Equal(t, "A Registrar", set.Registrars[0].Name, "an ID listed twice keeps its first row")
	})

	t.Run("columns are found by name, in any order", func(t *testing.T) {
		body := `"Link","Extra","IANA Number","Registrar Name","Public Contact","Country/Territory"` + "\n" +
			`"https://a.example","x",1,"A Registrar","Support +33 1 support@a.example","France"` + "\n"
		set, err := ParseAccreditedRegistrarsCSV([]byte(body), "u", registrarsNow)
		require.NoError(t, err)
		require.Len(t, set.Registrars, 1)
		assert.Equal(t, entities.AccreditedRegistrar{GurID: 1, Name: "A Registrar", Country: "France", CountryCode: "FR", ContactName: "Support", ContactPhone: "+33 1", ContactEmail: "support@a.example", URL: "https://a.example"}, set.Registrars[0])
	})

	t.Run("refused whole", func(t *testing.T) {
		for name, body := range map[string]string{
			"nothing":                     "",
			"an error page":               "<!DOCTYPE html><html><body>502 Bad Gateway</body></html>",
			"error code text":             "error code: 502",
			"a column missing":            `"Registrar Name","IANA Number","Country/Territory","Link"` + "\n" + `"A",1,"France","https://a.example"` + "\n",
			"a header and no rows":        header,
			"not UTF-8":                   header + "\"A \xff Registrar\",1,\"France\",\"null null null\",\"\"\n",
			"cut short inside a quote":    header + good + `"Cut sho`,
			"more rows lost than kept":    header + good + `"x","a","","",""` + "\n" + `"y","b","","",""` + "\n",
			"every row an ID that is not": header + `"x","a","","",""` + "\n",
		} {
			_, err := ParseAccreditedRegistrarsCSV([]byte(body), "u", registrarsNow)
			require.Error(t, err, name)
			assert.True(t, errorsIsAny(err, entities.ErrReferenceMalformed, entities.ErrReferenceEntriesRejects), "%s: %v", name, err)
		}
	})

	t.Run("a refusal never quotes the file", func(t *testing.T) {
		_, err := ParseAccreditedRegistrarsCSV([]byte("<html>secret-token-in-an-error-page</html>"), "u", registrarsNow)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "secret-token")
	})
}

func TestSources_FetchAccreditedRegistrars(t *testing.T) {
	ctx := context.Background()
	body := accreditedRegistrarsFixture(t)
	var seen http.Header
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("error code: 502"))
			return
		}
		// As ICANN's site answers: a download, with nothing to validate by.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="Accredited-Registrars-202612244316.csv"`)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	sources := NewSources(Config{AccreditedRegistrarsURL: srv.URL + "/list/csvdownload?token=secret"}, nil)
	sources.now = func() time.Time { return registrarsNow }
	assert.True(t, sources.Enabled(entities.ReferenceSourceICANNRegistrars))
	assert.False(t, sources.Enabled(entities.ReferenceSourceIANARegistrars), "the directory has its own URL")

	set, err := sources.FetchAccreditedRegistrars(ctx)
	require.NoError(t, err)
	assert.Len(t, set.Registrars, 12)
	assert.Equal(t, srv.URL+"/list/csvdownload", set.URL, "stored without its query string")
	assert.Equal(t, registrarsNow, set.GeneratedAt)
	assert.Empty(t, seen.Get("If-None-Match"), "never conditional: the publisher gives nothing to be conditional on")
	assert.Empty(t, seen.Get("If-Modified-Since"))
	assert.Equal(t, "domain-os-reference/1", seen.Get("User-Agent"))

	t.Run("a server error is a failed fetch, and the URL in it carries no query string", func(t *testing.T) {
		status = http.StatusBadGateway
		defer func() { status = http.StatusOK }()
		_, err := sources.FetchAccreditedRegistrars(ctx)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.NotContains(t, err.Error(), "secret")
	})

	t.Run("turned off", func(t *testing.T) {
		off := NewSources(Config{}, nil)
		assert.False(t, off.Enabled(entities.ReferenceSourceICANNRegistrars))
		_, err := off.FetchAccreditedRegistrars(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
	})

	t.Run("a response over the limit is refused", func(t *testing.T) {
		small := NewSources(Config{AccreditedRegistrarsURL: srv.URL, MaxBytes: 64}, nil)
		_, err := small.FetchAccreditedRegistrars(ctx)
		assert.ErrorIs(t, err, entities.ErrReferenceResponseLarge)
	})
}

// TestParseAccreditedRegistrarsCSV_LiveFile reads a whole export when one is
// given: ACCREDITED_REGISTRARS_CSV=/path/to/file go test -run LiveFile.
func TestParseAccreditedRegistrarsCSV_LiveFile(t *testing.T) {
	path := os.Getenv("ACCREDITED_REGISTRARS_CSV")
	if path == "" {
		t.Skip("set ACCREDITED_REGISTRARS_CSV to a downloaded export to run this")
	}
	body, err := os.ReadFile(path) // #nosec G703 -- opt-in test; the path is one the developer running it names
	require.NoError(t, err)
	set, err := ParseAccreditedRegistrarsCSV(body, icannRegistrarListURL, registrarsNow)
	require.NoError(t, err)
	assert.Greater(t, len(set.Registrars), 2000)
	noCode := map[string]int{}
	for _, a := range set.Registrars {
		if a.Country != "" && a.CountryCode == "" {
			noCode[a.Country]++
		}
		// The name is whatever ICANN lists, "ICANN@ GOCHINADOMAINS.COM"
		// included; the phone and the email are what can be checked.
		assert.True(t, a.ContactPhone == "" || strings.HasPrefix(a.ContactPhone, "+"), "%d: %q", a.GurID, a.ContactPhone)
		assert.True(t, a.ContactEmail == "" || (strings.Contains(a.ContactEmail, "@") && !strings.Contains(a.ContactEmail, " ")), "%d: %q", a.GurID, a.ContactEmail)
	}
	assert.Empty(t, noCode, "countries ICANN spells in a way this registry does not know")
	t.Logf("%d registrars, %d rejected", len(set.Registrars), set.Rejected)
}

func errorsIsAny(err error, targets ...error) bool {
	for _, target := range targets {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
