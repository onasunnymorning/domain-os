package services

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// fakePeerLinks keeps links in memory with the rules of the real table:
// one link per subject and peer, a file replacing its subjects' reviewed
// links.
type fakePeerLinks struct {
	links        map[entities.PeerLinkSubject]map[string]entities.PeerLink
	applications map[string]string
	contracted   map[string]bool
	replaces     int
	fail         error
}

func (f *fakePeerLinks) ReplaceReviewed(_ context.Context, subjects []entities.ReviewedPeerLinks) ([]entities.PeerLinksReplaced, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	f.replaces++
	if f.links == nil {
		f.links = map[entities.PeerLinkSubject]map[string]entities.PeerLink{}
	}
	var out []entities.PeerLinksReplaced
	for _, s := range subjects {
		r := entities.PeerLinksReplaced{Subject: s.Subject}
		stored := f.links[s.Subject]
		next := map[string]entities.PeerLink{}
		for _, l := range s.Links {
			if was, ok := stored[l.PeerTLD]; ok && was.Same(l) {
				r.Unchanged++
			} else {
				r.Stored++
			}
			next[l.PeerTLD] = l
		}
		for peer, was := range stored {
			if _, kept := next[peer]; kept {
				continue
			}
			if was.Origin == entities.PeerLinkReviewed {
				r.Removed++
			} else {
				next[peer] = was
			}
		}
		f.links[s.Subject] = next
		out = append(out, r)
	}
	return out, nil
}

func (f *fakePeerLinks) ListBySubject(_ context.Context, subject entities.PeerLinkSubject) ([]entities.PeerLink, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	var out []entities.PeerLink
	for _, peer := range []string{"accountant", "accountants", "fitness"} {
		if l, ok := f.links[subject][peer]; ok {
			out = append(out, l)
		}
	}
	return out, nil
}

func (f *fakePeerLinks) ApplicationStrings(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if name, ok := f.applications[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

func (f *fakePeerLinks) ContractedTLDs(_ context.Context, names []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, name := range names {
		if f.contracted[name] {
			out[name] = true
		}
	}
	return out, nil
}

var peerLinksNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// newPeerLinkService is the service as the admin API builds it, with the
// real parser.
func newPeerLinkService(repo *fakePeerLinks) *PeerLinkService {
	svc := NewPeerLinkService(repo, reference.ParsePeerLinkFile)
	svc.now = func() time.Time { return peerLinksNow }
	return svc
}

func peerPilot(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("../../infrastructure/reference/testdata/explore-peer-links-pilot.json")
	require.NoError(t, err)
	return body
}

// knownPeerLinks is a store whose reference data has the demonstration's
// application and peers.
func knownPeerLinks() *fakePeerLinks {
	return &fakePeerLinks{
		applications: map[string]string{"GEL2647T-T42189": "accounting"},
		contracted:   map[string]bool{"accountants": true, "accountant": true},
	}
}

func peerLinksFile(subjects string) []byte {
	return []byte(`{"format":"explore-peer-links/1","reviewedBy":"A. Reviewer","reviewedAt":"2026-12-21","subjects":[` + subjects + `]}`)
}

func TestPeerLinkService_UploadReviewed(t *testing.T) {
	ctx := context.Background()
	const pilot = "explore-peer-links-pilot.json"

	t.Run("the pilot file gives .accounting two peers with evidence and differences", func(t *testing.T) {
		repo := knownPeerLinks()
		svc := newPeerLinkService(repo)
		result, err := svc.UploadReviewed(ctx, pilot, peerPilot(t))
		require.NoError(t, err)
		assert.Equal(t, pilot, result.File)
		assert.Equal(t, 2, result.Stored)
		assert.Zero(t, result.Unchanged)
		assert.Zero(t, result.Removed)
		assert.Equal(t, []string{}, result.Notes, "the reference data knows the application and both peers")
		assert.Equal(t, time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), result.ReviewedAt)

		listed, err := svc.ListBySubject(ctx, "application", "GEL2647T-T42189")
		require.NoError(t, err)
		require.Len(t, listed.Links, 2)
		assert.Equal(t, "accountant", listed.Links[0].PeerTLD)
		assert.Equal(t, "accountants", listed.Links[1].PeerTLD)
		for _, l := range listed.Links {
			assert.NotEmpty(t, l.Evidence)
			assert.NotEmpty(t, l.Differences)
			assert.NotEmpty(t, l.Matching)
			assert.Equal(t, entities.PeerLinkReviewed, l.Origin)
			assert.Equal(t, entities.PeerLinkApproved, l.ReviewState)
		}
	})

	t.Run("the same file again changes nothing", func(t *testing.T) {
		svc := newPeerLinkService(knownPeerLinks())
		_, err := svc.UploadReviewed(ctx, pilot, peerPilot(t))
		require.NoError(t, err)
		result, err := svc.UploadReviewed(ctx, pilot, peerPilot(t))
		require.NoError(t, err)
		assert.Zero(t, result.Stored)
		assert.Equal(t, 2, result.Unchanged)
		assert.Zero(t, result.Removed)
	})

	t.Run("a file replaces the links of the subjects it names and leaves the others", func(t *testing.T) {
		repo := knownPeerLinks()
		svc := newPeerLinkService(repo)
		_, err := svc.UploadReviewed(ctx, pilot, peerPilot(t))
		require.NoError(t, err)
		result, err := svc.UploadReviewed(ctx, "gym.json", peerLinksFile(`{"kind":"string","id":"gym","peers":[{"tld":"fitness","matching":["m"],"evidence":"e"}]}`))
		require.NoError(t, err)
		assert.Equal(t, 1, result.Stored)
		assert.Equal(t, []string{"peer fitness is not a gTLD in the stored gtlds.json"}, result.Notes)

		accounting, err := svc.ListBySubject(ctx, "application", "GEL2647T-T42189")
		require.NoError(t, err)
		assert.Len(t, accounting.Links, 2, "a subject the second file does not name is left alone")

		result, err = svc.UploadReviewed(ctx, "accounting.json", peerLinksFile(`{"kind":"application","id":"GEL2647T-T42189","peers":[{"tld":"accountants","matching":["m"],"evidence":"e"}]}`))
		require.NoError(t, err)
		assert.Equal(t, 1, result.Stored)
		assert.Equal(t, 1, result.Removed)
		accounting, err = svc.ListBySubject(ctx, "application", "GEL2647T-T42189")
		require.NoError(t, err)
		require.Len(t, accounting.Links, 1)
		assert.Equal(t, "accountants", accounting.Links[0].PeerTLD)
	})

	t.Run("an application the reference data does not have is noted, not refused", func(t *testing.T) {
		repo := &fakePeerLinks{contracted: map[string]bool{"accountants": true}}
		result, err := newPeerLinkService(repo).UploadReviewed(ctx, pilot, peerPilot(t))
		require.NoError(t, err)
		assert.Equal(t, 2, result.Stored)
		assert.Equal(t, []string{
			"application GEL2647T-T42189 is not among the stored 2026 round applications",
			"peer accountant is not a gTLD in the stored gtlds.json",
		}, result.Notes)
	})

	t.Run("an application is not the peer of its own string", func(t *testing.T) {
		repo := &fakePeerLinks{applications: map[string]string{"GEL2647T-T42189": "accountants"}}
		result, err := newPeerLinkService(repo).UploadReviewed(ctx, pilot, peerPilot(t))
		require.ErrorIs(t, err, entities.ErrPeerLinkSelf)
		assert.ErrorIs(t, err, entities.ErrPeerLinkInvalid)
		assert.Contains(t, err.Error(), "GEL2647T-T42189")
		assert.Nil(t, result)
		assert.Zero(t, repo.replaces, "nothing is stored")
	})

	t.Run("an invalid link refuses the whole file, with the link named", func(t *testing.T) {
		repo := knownPeerLinks()
		body := peerLinksFile(`{"kind":"string","id":"gym","peers":[{"tld":"fitness","matching":["m"],"evidence":"e"},{"tld":"fit","matching":["m"]}]}`)
		_, err := newPeerLinkService(repo).UploadReviewed(ctx, "gym.json", body)
		require.ErrorIs(t, err, entities.ErrPeerLinkEvidenceMissing)
		assert.Contains(t, err.Error(), "subject 1, peer 2")
		assert.Zero(t, repo.replaces)
	})

	t.Run("a file that is not a peer file, and one too large", func(t *testing.T) {
		repo := knownPeerLinks()
		svc := newPeerLinkService(repo)
		_, err := svc.UploadReviewed(ctx, "export.csv", []byte("Priority,Primary String\r\n"))
		require.ErrorIs(t, err, entities.ErrReferenceMalformed)
		_, err = svc.UploadReviewed(ctx, "big.json", make([]byte, entities.PeerLinkFileUploadMax+1))
		require.ErrorIs(t, err, entities.ErrReferenceUploadLarge)
		assert.Zero(t, repo.replaces)
	})

	t.Run("a review dated after the upload is refused", func(t *testing.T) {
		svc := newPeerLinkService(knownPeerLinks())
		svc.now = func() time.Time { return time.Date(2026, 12, 20, 23, 0, 0, 0, time.UTC) }
		_, err := svc.UploadReviewed(ctx, pilot, peerPilot(t))
		require.ErrorIs(t, err, entities.ErrPeerLinkUnreviewed)
	})

	t.Run("a store that fails", func(t *testing.T) {
		repo := knownPeerLinks()
		repo.fail = errors.New("connection refused")
		_, err := newPeerLinkService(repo).UploadReviewed(ctx, pilot, peerPilot(t))
		require.ErrorIs(t, err, repo.fail)
		assert.NotErrorIs(t, err, entities.ErrPeerLinkInvalid)
	})
}

func TestPeerLinkService_ListBySubject(t *testing.T) {
	ctx := context.Background()
	svc := newPeerLinkService(knownPeerLinks())

	listed, err := svc.ListBySubject(ctx, "string", ".Accounting")
	require.NoError(t, err)
	assert.Equal(t, entities.PeerLinkSubject{Kind: entities.PeerLinkSubjectString, ID: "accounting"}, listed.Subject, "the subject is answered as it is stored")
	assert.Equal(t, []entities.PeerLink{}, listed.Links, "no link is an empty list, not null")

	_, err = svc.ListBySubject(ctx, "tld", "accounting")
	require.ErrorIs(t, err, entities.ErrPeerLinkInvalid)
	_, err = svc.ListBySubject(ctx, "application", "")
	require.ErrorIs(t, err, entities.ErrPeerLinkInvalid)
}
