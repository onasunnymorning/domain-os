package activities

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/storage"
	"go.temporal.io/sdk/activity"
)

// VerifyIngestionArgs contains the inputs for the post-ingestion verification activity.
type VerifyIngestionArgs struct {
	TLD         string `json:"tld"`
	StagedDBKey string `json:"stagedDbKey"`
	RunPrefix   string `json:"runPrefix"`
}

// VerifyIngestionResult contains the verification report.
type VerifyIngestionResult struct {
	Passed    bool                `json:"passed"`
	ReportKey string              `json:"reportKey,omitempty"`
	Checks    []VerificationCheck `json:"checks"`
}

// VerificationCheck is a single verification check result.
type VerificationCheck struct {
	Rule          string              `json:"rule"`
	Description   string              `json:"description"`
	Severity      string              `json:"severity"` // "error" | "warning" | "info"
	Passed        bool                `json:"passed"`
	Message       string              `json:"message"`
	Expected      int64               `json:"expected,omitempty"`
	Actual        int64               `json:"actual,omitempty"`
	AffectedCount int                 `json:"affectedCount,omitempty"`
	SampledItems  []map[string]string `json:"sampledItems,omitempty"`
}

// buildAdminAPIURL constructs the admin API base URL. Prefers API_URL if set
// (for deployed environments), otherwise falls back to API_HOST/API_PORT
// env vars (set in docker-compose/Tiltfile), defaulting to http://localhost:8080.
func buildAdminAPIURL() string {
	if u := os.Getenv("API_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	host := os.Getenv("API_HOST")
	port := os.Getenv("API_PORT")
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "8080"
	}
	return fmt.Sprintf("http://%s:%s", host, port)
}

// adminAPIGet performs an authenticated GET request against the admin API.
// Uses the shared TokenManager (Auth0 M2M) for authentication, falling back
// to ADMIN_TOKEN when Auth0 is not configured.
func adminAPIGet(client *http.Client, target string) (*http.Response, error) {
	req, err := http.NewRequest("GET", target, nil)
	if err != nil {
		return nil, err
	}
	token, err := GetBearerToken()
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", token)
	return client.Do(req)
}

// VerifyIngestion runs post-ingestion verification checks comparing the staged
// SQLite database against the live system via the admin API.
// Verification failures are informational — they do not fail the workflow.
func (a *EscrowImportActivities) VerifyIngestion(ctx context.Context, args VerifyIngestionArgs) (VerifyIngestionResult, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Starting post-ingestion verification", "tld", args.TLD)

	// Download staged DB
	s3c, err := storage.NewS3ClientFromEnv()
	if err != nil {
		return VerifyIngestionResult{}, fmt.Errorf("VerifyIngestion: create S3 client: %w", err)
	}

	dbPath, err := s3c.DownloadToFile(ctx, args.StagedDBKey)
	if err != nil {
		return VerifyIngestionResult{}, fmt.Errorf("VerifyIngestion: download staged DB (key=%s): %w", args.StagedDBKey, err)
	}
	defer os.Remove(dbPath)
	defer os.Remove(dbPath + "-wal")
	defer os.Remove(dbPath + "-shm")

	sqliteDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return VerifyIngestionResult{}, fmt.Errorf("VerifyIngestion: open SQLite (path=%s): %w", dbPath, err)
	}
	defer sqliteDB.Close()

	apiBase := buildAdminAPIURL()
	client := &http.Client{Timeout: 30 * time.Second}

	var checks []VerificationCheck

	// =========================================================================
	// Check 1: Domain count reconciliation via API
	// =========================================================================
	{
		var stagedCount int64
		if err := sqliteDB.QueryRow("SELECT COUNT(*) FROM domains").Scan(&stagedCount); err != nil {
			checks = append(checks, VerificationCheck{
				Rule: "domain_count", Description: "Domain count in staged DB matches live system",
				Severity: "error", Passed: false,
				Message: fmt.Sprintf("Failed to count staged domains: %v", err),
			})
		} else {
			live, liveErr := a.liveDomainCount(ctx, client, apiBase, args.TLD)
			if liveErr != nil {
				checks = append(checks, VerificationCheck{
					Rule: "domain_count", Description: "Domain count in staged DB matches live system",
					Severity: "error", Passed: false,
					Message: fmt.Sprintf("Failed to count live domains: %v", liveErr),
				})
			} else {
				checks = append(checks, domainCountCheck(stagedCount, live))
			}
		}
	}

	// =========================================================================
	// Check 2: Contact count (staged only — contacts are not TLD-scoped in API)
	// =========================================================================
	{
		var stagedCount int64
		if err := sqliteDB.QueryRow("SELECT COUNT(*) FROM contacts").Scan(&stagedCount); err == nil {
			checks = append(checks, VerificationCheck{
				Rule: "contact_count", Description: "Contact count in staged DB recorded for reference",
				Severity: "info", Passed: true,
				Expected: stagedCount, Actual: stagedCount,
				Message: fmt.Sprintf("%d contacts staged (cross-TLD, live comparison skipped)", stagedCount),
			})
		}
	}

	// =========================================================================
	// Check 3: Host count (staged only — hosts are not TLD-scoped)
	// =========================================================================
	{
		var stagedCount int64
		if err := sqliteDB.QueryRow("SELECT COUNT(*) FROM hosts").Scan(&stagedCount); err == nil {
			checks = append(checks, VerificationCheck{
				Rule: "host_count", Description: "Host count in staged DB recorded for reference",
				Severity: "info", Passed: true,
				Expected: stagedCount, Actual: stagedCount,
				Message: fmt.Sprintf("%d hosts staged (cross-TLD, live comparison skipped)", stagedCount),
			})
		}
	}

	// =========================================================================
	// Check 3b: Hosts, links and addresses of the TLD, staged against stored
	// =========================================================================
	if args.TLD != "" && a.ImportPool != nil {
		var hostChecks []VerificationCheck
		if err := heartbeatWhile(ctx, "verifying hosts", func() error {
			release, err := a.ImportPool.Acquire(ctx, func() { activity.RecordHeartbeat(ctx, "waiting for an import connection") })
			if err != nil {
				return err
			}
			defer release()
			importer, err := services.NewDirectDBImporterWith(a.RepositoryID, a.ImportPool)
			if err != nil {
				return err
			}
			// The import has just written the TLD's rows and the planner
			// does not know of them yet. Without this the counts below
			// may not finish; with stale statistics they are only slow,
			// so a failure here is not a reason to skip them.
			if err := importer.RefreshStatistics(ctx); err != nil {
				logger.Warn("Could not refresh statistics before verifying hosts", "tld", args.TLD, "error", err)
			}
			v, err := importer.VerifyHostImport(ctx, sqliteDB, args.TLD)
			if err != nil {
				return err
			}
			hostChecks = hostImportChecks(v)
			return nil
		}); err != nil {
			hostChecks = []VerificationCheck{hostImportNotCompared(err)}
		}
		checks = append(checks, hostChecks...)
	}

	// =========================================================================
	// Check 4: NNDN count
	// =========================================================================
	{
		var stagedCount int64
		if err := sqliteDB.QueryRow("SELECT COUNT(*) FROM nndns").Scan(&stagedCount); err == nil {
			checks = append(checks, VerificationCheck{
				Rule: "nndn_count", Description: "NNDN count in staged DB recorded for reference",
				Severity: "info", Passed: true,
				Expected: stagedCount, Actual: stagedCount,
				Message: fmt.Sprintf("%d NNDNs staged", stagedCount),
			})
		}
	}

	// =========================================================================
	// Check 5: Sample domain verification via API
	// Pick N random domains from staged DB, fetch via GET /domains/:name,
	// and verify they exist in the live system.
	// =========================================================================
	{
		const sampleSize = 20

		var totalDomains int64
		_ = sqliteDB.QueryRow("SELECT COUNT(*) FROM domains").Scan(&totalDomains)

		var sampleNames []string
		if totalDomains > 0 {
			rng := rand.New(rand.NewSource(time.Now().UnixNano())) //nolint:gosec // not security-sensitive
			seen := make(map[int64]bool)
			for len(sampleNames) < sampleSize && len(sampleNames) < int(totalDomains) {
				offset := rng.Int63n(totalDomains)
				if seen[offset] {
					continue
				}
				seen[offset] = true

				var name string
				if err := sqliteDB.QueryRow("SELECT name FROM domains LIMIT 1 OFFSET ?", offset).Scan(&name); err == nil {
					sampleNames = append(sampleNames, name)
				}
			}
		}

		mismatches := 0
		var sampledItems []map[string]string

		for _, domainName := range sampleNames {
			// Get staged fields
			var sClID, sRegistrant, sCrDate, sExDate string
			err := sqliteDB.QueryRow(
				"SELECT COALESCE(clID,''), COALESCE(registrant,''), COALESCE(crDate,''), COALESCE(exDate,'') FROM domains WHERE name = ?",
				domainName,
			).Scan(&sClID, &sRegistrant, &sCrDate, &sExDate)
			if err != nil {
				continue
			}

			// Fetch from API
			resp, err := adminAPIGet(client, fmt.Sprintf("%s/domains/%s", apiBase, domainName))
			if err != nil {
				sampledItems = append(sampledItems, map[string]string{
					"domain": domainName, "status": "api_error", "detail": err.Error(),
				})
				mismatches++
				continue
			}

			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			if resp.StatusCode == http.StatusNotFound {
				sampledItems = append(sampledItems, map[string]string{
					"domain": domainName, "status": "missing", "detail": "Domain exists in staged DB but not found via API",
				})
				mismatches++
				continue
			}

			if resp.StatusCode != http.StatusOK {
				sampledItems = append(sampledItems, map[string]string{
					"domain": domainName, "status": "api_error", "detail": fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body)),
				})
				mismatches++
				continue
			}

			var apiDomain map[string]interface{}
			if err := json.Unmarshal(body, &apiDomain); err != nil {
				sampledItems = append(sampledItems, map[string]string{
					"domain": domainName, "status": "parse_error", "detail": err.Error(),
				})
				mismatches++
				continue
			}

			// Compare registrar (clID) field — try common JSON key variants
			apiClID := jsonStringField(apiDomain, "ClID", "clId", "clID", "cl_id")
			if apiClID != "" && apiClID != sClID {
				sampledItems = append(sampledItems, map[string]string{
					"domain": domainName, "field": "clID",
					"staged": sClID, "live": apiClID,
				})
				mismatches++
			}
		}

		passed := mismatches == 0
		msg := fmt.Sprintf("%d/%d sample domains verified via API", len(sampleNames)-mismatches, len(sampleNames))
		if !passed {
			msg = fmt.Sprintf("%d mismatches in %d sample domains", mismatches, len(sampleNames))
		}

		check := VerificationCheck{
			Rule:          "api_sample_domains",
			Description:   "Random sample of domains verified via admin API (full stack test)",
			Severity:      "error",
			Passed:        passed,
			Message:       msg,
			AffectedCount: mismatches,
		}
		if len(sampledItems) > 0 {
			check.SampledItems = sampledItems
		}
		checks = append(checks, check)
	}

	// =========================================================================
	// Build overall result
	// =========================================================================
	allPassed := true
	for _, c := range checks {
		if !c.Passed && c.Severity == "error" {
			allPassed = false
			break
		}
	}

	result := VerifyIngestionResult{
		Passed: allPassed,
		Checks: checks,
	}

	// Upload verification report to S3
	reportJSON, _ := json.MarshalIndent(map[string]interface{}{
		"version":   "1.0",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"pipeline":  "escrow-verification",
		"context": map[string]string{
			"runPrefix": args.RunPrefix,
			"tld":       args.TLD,
		},
		"passed": allPassed,
		"checks": checks,
	}, "", "  ")

	reportKey := args.RunPrefix + "/verification-report.json"
	if err := s3c.UploadString(ctx, reportKey, string(reportJSON)); err != nil {
		logger.Warn("Failed to upload verification report", "error", err)
	} else {
		result.ReportKey = reportKey
	}

	logger.Info("Post-ingestion verification complete", "passed", allPassed, "checks", len(checks))

	return result, nil
}

// liveDomainCount is a count of the live system's domains, and whether it
// is one: the admin API counts no further than entities.DomainCountCap
// (Capped: there are more than Count) and estimates the whole table
// (Estimated), and neither can be compared with a staged count.
type liveDomainCount struct {
	Count     int64 `json:"count"`
	Capped    bool  `json:"capped"`
	Estimated bool  `json:"estimated"`
}

// liveDomainCount counts the domains of tld in the live system. With an
// import pool it counts them in the database, which is exact however many
// there are; without one it asks the admin API, whose count is capped.
func (a *EscrowImportActivities) liveDomainCount(ctx context.Context, client *http.Client, apiBase, tld string) (liveDomainCount, error) {
	if tld == "" || a.ImportPool == nil {
		return apiDomainCount(client, apiBase, tld)
	}
	var live liveDomainCount
	err := heartbeatWhile(ctx, "counting domains", func() error {
		release, err := a.ImportPool.Acquire(ctx, func() { activity.RecordHeartbeat(ctx, "waiting for an import connection") })
		if err != nil {
			return err
		}
		defer release()
		importer, err := services.NewDirectDBImporterWith(a.RepositoryID, a.ImportPool)
		if err != nil {
			return err
		}
		live.Count, err = importer.CountDomains(ctx, tld)
		return err
	})
	return live, err
}

// domainCountCheck compares the staged domain count with the live one. A
// live count that is not exact is compared only as far as it goes: a capped
// count below the staged one says nothing, and the check then says that
// nothing was compared instead of reporting the cap as a difference.
func domainCountCheck(staged int64, live liveDomainCount) VerificationCheck {
	c := VerificationCheck{
		Rule: "domain_count", Description: "Domain count in staged DB matches live system",
		Severity: "error", Passed: staged == live.Count,
		Expected: staged, Actual: live.Count,
		Message: fmt.Sprintf("Staged: %d, Live: %d", staged, live.Count),
	}
	switch {
	case live.Estimated, live.Capped && staged > live.Count:
		how := fmt.Sprintf("counting stopped at %d and there are more", live.Count)
		if live.Estimated {
			how = fmt.Sprintf("%d is an estimate", live.Count)
		}
		c.Passed, c.Actual = false, 0
		c.Message = fmt.Sprintf("Not compared: the live count is not exact (%s), so no difference was found and none is ruled out. Staged: %d", how, staged)
	case live.Capped:
		c.Passed = false
		c.Message = fmt.Sprintf("Count mismatch — Staged: %d, Live: more than %d", staged, live.Count)
	case !c.Passed:
		c.Message = fmt.Sprintf("Count mismatch — Staged: %d, Live: %d, Delta: %d", staged, live.Count, live.Count-staged)
	}
	return c
}

// apiDomainCount asks the admin API's count endpoint for the domains of
// tld. The answer says whether it is exact: see liveDomainCount.
func apiDomainCount(client *http.Client, baseURL, tld string) (liveDomainCount, error) {
	path := "/domains/count?tld_equals=" + url.QueryEscape(tld)
	resp, err := adminAPIGet(client, baseURL+path)
	if err != nil {
		return liveDomainCount{}, fmt.Errorf("GET %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return liveDomainCount{}, fmt.Errorf("GET %s returned HTTP %d: %s", path, resp.StatusCode, string(body))
	}

	var result liveDomainCount
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return liveDomainCount{}, fmt.Errorf("parse response from %s: %w", path, err)
	}
	return result, nil
}

// jsonStringField extracts a string value from a JSON map, trying multiple key names.
func jsonStringField(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
}

// hostImportNotCompared is the check reported when the staged hosts could
// not be compared with the stored ones at all. It is an error, since the
// hosts of the import are then unverified, and it says that nothing was
// compared: a query that timed out has found no difference.
func hostImportNotCompared(err error) VerificationCheck {
	return VerificationCheck{
		Rule: "host_import", Description: "Hosts, links and addresses in the staged DB match the live system",
		Severity: "error", Passed: false,
		Message: fmt.Sprintf("Not compared: the comparison did not finish, so no difference was found and none is ruled out. Run the verification again. Cause: %v", err),
	}
}

// hostImportChecks turns a comparison of the staged hosts with the stored
// ones into verification checks. Hosts are per registrar (ADR 0006): the
// import stages one host for every registrar that uses a name, so the
// deposit's own host count says nothing here, and what is compared is what
// was staged with what the TLD's domains now use.
func hostImportChecks(v services.HostImportVerification) []VerificationCheck {
	equal := func(rule, description, severity, what string, staged, stored int64) VerificationCheck {
		c := VerificationCheck{
			Rule: rule, Description: description, Severity: severity,
			Passed: staged == stored, Expected: staged, Actual: stored,
			Message: fmt.Sprintf("Staged: %d, Live: %d", staged, stored),
		}
		if !c.Passed {
			c.Message = fmt.Sprintf("%s mismatch — Staged: %d, Live: %d, Delta: %d", what, staged, stored, stored-staged)
		}
		return c
	}
	none := func(rule, description, found string, n int64) VerificationCheck {
		c := VerificationCheck{
			Rule: rule, Description: description, Severity: "error",
			Passed: n == 0, Actual: n, AffectedCount: int(n),
			Message: "None found",
		}
		if !c.Passed {
			c.Message = fmt.Sprintf("%d %s", n, found)
		}
		return c
	}
	links := equal("host_links", "Every staged domain-host link is stored", "error", "Link count", v.StagedLinks, v.StoredLinks)
	if v.StagedLinkRepeats > 0 {
		// The staging report counts link rows, this one links: without the
		// number the two reports seem to disagree about the same deposit.
		links.Message += fmt.Sprintf(". %d more staged row(s) repeat a link of the same domain to the same nameserver; a link is stored once, so they are not counted", v.StagedLinkRepeats)
	}
	return []VerificationCheck{
		links,
		none("host_links_cross_sponsor", "No domain of the TLD is linked to another registrar's host",
			"link(s) join a domain to a host of another registrar", v.CrossSponsorLinks),
		equal("hosts_linked", "Every staged host is stored and used by a domain of the TLD", "error", "Host count", v.StagedHosts, v.LinkedHosts),
		hostAddressCheck(v),
		none("host_addresses_under_anothers_domain", "No host under another registrar's domain holds addresses",
			"host(s) under another registrar's domain hold addresses", v.AddressesUnderAnothersDomain),
	}
}

// hostAddressesInMessage is how many differing addresses the host_addresses
// check spells out in its message; all that are listed are in its sampled
// items.
const hostAddressesInMessage = 3

// hostAddressCheck compares the addresses staged for the TLD's hosts with
// the stored ones, address by address, and names the ones that differ. The
// counts alone say neither which address nor why: a host another TLD uses
// keeps the addresses stored for that TLD, since an import adds addresses
// and removes none, and the counts are equal when one address is missing
// and another is extra.
//
// It is a warning, and it passes when every address is accounted for even
// if the counts differ: the staged count has an address the deposit writes
// two ways twice, and the import stores it once.
func hostAddressCheck(v services.HostImportVerification) VerificationCheck {
	c := VerificationCheck{
		Rule: "host_addresses", Description: "The addresses of the TLD's hosts are stored", Severity: "warning",
		Passed: v.AddressDifferenceCount == 0, Expected: v.StagedAddresses, Actual: v.StoredAddresses,
		Message: fmt.Sprintf("Staged: %d, Live: %d", v.StagedAddresses, v.StoredAddresses),
	}
	if c.Passed {
		if v.StagedAddresses != v.StoredAddresses {
			c.Message += ". Every staged address is stored and no other: the staged count has an address the deposit writes more than one way once for each"
		}
		return c
	}
	c.AffectedCount = int(v.AddressDifferenceCount)
	said := make([]string, 0, hostAddressesInMessage)
	for i, d := range v.AddressDifferences {
		note := hostAddressDifferenceNote(d)
		if i < hostAddressesInMessage {
			said = append(said, fmt.Sprintf("%s on %s %s", d.Address, d.Host, note))
		}
		item := map[string]string{
			"host": d.Host, "address": d.Address,
			"staged": fmt.Sprint(d.Staged), "live": fmt.Sprint(d.Stored),
			// On every item, empty or not: the report page takes its
			// columns from the first one.
			"registrars": strings.Join(d.Registrars, ", "),
			"note":       note,
		}
		c.SampledItems = append(c.SampledItems, item)
	}
	c.Message = fmt.Sprintf("%d address(es) differ — Staged: %d, Live: %d, Delta: %d. %s",
		v.AddressDifferenceCount, v.StagedAddresses, v.StoredAddresses, v.StoredAddresses-v.StagedAddresses, strings.Join(said, "; "))
	if more := v.AddressDifferenceCount - int64(len(said)); more > 0 {
		c.Message += fmt.Sprintf("; and %d more", more)
	}
	return c
}

// hostAddressDifferenceNote says, for one address, how staged and stored
// differ and what that most likely means.
func hostAddressDifferenceNote(d services.HostAddressDifference) string {
	switch {
	case d.NotAnAddress:
		return "was staged and is not stored: it is not an IP address, and the import leaves those out"
	case d.Stored == 0:
		return "was staged and is not stored"
	case d.Staged == 0 && d.OtherTLDLinks > 0:
		return fmt.Sprintf("is stored (%s) and was not staged: %d link(s) from domains of other TLDs use the host, and an import removes no address",
			strings.Join(d.Registrars, ", "), d.OtherTLDLinks)
	case d.Staged == 0:
		return fmt.Sprintf("is stored (%s) and was not staged: no other TLD uses the host, so it was stored before this import, which removes no address",
			strings.Join(d.Registrars, ", "))
	default:
		return fmt.Sprintf("was staged for %d host(s) of that name and is stored for %d (%s)", d.Staged, d.Stored, strings.Join(d.Registrars, ", "))
	}
}
