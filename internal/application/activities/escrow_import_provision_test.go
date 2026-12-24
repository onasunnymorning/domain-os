package activities

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
)

var depositPostal = []UnmappedRegistrarPostalInfo{{Type: "int", Street1: "1 Main St", City: "Amsterdam", CountryCode: "NL"}}

// provisionServer answers POST /registrars/provision with status and body,
// and keeps the request it was sent.
func provisionServer(t *testing.T, status int, body string) (*httptest.Server, *provisionBody) {
	t.Helper()
	var got provisionBody
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/registrars/provision", r.URL.Path)
		assert.Equal(t, "Bearer t", r.Header.Get("Authorization"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestProvisionFromDirectory(t *testing.T) {
	t.Run("a listed IANA ID is provisioned with the deposit's details", func(t *testing.T) {
		srv, got := provisionServer(t, http.StatusCreated, `{"ClID":"1234-example"}`)
		clid, note, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, " abuse@example.com ", "+1.5551234", "", depositPostal)
		require.NoError(t, err)
		assert.Equal(t, "1234-example", clid)
		assert.Empty(t, note)
		assert.Equal(t, 1234, got.GurID)
		assert.Equal(t, "abuse@example.com", got.Email)
		require.NotNil(t, got.PostalInfo[0])
		assert.Equal(t, "Amsterdam", got.PostalInfo[0].Address.City)
		assert.Equal(t, "NL", got.PostalInfo[0].Address.CC)
		assert.Nil(t, got.PostalInfo[1])
	})

	t.Run("a bare hostname is sent as an http URL", func(t *testing.T) {
		for _, c := range []struct{ in, want string }{
			{"whois.example.com", "http://whois.example.com"},
			{" www.example.com ", "http://www.example.com"},
			{"https://example.com/", "https://example.com/"},
			{"", ""},
		} {
			srv, got := provisionServer(t, http.StatusCreated, `{"ClID":"1234-example"}`)
			_, _, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", c.in, depositPostal)
			require.NoError(t, err)
			assert.Equal(t, c.want, got.URL, c.in)
		}
	})

	t.Run("an int address that is not ASCII is sent as loc", func(t *testing.T) {
		srv, got := provisionServer(t, http.StatusCreated, `{"ClID":"1234-example"}`)
		_, note, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", "",
			[]UnmappedRegistrarPostalInfo{{Type: "int", Street1: "Kaiserstraße 172", City: "St. Ingbert", CountryCode: "DE"}})
		require.NoError(t, err)
		assert.Empty(t, note)
		require.NotNil(t, got.PostalInfo[0])
		assert.Equal(t, "loc", got.PostalInfo[0].Type)
		assert.Equal(t, "Kaiserstraße 172", got.PostalInfo[0].Address.Street1)
		assert.Nil(t, got.PostalInfo[1])
	})

	t.Run("one address of each type is sent, and the deposit's own loc address before a retyped one", func(t *testing.T) {
		srv, got := provisionServer(t, http.StatusCreated, `{"ClID":"1234-example"}`)
		_, _, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", "",
			[]UnmappedRegistrarPostalInfo{
				{Type: "int", Street1: "Kaiserstraße 172", City: "St. Ingbert", CountryCode: "DE"},
				{Type: "LOC", Street1: "Kaiserstraße 174", City: "St. Ingbert", CountryCode: "DE"},
				{Type: "int", Street1: "1 Main St", City: "Amsterdam", CountryCode: "NL"},
				{Type: "int", Street1: "2 Main St", City: "Amsterdam", CountryCode: "NL"},
			})
		require.NoError(t, err)
		require.NotNil(t, got.PostalInfo[0])
		require.NotNil(t, got.PostalInfo[1])
		assert.Equal(t, "int", got.PostalInfo[0].Type)
		assert.Equal(t, "1 Main St", got.PostalInfo[0].Address.Street1)
		assert.Equal(t, "loc", got.PostalInfo[1].Type)
		assert.Equal(t, "Kaiserstraße 174", got.PostalInfo[1].Address.Street1)
	})

	t.Run("a registrar that exists by now is returned", func(t *testing.T) {
		srv, _ := provisionServer(t, http.StatusOK, `{"ClID":"1234-example"}`)
		clid, _, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", "", depositPostal)
		require.NoError(t, err)
		assert.Equal(t, "1234-example", clid)
	})

	for _, tc := range []struct {
		name   string
		status int
		body   string
		note   string
	}{
		{"an IANA ID the directory does not list", http.StatusNotFound, `{"error":"not found"}`, "is not in the directory"},
		{"a reserved IANA ID", http.StatusConflict, `{"error":"reserved"}`, "is reserved"},
		{"details the registrar rules refuse", http.StatusBadRequest, `{"error":"invalid email"}`, "refused: invalid email"},
	} {
		t.Run(tc.name+" is left unmapped with a note", func(t *testing.T) {
			srv, _ := provisionServer(t, tc.status, tc.body)
			clid, note, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", "", depositPostal)
			require.NoError(t, err)
			assert.Empty(t, clid)
			assert.Contains(t, note, tc.note)
		})
	}

	t.Run("a deposit without an email or a usable address is not sent", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Error("the admin API must not be called")
		}))
		defer srv.Close()
		for _, c := range []struct {
			email  string
			postal []UnmappedRegistrarPostalInfo
		}{
			{"", depositPostal},
			{"abuse@example.com", nil},
			{"abuse@example.com", []UnmappedRegistrarPostalInfo{{Type: "int", City: "Amsterdam"}}},
		} {
			clid, note, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, c.email, "", "", c.postal)
			require.NoError(t, err)
			assert.Empty(t, clid)
			assert.Contains(t, note, "not provisioned")
		}
	})

	t.Run("an API failure is an error, so the step is retried", func(t *testing.T) {
		srv, _ := provisionServer(t, http.StatusInternalServerError, `{"error":"boom"}`)
		_, _, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", "", depositPostal)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "boom")
	})
}

// stagedForRegistrarChecks is a staged database with three sponsors: one the
// import provisioned, one that is onboarding, one that is connected.
func stagedForRegistrarChecks(t *testing.T) *sql.DB {
	t.Helper()
	db, _ := setupResolveRegistrarsDB(t)
	t.Cleanup(func() { db.Close() })
	require.NoError(t, ensureProvisionedColumn(db))
	require.NoError(t, ensureProvisionedColumn(db), "adding the column twice is harmless")
	for _, m := range []struct {
		escrowID, clid, name string
		gurid                int
		provisioned          bool
	}{
		{"E1", "1234-new", "New Registrar", 1234, true},
		{"E2", "onb", "Onboarding Registrar", 2, false},
		{"E3", "con", "Connected Registrar", 3, false},
	} {
		_, err := db.Exec(upsertRegistrarMapping, m.escrowID, m.clid, m.name, m.gurid, m.provisioned)
		require.NoError(t, err)
	}
	_, err := db.Exec(`INSERT INTO domains (name, clID) VALUES
		('a.example', '1234-new'), ('b.example', '1234-new'),
		('c.example', 'onb'), ('d.example', 'con'), ('e.example', 'unmapped')`)
	require.NoError(t, err)
	return db
}

func TestUpsertRegistrarMapping_KeepsTheProvisionedMark(t *testing.T) {
	db := stagedForRegistrarChecks(t)
	provisioned := func() int {
		var p int
		require.NoError(t, db.QueryRow(`SELECT provisioned FROM registrar_mapping WHERE escrow_id = 'E1'`).Scan(&p))
		return p
	}

	// The step runs again and finds the registrar by its IANA ID.
	_, err := db.Exec(upsertRegistrarMapping, "E1", "1234-new", "New Registrar", 1234, false)
	require.NoError(t, err)
	assert.Equal(t, 1, provisioned(), "still the registrar this import provisioned")

	// An override maps the deposit's registrar to another one.
	_, err = db.Exec(upsertRegistrarMapping, "E1", "con", "New Registrar", 1234, false)
	require.NoError(t, err)
	assert.Equal(t, 0, provisioned(), "an existing registrar was not provisioned by the import")
}

func TestCheckProvisionedByImport(t *testing.T) {
	db := stagedForRegistrarChecks(t)
	check, err := checkProvisionedByImport(db)
	require.NoError(t, err)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.False(t, check.Passed)
	assert.Equal(t, 1, check.AffectedCount)
	assert.Equal(t, []map[string]any{{"clid": "1234-new", "nameInDeposit": "New Registrar", "gurid": 1234, "domains": 2}}, check.SampledItems)

	t.Run("none provisioned passes", func(t *testing.T) {
		_, err := db.Exec(`UPDATE registrar_mapping SET provisioned = 0`)
		require.NoError(t, err)
		check, err := checkProvisionedByImport(db)
		require.NoError(t, err)
		assert.True(t, check.Passed)
	})

	t.Run("a database staged before the column existed passes", func(t *testing.T) {
		old, _ := setupResolveRegistrarsDB(t)
		defer old.Close()
		check, err := checkProvisionedByImport(old)
		require.NoError(t, err)
		assert.True(t, check.Passed)
	})
}

func TestCheckSponsorsNotConnected(t *testing.T) {
	db := stagedForRegistrarChecks(t)
	platform := map[string]registrarOnPlatform{
		"1234-new": {Name: "New Registrar Ltd", Connection: "provisioned"},
		"onb":      {Name: "Onboarding Registrar", Connection: "onboarding"},
		"con":      {Name: "Connected Registrar", Connection: "connected"},
	}
	lookup := func(clid string) (registrarOnPlatform, error) {
		rar, ok := platform[clid]
		if !ok {
			return rar, errors.New("unexpected lookup of " + clid)
		}
		return rar, nil
	}

	check, err := checkSponsorsNotConnected(db, lookup)
	require.NoError(t, err)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.False(t, check.Passed)
	assert.Equal(t, 2, check.AffectedCount)
	assert.Contains(t, check.Message, "2 of 3")
	assert.Contains(t, check.Message, "3 domain(s)")
	assert.Equal(t, []map[string]any{
		{"clid": "1234-new", "name": "New Registrar Ltd", "connection": "provisioned", "domains": 2},
		{"clid": "onb", "name": "Onboarding Registrar", "connection": "onboarding", "domains": 1},
	}, check.SampledItems)

	t.Run("all connected passes", func(t *testing.T) {
		check, err := checkSponsorsNotConnected(db, func(string) (registrarOnPlatform, error) {
			return registrarOnPlatform{Connection: "connected"}, nil
		})
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.Zero(t, check.AffectedCount)
	})

	t.Run("a registrar that cannot be read fails the step, not the check", func(t *testing.T) {
		_, err := checkSponsorsNotConnected(db, func(string) (registrarOnPlatform, error) {
			return registrarOnPlatform{}, errors.New("api down")
		})
		require.Error(t, err)
	})
}

func TestAcknowledgements(t *testing.T) {
	report := dataqa.NewQAReport("escrow-staging", "k", nil)
	report.AddCheck(QACheck{Rule: "x", Severity: dataqa.SeverityError, Passed: true})
	report.AddCheck(QACheck{Rule: qaRuleSponsorsNotConnected, Severity: dataqa.SeverityAcknowledge, Passed: false, Message: "m", AffectedCount: 2})
	report.AddCheck(QACheck{Rule: qaRuleProvisionedByImport, Severity: dataqa.SeverityAcknowledge, Passed: true})

	assert.True(t, report.Passed, "a finding to acknowledge does not close the gate")
	assert.Equal(t, []QAAcknowledgement{{Rule: qaRuleSponsorsNotConnected, Message: "m", AffectedCount: 2}}, acknowledgements(report))
}
