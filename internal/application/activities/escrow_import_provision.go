package activities

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"sort"
	"strings"
	"unicode"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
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
	// Items are the things being accepted, for a finding whose acceptance
	// is of each one: the host names staged under another name, the contacts
	// filed under another registrar. At most
	// maxAcknowledgementItems are carried, since this travels in the
	// workflow's state; ItemsNotShown says how many more the QA report lists.
	Items         []map[string]any `json:"items,omitempty"`
	ItemsNotShown int              `json:"itemsNotShown,omitempty"`
}

// maxAcknowledgementItems bounds QAAcknowledgement.Items.
const maxAcknowledgementItems = 200

const (
	qaRuleProvisionedByImport     = "registrars_provisioned_by_import"
	qaRuleSponsorsNotConnected    = "sponsors_not_connected"
	qaRuleOperatorAccountOtherTLD = "operator_account_of_another_tld"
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

// depositEmail is the deposit's email for a registrar as the admin API
// takes it: one address. A field that is one address is sent as it is.
// Some registries put several in the one field
// ("tld-adm@example.com, info@example.com"), and a registrar here holds
// one: the first part that is an address is the one that is sent, since a
// registrar should not go unprovisioned over the others. A field with no
// address in it is sent whole, so the refusal names what the deposit holds.
func depositEmail(email string) string {
	email = strings.TrimSpace(email)
	if _, err := mail.ParseAddress(email); err == nil {
		return email
	}
	for _, part := range strings.FieldsFunc(email, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	}) {
		if _, err := mail.ParseAddress(part); err == nil {
			return part
		}
	}
	return email
}

// refusalText is the admin API's refusal on one line. It joins the errors
// behind a refusal with line breaks ("invalid registrar\ninvalid email"),
// which a page shows as a space, so the reason reads as one run of words.
func refusalText(answer []byte) string {
	var parts []string
	for _, line := range strings.Split(apiErrorText(answer), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, ": ")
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
	body := provisionBody{GurID: gurID, Email: depositEmail(email), Voice: strings.TrimSpace(voice), URL: depositURL(url)}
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
		return "", "not provisioned: the deposit's details for it were refused: " + refusalText(answer), nil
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
	GurID      int    `json:"GurID"`
	Connection string `json:"Connection"`
}

// fetchRegistrarOnPlatform reads a registrar's name, IANA ID and connection
// state.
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

// rememberRegistrars makes lookup ask about each registrar once: the two
// checks below read mostly the same registrars.
func rememberRegistrars(lookup func(clid string) (registrarOnPlatform, error)) func(clid string) (registrarOnPlatform, error) {
	seen := map[string]registrarOnPlatform{}
	return func(clid string) (registrarOnPlatform, error) {
		if rar, ok := seen[clid]; ok {
			return rar, nil
		}
		rar, err := lookup(clid)
		if err != nil {
			return rar, err
		}
		seen[clid] = rar
		return rar, nil
	}
}

// registrarNameKey is a registrar's name with everything but its letters and
// digits left out, in lower case: "GoDaddy.com, LLC" and "GoDaddy.com LLC"
// are one name.
func registrarNameKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sameRegistrarName says whether the deposit and the platform call a
// registrar the same, punctuation, spacing and case aside. A provisioned
// registrar has the directory's name, or that name with its IANA ID after it
// when another registrar already held the name
// (entities.DirectoryNameWithID).
func sameRegistrarName(inDeposit, onPlatform string, gurID int) bool {
	deposit := registrarNameKey(inDeposit)
	if deposit == "" {
		return false
	}
	return deposit == registrarNameKey(onPlatform) ||
		registrarNameKey(entities.DirectoryNameWithID(inDeposit, gurID)) == registrarNameKey(onPlatform)
}

// provisionedClIDs is the registrars this import provisioned. A database
// staged before the import could provision has none.
func provisionedClIDs(db *sql.DB) (map[string]bool, error) {
	out := map[string]bool{}
	rows, err := db.Query(`SELECT DISTINCT registrar_clid FROM registrar_mapping
		WHERE provisioned = 1 AND registrar_clid IS NOT NULL AND registrar_clid != ''`)
	if err != nil {
		if strings.Contains(err.Error(), "no such column") {
			return out, nil
		}
		return nil, fmt.Errorf("read provisioned registrars: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var clid string
		if err := rows.Scan(&clid); err != nil {
			return nil, fmt.Errorf("read provisioned registrars: %w", err)
		}
		out[clid] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read provisioned registrars: %w", err)
	}
	return out, nil
}

// pendingTransfersRequestedBy counts, by registrar, the pending transfers of
// the staged data that the registrar asked for. A database with no transfers
// staged has none.
func pendingTransfersRequestedBy(db *sql.DB) (map[string]int, error) {
	out := map[string]int{}
	staged, err := stagedHasTable(db, services.StagedDomainTransfersTable)
	if err != nil {
		return nil, fmt.Errorf("look for staged transfers: %w", err)
	}
	if !staged {
		return out, nil
	}
	// #nosec G202 -- the table and the condition are compile-time constants
	rows, err := db.Query(`SELECT TRIM(COALESCE(t.re_rr, '')), COUNT(*) FROM ` + services.StagedDomainTransfersTable + ` t
		WHERE ` + sqlIsPendingTransferRow + ` GROUP BY 1`)
	if err != nil {
		return nil, fmt.Errorf("count requested transfers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var clid string
		var n int
		if err := rows.Scan(&clid, &n); err != nil {
			return nil, fmt.Errorf("count requested transfers: %w", err)
		}
		out[clid] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count requested transfers: %w", err)
	}
	return out, nil
}

// checkProvisionedByImport lists the registrars this import created from
// the directory, each with the name the deposit gives it beside the name the
// directory gave it: a wrong IANA ID in a deposit shows as two names that
// differ, and those are listed first, so that only they need reading.
//
// The import provisions every registrar of the deposit that holds something
// (ResolveRegistrars), not only those that sponsor a domain, so this count
// can be higher than the number of sponsors. The message says how many
// sponsor no domain, and why they were made all the same. A registrar that
// cannot be read fails the step when it sponsors a domain; one that sponsors
// none is listed as differing, with no name from the directory.
func checkProvisionedByImport(db *sql.DB, lookup func(clid string) (registrarOnPlatform, error)) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleProvisionedByImport,
		Description: "Registrars this import created from the directory of IANA registrars, as sponsors of record with no users or credentials",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
		Message:     "The import provisioned no registrar",
	}
	rows, err := db.Query(`
		SELECT m.registrar_clid, COALESCE(MIN(m.name), ''), COALESCE(MIN(m.gurid), 0),
			(SELECT COUNT(*) FROM domains d WHERE d.clID = m.registrar_clid)
		FROM registrar_mapping m
		WHERE m.provisioned = 1 AND m.registrar_clid IS NOT NULL AND m.registrar_clid != ''
		GROUP BY m.registrar_clid
		ORDER BY 4 DESC, 1`)
	if err != nil {
		if strings.Contains(err.Error(), "no such column") {
			// Staged before the import could provision: it provisioned none.
			return check, nil
		}
		return check, fmt.Errorf("read provisioned registrars: %w", err)
	}
	type provisioned struct {
		clid, nameInDeposit string
		gurid, domains      int
	}
	var registrars []provisioned
	for rows.Next() {
		var p provisioned
		if err := rows.Scan(&p.clid, &p.nameInDeposit, &p.gurid, &p.domains); err != nil {
			rows.Close()
			return check, fmt.Errorf("read provisioned registrars: %w", err)
		}
		registrars = append(registrars, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return check, fmt.Errorf("read provisioned registrars: %w", err)
	}
	rows.Close()
	if len(registrars) == 0 {
		return check, nil
	}

	requested, err := pendingTransfersRequestedBy(db)
	if err != nil {
		return check, err
	}

	var differ, same []map[string]any
	var sponsoring, gaining, holdingNothing, notRead int64
	for _, p := range registrars {
		rar, err := lookup(p.clid)
		if err != nil {
			// A registrar that sponsors a domain has to be there, and the
			// step is tried again. One that sponsors nothing may have been
			// removed since it was provisioned, which is no reason to stop
			// the import: it is listed with no name to compare.
			if p.domains > 0 {
				return check, err
			}
			notRead++
			rar = registrarOnPlatform{}
		}
		switch {
		case p.domains > 0:
			sponsoring++
		case requested[p.clid] > 0:
			gaining++
		default:
			holdingNothing++
		}
		item := map[string]any{
			"clid": p.clid, "gurid": p.gurid, "nameInDeposit": p.nameInDeposit, "nameInDirectory": rar.Name,
			"domains": p.domains, "pendingTransfersRequested": requested[p.clid],
		}
		if sameRegistrarName(p.nameInDeposit, rar.Name, p.gurid) {
			item["sameName"] = true
			same = append(same, item)
		} else {
			item["sameName"] = false
			differ = append(differ, item)
		}
	}

	check.Passed = false
	check.AffectedCount = len(registrars)
	check.Detail = map[string]int64{
		"provisioned":                    int64(len(registrars)),
		"sponsoring_domains":             sponsoring,
		"requesting_a_pending_transfer":  gaining,
		"holding_nothing_that_is_staged": holdingNothing,
		"names_differ":                   int64(len(differ)),
		"not_read_from_the_platform":     notRead,
	}
	msg := fmt.Sprintf("The import provisioned %d registrar(s) from the directory: %d sponsor domains", len(registrars), sponsoring)
	if gaining > 0 {
		msg += fmt.Sprintf(", %d sponsor none and asked for a transfer that is still pending", gaining)
	}
	if holdingNothing > 0 {
		msg += fmt.Sprintf(", %d sponsor none and held only hosts or contacts in the deposit", holdingNothing)
	}
	if len(differ) == 0 {
		msg += ". Every one has the name in the directory that the deposit gives it"
	} else {
		msg += fmt.Sprintf(". %d have a name in the directory that differs from the deposit's: they are listed first. Check their IANA IDs", len(differ))
	}
	if notRead > 0 {
		msg += fmt.Sprintf(". %d of those, which sponsor no domain, could not be read from the platform and have no name to compare", notRead)
	}
	check.Message = msg
	items := make([]map[string]any, 0, len(registrars))
	items = append(items, differ...)
	items = append(items, same...)
	if len(items) > dataqa.MaxSampledItems {
		items = items[:dataqa.MaxSampledItems]
	}
	check.SampledItems = items
	return check, nil
}

// checkSponsorsNotConnected lists every registrar that sponsors a domain in
// the staged data and is not connected: it cannot log in over EPP, so its
// domains arrive with nobody able to manage them until it is onboarded.
//
// On a platform with few registrars most of them are the ones this import
// provisioned, which checkProvisionedByImport already lists. The others are
// the news here, so they come first: a registrar that was on the platform
// before the import and still cannot log in. An account of the registry
// operator acting as registrar (entities.TLDScopedReservedGurIDs) is counted
// apart: it sponsors the operator's own names and is not a registrar to
// onboard.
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

	provisioned, err := provisionedClIDs(db)
	if err != nil {
		return check, err
	}

	var others, byImport []map[string]any
	var domains, operatorAccounts, operatorDomains int64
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
		domains += int64(s.domains)
		if _, operator := entities.TLDScopedReservedGurIDs[rar.GurID]; operator {
			operatorAccounts++
			operatorDomains += int64(s.domains)
		}
		item := map[string]any{
			"clid": s.clid, "name": rar.Name, "connection": connection, "domains": s.domains,
			"provisionedByImport": provisioned[s.clid],
		}
		if provisioned[s.clid] {
			byImport = append(byImport, item)
		} else {
			others = append(others, item)
		}
	}
	notConnected := len(others) + len(byImport)
	if notConnected == 0 {
		check.Message = fmt.Sprintf("All %d sponsoring registrar(s) are connected", len(sponsors))
		return check, nil
	}
	check.Passed = false
	check.AffectedCount = notConnected
	check.Detail = map[string]int64{
		"sponsors":                    int64(len(sponsors)),
		"not_connected":               int64(notConnected),
		"provisioned_by_this_import":  int64(len(byImport)),
		"on_the_platform_before":      int64(len(others)),
		"registry_operator_accounts":  operatorAccounts,
		"domains":                     domains,
		"domains_of_operator_account": operatorDomains,
	}
	msg := fmt.Sprintf("%d of %d sponsoring registrar(s) are not connected; they sponsor %d domain(s) that nobody can manage over EPP until they are onboarded", notConnected, len(sponsors), domains)
	switch {
	case len(byImport) > 0 && len(others) > 0:
		msg += fmt.Sprintf(". %d were provisioned by this import (see %s); the other %d were on the platform before it and are listed first", len(byImport), qaRuleProvisionedByImport, len(others))
	case len(byImport) > 0:
		msg += fmt.Sprintf(". All of them were provisioned by this import (see %s)", qaRuleProvisionedByImport)
	}
	if operatorAccounts > 0 {
		msg += fmt.Sprintf(". %d of them, with %d domain(s), are accounts of the registry operator acting as registrar (IANA ID 9998 or 9999), not registrars to onboard", operatorAccounts, operatorDomains)
	}
	check.Message = msg
	items := make([]map[string]any, 0, notConnected)
	items = append(items, others...)
	items = append(items, byImport...)
	if len(items) > dataqa.MaxSampledItems {
		items = items[:dataqa.MaxSampledItems]
	}
	check.SampledItems = items
	return check, nil
}

// acknowledgements is what a report asks somebody to accept.
func acknowledgements(report *QAReport) []QAAcknowledgement {
	var out []QAAcknowledgement
	for _, c := range report.NeedsAcknowledgement() {
		ack := QAAcknowledgement{Rule: c.Rule, Message: c.Message, AffectedCount: c.AffectedCount}
		if c.Rule == qaRuleHostNamesRepaired || c.Rule == qaRuleContactsRefiled {
			if items, ok := c.SampledItems.([]map[string]any); ok {
				ack.Items = items
				if len(items) > maxAcknowledgementItems {
					ack.Items = items[:maxAcknowledgementItems]
					ack.ItemsNotShown = len(items) - maxAcknowledgementItems
				}
			}
		}
		out = append(out, ack)
	}
	return out
}

// resolveOperatorAccount says which registrar a deposit's registrar is when
// it carries one of the IANA IDs of the registry operator acting as registrar
// (entities.TLDScopedReservedGurIDs). known is false for any other IANA ID,
// and the caller then resolves the registrar as usual.
//
// For these IDs the answer is the account of the TLD being imported, when the
// platform has it. Otherwise clid is empty and note says why, so the person
// running the import maps the registrar by hand. Looking the ID up would
// return another TLD's account, since every TLD has one under the same ID.
func resolveOperatorAccount(gurID int, tld string, exists func(clid string) (bool, string)) (clid, note string, known bool) {
	if _, ok := entities.TLDScopedReservedGurIDs[gurID]; !ok {
		return "", "", false
	}
	want, ok := entities.OperatorRegistrarClID(gurID, tld)
	if !ok {
		return "", fmt.Sprintf("not mapped: IANA ID %d is the registry operator acting as registrar, and the import does not say which TLD it is for", gurID), true
	}
	if found, why := exists(want); !found {
		note := fmt.Sprintf("not mapped: IANA ID %d is the registry operator acting as registrar, and %s has no registrar %s", gurID, tldForMessage(tld), want)
		if why = strings.TrimSpace(why); why != "" {
			// The lookup may have failed and not answered "no": say what it said.
			note += " (" + why + ")"
		}
		return "", note, true
	}
	return want, "", true
}

// tldForMessage writes a TLD as people read it: ".co".
func tldForMessage(tld string) string {
	return "." + strings.ToLower(strings.Trim(strings.TrimSpace(tld), "."))
}

// checkOperatorAccountsOfAnotherTLD lists every account of a registry
// operator acting as registrar (IANA ID 9998 or 9999) that the staged data
// files objects under and that is not the account of the TLD being imported.
//
// Each TLD has its own two accounts, and its reports to ICANN count what
// they sponsor. A domain of one TLD under another TLD's account is counted
// for the wrong operator. The import no longer maps a deposit's registrar
// there by itself; an override still can, and a staging database built
// before that change may hold such a mapping. Somebody has to accept it, so
// the finding is one to acknowledge and does not fail the gate.
func checkOperatorAccountsOfAnotherTLD(db *sql.DB, tld string, lookup func(clid string) (registrarOnPlatform, error)) (QACheck, error) {
	check := QACheck{
		Rule:        qaRuleOperatorAccountOtherTLD,
		Description: "Domains, hosts and contacts are not filed under another TLD's registry-operator account (IANA ID 9998 or 9999)",
		Severity:    dataqa.SeverityAcknowledge,
		Passed:      true,
	}
	type held struct{ domains, hosts, contacts int }
	holders := map[string]*held{}
	var order []string
	for _, t := range []struct {
		table string
		add   func(h *held, n int)
	}{
		{"domains", func(h *held, n int) { h.domains = n }},
		{"hosts", func(h *held, n int) { h.hosts = n }},
		{"contacts", func(h *held, n int) { h.contacts = n }},
	} {
		// #nosec G202 -- the table name is one of three compile-time constants
		rows, err := db.Query(`SELECT clID, COUNT(*) FROM ` + t.table + `
			WHERE clID IN (SELECT registrar_clid FROM registrar_mapping WHERE registrar_clid IS NOT NULL AND registrar_clid != '')
			GROUP BY clID ORDER BY 1`)
		if err != nil {
			return check, fmt.Errorf("read the registrars of %s: %w", t.table, err)
		}
		for rows.Next() {
			var clid string
			var n int
			if err := rows.Scan(&clid, &n); err != nil {
				rows.Close()
				return check, fmt.Errorf("read the registrars of %s: %w", t.table, err)
			}
			h, ok := holders[clid]
			if !ok {
				h = &held{}
				holders[clid] = h
				order = append(order, clid)
			}
			t.add(h, n)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return check, fmt.Errorf("read the registrars of %s: %w", t.table, err)
		}
	}
	sort.Strings(order)

	items := make([]map[string]any, 0)
	var domains, hosts, contacts, notRead int64
	for _, clid := range order {
		rar, err := lookup(clid)
		if err != nil {
			// As in checkProvisionedByImport: a registrar that cannot be read
			// fails the step only when it sponsors a domain. One that holds
			// only hosts or contacts is counted and the report goes on.
			if holders[clid].domains > 0 {
				return check, err
			}
			notRead++
			continue
		}
		own, ok := entities.OperatorRegistrarClID(rar.GurID, tld)
		if _, operator := entities.TLDScopedReservedGurIDs[rar.GurID]; !operator || (ok && strings.EqualFold(own, clid)) {
			continue
		}
		h := holders[clid]
		domains += int64(h.domains)
		hosts += int64(h.hosts)
		contacts += int64(h.contacts)
		items = append(items, map[string]any{
			"clid": clid, "name": rar.Name, "gurid": rar.GurID, "accountOfThisTLD": own,
			"domains": h.domains, "hosts": h.hosts, "contacts": h.contacts,
		})
	}
	if len(items) == 0 {
		check.Message = fmt.Sprintf("Nothing is filed under another TLD's registry-operator account; what the operator holds is under the accounts of %s", tldForMessage(tld))
		if notRead > 0 {
			check.Message += fmt.Sprintf(". %d registrar(s) that sponsor no domain could not be read from the platform and were not checked", notRead)
			check.Detail = map[string]int64{"not_read_from_the_platform": notRead}
		}
		return check, nil
	}
	check.Passed = false
	check.AffectedCount = len(items)
	check.Detail = map[string]int64{
		"accounts": int64(len(items)), "domains": domains, "hosts": hosts, "contacts": contacts,
		"not_read_from_the_platform": notRead,
	}
	check.Message = fmt.Sprintf("%d registry-operator account(s) that are not those of %s hold %d domain(s), %d host(s) and %d contact(s) of this import. Each TLD has its own accounts under IANA IDs 9998 and 9999, and its reports count what they sponsor. To file these under the accounts of %s, run the import again and map the deposit's registrars to them", len(items), tldForMessage(tld), domains, hosts, contacts, tldForMessage(tld))
	if len(items) > dataqa.MaxSampledItems {
		items = items[:dataqa.MaxSampledItems]
	}
	check.SampledItems = items
	return check, nil
}
