package activities

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The escrow import and registrars that are not on the platform yet (ADR
// 0028, decisions 2 and 6).
//
// A deposit names its sponsors by IANA ID. One that has no registrar here
// but is in the directory of IANA registrars is provisioned: created as a
// sponsor of record, with no users and no credentials, so the migration can
// go on while the registrar is onboarded. One that is not in the directory
// stays unmapped and still fails QA.
//
// Importing under a registrar that cannot log in is a decision, not a
// default: the two checks below list the registrars this import provisioned
// and every sponsor that is not connected, and the workflow waits for an
// acknowledgement before it offers the import for confirmation.

// ProvisionedRegistrar is a registrar the import created from the directory.
type ProvisionedRegistrar struct {
	EscrowID    string `json:"escrowId"`
	Name        string `json:"name"` // as the deposit names it
	GurID       int    `json:"gurid"`
	ClID        string `json:"clid"`
	DomainCount int    `json:"domainCount"`
}

// QAAcknowledgement is a QA finding that does not fail the gate but that
// somebody has to accept before the import goes on.
type QAAcknowledgement struct {
	Rule          string `json:"rule"`
	Message       string `json:"message"`
	AffectedCount int    `json:"affectedCount"`
}

const (
	qaRuleProvisionedByImport  = "registrars_provisioned_by_import"
	qaRuleSponsorsNotConnected = "sponsors_not_connected"
)

// ensureProvisionedColumn adds registrar_mapping.provisioned to a staging
// database built before the column existed.
func ensureProvisionedColumn(db *sql.DB) error {
	_, err := db.Exec(`ALTER TABLE registrar_mapping ADD COLUMN provisioned INTEGER NOT NULL DEFAULT 0`)
	if err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return fmt.Errorf("add registrar_mapping.provisioned: %w", err)
	}
	return nil
}

// upsertRegistrarMapping records a mapping. A registrar this import
// provisioned keeps that mark when the step runs again and finds it by its
// IANA ID, as long as it still maps to the same registrar; an override to
// another registrar clears it.
const upsertRegistrarMapping = `
	INSERT INTO registrar_mapping (escrow_id, registrar_clid, name, gurid, provisioned) VALUES (?, ?, ?, ?, ?)
	ON CONFLICT(escrow_id) DO UPDATE SET
		provisioned = CASE
			WHEN registrar_mapping.registrar_clid = excluded.registrar_clid
			THEN MAX(registrar_mapping.provisioned, excluded.provisioned)
			ELSE excluded.provisioned END,
		registrar_clid = excluded.registrar_clid,
		name = excluded.name,
		gurid = excluded.gurid`

// provisionBody is the body of POST /registrars/provision.
type provisionBody struct {
	GurID      int                 `json:"GurID"`
	Email      string              `json:"Email"`
	Voice      string              `json:"Voice,omitempty"`
	URL        string              `json:"URL,omitempty"`
	PostalInfo [2]*provisionPostal `json:"PostalInfo"`
}

type provisionPostal struct {
	Type    string           `json:"Type"`
	Address provisionAddress `json:"Address"`
}

type provisionAddress struct {
	Street1 string `json:"Street1,omitempty"`
	City    string `json:"City"`
	SP      string `json:"SP,omitempty"`
	PC      string `json:"PC,omitempty"`
	CC      string `json:"CC"`
}

// depositURL is the deposit's URL for a registrar as the admin API takes
// it. Deposits often carry a bare hostname ("www.example.com"); it gets
// http:// in front, which is what RDERegistrar.ToEntity does with one.
func depositURL(url string) string {
	url = strings.TrimSpace(url)
	if url == "" || strings.Contains(url, "://") {
		return url
	}
	return "http://" + url
}

// depositPostalInfo is the addresses the deposit holds for a registrar as
// the admin API takes them: at most one of each type, "int" first, and only
// those with a city and a country. An "int" address is ASCII by definition
// (RFC 5733); a deposit that puts "Kaiserstraße" in one has a localised
// address under the wrong type, so it is sent as "loc" and not refused,
// unless the deposit holds a "loc" address of its own, which is then the one
// that is sent.
func depositPostalInfo(postal []UnmappedRegistrarPostalInfo) (out [2]*provisionPostal, n int) {
	var intl, loc, retyped *provisionPostal
	for _, pi := range postal {
		if strings.TrimSpace(pi.City) == "" || strings.TrimSpace(pi.CountryCode) == "" {
			continue
		}
		address := provisionAddress{Street1: pi.Street1, City: pi.City, SP: pi.StateProvince, PC: pi.PostalCode, CC: pi.CountryCode}
		switch {
		case strings.EqualFold(strings.TrimSpace(pi.Type), "loc"):
			if loc == nil {
				loc = &provisionPostal{Type: "loc", Address: address}
			}
		case !addressIsASCII(pi):
			if retyped == nil {
				retyped = &provisionPostal{Type: "loc", Address: address}
			}
		case intl == nil:
			intl = &provisionPostal{Type: "int", Address: address}
		}
	}
	if loc == nil {
		loc = retyped
	}
	for _, pi := range []*provisionPostal{intl, loc} {
		if pi != nil {
			out[n] = pi
			n++
		}
	}
	return out, n
}

// addressIsASCII says whether every part of the address that is sent is ASCII.
func addressIsASCII(pi UnmappedRegistrarPostalInfo) bool {
	for _, s := range []string{pi.Street1, pi.City, pi.StateProvince, pi.PostalCode, pi.CountryCode} {
		if !entities.IsASCII(s) {
			return false
		}
	}
	return true
}

// provisionFromDirectory asks the admin API to provision the registrar with
// this IANA ID, with the contact details the deposit holds for it. It
// returns the registrar's ClID, or a note saying why there is none: the ID
// is not in the directory, it is reserved, or the deposit's details were
// refused. A note is for the operator; only a failure to reach the API or an
// answer it should never give is an error.
func provisionFromDirectory(client *http.Client, baseURL, token string, gurID int, email, voice, url string, postal []UnmappedRegistrarPostalInfo) (clid, note string, err error) {
	body := provisionBody{GurID: gurID, Email: strings.TrimSpace(email), Voice: strings.TrimSpace(voice), URL: depositURL(url)}
	n := 0
	body.PostalInfo, n = depositPostalInfo(postal)
	if body.Email == "" || n == 0 {
		return "", "not provisioned: the deposit holds no email or no address with a city and country for it", nil
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return "", "", fmt.Errorf("encode provision request: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/registrars/provision", bytes.NewReader(payload))
	if err != nil {
		return "", "", fmt.Errorf("build provision request: %w", err)
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("provision registrar with IANA ID %d: %w", gurID, err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	switch resp.StatusCode {
	case http.StatusCreated, http.StatusOK:
		var rar struct {
			ClID string `json:"ClID"`
		}
		if decodeErr := json.Unmarshal(answer, &rar); decodeErr != nil || rar.ClID == "" {
			return "", "", fmt.Errorf("provision registrar with IANA ID %d: answer has no ClID", gurID)
		}
		return rar.ClID, "", nil
	case http.StatusNotFound:
		return "", fmt.Sprintf("not provisioned: IANA ID %d is not in the directory of IANA registrars", gurID), nil
	case http.StatusConflict:
		return "", fmt.Sprintf("not provisioned: IANA ID %d is reserved", gurID), nil
	case http.StatusBadRequest:
		return "", "not provisioned: the deposit's details for it were refused: " + apiErrorText(answer), nil
	default:
		return "", "", fmt.Errorf("provision registrar with IANA ID %d: api status %d: %s", gurID, resp.StatusCode, apiErrorText(answer))
	}
}

// apiErrorText is the admin API's error message, or the start of the body.
func apiErrorText(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return e.Error
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// registrarOnPlatform is what the checks read about a registrar.
type registrarOnPlatform struct {
	Name       string `json:"Name"`
	Connection string `json:"Connection"`
}

// fetchRegistrarOnPlatform reads a registrar's name and connection state.
func fetchRegistrarOnPlatform(client *http.Client, baseURL, token, clid string) (registrarOnPlatform, error) {
	req, err := http.NewRequest(http.MethodGet, baseURL+"/registrars/"+clid, nil)
	if err != nil {
		return registrarOnPlatform{}, fmt.Errorf("build request for registrar %s: %w", clid, err)
	}
	req.Header.Set("Authorization", token)
	resp, err := client.Do(req)
	if err != nil {
		return registrarOnPlatform{}, fmt.Errorf("read registrar %s: %w", clid, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return registrarOnPlatform{}, fmt.Errorf("read registrar %s: api status %d", clid, resp.StatusCode)
	}
	var rar registrarOnPlatform
	if err := json.NewDecoder(resp.Body).Decode(&rar); err != nil {
		return registrarOnPlatform{}, fmt.Errorf("decode registrar %s: %w", clid, err)
	}
	return rar, nil
}

// checkProvisionedByImport lists the registrars this import created from
// the directory, with what the deposit calls them: a wrong IANA ID in a
// deposit shows here as a registrar under an unexpected name.
func checkProvisionedByImport(db *sql.DB) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleProvisionedByImport,
		Description: "Registrars this import created from the directory of IANA registrars, as sponsors of record with no users or credentials",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
		Message:     "The import provisioned no registrar",
	}
	rows, err := db.Query(`
		SELECT m.registrar_clid, COALESCE(m.name, ''), COALESCE(m.gurid, 0),
			(SELECT COUNT(*) FROM domains d WHERE d.clID = m.registrar_clid)
		FROM registrar_mapping m
		WHERE m.provisioned = 1 AND m.registrar_clid IS NOT NULL AND m.registrar_clid != ''
		ORDER BY 4 DESC, 1`)
	if err != nil {
		if strings.Contains(err.Error(), "no such column") {
			// Staged before the import could provision: it provisioned none.
			return check, nil
		}
		return check, fmt.Errorf("read provisioned registrars: %w", err)
	}
	defer rows.Close()
	var items []map[string]any
	for rows.Next() {
		var clid, name string
		var gurid, domains int
		if err := rows.Scan(&clid, &name, &gurid, &domains); err != nil {
			return check, fmt.Errorf("read provisioned registrars: %w", err)
		}
		check.AffectedCount++
		if len(items) < dataqa.MaxSampledItems {
			items = append(items, map[string]any{"clid": clid, "nameInDeposit": name, "gurid": gurid, "domains": domains})
		}
	}
	if err := rows.Err(); err != nil {
		return check, fmt.Errorf("read provisioned registrars: %w", err)
	}
	if check.AffectedCount > 0 {
		check.Passed = false
		check.Message = fmt.Sprintf("The import provisioned %d registrar(s) from the directory. Check each IANA ID against the name in the deposit", check.AffectedCount)
		check.SampledItems = items
	}
	return check, nil
}

// checkSponsorsNotConnected lists every registrar that sponsors a domain in
// the staged data and is not connected: it cannot log in over EPP, so its
// domains arrive with nobody able to manage them until it is onboarded.
func checkSponsorsNotConnected(db *sql.DB, lookup func(clid string) (registrarOnPlatform, error)) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleSponsorsNotConnected,
		Description: "Registrars that sponsor domains in this import and are not connected, so cannot log in over EPP",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
	}
	rows, err := db.Query(`
		SELECT d.clID, COUNT(*) FROM domains d
		WHERE d.clID IN (SELECT registrar_clid FROM registrar_mapping WHERE registrar_clid IS NOT NULL AND registrar_clid != '')
		GROUP BY d.clID ORDER BY 2 DESC, 1`)
	if err != nil {
		return check, fmt.Errorf("read sponsors: %w", err)
	}
	type sponsor struct {
		clid    string
		domains int
	}
	var sponsors []sponsor
	for rows.Next() {
		var s sponsor
		if err := rows.Scan(&s.clid, &s.domains); err != nil {
			rows.Close()
			return check, fmt.Errorf("read sponsors: %w", err)
		}
		sponsors = append(sponsors, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return check, fmt.Errorf("read sponsors: %w", err)
	}
	rows.Close()

	var items []map[string]any
	domains := 0
	for _, s := range sponsors {
		rar, err := lookup(s.clid)
		if err != nil {
			return check, err
		}
		connection := strings.ToLower(strings.TrimSpace(rar.Connection))
		if connection == "connected" {
			continue
		}
		if connection == "" {
			connection = "provisioned"
		}
		check.AffectedCount++
		domains += s.domains
		if len(items) < dataqa.MaxSampledItems {
			items = append(items, map[string]any{"clid": s.clid, "name": rar.Name, "connection": connection, "domains": s.domains})
		}
	}
	if check.AffectedCount == 0 {
		check.Message = fmt.Sprintf("All %d sponsoring registrar(s) are connected", len(sponsors))
		return check, nil
	}
	check.Passed = false
	check.Message = fmt.Sprintf("%d of %d sponsoring registrar(s) are not connected; they sponsor %d domain(s) that nobody can manage over EPP until they are onboarded", check.AffectedCount, len(sponsors), domains)
	check.SampledItems = items
	return check, nil
}

// acknowledgements is what a report asks somebody to accept.
func acknowledgements(report *QAReport) []QAAcknowledgement {
	var out []QAAcknowledgement
	for _, c := range report.NeedsAcknowledgement() {
		out = append(out, QAAcknowledgement{Rule: c.Rule, Message: c.Message, AffectedCount: c.AffectedCount})
	}
	return out
}
