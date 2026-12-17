package postgres

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func testCABundle(t *testing.T, now time.Time) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "TMCH Test CA"}, NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(9, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// TestTMCHRepository runs the repository against the migrated test
// database, inside a transaction that is rolled back.
func TestTMCHRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewTMCHRepository(tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	gen := now.Add(-3 * time.Hour)
	event := func(set string) []entities.DomainEvent {
		return []entities.DomainEvent{entities.NewDomainEvent("test", "tmch."+set+".refreshed", set, "m", nil)}
	}
	eventsBefore := func() int64 {
		var n int64
		require.NoError(t, tx.Model(&DomainEventRecord{}).Where("type LIKE 'tmch.%'").Count(&n).Error)
		return n
	}

	t.Run("nothing fetched yet", func(t *testing.T) {
		status, err := repo.Status(ctx)
		require.NoError(t, err)
		assert.Nil(t, status.Certificates)
		assert.Nil(t, status.SMDRL)
		assert.Nil(t, status.DNL)
		assert.Nil(t, status.CRL)
		_, err = repo.GetCertificates(ctx)
		assert.ErrorIs(t, err, entities.ErrTMCHDataMissing)
		_, err = repo.GetCRL(ctx)
		assert.ErrorIs(t, err, entities.ErrTMCHDataMissing)
		revoked, err := repo.IsSMDRevoked(ctx, "0000001751373633628125-65535")
		require.NoError(t, err)
		assert.False(t, revoked)
		e, err := repo.LookupDNL(ctx, "example")
		require.NoError(t, err)
		assert.Nil(t, e)
	})

	t.Run("certificates", func(t *testing.T) {
		bundle, err := entities.NewTMCHCertificates(testCABundle(t, now), "https://ca.example/tmch.crt", now)
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceCertificates(ctx, bundle, event(entities.TMCHSetCertificates)))
		got, err := repo.GetCertificates(ctx)
		require.NoError(t, err)
		require.Len(t, got.Certificates, 1)
		assert.Equal(t, bundle.Certificates[0], got.Certificates[0])
		assert.Equal(t, now, got.FetchedAt)
		assert.Equal(t, "https://ca.example/tmch.crt", got.Source)
		status, err := repo.Status(ctx)
		require.NoError(t, err)
		require.NotNil(t, status.Certificates)
		assert.Equal(t, 1, status.Certificates.Entries)
		require.NotNil(t, status.Certificates.ExpiresAt)
		assert.Equal(t, bundle.ExpiresAt(), *status.Certificates.ExpiresAt)
		assert.Equal(t, int64(1), eventsBefore(), "the event is written with the set")

		// A second bundle replaces the first, it does not add to it.
		second, err := entities.NewTMCHCertificates(testCABundle(t, now.Add(time.Second)), "https://ca.example/tmch.crt", now.Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceCertificates(ctx, second, nil))
		got, err = repo.GetCertificates(ctx)
		require.NoError(t, err)
		require.Len(t, got.Certificates, 1)
		assert.Equal(t, second.Certificates[0].SerialNumber, got.Certificates[0].SerialNumber)
		assert.Equal(t, int64(1), eventsBefore(), "no events were given, none written")
		assert.ErrorIs(t, repo.ReplaceCertificates(ctx, second, event(entities.TMCHSetCertificates)), entities.ErrTMCHListStale, "the same bundle again")
		assert.Equal(t, int64(1), eventsBefore())
		status, err = repo.Status(ctx)
		require.NoError(t, err)
		assert.Equal(t, second.Fingerprint(), status.Certificates.Fingerprint)
	})

	t.Run("smdrl", func(t *testing.T) {
		list, err := entities.NewSMDRevocationList(1, gen, []entities.SMDRevocation{
			{SMDID: "0000001751373633628125-65535", RevokedAt: gen},
			{SMDID: "0000001681375789102250-65535", RevokedAt: gen.Add(-time.Hour)},
		}, "https://ry.example/smdrl-latest.csv", now)
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceSMDRL(ctx, list, event(entities.TMCHSetSMDRL)))
		revoked, err := repo.IsSMDRevoked(ctx, " 0000001751373633628125-65535")
		require.NoError(t, err)
		assert.True(t, revoked)
		revoked, err = repo.IsSMDRevoked(ctx, "0000009999999999999999-65535")
		require.NoError(t, err)
		assert.False(t, revoked)
		status, err := repo.Status(ctx)
		require.NoError(t, err)
		require.NotNil(t, status.SMDRL)
		assert.Equal(t, 2, status.SMDRL.Entries)
		assert.Equal(t, gen, status.SMDRL.GeneratedAt)
		assert.Nil(t, status.SMDRL.ExpiresAt)

		// The next generation drops a revocation: it is gone, not kept.
		next, err := entities.NewSMDRevocationList(1, gen.Add(12*time.Hour), []entities.SMDRevocation{{SMDID: "0000001751373633628125-65535", RevokedAt: gen}}, "https://ry.example/smdrl-latest.csv", now.Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceSMDRL(ctx, next, event(entities.TMCHSetSMDRL)))
		revoked, err = repo.IsSMDRevoked(ctx, "0000001681375789102250-65535")
		require.NoError(t, err)
		assert.False(t, revoked)
		status, err = repo.Status(ctx)
		require.NoError(t, err)
		assert.Equal(t, 1, status.SMDRL.Entries)
		assert.Equal(t, gen.Add(12*time.Hour), status.SMDRL.GeneratedAt)

		empty, err := entities.NewSMDRevocationList(1, gen.Add(24*time.Hour), nil, "https://ry.example/smdrl-latest.csv", now.Add(2*time.Minute))
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceSMDRL(ctx, empty, nil), "an empty list is stored: nothing revoked")
		revoked, err = repo.IsSMDRevoked(ctx, "0000001751373633628125-65535")
		require.NoError(t, err)
		assert.False(t, revoked)

		// The decision is made under the lock: the same generation again,
		// or an older one, is refused with its fetch time recorded and no
		// event, so a slow refresh behind a fast one cannot put a list back.
		events := eventsBefore()
		same, err := entities.NewSMDRevocationList(1, gen.Add(24*time.Hour), []entities.SMDRevocation{{SMDID: "late-1", RevokedAt: gen}}, "https://ry.example/smdrl-latest.csv", now.Add(3*time.Minute))
		require.NoError(t, err)
		err = repo.ReplaceSMDRL(ctx, same, event(entities.TMCHSetSMDRL))
		assert.ErrorIs(t, err, entities.ErrTMCHListStale)
		older, err := entities.NewSMDRevocationList(1, gen, []entities.SMDRevocation{{SMDID: "late-2", RevokedAt: gen}}, "https://ry.example/smdrl-latest.csv", now.Add(4*time.Minute))
		require.NoError(t, err)
		assert.ErrorIs(t, repo.ReplaceSMDRL(ctx, older, event(entities.TMCHSetSMDRL)), entities.ErrTMCHListStale)
		for _, id := range []string{"late-1", "late-2"} {
			revoked, err = repo.IsSMDRevoked(ctx, id)
			require.NoError(t, err)
			assert.False(t, revoked, "nothing of a refused list is stored")
		}
		status, err = repo.Status(ctx)
		require.NoError(t, err)
		assert.Equal(t, 0, status.SMDRL.Entries)
		assert.Equal(t, gen.Add(24*time.Hour), status.SMDRL.GeneratedAt)
		assert.Equal(t, now.Add(4*time.Minute), status.SMDRL.FetchedAt, "the fetch is recorded")
		assert.Equal(t, events, eventsBefore(), "no event for a refused list")

		require.NoError(t, repo.MarkFetched(ctx, entities.TMCHSetSMDRL, now.Add(5*time.Minute)))
		status, err = repo.Status(ctx)
		require.NoError(t, err)
		assert.Equal(t, now.Add(5*time.Minute), status.SMDRL.FetchedAt)
		require.NoError(t, repo.MarkFetched(ctx, entities.TMCHSetDNL, now), "a set never stored is left alone")
	})

	t.Run("dnl", func(t *testing.T) {
		entries := make([]entities.DNLEntry, 0, tmchBatch+5)
		for i := 0; i < tmchBatch+5; i++ {
			entries = append(entries, entities.DNLEntry{Label: "label-" + big.NewInt(int64(i)).String(), LookupKey: "2026110400/1/1/1/key" + big.NewInt(int64(i)).String(), InsertedAt: gen})
		}
		entries = append(entries, entities.DNLEntry{Label: "Example-One", LookupKey: "2026110400/2/1/5/dkDMTBXNSG4EMHfjzFhsadE9Rzb9lJ-mnHHZxYMFk-cftvfF", InsertedAt: gen})
		list, err := entities.NewDNLList(1, gen, entries, "https://ry.example/dnl-latest.csv", now)
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceDNL(ctx, list, event(entities.TMCHSetDNL)))
		e, err := repo.LookupDNL(ctx, "EXAMPLE-ONE")
		require.NoError(t, err)
		require.NotNil(t, e)
		assert.Equal(t, "example-one", e.Label)
		assert.Equal(t, "2026110400/2/1/5/dkDMTBXNSG4EMHfjzFhsadE9Rzb9lJ-mnHHZxYMFk-cftvfF", e.LookupKey)
		assert.Equal(t, gen, e.InsertedAt)
		e, err = repo.LookupDNL(ctx, "label-1003")
		require.NoError(t, err)
		require.NotNil(t, e, "past the first batch")
		e, err = repo.LookupDNL(ctx, "unlisted")
		require.NoError(t, err)
		assert.Nil(t, e)
		status, err := repo.Status(ctx)
		require.NoError(t, err)
		require.NotNil(t, status.DNL)
		assert.Equal(t, tmchBatch+6, status.DNL.Entries)
		assert.Equal(t, "https://ry.example/dnl-latest.csv", status.DNL.Source)
		assert.Equal(t, int64(4), eventsBefore())
	})

	t.Run("crl", func(t *testing.T) {
		next := gen.AddDate(0, 6, 0)
		// Serials in an order a locale-aware collation would not keep: the
		// list looks a serial up by byte order.
		list := &entities.TMVRevocationList{Issuer: "0f3a", Serials: []string{"1b", "2a", "a0", "ff01"}, GeneratedAt: gen, NextUpdate: next, FetchedAt: now, Source: "http://crl.example/tmch.crl"}
		require.NoError(t, repo.ReplaceCRL(ctx, list, event(entities.TMCHSetCRL)))
		stored, err := repo.GetCRL(ctx)
		require.NoError(t, err)
		assert.Equal(t, list, stored, "the list reads back as stored: issuer, validity and serials")
		assert.True(t, stored.Revoked("FF01"))
		assert.False(t, stored.Revoked("ff02"))
		assert.True(t, stored.ValidAt(now))
		assert.False(t, stored.ValidAt(next))

		status, err := repo.Status(ctx)
		require.NoError(t, err)
		require.NotNil(t, status.CRL)
		assert.Equal(t, 4, status.CRL.Entries)
		require.NotNil(t, status.CRL.ExpiresAt)
		assert.Equal(t, next, *status.CRL.ExpiresAt)
		assert.Equal(t, int64(5), eventsBefore())

		// The same list fetched again: only the fetch time moves.
		again := *list
		again.FetchedAt = now.Add(time.Minute)
		assert.ErrorIs(t, repo.ReplaceCRL(ctx, &again, event(entities.TMCHSetCRL)), entities.ErrTMCHListStale)
		stored, err = repo.GetCRL(ctx)
		require.NoError(t, err)
		assert.Equal(t, now.Add(time.Minute), stored.FetchedAt)
		assert.Len(t, stored.Serials, 4)
		assert.Equal(t, int64(5), eventsBefore())

		// A later list from the same CA replaces it whole, down to an empty
		// one.
		later := &entities.TMVRevocationList{Issuer: "0f3a", GeneratedAt: gen.Add(24 * time.Hour), NextUpdate: next.Add(24 * time.Hour), FetchedAt: now.Add(2 * time.Minute), Source: list.Source}
		require.NoError(t, repo.ReplaceCRL(ctx, later, event(entities.TMCHSetCRL)))
		stored, err = repo.GetCRL(ctx)
		require.NoError(t, err)
		assert.Empty(t, stored.Serials)
		assert.False(t, stored.Revoked("2a"))
		assert.Equal(t, int64(6), eventsBefore())

		// A list from a CA the stored bundle does not hold is refused, and
		// the stored list stays.
		stranger := &entities.TMVRevocationList{Issuer: "9c1d", Serials: []string{"01"}, GeneratedAt: gen.Add(48 * time.Hour), NextUpdate: next, FetchedAt: now.Add(3 * time.Minute), Source: list.Source}
		assert.ErrorIs(t, repo.ReplaceCRL(ctx, stranger, event(entities.TMCHSetCRL)), entities.ErrTMVRevocationListInvalid)
		stored, err = repo.GetCRL(ctx)
		require.NoError(t, err)
		assert.Equal(t, "0f3a", stored.Issuer)
		assert.Empty(t, stored.Serials)

		// After a CA rollover the new CA's list replaces the old CA's even
		// though it is dated earlier: the two CAs' dates do not order, and
		// the old list would refuse every mark the new CA's validators sign.
		ca, err := repo.GetCertificates(ctx)
		require.NoError(t, err)
		block, _ := pem.Decode([]byte(ca.Certificates[0].PEM))
		require.NotNil(t, block)
		sum := sha256.Sum256(block.Bytes)
		rolled := &entities.TMVRevocationList{Issuer: hex.EncodeToString(sum[:]), Serials: []string{"0a"}, GeneratedAt: gen.Add(-24 * time.Hour), NextUpdate: next, FetchedAt: now.Add(4 * time.Minute), Source: list.Source}
		require.NoError(t, repo.ReplaceCRL(ctx, rolled, event(entities.TMCHSetCRL)))
		stored, err = repo.GetCRL(ctx)
		require.NoError(t, err)
		assert.Equal(t, rolled, stored)
		assert.Equal(t, int64(7), eventsBefore())

		// From that CA an older list is still a mirror behind.
		older := *rolled
		older.GeneratedAt = rolled.GeneratedAt.Add(-time.Hour)
		assert.ErrorIs(t, repo.ReplaceCRL(ctx, &older, event(entities.TMCHSetCRL)), entities.ErrTMCHListStale)
	})
}

// TestTMCHRepository_GetCRLOnItsOwn reads the list outside any caller's
// transaction, which is how the EPP path will read it. Inside one, as
// TestTMCHRepository reads it, it is the same single statement.
func TestTMCHRepository_GetCRLOnItsOwn(t *testing.T) {
	list, err := NewTMCHRepository(getTestDB()).GetCRL(context.Background())
	if err != nil {
		assert.ErrorIs(t, err, entities.ErrTMCHDataMissing)
		return
	}
	assert.NotNil(t, list)
}
