// Package tmchtest is a test Clearinghouse for tests outside package tmch:
// it issues a CA and a validator certificate, signs marks as a validator
// does, and serves the trust data a registry would have fetched from it.
// Nothing but tests imports it.
package tmchtest

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/russellhaering/goxmldsig/etreeutils"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

const (
	nsDSig       = "http://www.w3.org/2000/09/xmldsig#"
	algExcC14N   = "http://www.w3.org/2001/10/xml-exc-c14n#"
	algEnveloped = "http://www.w3.org/2000/09/xmldsig#enveloped-signature"
	algRSASHA256 = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"
	algSHA256    = "http://www.w3.org/2001/04/xmlenc#sha256"
)

// Clearinghouse signs marks and is the stored trust data they verify
// against (the services' SMDTrustSource). Its certificates and lists are
// valid around the time it was made at.
type Clearinghouse struct {
	validatorKey *rsa.PrivateKey
	validator    *x509.Certificate
	certificates *entities.TMCHCertificates
	crl          *entities.TMVRevocationList
	madeAt       time.Time

	// Revoked are the IDs on the SMD revocation list.
	Revoked map[string]bool
	// NeverFetched says no SMD revocation list was ever stored.
	NeverFetched bool
	// ListGeneratedAt is when the stored SMD revocation list was
	// generated; zero is the Clearinghouse's own time.
	ListGeneratedAt time.Time
}

// New makes a Clearinghouse whose certificates are valid at now.
func New(t testing.TB, now time.Time) *Clearinghouse {
	t.Helper()
	now = now.UTC()
	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	validatorKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	issue := func(tmpl, parent *x509.Certificate, pub *rsa.PublicKey) *x509.Certificate {
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, caKey)
		require.NoError(t, err)
		cert, err := x509.ParseCertificate(der)
		require.NoError(t, err)
		return cert
	}
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test TMCH CA"},
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(5, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, SubjectKeyId: []byte{1, 2, 3, 4},
	}
	ca := issue(caTmpl, caTmpl, &caKey.PublicKey)
	c := &Clearinghouse{validatorKey: validatorKey, madeAt: now, Revoked: map[string]bool{}}
	c.validator = issue(&x509.Certificate{
		SerialNumber: big.NewInt(0xabc), Subject: pkix.Name{CommonName: "Test Validator"},
		NotBefore: now.AddDate(0, -6, 0), NotAfter: now.AddDate(0, 6, 0), KeyUsage: x509.KeyUsageDigitalSignature,
	}, ca, &validatorKey.PublicKey)

	c.certificates, err = entities.NewTMCHCertificates(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), "test", now)
	require.NoError(t, err)
	crlDER, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(30 * 24 * time.Hour)}, ca, caKey)
	require.NoError(t, err)
	c.crl, err = entities.NewTMVRevocationList(crlDER, c.certificates, "test", now)
	require.NoError(t, err)
	return c
}

var (
	sharedOnce sync.Once
	shared     *Clearinghouse
)

// Shared returns a Clearinghouse over keys made once per test binary, at
// the time of the first call: generating them is the slow part, and a
// test server is started hundreds of times. Each call returns its own
// copy, so one test's revocations are not another's.
func Shared(t testing.TB) *Clearinghouse {
	t.Helper()
	sharedOnce.Do(func() { shared = New(t, time.Now()) })
	require.NotNil(t, shared, "the shared test Clearinghouse could not be made")
	c := *shared
	c.Revoked = map[string]bool{}
	return &c
}

// GetCertificates is the stored CA bundle.
func (c *Clearinghouse) GetCertificates(context.Context) (*entities.TMCHCertificates, error) {
	return c.certificates, nil
}

// GetCRL is the stored certificate revocation list.
func (c *Clearinghouse) GetCRL(context.Context) (*entities.TMVRevocationList, error) {
	return c.crl, nil
}

// IsSMDRevoked reports whether the ID is in Revoked.
func (c *Clearinghouse) IsSMDRevoked(_ context.Context, smdID string) (bool, error) {
	return c.Revoked[smdID], nil
}

// Status reports the SMD revocation list as fetched, unless NeverFetched.
func (c *Clearinghouse) Status(context.Context) (*entities.TMCHStatus, error) {
	status := &entities.TMCHStatus{}
	if !c.NeverFetched {
		generated := c.ListGeneratedAt
		if generated.IsZero() {
			generated = c.madeAt
		}
		status.SMDRL = &entities.TMCHSetStatus{Set: entities.TMCHSetSMDRL, GeneratedAt: generated, FetchedAt: c.madeAt, Source: "test"}
	}
	return status, nil
}

// Sign returns a signed mark with this ID for the labels, valid for a year
// around the Clearinghouse's time, as an <smd:encodedSignedMark> carries
// it: the base64 of the file, folded into lines.
func (c *Clearinghouse) Sign(t testing.TB, id string, labels ...string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<smd:signedMark xmlns:smd="urn:ietf:params:xml:ns:signedMark-1.0" id="_smd-1"><smd:id>` + id + `</smd:id>`)
	b.WriteString(`<smd:issuerInfo issuerID="65535"><smd:org>Test TMV</smd:org><smd:email>tmv@example.test</smd:email></smd:issuerInfo>`)
	b.WriteString(`<smd:notBefore>` + c.madeAt.AddDate(0, -3, 0).Format(time.RFC3339) + `</smd:notBefore>`)
	b.WriteString(`<smd:notAfter>` + c.madeAt.AddDate(0, 9, 0).Format(time.RFC3339) + `</smd:notAfter>`)
	b.WriteString(`<mark:mark xmlns:mark="urn:ietf:params:xml:ns:mark-1.0"><mark:trademark><mark:id>000712423-65535</mark:id><mark:markName>Test</mark:markName>`)
	for _, l := range labels {
		b.WriteString(`<mark:label>` + l + `</mark:label>`)
	}
	b.WriteString(`</mark:trademark></mark:mark></smd:signedMark>`)
	doc := etree.NewDocument()
	require.NoError(t, doc.ReadFromString(b.String()))
	root := doc.Root()

	exclusive := dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	canonical, err := exclusive.Canonicalize(root.Copy())
	require.NoError(t, err)
	digest := sha256.Sum256(canonical)

	sig := root.CreateElement("Signature")
	sig.CreateAttr("xmlns", nsDSig)
	info := sig.CreateElement("SignedInfo")
	info.CreateElement("CanonicalizationMethod").CreateAttr("Algorithm", algExcC14N)
	info.CreateElement("SignatureMethod").CreateAttr("Algorithm", algRSASHA256)
	ref := info.CreateElement("Reference")
	ref.CreateAttr("URI", "#_smd-1")
	transforms := ref.CreateElement("Transforms")
	transforms.CreateElement("Transform").CreateAttr("Algorithm", algEnveloped)
	transforms.CreateElement("Transform").CreateAttr("Algorithm", algExcC14N)
	ref.CreateElement("DigestMethod").CreateAttr("Algorithm", algSHA256)
	ref.CreateElement("DigestValue").SetText(base64.StdEncoding.EncodeToString(digest[:]))

	nsCtx, err := etreeutils.NSBuildParentContext(info)
	require.NoError(t, err)
	detached, err := etreeutils.NSDetatch(nsCtx, info)
	require.NoError(t, err)
	signedInfo, err := exclusive.Canonicalize(detached)
	require.NoError(t, err)
	hashed := sha256.Sum256(signedInfo)
	value, err := rsa.SignPKCS1v15(rand.Reader, c.validatorKey, crypto.SHA256, hashed[:])
	require.NoError(t, err)
	sig.CreateElement("SignatureValue").SetText(base64.StdEncoding.EncodeToString(value))
	sig.CreateElement("KeyInfo").CreateElement("X509Data").CreateElement("X509Certificate").SetText(base64.StdEncoding.EncodeToString(c.validator.Raw))

	out, err := doc.WriteToBytes()
	require.NoError(t, err)
	encoded := base64.StdEncoding.EncodeToString(out)
	var folded strings.Builder
	for len(encoded) > 76 {
		folded.WriteString(encoded[:76] + "\n")
		encoded = encoded[76:]
	}
	folded.WriteString(encoded)
	return folded.String()
}
