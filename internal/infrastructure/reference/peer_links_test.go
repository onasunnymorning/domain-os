package reference

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var peerFileNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func peerPilotFile(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/explore-peer-links-pilot.json")
	require.NoError(t, err)
	return body
}

// peerFile is a file with one subject, application APP-1, and the peers
// given as JSON objects.
func peerFile(peers ...string) []byte {
	return []byte(`{"format":"explore-peer-links/1","reviewedBy":"A. Reviewer","reviewedAt":"2026-12-21",
"subjects":[{"kind":"application","id":"APP-1","peers":[` + strings.Join(peers, ",") + `]}]}`)
}

const peerOK = `{"tld":"accountants","matching":["m"],"differences":["d"],"evidence":"e"}`

// The pilot file is the ticket's acceptance: .accounting has two peers,
// each with evidence and differences.
func TestParsePeerLinkFile_Pilot(t *testing.T) {
	file, err := ParsePeerLinkFile(peerPilotFile(t), peerFileNow)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), file.ReviewedAt)
	assert.Contains(t, file.ReviewedBy, "decision D2")
	require.Len(t, file.Subjects, 1)
	accounting := file.Subjects[0]
	assert.Equal(t, entities.PeerLinkSubject{Kind: entities.PeerLinkSubjectApplication, ID: "GEL2647T-T42189"}, accounting.Subject)
	require.Len(t, accounting.Links, 2)
	assert.Equal(t, "accountant", accounting.Links[0].PeerTLD)
	assert.Equal(t, "accountants", accounting.Links[1].PeerTLD)
	for _, l := range accounting.Links {
		assert.Equal(t, entities.PeerLinkReviewed, l.Origin)
		assert.Equal(t, entities.PeerLinkApproved, l.ReviewState)
		assert.NotEmpty(t, l.Matching)
		assert.NotEmpty(t, l.Differences)
		assert.Contains(t, l.Evidence, "gtlds.json")
		// The registration policy of the peers was never read. The file
		// may say so; it may not claim it as something that matches.
		assert.Contains(t, l.Evidence, "Not checked: the registry's registration policy")
		for _, m := range l.Matching {
			assert.NotContains(t, strings.ToLower(m), "registration", "peer %s", l.PeerTLD)
			assert.NotContains(t, strings.ToLower(m), "open", "peer %s", l.PeerTLD)
		}
	}
}

func TestParsePeerLinkFile(t *testing.T) {
	t.Run("the state is approved unless the file says rejected, and the review is the file's", func(t *testing.T) {
		file, err := ParsePeerLinkFile(peerFile(peerOK, `{"tld":"bank","state":"rejected","evidence":"A regulated sector."}`), peerFileNow)
		require.NoError(t, err)
		links := file.Subjects[0].Links
		require.Len(t, links, 2)
		assert.Equal(t, entities.PeerLinkApproved, links[0].ReviewState)
		assert.Equal(t, entities.PeerLinkRejected, links[1].ReviewState)
		for _, l := range links {
			assert.Equal(t, "A. Reviewer", l.ReviewedBy)
			require.NotNil(t, l.ReviewedAt)
			assert.Equal(t, file.ReviewedAt, *l.ReviewedAt)
		}
	})

	t.Run("a byte order mark, a time with a zone and a subject without peers are read", func(t *testing.T) {
		body := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"format":"explore-peer-links/1","reviewedBy":"A. Reviewer","reviewedAt":"2026-12-21T10:00:00+01:00",
"subjects":[{"kind":"string","id":".GYM","peers":[]}]}`)...)
		file, err := ParsePeerLinkFile(body, peerFileNow)
		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), file.ReviewedAt)
		assert.Equal(t, entities.PeerLinkSubject{Kind: entities.PeerLinkSubjectString, ID: "gym"}, file.Subjects[0].Subject)
		assert.Empty(t, file.Subjects[0].Links)
	})

	t.Run("a date that has begun east of UTC is today, not the future", func(t *testing.T) {
		// 12:00 UTC on the 21st is 01:00 on the 22nd in Auckland.
		body := `{"format":"explore-peer-links/1","reviewedBy":"A. Reviewer","reviewedAt":"2026-12-22","subjects":[{"kind":"string","id":"gym","peers":[]}]}`
		file, err := ParsePeerLinkFile([]byte(body), peerFileNow)
		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), file.ReviewedAt)
		_, err = ParsePeerLinkFile([]byte(body), peerFileNow.Add(-3*time.Hour))
		require.ErrorIs(t, err, entities.ErrPeerLinkUnreviewed, "at 09:00 UTC the 22nd has begun nowhere")
	})

	t.Run("a file over the limit", func(t *testing.T) {
		_, err := ParsePeerLinkFile(make([]byte, entities.PeerLinkFileUploadMax+1), peerFileNow)
		require.ErrorIs(t, err, entities.ErrReferenceUploadLarge)
	})

	malformed := map[string]string{
		"not JSON":                  `subject,peer`,
		"not UTF-8":                 "{\"format\":\"\xff\"}",
		"another format":            `{"format":"explore-peer-links/2","reviewedBy":"A","reviewedAt":"2026-12-21","subjects":[]}`,
		"no format":                 `{"reviewedBy":"A","reviewedAt":"2026-12-21","subjects":[]}`,
		"a misspelt field":          string(peerFile(`{"tld":"accountants","matching":["m"],"diferences":["d"],"evidence":"e"}`)),
		"text after the file":       string(peerFile(peerOK)) + `{}`,
		"a list as evidence":        string(peerFile(`{"tld":"accountants","matching":["m"],"evidence":["e"]}`)),
		"a subject without peers":   `{"format":"explore-peer-links/1","reviewedBy":"A","reviewedAt":"2026-12-21","subjects":[{"kind":"application","id":"APP-1"}]}`,
		"a subject with null peers": `{"format":"explore-peer-links/1","reviewedBy":"A","reviewedAt":"2026-12-21","subjects":[{"kind":"application","id":"APP-1","peers":null}]}`,
	}
	for name, body := range malformed {
		t.Run(name, func(t *testing.T) {
			_, err := ParsePeerLinkFile([]byte(body), peerFileNow)
			require.ErrorIs(t, err, entities.ErrReferenceMalformed)
		})
	}

	header := func(by, at, subjects string) string {
		return `{"format":"explore-peer-links/1","reviewedBy":"` + by + `","reviewedAt":"` + at + `","subjects":[` + subjects + `]}`
	}
	subject := `{"kind":"application","id":"APP-1","peers":[` + peerOK + `]}`
	invalid := map[string]struct {
		body  string
		want  error
		names string
	}{
		"no reviewer":                  {header(" ", "2026-12-21", subject), entities.ErrPeerLinkUnreviewed, "reviewedBy"},
		"no time of review":            {header("A", "", subject), entities.ErrPeerLinkUnreviewed, "reviewedAt"},
		"a time that is not one":       {header("A", "21/12/2026", subject), entities.ErrPeerLinkUnreviewed, "reviewedAt"},
		"a review in the future":       {header("A", "2026-12-23", subject), entities.ErrPeerLinkUnreviewed, "future"},
		"a time in the future":         {header("A", "2026-12-21T12:00:01Z", subject), entities.ErrPeerLinkUnreviewed, "future"},
		"no subject":                   {header("A", "2026-12-21", ""), entities.ErrPeerLinkSubjectInvalid, "no subject"},
		"an unknown kind":              {header("A", "2026-12-21", subject+`,{"kind":"tld","id":"gym","peers":[]}`), entities.ErrPeerLinkSubjectInvalid, "subject 2"},
		"a subject twice":              {header("A", "2026-12-21", subject+`,{"kind":"application","id":" APP-1","peers":[]}`), entities.ErrPeerLinkDuplicate, "APP-1"},
		"a peer twice":                 {string(peerFile(peerOK, `{"tld":".Accountants","matching":["m"],"evidence":"e"}`)), entities.ErrPeerLinkDuplicate, "subject 1"},
		"no evidence":                  {string(peerFile(peerOK, `{"tld":"accountant","matching":["m"]}`)), entities.ErrPeerLinkEvidenceMissing, "subject 1, peer 2"},
		"nothing that matches":         {string(peerFile(peerOK, peerOK[:0]+`{"tld":"accountant","differences":["d"],"evidence":"e"}`)), entities.ErrPeerLinkAttributeInvalid, "subject 1, peer 2"},
		"pending in a reviewed file":   {string(peerFile(`{"tld":"accountant","state":"pending","matching":["m"],"evidence":"e"}`)), entities.ErrPeerLinkReviewStateInvalid, "subject 1, peer 1"},
		"a peer that is not a TLD":     {string(peerFile(`{"tld":"accountant.example","matching":["m"],"evidence":"e"}`)), entities.ErrPeerLinkPeerInvalid, "subject 1, peer 1"},
		"a string as its own peer":     {header("A", "2026-12-21", `{"kind":"string","id":"gym","peers":[{"tld":"GYM","matching":["m"],"evidence":"e"}]}`), entities.ErrPeerLinkSelf, "subject 1, peer 1"},
		"one bad link among good ones": {header("A", "2026-12-21", subject+`,{"kind":"string","id":"gym","peers":[{"tld":"fitness","matching":["m"],"evidence":"e"},{"tld":"fit","matching":[""],"evidence":"e"}]}`), entities.ErrPeerLinkAttributeInvalid, "subject 2, peer 2"},
	}
	for name, c := range invalid {
		t.Run(name, func(t *testing.T) {
			file, err := ParsePeerLinkFile([]byte(c.body), peerFileNow)
			require.ErrorIs(t, err, c.want)
			assert.ErrorIs(t, err, entities.ErrPeerLinkInvalid)
			assert.Contains(t, err.Error(), c.names, "the refusal names where")
			assert.Nil(t, file, "the whole file is refused")
		})
	}
}
