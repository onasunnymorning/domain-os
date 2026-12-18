package tmch

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/russellhaering/goxmldsig/etreeutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// smdSigner is a test Clearinghouse: a CA, a validator certificate it
// issued, and the trust data a registry would have fetched from it.
type smdSigner struct {
	caKey, validatorKey *rsa.PrivateKey
	ca, validator       *x509.Certificate
	trust               entities.SMDTrust
	now                 time.Time
}

func newSMDSigner(t *testing.T) *smdSigner {
	t.Helper()
	now := time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
	s := &smdSigner{now: now}
	var err error
	s.caKey, err = rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	s.validatorKey, err = rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	issue := func(tmpl, parent *x509.Certificate, pub *rsa.PublicKey) *x509.Certificate {
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, s.caKey)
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
	s.ca = issue(caTmpl, caTmpl, &s.caKey.PublicKey)
	s.validator = issue(&x509.Certificate{
		SerialNumber: big.NewInt(0xabc), Subject: pkix.Name{CommonName: "Test Validator"},
		NotBefore: now.AddDate(0, -6, 0), NotAfter: now.AddDate(0, 6, 0), KeyUsage: x509.KeyUsageDigitalSignature,
	}, s.ca, &s.validatorKey.PublicKey)

	bundle, err := entities.NewTMCHCertificates(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.ca.Raw}), "test", now)
	require.NoError(t, err)
	crlDER, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(24 * time.Hour)}, s.ca, s.caKey)
	require.NoError(t, err)
	crl, err := entities.NewTMVRevocationList(crlDER, bundle, "test", now)
	require.NoError(t, err)
	smdrl, err := entities.NewSMDRevocationList(entities.TMCHListVersion, now, []entities.SMDRevocation{{SMDID: "0000001-revoked", RevokedAt: now}}, "test", now)
	require.NoError(t, err)
	s.trust = entities.SMDTrust{Certificates: bundle, Revoked: crl, SMDRL: smdrl}
	return s
}

// smdOptions change how a test signed mark is written; the zero value is a
// mark as the Clearinghouse writes one.
type smdOptions struct {
	id             string // the <smd:id>
	labels         []string
	contentC14N    string // a canonicalization transform after the enveloped one
	signatureAlg   string
	digestAlg      string
	referenceURI   string
	noEnveloped    bool
	withIssuerCert bool // the CA's certificate beside the validator's
	signKeyInfo    bool // a second reference, to the signature\'s <KeyInfo>
	signWith       *rsa.PrivateKey
	// beforeSign changes the document before it is signed; afterSign
	// after, which is tampering.
	beforeSign, afterSign func(root *etree.Element)
}

const smdBody = `<smd:signedMark xmlns:smd="urn:ietf:params:xml:ns:signedMark-1.0" id="_smd-1">
  <smd:id>ID</smd:id>
  <smd:issuerInfo issuerID="65535"><smd:org>Test TMV</smd:org><smd:email>tmv@example.test</smd:email></smd:issuerInfo>
  <smd:notBefore>2026-09-01T00:00:00.000Z</smd:notBefore>
  <smd:notAfter>2027-09-01T00:00:00.000Z</smd:notAfter>
  <mark:mark xmlns:mark="urn:ietf:params:xml:ns:mark-1.0">
    <mark:trademark>
      <mark:id>000712423-65535</mark:id>
      <mark:markName>Test &amp; Validate</mark:markName>
      <mark:holder entitlement="owner"><mark:org>Example Corp</mark:org></mark:holder>
      <mark:jurisdiction>US</mark:jurisdiction>
      <mark:class>15</mark:class>
LABELS      <mark:goodsAndServices>guitars</mark:goodsAndServices>
      <mark:regNum>1234</mark:regNum>
      <mark:regDate>2012-12-31T23:00:00.000Z</mark:regDate>
    </mark:trademark>
  </mark:mark>
</smd:signedMark>`

// sign writes a signed mark document and signs it as a validator does: an
// enveloped signature over the <smd:signedMark>, by its id.
func (s *smdSigner) sign(t *testing.T, o smdOptions) []byte {
	t.Helper()
	if o.id == "" {
		o.id = "0000001761376042759136-65535"
	}
	if o.labels == nil {
		o.labels = []string{"test-validate", "testvalidate"}
	}
	if o.signatureAlg == "" {
		o.signatureAlg = algRSASHA256
	}
	if o.digestAlg == "" {
		o.digestAlg = algSHA256
	}
	if o.referenceURI == "" {
		o.referenceURI = "#_smd-1"
	}
	if o.signWith == nil {
		o.signWith = s.validatorKey
	}
	var labels strings.Builder
	for _, l := range o.labels {
		labels.WriteString("      <mark:label>" + l + "</mark:label>\n")
	}
	doc := etree.NewDocument()
	require.NoError(t, doc.ReadFromString(strings.NewReplacer("ID", o.id, "LABELS", labels.String()).Replace(smdBody)))
	root := doc.Root()
	if o.beforeSign != nil {
		o.beforeSign(root)
	}

	content := dsig.MakeC14N10RecCanonicalizer()
	if o.contentC14N == algExcC14N {
		content = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	}
	canonical, err := content.Canonicalize(root.Copy())
	require.NoError(t, err)
	digest := sha256.Sum256(canonical)

	sig := root.CreateElement("Signature")
	sig.CreateAttr("xmlns", nsDSig)
	info := sig.CreateElement("SignedInfo")
	info.CreateElement("CanonicalizationMethod").CreateAttr("Algorithm", algExcC14N)
	info.CreateElement("SignatureMethod").CreateAttr("Algorithm", o.signatureAlg)
	ref := info.CreateElement("Reference")
	ref.CreateAttr("URI", o.referenceURI)
	transforms := ref.CreateElement("Transforms")
	if !o.noEnveloped {
		transforms.CreateElement("Transform").CreateAttr("Algorithm", algEnveloped)
	}
	if o.contentC14N != "" {
		transforms.CreateElement("Transform").CreateAttr("Algorithm", o.contentC14N)
	}
	ref.CreateElement("DigestMethod").CreateAttr("Algorithm", o.digestAlg)
	ref.CreateElement("DigestValue").SetText(base64.StdEncoding.EncodeToString(digest[:]))

	// The rest of the signature, so that the key info can be signed too,
	// as the Clearinghouse does: a second reference, to its Id.
	valueEl := sig.CreateElement("SignatureValue")
	keyInfo := sig.CreateElement("KeyInfo")
	x509Data := keyInfo.CreateElement("X509Data")
	if o.withIssuerCert {
		x509Data.CreateElement("X509Certificate").SetText(base64.StdEncoding.EncodeToString(s.ca.Raw))
	}
	x509Data.CreateElement("X509Certificate").SetText(base64.StdEncoding.EncodeToString(s.validator.Raw))
	if o.signKeyInfo {
		keyInfo.CreateAttr("Id", "_key-1")
		kiCtx, err := etreeutils.NSBuildParentContext(keyInfo)
		require.NoError(t, err)
		kiDetached, err := etreeutils.NSDetatch(kiCtx, keyInfo)
		require.NoError(t, err)
		kiCanonical, err := dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("").Canonicalize(kiDetached)
		require.NoError(t, err)
		kiDigest := sha256.Sum256(kiCanonical)
		kiRef := info.CreateElement("Reference")
		kiRef.CreateAttr("URI", "#_key-1")
		kiRef.CreateElement("Transforms").CreateElement("Transform").CreateAttr("Algorithm", algExcC14N)
		kiRef.CreateElement("DigestMethod").CreateAttr("Algorithm", algSHA256)
		kiRef.CreateElement("DigestValue").SetText(base64.StdEncoding.EncodeToString(kiDigest[:]))
	}

	nsCtx, err := etreeutils.NSBuildParentContext(info)
	require.NoError(t, err)
	detached, err := etreeutils.NSDetatch(nsCtx, info)
	require.NoError(t, err)
	signedInfo, err := dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("").Canonicalize(detached)
	require.NoError(t, err)
	hashed := sha256.Sum256(signedInfo)
	value, err := rsa.SignPKCS1v15(rand.Reader, o.signWith, crypto.SHA256, hashed[:])
	require.NoError(t, err)
	valueEl.SetText(base64.StdEncoding.EncodeToString(value))

	if o.afterSign != nil {
		o.afterSign(root)
	}
	out, err := doc.WriteToBytes()
	require.NoError(t, err)
	return out
}

// encode is a document as an <smd:encodedSignedMark> carries it: base64,
// folded into lines and indented.
func encode(document []byte) string {
	b64 := base64.StdEncoding.EncodeToString(document)
	var out strings.Builder
	for len(b64) > 64 {
		out.WriteString("\n      " + b64[:64])
		b64 = b64[64:]
	}
	out.WriteString("\n      " + b64 + "\n    ")
	return out.String()
}

func find(root *etree.Element, tag string) *etree.Element { return root.FindElement(".//" + tag) }

func TestParseSignedMark(t *testing.T) {
	s := newSMDSigner(t)

	t.Run("a signed mark is read and passes the domain's eight steps", func(t *testing.T) {
		mark, err := ParseEncodedSignedMark(encode(s.sign(t, smdOptions{})))
		require.NoError(t, err)
		assert.Equal(t, "0000001761376042759136-65535", mark.ID)
		assert.Equal(t, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), mark.NotBefore)
		assert.Equal(t, time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC), mark.NotAfter)
		assert.Equal(t, []string{"test-validate", "testvalidate"}, mark.Labels)
		assert.True(t, mark.Certificate.Equal(s.validator))

		require.NoError(t, mark.Verify(s.trust, "test-validate", s.now))
		assert.ErrorIs(t, mark.Verify(s.trust, "other", s.now), entities.ErrSMDLabelMismatch)
		assert.ErrorIs(t, mark.Verify(s.trust, "test-validate", s.now.AddDate(1, 0, 0)), entities.ErrSMDCertificateNotValid)
	})

	t.Run("the forms a validator may write", func(t *testing.T) {
		for name, o := range map[string]smdOptions{
			"exclusive canonicalization of the content": {contentC14N: algExcC14N},
			"canonical XML 1.0 named as a transform":    {contentC14N: algC14N10},
			// Not the id: the lookup is of the attribute in no namespace.
			// Exclusive canonicalization leaves an unused declaration out,
			// so it may even be added after signing.
			"a namespace declared with the prefix id": {contentC14N: algExcC14N, afterSign: func(root *etree.Element) {
				root.Attr = append([]etree.Attr{{Space: "xmlns", Key: "id", Value: "urn:unused"}}, root.Attr...)
			}},
			"the issuer's certificate sent along":        {withIssuerCert: true},
			"the key info signed too, as ICANN's are":    {signKeyInfo: true},
			"labels in upper case are read in lower":     {labels: []string{"Test-Validate", " TESTVALIDATE "}},
			"a comment in the content, which is ignored": {beforeSign: func(root *etree.Element) { find(root, "mark:trademark").CreateComment("a note") }},
		} {
			mark, err := ParseSignedMark(s.sign(t, o))
			require.NoError(t, err, name)
			assert.NoError(t, mark.Verify(s.trust, "test-validate", s.now), name)
		}
	})

	t.Run("what was changed after signing does not verify", func(t *testing.T) {
		for name, o := range map[string]smdOptions{
			"a label added":         {afterSign: func(root *etree.Element) { find(root, "mark:trademark").CreateElement("mark:label").SetText("stolen") }},
			"a label changed":       {afterSign: func(root *etree.Element) { find(root, "mark:label").SetText("stolen") }},
			"the validity extended": {afterSign: func(root *etree.Element) { find(root, "smd:notAfter").SetText("2037-09-01T00:00:00.000Z") }},
			"the ID changed":        {afterSign: func(root *etree.Element) { find(root, "smd:id").SetText("0000009-65535") }},
			"the stated digest changed": {afterSign: func(root *etree.Element) {
				find(root, "DigestValue").SetText(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			}},
			"signed with another key": {signWith: s.caKey},
			"a signed key info changed": {signKeyInfo: true, afterSign: func(root *etree.Element) {
				find(root, "X509Data").CreateElement("X509Certificate").SetText(base64.StdEncoding.EncodeToString(s.ca.Raw))
			}},
		} {
			mark, err := ParseSignedMark(s.sign(t, o))
			require.NoError(t, err, name)
			assert.ErrorIs(t, mark.Verify(s.trust, "stolen", s.now), entities.ErrSMDSignatureInvalid, name)
			assert.ErrorIs(t, mark.Verify(s.trust, "test-validate", s.now), entities.ErrSMDSignatureInvalid, name)
		}
	})

	t.Run("a signature that does not cover the signed mark is refused", func(t *testing.T) {
		for name, o := range map[string]smdOptions{
			"it names another element":                                  {referenceURI: "#other"},
			"it names the whole document, which a wrapper could extend": {referenceURI: ""},
			"it is not enveloped":                                       {noEnveloped: true},
			"SHA-1 signature":                                           {signatureAlg: "http://www.w3.org/2000/09/xmldsig#rsa-sha1"},
			"SHA-1 digest":                                              {digestAlg: "http://www.w3.org/2000/09/xmldsig#sha1"},
			"an unknown transform":                                      {contentC14N: "http://www.w3.org/TR/1999/REC-xslt-19991116"},
			"a second signature":                                        {afterSign: func(root *etree.Element) { root.AddChild(find(root, "Signature").Copy()) }},
			"the signed mark referenced twice":                          {afterSign: func(root *etree.Element) { r := find(root, "Reference"); r.Parent().AddChild(r.Copy()) }},
			"a reference to something else": {afterSign: func(root *etree.Element) {
				r := find(root, "Reference").Copy()
				r.CreateAttr("URI", "#elsewhere")
				find(root, "SignedInfo").AddChild(r)
			}},
			"the key info referenced twice": {signKeyInfo: true, afterSign: func(root *etree.Element) {
				r := find(root, "Reference[2]")
				r.Parent().AddChild(r.Copy())
			}},
			"two canonicalization transforms": {afterSign: func(root *etree.Element) {
				find(root, "Transforms").CreateElement("Transform").CreateAttr("Algorithm", algExcC14N)
				find(root, "Transforms").CreateElement("Transform").CreateAttr("Algorithm", algC14N10)
			}},
			"the enveloped transform after the canonicalization": {afterSign: func(root *etree.Element) {
				find(root, "Transforms").CreateElement("Transform").CreateAttr("Algorithm", algEnveloped)
			}},
			"nested too deep": {afterSign: func(root *etree.Element) {
				el := find(root, "mark:trademark")
				for i := 0; i < maxSMDDepth; i++ {
					el = el.CreateElement("mark:wrapper")
				}
			}},
			"too many elements": {afterSign: func(root *etree.Element) {
				el := find(root, "mark:trademark")
				for i := 0; i < maxSMDElements; i++ {
					el.CreateElement("mark:filler")
				}
			}},
			"an enveloped transform on the key info": {signKeyInfo: true, afterSign: func(root *etree.Element) {
				find(root, "Reference[2]/Transforms").CreateElement("Transform").CreateAttr("Algorithm", algEnveloped)
			}},
			"the signature moved inside": {afterSign: func(root *etree.Element) {
				sig := find(root, "Signature")
				root.RemoveChild(sig)
				find(root, "mark:mark").AddChild(sig)
			}},
			"no certificate":                     {afterSign: func(root *etree.Element) { k := find(root, "X509Data"); k.Parent().RemoveChild(k) }},
			"a certificate that is not":          {afterSign: func(root *etree.Element) { find(root, "X509Certificate").SetText("AAAA") }},
			"two validator certificates":         {afterSign: func(root *etree.Element) { c := find(root, "X509Certificate"); c.Parent().AddChild(c.Copy()) }},
			"no signature value":                 {afterSign: func(root *etree.Element) { find(root, "SignatureValue").SetText("") }},
			"no id for the signature":            {afterSign: func(root *etree.Element) { root.RemoveAttr("id") }},
			"no labels":                          {labels: []string{}},
			"no smd:id":                          {afterSign: func(root *etree.Element) { root.RemoveChild(find(root, "smd:id")) }},
			"an empty smd:id":                    {afterSign: func(root *etree.Element) { find(root, "smd:id").SetText(" ") }},
			"no notAfter":                        {afterSign: func(root *etree.Element) { root.RemoveChild(find(root, "smd:notAfter")) }},
			"a notBefore that is no date":        {afterSign: func(root *etree.Element) { find(root, "smd:notBefore").SetText("yesterday") }},
			"two marks":                          {afterSign: func(root *etree.Element) { root.AddChild(find(root, "mark:mark").Copy()) }},
			"a signed mark of another namespace": {afterSign: func(root *etree.Element) { root.CreateAttr("xmlns:smd", "urn:example:not-a-signed-mark") }},
		} {
			o := o
			if name == "it names the whole document, which a wrapper could extend" {
				o.afterSign = func(root *etree.Element) { find(root, "Reference").CreateAttr("URI", "") }
			}
			_, err := ParseSignedMark(s.sign(t, o))
			assert.ErrorIs(t, err, entities.ErrSMDMalformed, name)
		}
	})

	t.Run("what is not a signed mark at all", func(t *testing.T) {
		good := s.sign(t, smdOptions{})
		for name, encoded := range map[string]string{
			"empty":                 "",
			"not base64":            "<smd:signedMark/>",
			"base64 of no XML":      base64.StdEncoding.EncodeToString([]byte("not xml")),
			"another document":      base64.StdEncoding.EncodeToString([]byte(`<epp xmlns="urn:ietf:params:xml:ns:epp-1.0"/>`)),
			"a document type":       base64.StdEncoding.EncodeToString(append([]byte(`<!DOCTYPE smd [<!ENTITY l "stolen">]>`), good...)),
			"larger than the limit": base64.StdEncoding.EncodeToString(append(good, make([]byte, maxSMDBytes)...)),
			"far too large to read": strings.Repeat("A", maxSMDEncoded+1),
		} {
			_, err := ParseEncodedSignedMark(encoded)
			assert.ErrorIs(t, err, entities.ErrSMDMalformed, name)
		}
	})

	t.Run("a comment cannot shorten what is read", func(t *testing.T) {
		// Comments are not signed, so one can be added to a signed mark.
		// Splitting a label or the ID with one must not change what is
		// read: the mark was signed for the whole text.
		split := func(tag string) func(root *etree.Element) {
			return func(root *etree.Element) {
				el := find(root, tag)
				whole := el.Text()
				el.SetText(whole[:4])
				el.CreateComment("cut here")
				el.CreateText(whole[4:])
			}
		}
		mark, err := ParseSignedMark(s.sign(t, smdOptions{afterSign: split("mark:label")}))
		require.NoError(t, err)
		assert.Equal(t, []string{"test-validate", "testvalidate"}, mark.Labels)
		require.NoError(t, mark.Verify(s.trust, "test-validate", s.now))
		assert.ErrorIs(t, mark.Verify(s.trust, "test", s.now), entities.ErrSMDLabelMismatch)

		mark, err = ParseSignedMark(s.sign(t, smdOptions{afterSign: split("smd:id")}))
		require.NoError(t, err)
		assert.Equal(t, "0000001761376042759136-65535", mark.ID)
		mark, err = ParseSignedMark(s.sign(t, smdOptions{afterSign: split("smd:notAfter")}))
		require.NoError(t, err)
		assert.Equal(t, time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC), mark.NotAfter)
	})

	t.Run("a time without a zone is UTC", func(t *testing.T) {
		mark, err := ParseSignedMark(s.sign(t, smdOptions{beforeSign: func(root *etree.Element) { find(root, "smd:notBefore").SetText("2026-09-01T00:00:00") }}))
		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), mark.NotBefore)
	})

	t.Run("the signature check needs an RSA certificate", func(t *testing.T) {
		mark, err := ParseSignedMark(s.sign(t, smdOptions{}))
		require.NoError(t, err)
		assert.NoError(t, mark.Signature.VerifySignature(s.validator))
		assert.Error(t, mark.Signature.VerifySignature(nil))
		assert.Error(t, mark.Signature.VerifySignature(s.ca), "another certificate's key")
	})
}

// TestParseSignedMark_RFC7848Example reads the signed mark printed in RFC
// 7848 §2.3, which ICANN's test Clearinghouse signed: a signature this code
// did not make. testdata/rfc7848-signed-mark.xml is that example with the
// RFC's page breaks and one-column margin removed, and nothing else changed.
//
// The signature over <SignedInfo> verifies with the certificate in the
// file, which is the half an implementation gets wrong: exclusive
// canonicalization and RSA with SHA-256, as the Clearinghouse does them.
// The content's digest does not match, and cannot: the RFC says the
// example's content was indented for print after it was signed. So the
// file as a whole is refused at step 5, as a mark changed after signing is.
func TestParseSignedMark_RFC7848Example(t *testing.T) {
	doc, err := os.ReadFile("testdata/rfc7848-signed-mark.xml")
	require.NoError(t, err)
	mark, err := ParseSignedMark(doc)
	require.NoError(t, err)
	assert.Equal(t, "0000001751376056503931-65535", mark.ID)
	assert.Equal(t, time.Date(2013, 8, 9, 13, 55, 3, 931000000, time.UTC), mark.NotBefore)
	assert.Equal(t, time.Date(2017, 7, 23, 22, 0, 0, 0, time.UTC), mark.NotAfter)
	assert.Len(t, mark.Labels, 10)
	assert.Contains(t, mark.Labels, "testandvalidate")
	assert.Equal(t, "Validator TMCH TEST CERT", mark.Certificate.Subject.CommonName)
	assert.Equal(t, "ICANN TMCH TEST CA", mark.Certificate.Issuer.CommonName)

	sig, ok := mark.Signature.(*smdSignature)
	require.True(t, ok)
	require.Error(t, sig.digestErr, "the printed content was re-indented after signing")
	assert.Error(t, mark.Signature.VerifySignature(mark.Certificate))
	// The validator's signature itself, over <SignedInfo> as this code
	// canonicalizes it.
	signedOnly := *sig
	signedOnly.digestErr = nil
	assert.NoError(t, signedOnly.VerifySignature(mark.Certificate), "ICANN's signature over <SignedInfo> verifies")
}

// TestParseSignedMark_ICANNTestRepository runs ICANN's own test signed
// marks (testdata/icann, see PROVENANCE.md) through the parser and the
// domain's eight steps, against the pilot Clearinghouse's CA certificate,
// certificate revocation list and SMD revocation list as ICANN published
// them. Each file is one outcome ICANN names: a good mark, a revoked mark, a
// mark whose signature is invalid, and a mark whose validator certificate
// was revoked. These are complete files this code did not write, so they
// prove the whole of the signature check, content digest included.
//
// The clock is fixed inside the validity of every file: the marks run to
// October 2027 and the revocation list to April 2027.
func TestParseSignedMark_ICANNTestRepository(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	read := func(name string) []byte {
		b, err := os.ReadFile("testdata/icann/" + name)
		require.NoError(t, err)
		return b
	}
	bundle, err := entities.NewTMCHCertificates(read("tmch_pilot.crt"), "testdata", now)
	require.NoError(t, err)
	crl, err := entities.NewTMVRevocationList(read("tmch_pilot.crl"), bundle, "testdata", now)
	require.NoError(t, err)
	require.Len(t, crl.Serials, 1, "the pilot CA has revoked one validator certificate")
	smdrl, err := ParseSMDRL(strings.NewReader(string(read("smd-test-revocation-22nov22-en.csv"))), "testdata", now)
	require.NoError(t, err)
	// The published test list is of November 2022 and a list that old
	// verifies nothing (entities.SMDRevocationListMaxAge): it stands here
	// for the day's list a registry would hold.
	smdrl.GeneratedAt = now.Add(-time.Hour)
	trust := entities.SMDTrust{Certificates: bundle, Revoked: crl, SMDRL: smdrl}

	// encoded is the base64 between the file's markers: what a registrar
	// puts in <smd:encodedSignedMark>.
	encoded := func(name string) string {
		file := string(read(name))
		_, rest, ok := strings.Cut(file, "-----BEGIN ENCODED SMD-----")
		require.True(t, ok, name)
		body, _, ok := strings.Cut(rest, "-----END ENCODED SMD-----")
		require.True(t, ok, name)
		return body
	}

	for _, tt := range []struct {
		file, id string
		want     error
	}{
		{"smd-active-22nov22-en.smd", "000000851669081693741-65535", nil},
		{"smd-revoked-22nov22-en.smd", "000000541669081776937-65535", entities.ErrSMDRevoked},
		{"smd-invalid-22nov22-en.smd", "000000871669081697634-65535", entities.ErrSMDSignatureInvalid},
		{"tmv-cert-revoked-22nov22-en.smd", "000000881669080980446-65535", entities.ErrSMDCertificateRevoked},
	} {
		t.Run(tt.file, func(t *testing.T) {
			mark, err := ParseEncodedSignedMark(encoded(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.id, mark.ID, "the ID in the file's own header")
			assert.Contains(t, mark.Labels, "test-validate")
			assert.Equal(t, time.Date(2027, 10, 1, 0, 0, 0, 0, time.UTC).Year(), mark.NotAfter.Year())

			err = mark.Verify(trust, "test-validate", now)
			if tt.want == nil {
				require.NoError(t, err)
				assert.ErrorIs(t, mark.Verify(trust, "not-a-label", now), entities.ErrSMDLabelMismatch)
				// Long before the mark runs out, the revocation list ICANN
				// published does: a registry that stopped refreshing it
				// admits nothing.
				assert.ErrorIs(t, mark.Verify(trust, "test-validate", crl.NextUpdate), entities.ErrTMVRevocationListExpired)
				return
			}
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

// TestParseSignedMark_OneDocumentElement: what stands beside the signed
// mark at the top of the file is not signed, and the reader would hand back
// the first element and say nothing of the rest.
func TestParseSignedMark_OneDocumentElement(t *testing.T) {
	s := newSMDSigner(t)
	good := s.sign(t, smdOptions{})
	_, err := ParseSignedMark(good)
	require.NoError(t, err)

	start := bytes.Index(good, []byte("<smd:signedMark"))
	require.GreaterOrEqual(t, start, 0)
	for name, document := range map[string][]byte{
		"a second element after it": append(append([]byte{}, good...), "<extra/>"...),
		"the signed mark twice":     append(append([]byte{}, good...), good[start:]...),
		"text after it":             append(append([]byte{}, good...), "trailing"...),
	} {
		_, err := ParseSignedMark(document)
		assert.ErrorIs(t, err, entities.ErrSMDMalformed, name)
	}
	// Not XML either: an attribute given twice, which the reader would
	// quietly reduce to one.
	open := []byte("<smd:signedMark ")
	twice := bytes.Replace(good, open, []byte(`<smd:signedMark id="_again" `), 1)
	require.NotEqual(t, good, twice)
	_, err = ParseSignedMark(twice)
	assert.ErrorIs(t, err, entities.ErrSMDMalformed, "the id attribute twice")

	var many strings.Builder
	for i := 0; i <= maxSMDAttributes; i++ {
		fmt.Fprintf(&many, `a%d="" `, i)
	}
	_, err = ParseSignedMark(bytes.Replace(good, open, []byte("<smd:signedMark "+many.String()), 1))
	assert.ErrorIs(t, err, entities.ErrSMDMalformed, "more attributes than a signed mark has")

	_, err = ParseSignedMark(append(append([]byte{}, good...), " \n<!-- a note -->\n"...))
	assert.NoError(t, err, "white space and a comment after it are no content")
}
