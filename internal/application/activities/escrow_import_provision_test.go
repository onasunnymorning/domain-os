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
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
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

	t.Run("one address is sent when the deposit's email holds several", func(t *testing.T) {
		for in, want := range map[string]string{
			"tld-adm@example.com, info@example.com": "tld-adm@example.com",
			"tld-adm@example.com;info@example.com":  "tld-adm@example.com",
			" tld-adm@example.com info@example.com": "tld-adm@example.com",
			", info@example.com":                    "info@example.com",
			"n/a, info@example.com":                 "info@example.com",
			// One address is sent as the deposit has it, name and all.
			"Registry Admin <admin@example.com>": "Registry Admin <admin@example.com>",
			// Nothing in it is an address: the API is left to refuse it.
			"see the website": "see the website",
		} {
			srv, got := provisionServer(t, http.StatusCreated, `{"ClID":"1234-example"}`)
			clid, note, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, in, "", "", depositPostal)
			require.NoError(t, err)
			assert.Equal(t, "1234-example", clid)
			assert.Empty(t, note)
			assert.Equal(t, want, got.Email, in)
		}
	})

	t.Run("a refusal is told on one line", func(t *testing.T) {
		srv, _ := provisionServer(t, http.StatusBadRequest, `{"error":"invalid registrar\ninvalid email"}`)
		clid, note, err := provisionFromDirectory(srv.Client(), srv.URL, "Bearer t", 1234, "abuse@example.com", "", "", depositPostal)
		require.NoError(t, err)
		assert.Empty(t, clid)
		assert.Equal(t, "not provisioned: the deposit's details for it were refused: invalid registrar: invalid email", note)
	})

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

// platformForRegistrarChecks is the registrars of stagedForRegistrarChecks
// as the platform has them.
func platformForRegistrarChecks(platform map[string]registrarOnPlatform) func(string) (registrarOnPlatform, error) {
	return func(clid string) (registrarOnPlatform, error) {
		rar, ok := platform[clid]
		if !ok {
			return rar, errors.New("unexpected lookup of " + clid)
		}
		return rar, nil
	}
}

func TestSameRegistrarName(t *testing.T) {
	for _, tc := range []struct {
		inDeposit, onPlatform string
		gurid                 int
		want                  bool
	}{
		{"GoDaddy.com, LLC", "GoDaddy.com, LLC", 146, true},
		{"GoDaddy.com, LLC", "godaddy.com  llc", 146, true},
		{"Gandi SAS", "Gandi SAS (IANA 81)", 81, true}, // the directory's name was taken
		{"Gandi SAS", "Gandi SAS (IANA 82)", 81, false},
		{"Gandi SAS", "Key-Systems GmbH", 81, false},
		{"", "", 81, false}, // a deposit that names nobody matches nothing
	} {
		assert.Equal(t, tc.want, sameRegistrarName(tc.inDeposit, tc.onPlatform, tc.gurid), "%q / %q", tc.inDeposit, tc.onPlatform)
	}
}

func TestCheckProvisionedByImport(t *testing.T) {
	db := stagedForRegistrarChecks(t)
	lookup := platformForRegistrarChecks(map[string]registrarOnPlatform{
		"1234-new": {Name: "New Registrar", GurID: 1234, Connection: "provisioned"},
	})
	check, err := checkProvisionedByImport(db, lookup)
	require.NoError(t, err)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.False(t, check.Passed)
	assert.Equal(t, 1, check.AffectedCount)
	assert.Contains(t, check.Message, "1 sponsor domains")
	assert.Contains(t, check.Message, "Every one has the name in the directory that the deposit gives it")
	assert.Equal(t, []map[string]any{{
		"clid": "1234-new", "nameInDeposit": "New Registrar", "nameInDirectory": "New Registrar", "sameName": true,
		"gurid": 1234, "domains": 2, "pendingTransfersRequested": 0,
	}}, check.SampledItems)

	t.Run("more provisioned than sponsors is explained, and differing names come first", func(t *testing.T) {
		db := stagedForRegistrarChecks(t)
		// Two more registrars the deposit names: one holds only a host, one
		// has asked for a transfer. Neither sponsors a domain. The deposit
		// gives the first an IANA ID that is somebody else's.
		for _, m := range []struct {
			escrowID, clid, name string
			gurid                int
		}{
			{"E4", "55-hosts-only", "Hosts Only Ltd", 55},
			{"E5", "66-gaining", "Gaining Registrar", 66},
		} {
			_, err := db.Exec(upsertRegistrarMapping, m.escrowID, m.clid, m.name, m.gurid, true)
			require.NoError(t, err)
		}
		_, err := db.Exec(stagedTransfersDDL)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO domain_transfers (domain_name, status, re_rr, ac_rr) VALUES
			('c.example', 'pending', '66-gaining', 'onb'), ('d.example', 'serverApproved', '55-hosts-only', 'con')`)
		require.NoError(t, err)

		check, err := checkProvisionedByImport(db, platformForRegistrarChecks(map[string]registrarOnPlatform{
			"1234-new":      {Name: "New Registrar"},
			"55-hosts-only": {Name: "Somebody Else GmbH"},
			"66-gaining":    {Name: "Gaining Registrar"},
		}))
		require.NoError(t, err)
		assert.Equal(t, 3, check.AffectedCount)
		assert.Equal(t, map[string]int64{
			"provisioned": 3, "sponsoring_domains": 1, "requesting_a_pending_transfer": 1,
			"holding_nothing_that_is_staged": 1, "names_differ": 1, "not_read_from_the_platform": 0,
		}, check.Detail)
		assert.Contains(t, check.Message, "provisioned 3 registrar(s) from the directory: 1 sponsor domains, 1 sponsor none and asked for a transfer that is still pending, 1 sponsor none and held only hosts or contacts in the deposit")
		assert.Contains(t, check.Message, "1 have a name in the directory that differs from the deposit's")
		items := check.SampledItems.([]map[string]any)
		require.Len(t, items, 3)
		assert.Equal(t, "55-hosts-only", items[0]["clid"], "the one to read comes first, whatever it sponsors")
		assert.Equal(t, false, items[0]["sameName"])
		assert.Equal(t, "Somebody Else GmbH", items[0]["nameInDirectory"])
		assert.Equal(t, "1234-new", items[1]["clid"])
		assert.Equal(t, 1, items[2]["pendingTransfersRequested"])
	})

	t.Run("a sponsor that cannot be read fails the step, not the check", func(t *testing.T) {
		_, err := checkProvisionedByImport(db, func(string) (registrarOnPlatform, error) {
			return registrarOnPlatform{}, errors.New("api down")
		})
		require.Error(t, err)
	})

	t.Run("a registrar that sponsors nothing and is gone does not stop the import", func(t *testing.T) {
		db := stagedForRegistrarChecks(t)
		_, err := db.Exec(upsertRegistrarMapping, "E4", "55-hosts-only", "Hosts Only Ltd", 55, true)
		require.NoError(t, err)
		// The platform no longer has 55-hosts-only: the lookup fails for it.
		check, err := checkProvisionedByImport(db, platformForRegistrarChecks(map[string]registrarOnPlatform{
			"1234-new": {Name: "New Registrar"},
		}))
		require.NoError(t, err)
		assert.Equal(t, 2, check.AffectedCount)
		assert.Contains(t, check.Message, "1 of those, which sponsor no domain, could not be read from the platform")
		items := check.SampledItems.([]map[string]any)
		assert.Equal(t, "55-hosts-only", items[0]["clid"])
		assert.Equal(t, "", items[0]["nameInDirectory"])
		assert.Equal(t, false, items[0]["sameName"])
	})

	t.Run("none provisioned passes and asks about nobody", func(t *testing.T) {
		_, err := db.Exec(`UPDATE registrar_mapping SET provisioned = 0`)
		require.NoError(t, err)
		check, err := checkProvisionedByImport(db, platformForRegistrarChecks(nil))
		require.NoError(t, err)
		assert.True(t, check.Passed)
	})

	t.Run("a database staged before the column existed passes", func(t *testing.T) {
		old, _ := setupResolveRegistrarsDB(t)
		defer old.Close()
		check, err := checkProvisionedByImport(old, platformForRegistrarChecks(nil))
		require.NoError(t, err)
		assert.True(t, check.Passed)
	})
}

func TestCheckSponsorsNotConnected(t *testing.T) {
	db := stagedForRegistrarChecks(t)
	lookup := platformForRegistrarChecks(map[string]registrarOnPlatform{
		"1234-new": {Name: "New Registrar Ltd", Connection: "provisioned"},
		"onb":      {Name: "Onboarding Registrar", Connection: "onboarding"},
		"con":      {Name: "Connected Registrar", Connection: "connected"},
	})

	check, err := checkSponsorsNotConnected(db, lookup)
	require.NoError(t, err)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.False(t, check.Passed)
	assert.Equal(t, 2, check.AffectedCount)
	assert.Contains(t, check.Message, "2 of 3")
	assert.Contains(t, check.Message, "3 domain(s)")
	assert.Contains(t, check.Message, "1 were provisioned by this import (see registrars_provisioned_by_import); the other 1 were on the platform before it and are listed first")
	assert.NotContains(t, check.Message, "registry operator")
	assert.Equal(t, []map[string]any{
		{"clid": "onb", "name": "Onboarding Registrar", "connection": "onboarding", "domains": 1, "provisionedByImport": false},
		{"clid": "1234-new", "name": "New Registrar Ltd", "connection": "provisioned", "domains": 2, "provisionedByImport": true},
	}, check.SampledItems)

	t.Run("an account of the registry operator is counted apart", func(t *testing.T) {
		check, err := checkSponsorsNotConnected(db, platformForRegistrarChecks(map[string]registrarOnPlatform{
			"1234-new": {Name: "New Registrar Ltd", Connection: "provisioned"},
			"onb":      {Name: "example - Reserved - Non-Billable", GurID: entities.ReservedGurIDRegistryNonBillable, Connection: "provisioned"},
			"con":      {Name: "Connected Registrar", Connection: "connected"},
		}))
		require.NoError(t, err)
		assert.Equal(t, 2, check.AffectedCount, "it is still not connected")
		assert.Contains(t, check.Message, "1 of them, with 1 domain(s), are accounts of the registry operator acting as registrar")
	})

	t.Run("only registrars this import provisioned", func(t *testing.T) {
		check, err := checkSponsorsNotConnected(db, platformForRegistrarChecks(map[string]registrarOnPlatform{
			"1234-new": {Name: "New Registrar Ltd", Connection: "provisioned"},
			"onb":      {Connection: "connected"},
			"con":      {Connection: "connected"},
		}))
		require.NoError(t, err)
		assert.Contains(t, check.Message, "All of them were provisioned by this import")
	})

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

func TestRememberRegistrars(t *testing.T) {
	asked := 0
	lookup := rememberRegistrars(func(clid string) (registrarOnPlatform, error) {
		asked++
		if clid == "down" {
			return registrarOnPlatform{}, errors.New("api down")
		}
		return registrarOnPlatform{Name: clid}, nil
	})
	for range 2 {
		rar, err := lookup("a")
		require.NoError(t, err)
		assert.Equal(t, "a", rar.Name)
	}
	assert.Equal(t, 1, asked)
	_, err := lookup("down")
	require.Error(t, err)
	_, err = lookup("down")
	require.Error(t, err, "a failure is not remembered as an answer")
	assert.Equal(t, 3, asked)
}

func TestAcknowledgements(t *testing.T) {
	report := dataqa.NewQAReport("escrow-staging", "k", nil)
	report.AddCheck(QACheck{Rule: "x", Severity: dataqa.SeverityError, Passed: true})
	report.AddCheck(QACheck{Rule: qaRuleSponsorsNotConnected, Severity: dataqa.SeverityAcknowledge, Passed: false, Message: "m", AffectedCount: 2})
	report.AddCheck(QACheck{Rule: qaRuleProvisionedByImport, Severity: dataqa.SeverityAcknowledge, Passed: true})

	assert.True(t, report.Passed, "a finding to acknowledge does not close the gate")
	assert.Equal(t, []QAAcknowledgement{{Rule: qaRuleSponsorsNotConnected, Message: "m", AffectedCount: 2}}, acknowledgements(report))
}

func TestResolveOperatorAccount(t *testing.T) {
	has := func(clids ...string) func(string) (bool, string) {
		return func(clid string) (bool, string) {
			for _, c := range clids {
				if c == clid {
					return true, ""
				}
			}
			return false, "not found"
		}
	}

	// An ordinary registrar is not this rule's business.
	clid, note, known := resolveOperatorAccount(146, "co", has("9999-co"))
	assert.False(t, known)
	assert.Empty(t, clid)
	assert.Empty(t, note)

	// The operator's ID is the account of the TLD being imported, whatever
	// other TLD has an account under the same ID.
	clid, note, known = resolveOperatorAccount(9999, "co", has("9999-build", "9999-co"))
	assert.True(t, known)
	assert.Equal(t, "9999-co", clid)
	assert.Empty(t, note)

	clid, _, known = resolveOperatorAccount(9998, "CO", has("9998-co"))
	assert.True(t, known)
	assert.Equal(t, "9998-co", clid)

	// The TLD has no such account: nobody is chosen, and the note says why.
	clid, note, known = resolveOperatorAccount(9999, "co", has("9999-build"))
	assert.True(t, known, "still not to be looked up by IANA ID or by name")
	assert.Empty(t, clid)
	assert.Contains(t, note, "IANA ID 9999")
	assert.Contains(t, note, ".co has no registrar 9999-co (not found)")

	// No TLD: the existence of an account is not even asked.
	clid, note, known = resolveOperatorAccount(9999, "", func(string) (bool, string) {
		t.Fatal("asked for a registrar without a TLD")
		return false, ""
	})
	assert.True(t, known)
	assert.Empty(t, clid)
	assert.Contains(t, note, "does not say which TLD")
}

func TestCheckOperatorAccountsOfAnotherTLD(t *testing.T) {
	db := stagedForRegistrarChecks(t)
	for _, m := range []struct {
		escrowID, clid, name string
		gurid                int
	}{
		{"E4", "9999-example", "The operator", 9999},
		{"E5", "9999-build", "Somebody Ltd", 9999},
		{"E6", "9998-build", "Somebody Else Ltd", 9998},
	} {
		_, err := db.Exec(upsertRegistrarMapping, m.escrowID, m.clid, m.name, m.gurid, false)
		require.NoError(t, err)
	}
	platform := map[string]registrarOnPlatform{
		"1234-new":     {Name: "New Registrar", GurID: 1234},
		"onb":          {Name: "Onboarding Registrar", GurID: 2},
		"con":          {Name: "Connected Registrar", GurID: 3},
		"9999-example": {Name: "example - Reserved - Non-Billable", GurID: 9999},
		"9999-build":   {Name: "build - Reserved - Non-Billable", GurID: 9999},
		"9998-build":   {Name: "build - Reserved - Billable", GurID: 9998},
	}

	// The operator's names are under the TLD's own account: nothing to say.
	_, err := db.Exec(`INSERT INTO domains (name, clID) VALUES ('f.example', '9999-example')`)
	require.NoError(t, err)
	check, err := checkOperatorAccountsOfAnotherTLD(db, "example", platformForRegistrarChecks(platform))
	require.NoError(t, err)
	assert.Equal(t, dataqa.SeverityAcknowledge, check.Severity)
	assert.True(t, check.Passed)
	assert.Contains(t, check.Message, "the accounts of .example")

	// A domain and two hosts under another TLD's account. The account that
	// holds nothing (9998-build) is mapped and not listed.
	_, err = db.Exec(`INSERT INTO domains (name, clID) VALUES ('g.example', '9999-build')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO hosts (name, clID) VALUES ('ns1.g.example', '9999-build'), ('ns2.g.example', '9999-build')`)
	require.NoError(t, err)
	check, err = checkOperatorAccountsOfAnotherTLD(db, "example", platformForRegistrarChecks(platform))
	require.NoError(t, err)
	assert.False(t, check.Passed)
	assert.Equal(t, 1, check.AffectedCount)
	assert.Contains(t, check.Message, "1 registry-operator account(s) that are not those of .example hold 1 domain(s), 2 host(s) and 0 contact(s)")
	assert.Equal(t, map[string]int64{"accounts": 1, "domains": 1, "hosts": 2, "contacts": 0, "not_read_from_the_platform": 0}, check.Detail)
	assert.Equal(t, []map[string]any{{
		"clid": "9999-build", "name": "build - Reserved - Non-Billable", "gurid": 9999, "accountOfThisTLD": "9999-example",
		"domains": 1, "hosts": 2, "contacts": 0,
	}}, check.SampledItems)

	// A registrar that is gone from the platform: it holds only a contact,
	// so the report goes on and says it was not checked. If it sponsored a
	// domain the step would fail.
	_, err = db.Exec(upsertRegistrarMapping, "E7", "gone", "Gone Ltd", 7, false)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO contacts (id, clID) VALUES ('C1', 'gone')`)
	require.NoError(t, err)
	check, err = checkOperatorAccountsOfAnotherTLD(db, "example", platformForRegistrarChecks(platform))
	require.NoError(t, err)
	assert.Equal(t, 1, check.AffectedCount)
	assert.Equal(t, int64(1), check.Detail.(map[string]int64)["not_read_from_the_platform"])
	_, err = db.Exec(`INSERT INTO domains (name, clID) VALUES ('h.example', 'gone')`)
	require.NoError(t, err)
	_, err = checkOperatorAccountsOfAnotherTLD(db, "example", platformForRegistrarChecks(platform))
	require.Error(t, err)
	_, err = db.Exec(`DELETE FROM domains WHERE name = 'h.example'`)
	require.NoError(t, err)

	// It is a finding to accept, so it reaches the acknowledgement step.
	report := &QAReport{Passed: true}
	report.AddCheck(check)
	assert.True(t, report.Passed, "the gate stays open")
	assert.Len(t, acknowledgements(report), 1)
}
