package tmch

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"hash"
	"strings"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/russellhaering/goxmldsig/etreeutils"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Signed Mark Data files (RFC 7848 §2.3, ADR 0026 decision 7). A sunrise
// registration carries one as <smd:encodedSignedMark>: a <smd:signedMark>
// document, base64-encoded, whose enveloped XML signature a Trademark
// Validator made with a certificate ICANN's TMCH CA issued.
//
// This file is the adapter half of RFC 9361 §5.2.2: it reads the document
// (step 1) and holds what checking the signature needs (the mechanics of
// step 5). Whether the certificate is trusted, valid and unrevoked, whether
// the mark is in its validity and unrevoked, and whether it covers the
// label are the domain's to decide, in entities.SignedMark.Verify.
//
// What is read is what was signed. The signature has to cover the
// <smd:signedMark> element itself, by its id, and the ID, the validity and
// the labels are taken from that element and from nowhere else in the
// document, so content the validator did not sign cannot ride along.

const (
	nsSignedMark = "urn:ietf:params:xml:ns:signedMark-1.0"
	nsMark       = "urn:ietf:params:xml:ns:mark-1.0"
	nsDSig       = "http://www.w3.org/2000/09/xmldsig#"

	algEnveloped  = "http://www.w3.org/2000/09/xmldsig#enveloped-signature"
	algExcC14N    = "http://www.w3.org/2001/10/xml-exc-c14n#"
	algC14N10     = "http://www.w3.org/TR/2001/REC-xml-c14n-20010315"
	algRSASHA256  = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"
	algRSASHA512  = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha512"
	algSHA256     = "http://www.w3.org/2001/04/xmlenc#sha256"
	algSHA512     = "http://www.w3.org/2001/04/xmlenc#sha512"
	nsExcC14N     = algExcC14N
	maxSMDBytes   = 256 << 10
	maxSMDEncoded = maxSMDBytes/3*4 + 4096 // the base64 of maxSMDBytes, with room for line breaks

	// A signed mark is a flat document: ICANN's test marks are 7 elements
	// deep and under a hundred elements, and a mark with every label a
	// holder may have stays in the hundreds. The canonicalizers copy each
	// subtree at every level, so the work they do grows with depth times
	// size; these bounds keep a file that is only shaped to be expensive
	// from being canonicalized at all.
	maxSMDDepth    = 32
	maxSMDElements = 4096
	// Attributes and namespace declarations on one element. ICANN's test
	// marks have at most two; sorting them for canonicalization is
	// quadratic in their number.
	maxSMDAttributes = 16
)

// malformed wraps what was wrong with the file in the domain's refusal for
// step 1.
func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", entities.ErrSMDMalformed, fmt.Sprintf(format, args...))
}

// SignedMarkReader reads signed marks for the application layer: its
// port is the services' SignedMarkReader.
type SignedMarkReader struct{}

// ParseEncodedSignedMark is the package's ParseEncodedSignedMark.
func (SignedMarkReader) ParseEncodedSignedMark(encoded string) (*entities.SignedMark, error) {
	return ParseEncodedSignedMark(encoded)
}

// ParseEncodedSignedMark reads the content of an <smd:encodedSignedMark>:
// the base64 of a signed mark document, with any white space the XML
// carried. Anything that is not a signed mark is entities.ErrSMDMalformed.
func ParseEncodedSignedMark(encoded string) (*entities.SignedMark, error) {
	if len(encoded) > maxSMDEncoded {
		return nil, malformed("larger than %d bytes", maxSMDBytes)
	}
	// base64 in XML is folded into lines; the decoder takes none of that.
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		}
		return r
	}, encoded)
	doc, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return nil, malformed("not base64: %v", err)
	}
	return ParseSignedMark(doc)
}

// ParseSignedMark reads a <smd:signedMark> document.
func ParseSignedMark(document []byte) (*entities.SignedMark, error) {
	if len(document) > maxSMDBytes {
		return nil, malformed("larger than %d bytes", maxSMDBytes)
	}
	doc := etree.NewDocument()
	// The reader would drop a repeated attribute and keep the last; kept,
	// it is found and refused below, as the XML it is not.
	doc.ReadSettings.PreserveDuplicateAttrs = true
	if err := doc.ReadFromBytes(document); err != nil {
		return nil, malformed("not XML: %v", err)
	}
	// A signed mark declares no document type. One that does could define
	// entities, and what an entity expands to is not what the validator
	// saw.
	//
	// An XML document is one element. The reader takes several and hands
	// back the first, so a second one, or text beside it, is refused here:
	// what follows a signed mark is not signed.
	elements := 0
	for _, tok := range doc.Child {
		switch tok := tok.(type) {
		case *etree.Directive:
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(tok.Data)), "DOCTYPE") {
				return nil, malformed("a document type declaration")
			}
		case *etree.Element:
			elements++
		case *etree.CharData:
			if strings.TrimSpace(tok.Data) != "" {
				return nil, malformed("text outside the <signedMark>")
			}
		}
	}
	if elements != 1 {
		return nil, malformed("%d top-level elements, expected the one <signedMark>", elements)
	}
	root := doc.Root()
	if root == nil || root.Tag != "signedMark" || root.NamespaceURI() != nsSignedMark {
		return nil, malformed("the document is not a <signedMark> of %s", nsSignedMark)
	}
	if count := 0; !withinBounds(root, 1, &count) {
		return nil, malformed("nested deeper than %d elements, holding more than %d, or an element with more than %d attributes or one given twice",
			maxSMDDepth, maxSMDElements, maxSMDAttributes)
	}
	id := attr(root, "id", "")
	if id == "" {
		return nil, malformed("the <signedMark> has no id for its signature to name")
	}

	mark := &entities.SignedMark{}
	smdID, err := onlyChild(root, nsSignedMark, "id")
	if err != nil {
		return nil, err
	}
	if mark.ID = strings.TrimSpace(text(smdID)); mark.ID == "" {
		return nil, malformed("an empty <id>")
	}
	if mark.NotBefore, err = childTime(root, "notBefore"); err != nil {
		return nil, err
	}
	if mark.NotAfter, err = childTime(root, "notAfter"); err != nil {
		return nil, err
	}
	markEl, err := onlyChild(root, nsMark, "mark")
	if err != nil {
		return nil, err
	}
	// The labels of every trademark, treaty or statute and court entry of
	// the mark (RFC 7848 §2.2): each is a label the holder may register.
	for _, entry := range markEl.ChildElements() {
		if entry.NamespaceURI() != nsMark {
			continue
		}
		for _, l := range children(entry, nsMark, "label") {
			if label := strings.ToLower(strings.TrimSpace(text(l))); label != "" {
				mark.Labels = append(mark.Labels, label)
			}
		}
	}
	if len(mark.Labels) == 0 {
		return nil, malformed("the mark has no label")
	}

	sig, err := readSignature(root, id)
	if err != nil {
		return nil, err
	}
	mark.Certificate, mark.Signature = sig.certificate, sig
	return mark, nil
}

// withinBounds reports whether el, at this depth, and everything under it
// stay within maxSMDDepth, maxSMDElements and maxSMDAttributes, and no
// element carries an attribute twice: the same name in the same namespace,
// whatever the prefixes, or the same namespace declaration. It stops at the
// first excess.
func withinBounds(el *etree.Element, depth int, count *int) bool {
	if *count++; depth > maxSMDDepth || *count > maxSMDElements || len(el.Attr) > maxSMDAttributes {
		return false
	}
	for i := range el.Attr {
		for j := range el.Attr[:i] {
			if sameAttribute(&el.Attr[i], &el.Attr[j]) {
				return false
			}
		}
	}
	for _, child := range el.ChildElements() {
		if !withinBounds(child, depth+1, count) {
			return false
		}
	}
	return true
}

// sameAttribute reports whether two attributes of one element are the same
// attribute to XML: one expanded name. Namespace declarations are compared
// as written, since xmlns:a and xmlns:b may both name one namespace.
func sameAttribute(a, b *etree.Attr) bool {
	if a.Key != b.Key {
		return false
	}
	aDecl, bDecl := a.Space == "xmlns" || a.FullKey() == "xmlns", b.Space == "xmlns" || b.FullKey() == "xmlns"
	if aDecl || bDecl {
		return aDecl && bDecl && a.Space == b.Space
	}
	return a.Space == b.Space || a.NamespaceURI() == b.NamespaceURI()
}

// attr is the value of an element's attribute of this name in no namespace,
// which is where every attribute of a signed mark and its signature is.
// etree's own lookup by bare name takes the first of that local name in any
// namespace, xmlns:id before id.
func attr(el *etree.Element, name, dflt string) string {
	for _, a := range el.Attr {
		if a.Space == "" && a.Key == name {
			return a.Value
		}
	}
	return dflt
}

// text is an element's character data, whole: every run of it, across any
// comment that splits it. The signature is over the document without its
// comments, where <label>ab<!-- -->cd</label> is "abcd"; a reader that
// stopped at the comment would take "ab" from a mark signed for "abcd".
func text(el *etree.Element) string {
	var b strings.Builder
	for _, tok := range el.Child {
		if c, ok := tok.(*etree.CharData); ok {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

// children returns el's direct children named tag in namespace ns.
func children(el *etree.Element, ns, tag string) []*etree.Element {
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		if c.Tag == tag && c.NamespaceURI() == ns {
			out = append(out, c)
		}
	}
	return out
}

// onlyChild returns el's one direct child named tag in namespace ns.
func onlyChild(el *etree.Element, ns, tag string) (*etree.Element, error) {
	found := children(el, ns, tag)
	if len(found) != 1 {
		return nil, malformed("%d <%s> in <%s>, expected one", len(found), tag, el.Tag)
	}
	return found[0], nil
}

// childTime reads an xs:dateTime child of the signed mark. One without a
// time zone is read as UTC, which is what the Clearinghouse writes.
func childTime(root *etree.Element, tag string) (time.Time, error) {
	el, err := onlyChild(root, nsSignedMark, tag)
	if err != nil {
		return time.Time{}, err
	}
	text := strings.TrimSpace(text(el))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, text); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, malformed("<%s> %q is not a date and time", tag, text)
}

// smdSignature is a signed mark's XML signature, read and half checked: the
// digest of the signed content has been compared with the one the
// signature states, and what remains is to check the signature over that
// statement with a certificate's key. It is the entities.SignatureCheck of
// the mark it was read from.
type smdSignature struct {
	certificate *x509.Certificate
	// signedInfo is <SignedInfo> in canonical form: the bytes the
	// validator signed.
	signedInfo []byte
	value      []byte
	hash       crypto.Hash
	// digestErr is set when the signed mark's content does not have the
	// digest <SignedInfo> states: the content was changed after signing.
	digestErr error
}

// VerifySignature implements entities.SignatureCheck: the content has the
// digest the signature states, and the signature over that statement
// verifies with the key of cert.
func (s *smdSignature) VerifySignature(cert *x509.Certificate) error {
	if s.digestErr != nil {
		return s.digestErr
	}
	if cert == nil {
		return errors.New("no certificate to verify with")
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("the certificate's key is %T, and the signature is RSA", cert.PublicKey)
	}
	h := s.hash.New()
	h.Write(s.signedInfo)
	if err := rsa.VerifyPKCS1v15(key, s.hash, h.Sum(nil), s.value); err != nil {
		return fmt.Errorf("the signature does not verify with the certificate's key: %w", err)
	}
	return nil
}

// readSignature reads the one <Signature> of the signed mark, which must be
// its direct child and cover the element with this id, and checks the
// digest of everything it covers.
func readSignature(root *etree.Element, id string) (*smdSignature, error) {
	sigEl, err := onlyChild(root, nsDSig, "Signature")
	if err != nil {
		return nil, err
	}
	signedInfo, err := onlyChild(sigEl, nsDSig, "SignedInfo")
	if err != nil {
		return nil, err
	}
	sig := &smdSignature{}

	c14n, err := onlyChild(signedInfo, nsDSig, "CanonicalizationMethod")
	if err != nil {
		return nil, err
	}
	canonicalInfo, err := canonicalizer(c14n)
	if err != nil {
		return nil, err
	}
	method, err := onlyChild(signedInfo, nsDSig, "SignatureMethod")
	if err != nil {
		return nil, err
	}
	switch alg := attr(method, "Algorithm", ""); alg {
	case algRSASHA256:
		sig.hash = crypto.SHA256
	case algRSASHA512:
		sig.hash = crypto.SHA512
	default:
		// SHA-1 among them: a signature a collision could forge is none.
		return nil, malformed("signature method %q is not accepted", alg)
	}

	// The references say what the signature covers. One has to be the
	// signed mark itself, by its id: a signature over some other element of
	// the document says nothing about the mark read here. The Clearinghouse
	// also signs the signature's own <KeyInfo>, by its Id, so the
	// certificate cannot be swapped; that is the only other reference
	// accepted, and it is checked like the first.
	keyInfo, err := onlyChild(sigEl, nsDSig, "KeyInfo")
	if err != nil {
		return nil, err
	}
	covered, keyInfoCovered := false, false
	for _, ref := range children(signedInfo, nsDSig, "Reference") {
		uri := attr(ref, "URI", "")
		var content *etree.Element
		switch {
		case uri == "#"+id && !covered:
			covered = true
			// The signed mark without its signature: the
			// enveloped-signature transform, which must be there.
			content = root.Copy()
			for _, s := range children(content, nsDSig, "Signature") {
				content.RemoveChild(s)
			}
		case uri != "#"+id && uri == "#"+attr(keyInfo, "Id", "\x00") && !keyInfoCovered:
			keyInfoCovered = true
			nsCtx, err := etreeutils.NSBuildParentContext(keyInfo)
			if err != nil {
				return nil, malformed("namespaces of the key info: %v", err)
			}
			if content, err = etreeutils.NSDetatch(nsCtx, keyInfo); err != nil {
				return nil, malformed("namespaces of the key info: %v", err)
			}
		default:
			// A repeated reference among them: each one is canonicalized
			// and hashed, so repeats are work for nothing.
			return nil, malformed("the signature covers %q, which is neither the signed mark %q nor its own key info, or is covered twice", uri, "#"+id)
		}
		ok, err := referenceDigestMatches(ref, content, uri == "#"+id)
		if err != nil {
			return nil, err
		}
		if !ok && sig.digestErr == nil {
			sig.digestErr = fmt.Errorf("what the signature covers as %q does not have the digest it states", uri)
		}
	}
	if !covered {
		return nil, malformed("the signature does not cover the signed mark %q", "#"+id)
	}

	// <SignedInfo> as signed: canonicalized on its own, with the namespaces
	// in scope where it stands.
	nsCtx, err := etreeutils.NSBuildParentContext(signedInfo)
	if err != nil {
		return nil, malformed("namespaces of the signature: %v", err)
	}
	detached, err := etreeutils.NSDetatch(nsCtx, signedInfo)
	if err != nil {
		return nil, malformed("namespaces of the signature: %v", err)
	}
	if sig.signedInfo, err = canonicalInfo.Canonicalize(detached); err != nil {
		return nil, malformed("the signature does not canonicalize: %v", err)
	}
	if sig.value, err = base64Child(sigEl, "SignatureValue"); err != nil {
		return nil, err
	}

	if sig.certificate, err = signingCertificate(keyInfo); err != nil {
		return nil, err
	}
	return sig, nil
}

// referenceDigestMatches applies a <Reference>'s transforms to content and
// reports whether the result has the digest the reference states. The
// content is canonicalized as the one canonicalization transform says, by
// default as Canonical XML 1.0 without comments (XML Signature §4.4.3.2).
// The reference to the signed mark must name the enveloped-signature
// transform, which the caller has applied; no other reference may.
//
// The chain accepted is the one the Clearinghouse writes: the enveloped
// transform if any, then at most one canonicalization. A longer chain would
// have to be applied step by step, each to the octets of the one before;
// rather than apply only its last step and get a digest the signer did not,
// it is refused.
func referenceDigestMatches(ref, content *etree.Element, enveloped bool) (bool, error) {
	canonical := dsig.MakeC14N10RecCanonicalizer()
	sawEnveloped, sawCanonical := false, false
	transforms := children(ref, nsDSig, "Transforms")
	if len(transforms) > 1 {
		return false, malformed("%d <Transforms> in a <Reference>", len(transforms))
	}
	for _, list := range transforms {
		for _, tr := range children(list, nsDSig, "Transform") {
			if attr(tr, "Algorithm", "") == algEnveloped {
				if sawEnveloped || sawCanonical {
					return false, malformed("the enveloped-signature transform is not the one first transform")
				}
				sawEnveloped = true
				continue
			}
			if sawCanonical {
				return false, malformed("more than one canonicalization transform in a <Reference>")
			}
			sawCanonical = true
			var err error
			if canonical, err = canonicalizer(tr); err != nil {
				return false, err
			}
		}
	}
	if sawEnveloped != enveloped {
		if enveloped {
			return false, malformed("the signature is not an enveloped signature")
		}
		return false, malformed("an enveloped-signature transform on what does not hold the signature")
	}
	digestMethod, err := onlyChild(ref, nsDSig, "DigestMethod")
	if err != nil {
		return false, err
	}
	var digest hash.Hash
	switch alg := attr(digestMethod, "Algorithm", ""); alg {
	case algSHA256:
		digest = sha256.New()
	case algSHA512:
		digest = sha512.New()
	default:
		return false, malformed("digest method %q is not accepted", alg)
	}
	stated, err := base64Child(ref, "DigestValue")
	if err != nil {
		return false, err
	}
	bytes, err := canonical.Canonicalize(content)
	if err != nil {
		return false, malformed("what the signature covers does not canonicalize: %v", err)
	}
	digest.Write(bytes)
	return subtle.ConstantTimeCompare(digest.Sum(nil), stated) == 1, nil
}

// canonicalizer is the canonicalization an element's Algorithm names: the
// two a signed mark is written with (RFC 7848 §2.3 examples use exclusive
// canonicalization; the default without one is Canonical XML 1.0).
func canonicalizer(el *etree.Element) (dsig.Canonicalizer, error) {
	switch alg := attr(el, "Algorithm", ""); alg {
	case algExcC14N:
		prefixes := ""
		for _, inc := range children(el, nsExcC14N, "InclusiveNamespaces") {
			prefixes = attr(inc, "PrefixList", "")
		}
		return dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList(prefixes), nil
	case algC14N10:
		return dsig.MakeC14N10RecCanonicalizer(), nil
	default:
		return nil, malformed("canonicalization or transform %q is not accepted", alg)
	}
}

// base64Child decodes the one <tag> child of el.
func base64Child(el *etree.Element, tag string) ([]byte, error) {
	child, err := onlyChild(el, nsDSig, tag)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(string(bytes.Join(bytes.Fields([]byte(text(child))), nil)))
	if err != nil || len(raw) == 0 {
		return nil, malformed("<%s> is not base64", tag)
	}
	return raw, nil
}

// signingCertificate is the validator's certificate from the signature's
// key info: the end-entity certificate among those given. A validator may
// send its issuer along; the issuer the registry trusts is the one in its
// own TMCH CA bundle, never one a file brought.
func signingCertificate(keyInfo *etree.Element) (*x509.Certificate, error) {
	var leaf *x509.Certificate
	for _, data := range children(keyInfo, nsDSig, "X509Data") {
		for _, el := range children(data, nsDSig, "X509Certificate") {
			der, err := base64.StdEncoding.DecodeString(string(bytes.Join(bytes.Fields([]byte(text(el))), nil)))
			if err != nil {
				return nil, malformed("the certificate is not base64")
			}
			cert, err := x509.ParseCertificate(der)
			if err != nil {
				return nil, malformed("the certificate does not parse: %v", err)
			}
			if cert.IsCA {
				continue
			}
			if leaf != nil {
				return nil, malformed("more than one signing certificate")
			}
			leaf = cert
		}
	}
	if leaf == nil {
		return nil, malformed("no signing certificate")
	}
	return leaf, nil
}
