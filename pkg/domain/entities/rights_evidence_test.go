package entities

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaimsNotice_Verify(t *testing.T) {
	// The example of RFC 9361 §6.1: label "example-one", notAfter
	// 2010-08-16T09:00:00Z, notice number 9223372036854775807, TCNID
	// 370d0b7c9223372036854775807.
	notAfter := time.Date(2010, 8, 16, 9, 0, 0, 0, time.UTC)
	assert.Equal(t, "370d0b7c", ClaimsNoticeChecksum("example-one", notAfter, "9223372036854775807"))

	now := notAfter.AddDate(0, 0, -10)
	notice := func(change func(*ClaimsNotice)) ClaimsNotice {
		n := ClaimsNotice{ID: "370d0b7c9223372036854775807", NotAfter: notAfter, AcceptedAt: now.Add(-time.Hour)}
		if change != nil {
			change(&n)
		}
		return n
	}
	tests := []struct {
		name    string
		notice  ClaimsNotice
		ruleset RPMRuleset
		label   string
		err     error
	}{
		{"the RFC's example", notice(nil), RPMRuleset2012, "example-one", nil},
		{"the label in upper case", notice(nil), RPMRuleset2012, "EXAMPLE-ONE", nil},
		{"the checksum in upper case", notice(func(n *ClaimsNotice) { n.ID = "370D0B7C9223372036854775807" }), RPMRuleset2012, "example-one", nil},
		{"another label", notice(nil), RPMRuleset2012, "example-two", ErrClaimsNoticeChecksum},
		{"an expiry that was changed", notice(func(n *ClaimsNotice) { n.NotAfter = notAfter.Add(time.Hour) }), RPMRuleset2012, "example-one", ErrClaimsNoticeChecksum},
		{"an ID that is only a checksum", notice(func(n *ClaimsNotice) { n.ID = "370d0b7c" }), RPMRuleset2012, "example-one", ErrClaimsNoticeMalformed},
		{"an ID that does not start with one", notice(func(n *ClaimsNotice) { n.ID = "zzzzzzzz9223372036854775807" }), RPMRuleset2012, "example-one", ErrClaimsNoticeMalformed},
		{"a notice number that is not a number", notice(func(n *ClaimsNotice) { n.ID = "370d0b7cabc" }), RPMRuleset2012, "example-one", ErrClaimsNoticeMalformed},
		{"no acceptance time", notice(func(n *ClaimsNotice) { n.AcceptedAt = time.Time{} }), RPMRuleset2012, "example-one", ErrClaimsNoticeMalformed},
		{"accepted in the future", notice(func(n *ClaimsNotice) { n.AcceptedAt = now.Add(time.Minute) }), RPMRuleset2012, "example-one", ErrClaimsNoticeAcceptedInFuture},
		{"accepted 49 hours ago, 2012 round", notice(func(n *ClaimsNotice) { n.AcceptedAt = now.Add(-49 * time.Hour) }), RPMRuleset2012, "example-one", ErrClaimsNoticeAcceptanceTooOld},
		{"accepted 49 hours ago, 2026 round", notice(func(n *ClaimsNotice) { n.AcceptedAt = now.Add(-49 * time.Hour) }), RPMRuleset2026, "example-one", nil},
		{"accepted 13 months ago, 2026 round", notice(func(n *ClaimsNotice) { n.AcceptedAt = now.AddDate(0, -13, 0) }), RPMRuleset2026, "example-one", ErrClaimsNoticeAcceptanceTooOld},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.notice.Verify(tt.ruleset, tt.label, now)
			if tt.err == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.err)
		})
	}
	t.Run("expired", func(t *testing.T) {
		assert.ErrorIs(t, notice(nil).Verify(RPMRuleset2012, "example-one", notAfter), ErrClaimsNoticeExpired)
	})
}

func TestTLD_VerifyClaims(t *testing.T) {
	tld := guideExample()
	ga := &tld.Phases[3]
	now := planDay(60)
	listed := &DNLEntry{Label: "brand", LookupKey: "key", InsertedAt: planDay(-100)}
	tested := &Registrar{TMCHTestedAt: planDayPtr(1)}
	notAfter := now.AddDate(1, 0, 0)
	good := &ClaimsNotice{ID: ClaimsNoticeChecksum("brand", notAfter, "42") + "42", NotAfter: notAfter, AcceptedAt: now.Add(-time.Hour)}

	assert.NoError(t, tld.VerifyClaims(ga, listed, nil, tested, good, "brand", now))
	assert.NoError(t, tld.VerifyClaims(ga, nil, nil, &Registrar{}, nil, "plain", now), "a label not listed needs nothing, from anyone")
	assert.NoError(t, tld.VerifyClaims(ga, listed, nil, &Registrar{}, nil, "brand", planDay(300)), "nor does any label once the window has closed")
	assert.ErrorIs(t, tld.VerifyClaims(ga, listed, nil, &Registrar{}, good, "brand", now), ErrRegistrarNotTMCHTested)
	assert.ErrorIs(t, tld.VerifyClaims(ga, listed, nil, nil, good, "brand", now), ErrRegistrarNotTMCHTested)
	assert.ErrorIs(t, tld.VerifyClaims(ga, listed, nil, tested, nil, "brand", now), ErrClaimsNoticeRequired)
	assert.ErrorIs(t, tld.VerifyClaims(ga, listed, nil, tested, good, "other", now), ErrClaimsNoticeChecksum)

	// The round decides how old an acceptance may be.
	old := *good
	old.AcceptedAt = now.Add(-72 * time.Hour)
	assert.NoError(t, tld.VerifyClaims(ga, listed, nil, tested, &old, "brand", now))
	tld.LaunchPlan.Ruleset = RPMRuleset2012
	assert.ErrorIs(t, tld.VerifyClaims(ga, listed, nil, tested, &old, "brand", now), ErrClaimsNoticeAcceptanceTooOld)
}

// smdFixture is a TMCH CA, a validator certificate it issued, and the lists
// a signed mark is checked against.
type smdFixture struct {
	trust     SMDTrust
	caKey     *ecdsa.PrivateKey
	ca        *x509.Certificate
	validator *x509.Certificate
}

func newCertificate(t *testing.T, template, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, template, parent, pub, signer)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return cert
}

func newSMDFixture(t *testing.T, now time.Time) *smdFixture {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test TMCH CA"},
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(5, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		SubjectKeyId: []byte{1, 2, 3, 4},
	}
	ca := newCertificate(t, caTemplate, caTemplate, &caKey.PublicKey, caKey)

	validatorKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	validator := newCertificate(t, &x509.Certificate{
		SerialNumber: big.NewInt(0xabc), Subject: pkix.Name{CommonName: "Test Validator"},
		NotBefore: now.AddDate(0, -6, 0), NotAfter: now.AddDate(0, 6, 0), KeyUsage: x509.KeyUsageDigitalSignature,
	}, ca, &validatorKey.PublicKey, caKey)

	bundle, err := NewTMCHCertificates(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), "test", now)
	require.NoError(t, err)
	f := &smdFixture{caKey: caKey, ca: ca, validator: validator}
	smdrl, err := NewSMDRevocationList(TMCHListVersion, now, []SMDRevocation{{SMDID: "revoked-1", RevokedAt: now}}, "test", now)
	require.NoError(t, err)
	f.trust = SMDTrust{Certificates: bundle, Revoked: f.crl(t, now), SMDRL: smdrl}
	return f
}

// crl issues a revocation list naming the serials, signed by the CA.
func (f *smdFixture) crl(t *testing.T, now time.Time, serials ...int64) *TMVRevocationList {
	t.Helper()
	list, err := NewTMVRevocationList(f.crlDER(t, f.ca, f.caKey, now, serials...), f.trustCA(t, now), "test", now)
	require.NoError(t, err)
	return list
}

func (f *smdFixture) trustCA(t *testing.T, now time.Time) *TMCHCertificates {
	t.Helper()
	bundle, err := NewTMCHCertificates(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.ca.Raw}), "test", now)
	require.NoError(t, err)
	return bundle
}

func (f *smdFixture) crlDER(t *testing.T, issuer *x509.Certificate, key *ecdsa.PrivateKey, now time.Time, serials ...int64) []byte {
	t.Helper()
	template := &x509.RevocationList{Number: big.NewInt(7), ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(23 * time.Hour)}
	for _, s := range serials {
		template.RevokedCertificateEntries = append(template.RevokedCertificateEntries, x509.RevocationListEntry{SerialNumber: big.NewInt(s), RevocationTime: now.Add(-2 * time.Hour)})
	}
	der, err := x509.CreateRevocationList(rand.Reader, template, issuer, key)
	require.NoError(t, err)
	return der
}

// signatureResult is a SignatureCheck that answers as told and records the
// certificate it was asked about.
type signatureResult struct {
	err   error
	asked *x509.Certificate
}

func (s *signatureResult) VerifySignature(cert *x509.Certificate) error {
	s.asked = cert
	return s.err
}

func TestSignedMark_Verify(t *testing.T) {
	now := time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
	f := newSMDFixture(t, now)
	mark := func(change func(*SignedMark)) *SignedMark {
		m := &SignedMark{ID: "0000001-65535", NotBefore: now.AddDate(0, -1, 0), NotAfter: now.AddDate(0, 11, 0),
			Labels: []string{"brand", "brand-name"}, Certificate: f.validator, Signature: &signatureResult{}}
		if change != nil {
			change(m)
		}
		return m
	}

	t.Run("a good mark passes all eight steps", func(t *testing.T) {
		sig := &signatureResult{}
		m := mark(func(m *SignedMark) { m.Signature = sig })
		require.NoError(t, m.Verify(f.trust, "Brand-Name", now))
		assert.Same(t, f.validator, sig.asked, "the signature is checked with the validator's certificate")
	})

	// A certificate from a CA the registry does not hold.
	strangerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	strangerTemplate := &x509.Certificate{SerialNumber: big.NewInt(9), Subject: pkix.Name{CommonName: "Stranger CA"},
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, SubjectKeyId: []byte{9}}
	stranger := newCertificate(t, strangerTemplate, strangerTemplate, &strangerKey.PublicKey, strangerKey)
	untrusted := newCertificate(t, &x509.Certificate{SerialNumber: big.NewInt(0xabc), Subject: pkix.Name{CommonName: "Test Validator"},
		NotBefore: now.AddDate(0, -6, 0), NotAfter: now.AddDate(0, 6, 0)}, stranger, &strangerKey.PublicKey, strangerKey)

	revoking := f.trust
	revoking.Revoked = f.crl(t, now, 0xabc)

	tests := []struct {
		name  string
		mark  *SignedMark
		trust SMDTrust
		label string
		at    time.Time
		err   error
	}{
		{"1: no ID", mark(func(m *SignedMark) { m.ID = " " }), f.trust, "brand", now, ErrSMDMalformed},
		{"1: no label", mark(func(m *SignedMark) { m.Labels = nil }), f.trust, "brand", now, ErrSMDMalformed},
		{"1: no certificate", mark(func(m *SignedMark) { m.Certificate = nil }), f.trust, "brand", now, ErrSMDMalformed},
		{"1: nothing at all", nil, f.trust, "brand", now, ErrSMDMalformed},
		{"2: a certificate the TMCH CA did not issue", mark(func(m *SignedMark) { m.Certificate = untrusted }), f.trust, "brand", now, ErrSMDCertificateUntrusted},
		{"3: the certificate has expired", mark(nil), f.trust, "brand", now.AddDate(0, 7, 0), ErrSMDCertificateNotValid},
		{"3: the certificate is not valid yet", mark(nil), f.trust, "brand", now.AddDate(0, -7, 0), ErrSMDCertificateNotValid},
		{"4: the certificate is revoked", mark(nil), revoking, "brand", now, ErrSMDCertificateRevoked},
		{"5: the signature does not verify", mark(func(m *SignedMark) { m.Signature = &signatureResult{err: errors.New("digest mismatch")} }), f.trust, "brand", now, ErrSMDSignatureInvalid},
		{"6: the mark is not valid yet", mark(func(m *SignedMark) { m.NotBefore = now.Add(time.Hour) }), f.trust, "brand", now, ErrSMDNotValidYet},
		{"6: the mark has expired", mark(func(m *SignedMark) { m.NotAfter = now }), f.trust, "brand", now, ErrSMDExpired},
		{"7: the mark is revoked", mark(func(m *SignedMark) { m.ID = "revoked-1" }), f.trust, "brand", now, ErrSMDRevoked},
		{"8: the label is not the mark's", mark(nil), f.trust, "other", now, ErrSMDLabelMismatch},
		{"the order holds: an untrusted certificate is named before a bad label", mark(func(m *SignedMark) { m.Certificate = untrusted }), f.trust, "other", now, ErrSMDCertificateUntrusted},
		{"the order holds: a revoked certificate is named before a revoked mark", mark(func(m *SignedMark) { m.ID = "revoked-1" }), revoking, "brand", now, ErrSMDCertificateRevoked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t, tt.mark.Verify(tt.trust, tt.label, tt.at), tt.err)
		})
	}

	t.Run("7: an SMD revocation list too old to say refuses", func(t *testing.T) {
		// The certificate revocation list is the day's at each instant,
		// so only the age of the SMD revocation list can refuse.
		at := func(when time.Time) SMDTrust {
			trust := f.trust
			trust.Revoked = f.crl(t, when)
			return trust
		}
		limit := now.Add(SMDRevocationListMaxAge)
		require.NoError(t, mark(nil).Verify(at(limit), "brand", limit), "at its age limit the list still says")
		late := limit.Add(time.Second)
		assert.ErrorIs(t, mark(nil).Verify(at(late), "brand", late), ErrSMDRevocationListStale)
		assert.ErrorIs(t, mark(func(m *SignedMark) { m.ID = "revoked-1" }).Verify(at(late), "brand", late), ErrSMDRevocationListStale, "and is not asked")
		undated := at(now)
		undated.SMDRL = &SMDRevocationList{}
		assert.ErrorIs(t, mark(nil).Verify(undated, "brand", now), ErrSMDRevocationListStale, "a list with no generation time says nothing")
	})

	t.Run("a bundle that expired in storage refuses", func(t *testing.T) {
		// The validator's certificate outlives the CA here, so only the
		// bundle's own dates can refuse.
		late := f.ca.NotAfter.Add(time.Hour)
		long := newCertificate(t, &x509.Certificate{SerialNumber: big.NewInt(0xdef), Subject: pkix.Name{CommonName: "Long Validator"},
			NotBefore: now.AddDate(0, -6, 0), NotAfter: late.AddDate(1, 0, 0)}, f.ca, &f.caKey.PublicKey, f.caKey)
		m := mark(func(m *SignedMark) { m.Certificate = long; m.NotAfter = late.AddDate(1, 0, 0) })
		require.NoError(t, m.Verify(f.trust, "brand", now))
		assert.ErrorIs(t, m.Verify(f.trust, "brand", late), ErrTMCHCertificatesExpired)
	})

	t.Run("a revocation list past its next update refuses", func(t *testing.T) {
		// The list in the fixture is due again 23 hours from now.
		require.NoError(t, mark(nil).Verify(f.trust, "brand", now.Add(22*time.Hour)))
		assert.ErrorIs(t, mark(nil).Verify(f.trust, "brand", now.Add(23*time.Hour)), ErrTMVRevocationListExpired)
		assert.ErrorIs(t, mark(nil).Verify(f.trust, "brand", now.Add(-2*time.Hour)), ErrTMVRevocationListExpired, "nor before it was issued")
	})

	t.Run("another CA's revocation list does not clear a certificate", func(t *testing.T) {
		// Two CAs in the bundle. The validator is revoked by its own CA;
		// the other CA's list, which is empty, must not pass it.
		both, err := NewTMCHCertificates(append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.ca.Raw}),
			pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: stranger.Raw})...), "test", now)
		require.NoError(t, err)
		others, err := NewTMVRevocationList(f.crlDER(t, stranger, strangerKey, now), both, "test", now)
		require.NoError(t, err)
		own, err := NewTMVRevocationList(f.crlDER(t, f.ca, f.caKey, now, 0xabc), both, "test", now)
		require.NoError(t, err)
		assert.NotEqual(t, own.Issuer, others.Issuer)

		trust := SMDTrust{Certificates: both, Revoked: others, SMDRL: f.trust.SMDRL}
		assert.ErrorIs(t, mark(nil).Verify(trust, "brand", now), ErrTMCHDataMissing)
		trust.Revoked = own
		assert.ErrorIs(t, mark(nil).Verify(trust, "brand", now), ErrSMDCertificateRevoked)
	})

	t.Run("trust data never fetched refuses", func(t *testing.T) {
		for _, missing := range []SMDTrust{
			{Revoked: f.trust.Revoked, SMDRL: f.trust.SMDRL},
			{Certificates: f.trust.Certificates, SMDRL: f.trust.SMDRL},
			{Certificates: f.trust.Certificates, Revoked: f.trust.Revoked},
		} {
			assert.ErrorIs(t, mark(nil).Verify(missing, "brand", now), ErrTMCHDataMissing)
		}
	})
}

func TestTMVRevocationList(t *testing.T) {
	now := time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
	f := newSMDFixture(t, now)
	ca := f.trustCA(t, now)

	der := f.crlDER(t, f.ca, f.caKey, now, 0xabc, 0x10)
	list, err := NewTMVRevocationList(der, ca, "https://example.test/tmch.crl", now)
	require.NoError(t, err)
	assert.Equal(t, []string{"10", "abc"}, list.Serials)
	assert.True(t, list.Revoked("ABC"))
	assert.True(t, list.Revoked(f.validator.SerialNumber.Text(16)), "the serial as a certificate writes it")
	assert.False(t, list.Revoked("abd"))
	assert.Equal(t, now.Add(-time.Hour), list.GeneratedAt)

	status := list.Status()
	assert.Equal(t, TMCHSetCRL, status.Set)
	assert.Equal(t, 2, status.Entries)
	require.NotNil(t, status.ExpiresAt)
	assert.Equal(t, now.Add(23*time.Hour), *status.ExpiresAt)

	t.Run("PEM is read too", func(t *testing.T) {
		fromPEM, err := NewTMVRevocationList(pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der}), ca, "test", now)
		require.NoError(t, err)
		assert.Equal(t, list.Serials, fromPEM.Serials)
	})
	t.Run("a list the TMCH CA did not sign is refused", func(t *testing.T) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		template := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Other CA"},
			NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, SubjectKeyId: []byte{7}}
		other := newCertificate(t, template, template, &key.PublicKey, key)
		_, err = NewTMVRevocationList(f.crlDER(t, other, key, now), ca, "test", now)
		assert.ErrorIs(t, err, ErrTMVRevocationListInvalid)
	})
	t.Run("a list outside its validity is not stored", func(t *testing.T) {
		_, err := NewTMVRevocationList(der, ca, "test", now.Add(23*time.Hour))
		assert.ErrorIs(t, err, ErrTMVRevocationListExpired)
		_, err = NewTMVRevocationList(der, ca, "test", now.Add(-2*time.Hour))
		assert.ErrorIs(t, err, ErrTMVRevocationListExpired)
		assert.True(t, list.ValidAt(now))
		assert.False(t, list.ValidAt(now.Add(23*time.Hour)))

		// The standard library will not issue a list with no nextUpdate,
		// so that refusal is covered by ValidAt alone.
		assert.False(t, (&TMVRevocationList{GeneratedAt: now.Add(-time.Hour)}).ValidAt(now))
	})

	t.Run("what is not a list, and no CA to check it with", func(t *testing.T) {
		_, err := NewTMVRevocationList([]byte("not a crl"), ca, "test", now)
		assert.ErrorIs(t, err, ErrTMVRevocationListInvalid)
		_, err = NewTMVRevocationList(der, nil, "test", now)
		assert.ErrorIs(t, err, ErrTMCHDataMissing)
	})
	t.Run("what replaces a stored list", func(t *testing.T) {
		replaces, err := list.Supersedes(nil, ca)
		require.NoError(t, err)
		assert.True(t, replaces, "nothing is stored")

		same := *list
		replaces, err = same.Supersedes(list, ca)
		require.NoError(t, err)
		assert.False(t, replaces, "the same list fetched again")
		same.GeneratedAt = list.GeneratedAt.Add(time.Hour)
		replaces, err = same.Supersedes(list, ca)
		require.NoError(t, err)
		assert.True(t, replaces, "a later list from the same CA")
		same.GeneratedAt = list.GeneratedAt.Add(-time.Hour)
		replaces, err = same.Supersedes(list, ca)
		require.NoError(t, err)
		assert.False(t, replaces, "an older list from the same CA is a mirror behind")

		// After a rollover the stored list is another CA's. The dates of
		// two CAs do not order, so the bundle decides.
		old := *list
		old.Issuer = "another ca"
		old.GeneratedAt = list.GeneratedAt.Add(24 * time.Hour)
		replaces, err = list.Supersedes(&old, ca)
		require.NoError(t, err)
		assert.True(t, replaces, "the bundle holds the new issuer")
		_, err = old.Supersedes(list, ca)
		assert.ErrorIs(t, err, ErrTMVRevocationListInvalid, "the bundle does not hold this issuer")
		_, err = list.Supersedes(&old, nil)
		assert.ErrorIs(t, err, ErrTMVRevocationListInvalid, "no bundle to check the issuer against")
		assert.True(t, ca.Holds(list.Issuer))
		assert.False(t, ca.Holds("another ca"))
	})
	t.Run("the status report knows the set", func(t *testing.T) {
		got, err := TMCHStatus{CRL: &status}.Set(TMCHSetCRL)
		require.NoError(t, err)
		assert.Equal(t, 2, got.Entries)
		_, err = TMCHStatus{}.Set(TMCHSetCRL)
		assert.ErrorIs(t, err, ErrTMCHDataMissing)
		event, err := NewTMCHRefreshEvent("test", status)
		require.NoError(t, err)
		assert.Equal(t, EventTMCHCRLRefreshed, event.Type)
	})
}

func TestTrademarkRecord(t *testing.T) {
	now := planDay(10)
	sunrise := planLaunch("sunrise", LaunchModeSunrise, RegistrationModelApplication, planDay(1), planDayPtr(61))
	ga := planGA("ga", planDay(75), nil)
	mark := &SignedMark{ID: "0000001-65535", NotBefore: planDay(-100), NotAfter: planDay(300)}
	roid := RoidType("12345_DOM-TEST")
	appID := RoidType("67890_APP-TEST")
	require.NoError(t, roid.Validate())
	require.NoError(t, appID.Validate())

	t.Run("a sunrise application, later allocated", func(t *testing.T) {
		r, err := NewSunriseTrademarkRecord(mark, "brand.example", "registrar-1", &sunrise, now)
		require.NoError(t, err)
		require.NoError(t, r.ForApplication(appID))
		require.NoError(t, r.Validate())
		assert.Equal(t, TrademarkRecordSunrise, r.Kind)
		assert.Equal(t, "sunrise", r.PhaseName.String())
		assert.Equal(t, TrademarkReportingWaiting, r.Reporting)
		_, due := r.ReportDueAt()
		assert.False(t, due, "nothing is registered, so nothing is due")
		assert.ErrorIs(t, r.Reported(now), ErrInvalidTrademarkRecord)

		registered := planDay(62)
		require.NoError(t, r.Registered(roid, registered))
		require.NoError(t, r.Validate())
		at, due := r.ReportDueAt()
		require.True(t, due)
		assert.Equal(t, registered.Add(26*time.Hour), at)
		assert.False(t, r.ReportOverdueAt(registered.Add(26*time.Hour)))
		assert.True(t, r.ReportOverdueAt(registered.Add(26*time.Hour+time.Second)))
		assert.ErrorIs(t, r.Registered(roid, registered), ErrInvalidTrademarkRecord, "registered once")

		require.NoError(t, r.Reported(registered.Add(time.Hour)))
		assert.Equal(t, TrademarkReportingReported, r.Reporting)
		assert.False(t, r.ReportOverdueAt(planDay(200)))
		assert.ErrorIs(t, r.Reported(planDay(63)), ErrInvalidTrademarkRecord, "reported once")
	})

	t.Run("a claims registration in GA names no phase", func(t *testing.T) {
		notice := ClaimsNotice{ID: "370d0b7c42", NotAfter: planDay(400), AcceptedAt: planDay(79)}
		r, err := NewClaimsTrademarkRecord(notice, "brand.example", "registrar-1", &ga, planDay(80))
		require.NoError(t, err)
		require.NoError(t, r.Registered(roid, planDay(80)))
		require.NoError(t, r.Validate())
		assert.Empty(t, r.PhaseName)
		assert.Equal(t, "370d0b7c42", r.NoticeID)
		assert.Empty(t, r.SMDID)
	})

	t.Run("what does not hold together", func(t *testing.T) {
		_, err := NewSunriseTrademarkRecord(nil, "brand.example", "registrar-1", &sunrise, now)
		assert.ErrorIs(t, err, ErrInvalidTrademarkRecord)
		_, err = NewClaimsTrademarkRecord(ClaimsNotice{}, "brand.example", "registrar-1", &ga, now)
		assert.ErrorIs(t, err, ErrInvalidTrademarkRecord)
		_, err = NewSunriseTrademarkRecord(mark, "not a name", "registrar-1", &sunrise, now)
		assert.ErrorIs(t, err, ErrInvalidTrademarkRecord)
		_, err = NewSunriseTrademarkRecord(mark, "brand.example", "", &sunrise, now)
		assert.ErrorIs(t, err, ErrInvalidTrademarkRecord)

		r, err := NewSunriseTrademarkRecord(mark, "brand.example", "registrar-1", &sunrise, now)
		require.NoError(t, err)
		assert.ErrorIs(t, r.ForApplication("bad id"), ErrInvalidTrademarkRecord)
		assert.ErrorIs(t, r.Registered("bad id", now), ErrInvalidTrademarkRecord)
		mixed := *r
		mixed.NoticeID = "370d0b7c42"
		assert.ErrorIs(t, mixed.Validate(), ErrInvalidTrademarkRecord)
		unknown := *r
		unknown.Kind = "landrush"
		assert.ErrorIs(t, unknown.Validate(), ErrInvalidTrademarkRecord)
		state := *r
		state.Reporting = TrademarkReportingPending
		assert.ErrorIs(t, state.Validate(), ErrInvalidTrademarkRecord)

		// A registered record in a state nothing knows would never be due
		// and never be reported.
		registered := *r
		require.NoError(t, registered.Registered(roid, now))
		for _, unknown := range []TrademarkReportingState{"", "lost"} {
			registered.Reporting = unknown
			assert.ErrorIs(t, registered.Validate(), ErrInvalidTrademarkRecord)
		}

		// Registered without a domain, a domain without a registration,
		// and reported without a time or a time without a report.
		good := *r
		require.NoError(t, good.Registered(roid, now))
		require.NoError(t, good.Validate())
		noDomain := good
		noDomain.DomainRoID = ""
		assert.ErrorIs(t, noDomain.Validate(), ErrInvalidTrademarkRecord)
		badDomain := good
		badDomain.DomainRoID = "bad id"
		assert.ErrorIs(t, badDomain.Validate(), ErrInvalidTrademarkRecord)
		early := *r
		early.DomainRoID = roid
		assert.ErrorIs(t, early.Validate(), ErrInvalidTrademarkRecord)
		noTime := good
		noTime.Reporting = TrademarkReportingReported
		assert.ErrorIs(t, noTime.Validate(), ErrInvalidTrademarkRecord)
		stray := good
		stray.ReportedAt = &now
		assert.ErrorIs(t, stray.Validate(), ErrInvalidTrademarkRecord)
		require.NoError(t, good.Reported(now.Add(time.Hour)))
		require.NoError(t, good.Validate())
	})

	t.Run("a zero time is refused and leaves the record as it was", func(t *testing.T) {
		r, err := NewSunriseTrademarkRecord(mark, "brand.example", "registrar-1", &sunrise, now)
		require.NoError(t, err)
		assert.ErrorIs(t, r.Registered(roid, time.Time{}), ErrInvalidTrademarkRecord)
		assert.Nil(t, r.RegisteredAt)
		assert.Empty(t, r.DomainRoID)
		assert.Equal(t, TrademarkReportingWaiting, r.Reporting)
		require.NoError(t, r.Validate())
		require.NoError(t, r.Registered(roid, now), "the right time is still accepted")

		assert.ErrorIs(t, r.Reported(time.Time{}), ErrInvalidTrademarkRecord)
		assert.Nil(t, r.ReportedAt)
		assert.Equal(t, TrademarkReportingPending, r.Reporting)
		assert.True(t, r.ReportOverdueAt(now.Add(27*time.Hour)), "still due")
		require.NoError(t, r.Validate())
		require.NoError(t, r.Reported(now.Add(time.Hour)), "the right time is still accepted")
		require.NoError(t, r.Validate())
	})

	t.Run("a constructor returns nothing Validate would refuse", func(t *testing.T) {
		notice := ClaimsNotice{ID: "370d0b7c42", NotAfter: planDay(400), AcceptedAt: planDay(79)}
		for name, build := range map[string]func() (*TrademarkRecord, error){
			"no verification time": func() (*TrademarkRecord, error) {
				return NewSunriseTrademarkRecord(mark, "brand.example", "registrar-1", &sunrise, time.Time{})
			},
			"a mark with no validity": func() (*TrademarkRecord, error) {
				return NewSunriseTrademarkRecord(&SignedMark{ID: "0000001-65535"}, "brand.example", "registrar-1", &sunrise, now)
			},
			"a mark whose validity ends before it starts": func() (*TrademarkRecord, error) {
				return NewSunriseTrademarkRecord(&SignedMark{ID: "0000001-65535", NotBefore: planDay(300), NotAfter: planDay(-100)}, "brand.example", "registrar-1", &sunrise, now)
			},
			"a notice with no expiry": func() (*TrademarkRecord, error) {
				return NewClaimsTrademarkRecord(ClaimsNotice{ID: notice.ID, AcceptedAt: notice.AcceptedAt}, "brand.example", "registrar-1", &ga, now)
			},
			"a notice never accepted": func() (*TrademarkRecord, error) {
				return NewClaimsTrademarkRecord(ClaimsNotice{ID: notice.ID, NotAfter: notice.NotAfter}, "brand.example", "registrar-1", &ga, now)
			},
		} {
			r, err := build()
			assert.ErrorIs(t, err, ErrInvalidTrademarkRecord, name)
			assert.Nil(t, r, name)
		}
	})

	t.Run("evidence of the other kind is refused whole or in part", func(t *testing.T) {
		at := planDay(79)
		s, err := NewSunriseTrademarkRecord(mark, "brand.example", "registrar-1", &sunrise, now)
		require.NoError(t, err)
		for name, change := range map[string]func(*TrademarkRecord){
			"a notice expiry":     func(r *TrademarkRecord) { r.NoticeNotAfter = &at },
			"a notice acceptance": func(r *TrademarkRecord) { r.NoticeAcceptedAt = &at },
			"a zero mark time":    func(r *TrademarkRecord) { r.SMDNotAfter = &time.Time{} },
		} {
			c := *s
			change(&c)
			assert.ErrorIs(t, c.Validate(), ErrInvalidTrademarkRecord, name)
		}

		notice := ClaimsNotice{ID: "370d0b7c42", NotAfter: planDay(400), AcceptedAt: at}
		cl, err := NewClaimsTrademarkRecord(notice, "brand.example", "registrar-1", &ga, planDay(80))
		require.NoError(t, err)
		for name, change := range map[string]func(*TrademarkRecord){
			"a mark start":       func(r *TrademarkRecord) { r.SMDNotBefore = &at },
			"a mark end":         func(r *TrademarkRecord) { r.SMDNotAfter = &at },
			"a zero notice time": func(r *TrademarkRecord) { r.NoticeAcceptedAt = &time.Time{} },
		} {
			c := *cl
			change(&c)
			assert.ErrorIs(t, c.Validate(), ErrInvalidTrademarkRecord, name)
		}
	})
}

func TestTLD_SunriseSettlesFirst(t *testing.T) {
	tld := guideExample()
	sunrise, lrp, ga := &tld.Phases[0], &tld.Phases[1], &tld.Phases[3]
	registrar := &Registrar{GurID: 1234}
	during, after := planDay(10), planDay(35)

	assert.NoError(t, tld.SunriseSettledFor(sunrise, registrar, true, during), "the sunrise itself is never gated")
	assert.ErrorIs(t, tld.SunriseSettledFor(lrp, registrar, false, during), ErrSunriseUnsettled, "a first-come sunrise still open gates the rest")
	assert.ErrorIs(t, tld.SunriseSettledFor(ga, registrar, false, during), ErrSunriseUnsettled)
	assert.ErrorIs(t, tld.SunriseSettledFor(lrp, registrar, true, after), ErrSunriseUnsettled, "closed, with an application not final")
	assert.NoError(t, tld.SunriseSettledFor(lrp, registrar, false, after), "closed and settled")
	for _, gurID := range []int{9998, 9999} {
		assert.NoError(t, tld.SunriseSettledFor(lrp, &Registrar{GurID: gurID}, true, during), "the operator acting as registrar is exempt")
	}
	assert.ErrorIs(t, tld.SunriseSettledFor(lrp, nil, false, during), ErrSunriseUnsettled)

	noPlan := guideExample()
	noPlan.LaunchPlan = nil
	assert.NoError(t, noPlan.SunriseSettledFor(&noPlan.Phases[1], registrar, true, during), "a TLD with no plan is not gated")

	t.Run("the sunrise phases whose applications keep it unsettled", func(t *testing.T) {
		assert.Empty(t, tld.SunriseApplicationPhases(after), "a sunrise that registers at once holds none")
		byApplication := guideExample()
		byApplication.Phases[0].Launch.Model = RegistrationModelApplication
		assert.Empty(t, byApplication.SunriseApplicationPhases(planDay(0)), "not before it starts")
		assert.Equal(t, []ClIDType{"sunrise"}, byApplication.SunriseApplicationPhases(during))
		assert.Equal(t, []ClIDType{"sunrise"}, byApplication.SunriseApplicationPhases(after), "and still once it has closed")
		byApplication.LaunchPlan = nil
		assert.Empty(t, byApplication.SunriseApplicationPhases(after), "a TLD with no plan is not gated")
	})

	t.Run("an End-Date sunrise allocates nothing before it closes", func(t *testing.T) {
		endDate := guideExample()
		endDate.LaunchPlan.SunriseType = SunriseTypeEndDate
		s := &endDate.Phases[0]
		assert.ErrorIs(t, endDate.SunriseAllocatesAt(s, planDay(30)), ErrSunriseStillOpen)
		assert.NoError(t, endDate.SunriseAllocatesAt(s, planDay(31)), "the end is exclusive: closed at its end instant")
		assert.NoError(t, endDate.SunriseAllocatesAt(&endDate.Phases[1], planDay(32)), "another phase allocates as before")
		assert.NoError(t, tld.SunriseAllocatesAt(sunrise, planDay(10)), "a Start-Date sunrise may allocate while it runs")
		assert.NoError(t, noPlan.SunriseAllocatesAt(&noPlan.Phases[0], planDay(10)))
	})

	t.Run("the registrar's TMCH marker", func(t *testing.T) {
		assert.False(t, (&Registrar{}).TMCHTested())
		assert.True(t, (&Registrar{TMCHTestedAt: planDayPtr(1)}).TMCHTested())
		assert.False(t, registrar.IsOperatorActingAsRegistrar())
	})
}
