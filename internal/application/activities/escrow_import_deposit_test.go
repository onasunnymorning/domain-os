package activities

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// analysisOf is the analysis file of a deposit with this watermark and these
// header counts, as the analysis step saves it.
func analysisOf(t *testing.T, watermark string, counts map[string]int) []byte {
	t.Helper()
	svc := services.XMLEscrowService{}
	svc.Deposit.Watermark = watermark
	for uri, n := range counts {
		svc.Header.Count = append(svc.Header.Count, entities.RDECount{Uri: uri, ID: n})
	}
	data, err := json.Marshal(svc)
	require.NoError(t, err)
	return data
}

func TestParseDepositFacts(t *testing.T) {
	facts, err := parseDepositFacts(analysisOf(t, "2026-10-24T00:00:00Z", map[string]int{
		entities.DOMAIN_URI: 1200, entities.CONTACT_URI: 0, entities.HOST_URI: 400, entities.REGISTRAR_URI: 20,
	}))
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC), facts.Watermark)
	assert.Equal(t, map[string]int64{"domains": 1200, "contacts": 0, "hosts": 400}, facts.Declared,
		"a count of 0 is a count; NNDNs, which the header does not count, are absent; registrars are not compared")

	t.Run("a kind the header counts more than once adds up", func(t *testing.T) {
		svc := services.XMLEscrowService{}
		svc.Header.Count = []entities.RDECount{
			{Uri: entities.DOMAIN_URI, ID: 600}, {Uri: entities.HOST_URI, ID: 7}, {Uri: entities.DOMAIN_URI, ID: 600},
		}
		data, err := json.Marshal(svc)
		require.NoError(t, err)
		facts, err := parseDepositFacts(data)
		require.NoError(t, err)
		assert.Equal(t, map[string]int64{"domains": 1200, "hosts": 7}, facts.Declared)
	})

	t.Run("a watermark that cannot be read is no watermark", func(t *testing.T) {
		facts, err := parseDepositFacts(analysisOf(t, "last tuesday", nil))
		require.NoError(t, err)
		assert.True(t, facts.Watermark.IsZero())
		assert.Empty(t, facts.Declared)
	})

	t.Run("a watermark with fractional seconds and an offset", func(t *testing.T) {
		facts, err := parseDepositFacts(analysisOf(t, "2026-10-24T02:00:00.0+02:00", nil))
		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC), facts.Watermark)
	})

	t.Run("not an analysis", func(t *testing.T) {
		_, err := parseDepositFacts([]byte("<deposit/>"))
		require.Error(t, err)
	})
}

func TestCheckDepositHeaderCounts(t *testing.T) {
	declared := func(domains, contacts, hosts, nndns int64) *depositFacts {
		return &depositFacts{Declared: map[string]int64{"domains": domains, "contacts": contacts, "hosts": hosts, "nndns": nndns}}
	}
	staged := func(domains, contacts, hostsInDeposit, nndns int64) map[string]int64 {
		// "hosts" is the count after hosts were made per registrar, which
		// the header says nothing about.
		return map[string]int64{"domains": domains, "contacts": contacts, "hosts": 650, "hosts_in_deposit": hostsInDeposit, "nndns": nndns}
	}

	t.Run("a thin deposit that is staged whole passes and says it has no contacts", func(t *testing.T) {
		summary := staged(1200, 0, 400, 90)
		check := checkDepositHeaderCounts(declared(1200, 0, 400, 90), "", summary, 0)
		assert.Equal(t, qaRuleDepositHeaderCounts, check.Rule)
		assert.Equal(t, dataqa.SeverityWarning, check.Severity)
		assert.True(t, check.Passed)
		assert.Zero(t, check.AffectedCount)
		assert.Contains(t, check.Message, "1200 domains, 0 contacts, 400 hosts, 90 nndns")
		assert.Contains(t, check.Message, "The deposit declares no contacts")
		assert.Equal(t, int64(90), summary["deposit_nndns"])
		assert.Equal(t, int64(400), summary["deposit_hosts"])
	})

	t.Run("contacts that staging lost do not pass", func(t *testing.T) {
		check := checkDepositHeaderCounts(declared(1200, 1000, 400, 90), "", staged(1200, 0, 400, 90), 0)
		assert.False(t, check.Passed)
		assert.Equal(t, 1000, check.AffectedCount)
		assert.Contains(t, check.Message, "contacts: 1000 declared, 0 staged")
		assert.Contains(t, check.Message, "It does hold the declared 1200 domains, 400 hosts, 90 nndns")
		assert.NotContains(t, check.Message, "declares no contacts")
	})

	t.Run("contacts removed with dead registrars are accounted for", func(t *testing.T) {
		check := checkDepositHeaderCounts(declared(10, 100, 5, 0), "", staged(10, 85, 5, 0), 15)
		assert.True(t, check.Passed, check.Message)

		check = checkDepositHeaderCounts(declared(10, 100, 5, 0), "", staged(10, 80, 5, 0), 15)
		assert.False(t, check.Passed)
		assert.Equal(t, 5, check.AffectedCount)
		assert.Contains(t, check.Message, "contacts: 100 declared, 80 staged and 15 removed with registrars that hold nothing else")
	})

	t.Run("more domains or NNDNs than declared do not pass either", func(t *testing.T) {
		check := checkDepositHeaderCounts(declared(10, 0, 5, 3), "", staged(12, 0, 5, 2), 0)
		assert.False(t, check.Passed)
		assert.Equal(t, 3, check.AffectedCount)
		assert.Contains(t, check.Message, "domains: 10 declared, 12 staged")
		assert.Contains(t, check.Message, "nndns: 3 declared, 2 staged")
	})

	t.Run("hosts: fewer is reported, more is not", func(t *testing.T) {
		check := checkDepositHeaderCounts(declared(10, 0, 5, 0), "", staged(10, 0, 6, 0), 0)
		assert.True(t, check.Passed, "resolving a host-only registrar can add a copy")
		assert.Contains(t, check.Message, "5 hosts")
		assert.Contains(t, check.Message, "6 host(s) were staged before hosts were made per registrar, 1 more than the header declares")
		assert.EqualValues(t, 1, check.Detail.(map[string]int64)["hosts_more_than_declared"])

		check = checkDepositHeaderCounts(declared(10, 0, 5, 0), "", staged(10, 0, 5, 0), 0)
		assert.True(t, check.Passed)
		assert.NotContains(t, check.Message, "more than the header declares")

		check = checkDepositHeaderCounts(declared(10, 0, 5, 0), "", staged(10, 0, 4, 0), 0)
		assert.False(t, check.Passed)
		assert.Contains(t, check.Message, "hosts: 5 declared, 4 staged before hosts were made per registrar")
	})

	t.Run("a kind with nothing to compare is named, not passed over", func(t *testing.T) {
		facts := &depositFacts{Declared: map[string]int64{"domains": 10, "hosts": 5}}
		summary := map[string]int64{"domains": 10, "contacts": 7, "hosts": 9, "nndns": 2} // staged before hosts were counted
		check := checkDepositHeaderCounts(facts, "", summary, 0)
		assert.True(t, check.Passed)
		assert.Contains(t, check.Message, "Not compared, because the header or the staging database has no count for them: contacts, hosts, nndns")
	})

	t.Run("a header that counts nothing does not pass", func(t *testing.T) {
		check := checkDepositHeaderCounts(&depositFacts{}, "", staged(10, 0, 5, 0), 0)
		assert.False(t, check.Passed)
		assert.Contains(t, check.Message, "compared with nothing")
	})

	t.Run("no header to read does not pass, and says why", func(t *testing.T) {
		check := checkDepositHeaderCounts(nil, "the import did not say where the analysis of the deposit is", staged(10, 0, 5, 0), 0)
		assert.False(t, check.Passed)
		assert.Equal(t, dataqa.SeverityWarning, check.Severity, "it warns: the gate stays open")
		assert.Contains(t, check.Message, "the import did not say where the analysis of the deposit is")
	})
}

func TestCheckExpiryInPast(t *testing.T) {
	now := time.Date(2026, 12, 25, 20, 39, 18, 0, time.UTC)
	watermark := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	db := setupMockStagedDB(t)
	t.Cleanup(func() { db.Close() })
	_, err := db.Exec(`INSERT INTO domains (name, exdate) VALUES
		('old.example',      '2026-08-06T23:59:59.0Z'),
		('older.example',    '2026-08-06T23:59:59.0Z'),
		('eve.example',      '2026-10-23T23:59:59.0Z'),
		('same-day.example', '2026-10-24T00:00:00.0Z'),
		('since.example',    '2026-11-30T12:00:00.0Z'),
		('today.example',    '2026-12-25T20:39:17.0Z'),
		('later.example',    '2026-12-25T20:39:19.0Z'),
		('future.example',   '2027-06-01T00:00:00.0Z'),
		('no-date.example',  ''),
		('null.example',     NULL)`)
	require.NoError(t, err)

	summary := map[string]int64{}
	check, err := checkExpiryInPast(db, now, watermark, summary)
	require.NoError(t, err)
	assert.Equal(t, qaRuleExpiryInPast, check.Rule)
	assert.Equal(t, dataqa.SeverityInfo, check.Severity)
	assert.True(t, check.Passed, "it informs and never fails")
	assert.Equal(t, 6, check.AffectedCount)
	assert.Contains(t, check.Message, "6 domains have expiry dates in the past: 3 had expired when the deposit was made (2026-10-24) and 3 expired in the 62 day(s) since")
	assert.Equal(t, map[string]any{
		"deposit_watermark": "2026-10-24T00:00:00Z", "deposit_age_days": int64(62),
		"expired_at_deposit": int64(3), "expired_since_deposit": int64(3),
		"expired_by_month": map[string]int64{"2026-08": 2, "2026-10": 2, "2026-11": 1, "2026-12": 1},
	}, check.Detail)
	assert.Equal(t, int64(6), summary["domains_expired"])
	assert.Equal(t, int64(3), summary["domains_expired_at_deposit"])
	assert.Equal(t, int64(3), summary["domains_expired_since_deposit"])
	assert.Equal(t, int64(62), summary["deposit_age_days"])
	samples := check.SampledItems.([]map[string]string)
	require.Len(t, samples, 6)
	assert.Equal(t, map[string]string{"domain": "old.example", "expiryDate": "2026-08-06T23:59:59.0Z"}, samples[0], "the first to expire first, by name within a moment")

	t.Run("no watermark: the total, and a message that says what is missing", func(t *testing.T) {
		summary := map[string]int64{}
		check, err := checkExpiryInPast(db, now, time.Time{}, summary)
		require.NoError(t, err)
		assert.Equal(t, 6, check.AffectedCount)
		assert.Contains(t, check.Message, "The deposit's watermark could not be read")
		assert.NotContains(t, summary, "domains_expired_at_deposit")
	})

	t.Run("a watermark after now is not believed", func(t *testing.T) {
		check, err := checkExpiryInPast(db, now, now.Add(time.Hour), map[string]int64{})
		require.NoError(t, err)
		assert.Contains(t, check.Message, "The deposit's watermark could not be read")
	})

	t.Run("none expired", func(t *testing.T) {
		check, err := checkExpiryInPast(db, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Time{}, map[string]int64{})
		require.NoError(t, err)
		assert.True(t, check.Passed)
		assert.Zero(t, check.AffectedCount)
		assert.Equal(t, "No domains have expiry dates in the past", check.Message)
		assert.Nil(t, check.SampledItems)
	})
}

// fakeObjects is an object store of a few small objects.
type fakeObjects struct {
	objects map[string][]byte
	dir     string
}

func (f fakeObjects) Exists(_ context.Context, key string) (bool, error) {
	_, ok := f.objects[key]
	return ok, nil
}

func (f fakeObjects) DownloadToFile(_ context.Context, key string) (string, error) {
	data, ok := f.objects[key]
	if !ok {
		return "", errors.New("no such key: " + key)
	}
	path := filepath.Join(f.dir, filepath.Base(key))
	return path, os.WriteFile(path, data, 0o600)
}

func TestReadDepositFactsAndContactsCleaned(t *testing.T) {
	ctx := context.Background()
	cleanup, err := json.Marshal(CleanOrphanedContactsResult{DeletedContacts: 15, ReassignedContacts: 4})
	require.NoError(t, err)
	store := fakeObjects{dir: t.TempDir(), objects: map[string][]byte{
		"run/d-analysis.json":     analysisOf(t, "2026-10-24T00:00:00Z", map[string]int{entities.DOMAIN_URI: 3}),
		"run/cleanup-report.json": cleanup,
		"bad/d-analysis.json":     []byte("not json"),
		"bad/cleanup-report.json": []byte("not json"),
	}}

	facts, why := readDepositFacts(ctx, store, "run/d-analysis.json")
	require.NotNil(t, facts, why)
	assert.Equal(t, int64(3), facts.Declared["domains"])
	_, err = os.Stat(filepath.Join(store.dir, "d-analysis.json"))
	assert.True(t, os.IsNotExist(err), "the downloaded copy is removed")

	for _, key := range []string{"", "  ", "run/missing.json", "bad/d-analysis.json"} {
		facts, why := readDepositFacts(ctx, store, key)
		assert.Nil(t, facts, key)
		assert.NotEmpty(t, why, key)
	}

	assert.Equal(t, int64(15), readContactsCleaned(ctx, store, "run"), "only the deleted ones left the deposit; the reassigned are still staged")
	assert.Zero(t, readContactsCleaned(ctx, store, "other"), "no report: nothing was cleaned")
	assert.Zero(t, readContactsCleaned(ctx, store, "bad"))
	assert.Zero(t, readContactsCleaned(ctx, store, ""))
}
