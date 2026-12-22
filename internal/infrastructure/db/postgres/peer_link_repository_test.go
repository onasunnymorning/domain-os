package postgres

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var peerLinkReviewedAt = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

func peerSubject(t *testing.T, kind, id string) entities.PeerLinkSubject {
	t.Helper()
	s, err := entities.NewPeerLinkSubject(kind, id)
	require.NoError(t, err)
	return s
}

// reviewedPeers is what a file says of one subject: an approved link to
// each peer, with evidence that tells the files apart.
func reviewedPeers(t *testing.T, subject entities.PeerLinkSubject, evidence string, peers ...string) entities.ReviewedPeerLinks {
	t.Helper()
	links := make([]entities.PeerLink, 0, len(peers))
	for _, peer := range peers {
		l, err := entities.NewReviewedPeerLink(subject, peer, []string{"Same profession"}, []string{"Another operator"}, evidence,
			entities.PeerLinkReview{State: entities.PeerLinkApproved, By: "A. Reviewer", At: peerLinkReviewedAt})
		require.NoError(t, err)
		links = append(links, l)
	}
	set, err := entities.NewReviewedPeerLinks(subject, links)
	require.NoError(t, err)
	return set
}

func peersOf(links []entities.PeerLink) []string {
	out := make([]string, 0, len(links))
	for _, l := range links {
		out = append(out, l.PeerTLD)
	}
	return out
}

// TestPeerLinkRepository runs against the migrated test database, inside a
// transaction that is rolled back.
func TestPeerLinkRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewPeerLinkRepository(tx)
	require.NoError(t, deleteAll(tx, &PeerLinkRecord{}))

	accounting := peerSubject(t, "application", "GEL2647T-T42189")
	gym := peerSubject(t, "string", "gym")
	count := func(t *testing.T) int64 {
		t.Helper()
		var n int64
		require.NoError(t, tx.Model(&PeerLinkRecord{}).Count(&n).Error)
		return n
	}

	t.Run("a subject with no link is an empty list", func(t *testing.T) {
		links, err := repo.ListBySubject(ctx, accounting)
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLink{}, links)
	})

	t.Run("a file's links are stored and read back as written", func(t *testing.T) {
		file := reviewedPeers(t, accounting, "gtlds.json of 2026-12-20", "accountants", "accountant")
		replaced, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{file, reviewedPeers(t, gym, "e", "fitness")})
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Stored: 2}, {Subject: gym, Stored: 1}}, replaced)

		links, err := repo.ListBySubject(ctx, accounting)
		require.NoError(t, err)
		require.Len(t, links, 2)
		assert.Equal(t, []string{"accountant", "accountants"}, peersOf(links), "by peer")
		for i, l := range links {
			assert.True(t, l.Same(file.Links[i]), "peer %s", l.PeerTLD)
			assert.Equal(t, []string{"Same profession"}, l.Matching)
			assert.Equal(t, []string{"Another operator"}, l.Differences)
			assert.Equal(t, "gtlds.json of 2026-12-20", l.Evidence)
			assert.Equal(t, entities.PeerLinkReviewed, l.Origin)
			assert.Equal(t, "A. Reviewer", l.ReviewedBy)
			require.NotNil(t, l.ReviewedAt)
			assert.True(t, l.ReviewedAt.Equal(peerLinkReviewedAt))
		}
	})

	t.Run("the same file again changes nothing", func(t *testing.T) {
		before := count(t)
		replaced, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, accounting, "gtlds.json of 2026-12-20", "accountants", "accountant")})
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Unchanged: 2}}, replaced)
		assert.Equal(t, before, count(t))
	})

	t.Run("a new file replaces its subject's reviewed links and leaves other subjects alone", func(t *testing.T) {
		replaced, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, accounting, "second review", "accountants", "cpa")})
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Stored: 2, Removed: 1}}, replaced)

		links, err := repo.ListBySubject(ctx, accounting)
		require.NoError(t, err)
		assert.Equal(t, []string{"accountants", "cpa"}, peersOf(links))
		assert.Equal(t, "second review", links[0].Evidence, "a changed link is overwritten")

		other, err := repo.ListBySubject(ctx, gym)
		require.NoError(t, err)
		assert.Equal(t, []string{"fitness"}, peersOf(other))
	})

	t.Run("an inferred link stays unless the file has its peer", func(t *testing.T) {
		for _, peer := range []string{"tax", "cpa"} {
			inferred, err := entities.NewInferredPeerLink(accounting, peer, []string{"Rule: same category"}, nil, "")
			require.NoError(t, err)
			rec := toPeerLinkRecord(inferred)
			require.NoError(t, tx.Save(&rec).Error)
		}
		replaced, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, accounting, "third review", "cpa")})
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Stored: 1, Removed: 1}}, replaced,
			"the reviewed link to accountants is removed, the inferred one to tax is not the file's to remove")

		links, err := repo.ListBySubject(ctx, accounting)
		require.NoError(t, err)
		require.Equal(t, []string{"cpa", "tax"}, peersOf(links))
		assert.Equal(t, entities.PeerLinkReviewed, links[0].Origin, "one link per subject and peer: the reviewed one took the inferred one's place")
		assert.Equal(t, entities.PeerLinkInferred, links[1].Origin)
		assert.Equal(t, entities.PeerLinkPending, links[1].ReviewState)
		assert.Nil(t, links[1].ReviewedAt)
	})

	t.Run("a subject with no peers has its reviewed links removed", func(t *testing.T) {
		replaced, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, accounting, "none")})
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Removed: 1}}, replaced)
		links, err := repo.ListBySubject(ctx, accounting)
		require.NoError(t, err)
		assert.Equal(t, []string{"tax"}, peersOf(links))
	})

	t.Run("an application and a string of the same spelling are two subjects", func(t *testing.T) {
		asString := peerSubject(t, "string", "gel2647t-t42189")
		_, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, asString, "e", "accountants")})
		require.NoError(t, err)
		links, err := repo.ListBySubject(ctx, accounting)
		require.NoError(t, err)
		assert.Equal(t, []string{"tax"}, peersOf(links))
	})

	t.Run("a stored row the entity no longer accepts does not block the file that corrects it", func(t *testing.T) {
		broken := peerSubject(t, "string", "brokenrow")
		_, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, broken, "e", "accountants", "accountant")})
		require.NoError(t, err)
		require.NoError(t, tx.Exec("UPDATE reference_peer_links SET reviewed_by = '' WHERE subject_id = 'brokenrow'").Error)
		_, err = repo.ListBySubject(ctx, broken)
		require.ErrorIs(t, err, entities.ErrPeerLinkUnreviewed, "a listing says the row is unreadable")

		replaced, err := repo.ReplaceReviewed(ctx, []entities.ReviewedPeerLinks{reviewedPeers(t, broken, "e", "accountants")})
		require.NoError(t, err)
		assert.Equal(t, []entities.PeerLinksReplaced{{Subject: broken, Stored: 1, Removed: 1}}, replaced)
		links, err := repo.ListBySubject(ctx, broken)
		require.NoError(t, err)
		assert.Equal(t, []string{"accountants"}, peersOf(links))
	})

	t.Run("the database refuses a value the entity does not know", func(t *testing.T) {
		for column, value := range map[string]string{"subject_kind": "tld", "origin": "guessed", "review_state": "maybe"} {
			require.NoError(t, tx.SavePoint("bad").Error)
			err := tx.Exec("UPDATE reference_peer_links SET "+column+" = ? WHERE subject_kind = 'string' AND subject_id = 'gym'", value).Error
			assert.Error(t, err, column)
			require.NoError(t, tx.RollbackTo("bad").Error)
		}
	})

	t.Run("what the reference tables know of a file's names", func(t *testing.T) {
		require.NoError(t, tx.Create(&ReferenceGTLDApplicationRecord{ApplicationID: "PEERTEST-1", Name: "peertest", Applicant: "Peer Test, LLC", Status: entities.GTLDApplicationStatusActive}).Error)
		require.NoError(t, tx.Create(&ReferenceGTLDContractRecord{Name: "peertestpeer", RegistryOperator: "Peer Test Registry"}).Error)

		strings, err := repo.ApplicationStrings(ctx, []string{"PEERTEST-1", "PEERTEST-2"})
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"PEERTEST-1": "peertest"}, strings)
		tlds, err := repo.ContractedTLDs(ctx, []string{"peertestpeer", "peertestnone"})
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{"peertestpeer": true}, tlds)

		strings, err = repo.ApplicationStrings(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, strings)
		tlds, err = repo.ContractedTLDs(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, tlds)
	})
}

// Different files for one subject uploaded at once are stored one after
// the other: the subject ends with exactly the links of one of them. The
// lock is what does it; without it two writers that both read "nothing
// stored" insert the same key, or leave a mix of two files. Each file also
// names a subject of its own, in an order that differs per writer, to show
// that the locks do not deadlock. This test commits, so it cleans up.
func TestPeerLinkRepository_ConcurrentReplace(t *testing.T) {
	db := getTestDB()
	ctx := context.Background()
	repo := NewPeerLinkRepository(db)
	shared := peerSubject(t, "application", "PEERS-AT-ONCE")
	cleanup := func() {
		require.NoError(t, db.Where("subject_id LIKE ?", "PEERS-AT-ONCE%").Delete(&PeerLinkRecord{}).Error)
	}
	cleanup()
	t.Cleanup(cleanup)

	const writers = 8
	files := make([][]entities.ReviewedPeerLinks, writers)
	for i := range files {
		own := reviewedPeers(t, peerSubject(t, "application", fmt.Sprintf("PEERS-AT-ONCE-%d", i)), "own", "accountants")
		// Writer i links the shared subject to two peers only it names,
		// and to one every writer names.
		both := reviewedPeers(t, shared, fmt.Sprintf("file %d", i), "accountants", fmt.Sprintf("peer%da", i), fmt.Sprintf("peer%db", i))
		if i%2 == 0 {
			files[i] = []entities.ReviewedPeerLinks{both, own}
		} else {
			files[i] = []entities.ReviewedPeerLinks{own, both}
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := range files {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = repo.ReplaceReviewed(ctx, files[i])
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		require.NoError(t, err, "writer %d", i)
	}

	links, err := repo.ListBySubject(ctx, shared)
	require.NoError(t, err)
	require.Len(t, links, 3, "the links of one file, not of several")
	evidence := links[0].Evidence
	var winner int
	_, err = fmt.Sscanf(evidence, "file %d", &winner)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"accountants", fmt.Sprintf("peer%da", winner), fmt.Sprintf("peer%db", winner)}, peersOf(links))
	for _, l := range links {
		assert.Equal(t, evidence, l.Evidence, "every link is from the same file")
	}
	for i := 0; i < writers; i++ {
		own, err := repo.ListBySubject(ctx, peerSubject(t, "application", fmt.Sprintf("PEERS-AT-ONCE-%d", i)))
		require.NoError(t, err)
		assert.Len(t, own, 1, "writer %d's own subject", i)
	}
}

// The ticket's acceptance against the real table: the pilot file, read by
// the real parser and stored, gives .accounting two peers with evidence and
// differences, and storing it again writes nothing.
func TestPeerLinkRepository_PilotFile(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewPeerLinkRepository(tx)
	require.NoError(t, deleteAll(tx, &PeerLinkRecord{}))

	body, err := os.ReadFile("../../reference/testdata/explore-peer-links-pilot.json")
	require.NoError(t, err)
	file, err := reference.ParsePeerLinkFile(body, time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	accounting := peerSubject(t, "application", "GEL2647T-T42189")
	replaced, err := repo.ReplaceReviewed(ctx, file.Subjects)
	require.NoError(t, err)
	assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Stored: 2}}, replaced)

	links, err := repo.ListBySubject(ctx, accounting)
	require.NoError(t, err)
	require.Equal(t, []string{"accountant", "accountants"}, peersOf(links))
	for i, l := range links {
		assert.True(t, l.Same(file.Subjects[0].Links[i]), "peer %s is read back as the file has it", l.PeerTLD)
		assert.NotEmpty(t, l.Evidence)
		assert.NotEmpty(t, l.Differences)
		assert.NotEmpty(t, l.Matching)
	}

	replaced, err = repo.ReplaceReviewed(ctx, file.Subjects)
	require.NoError(t, err)
	assert.Equal(t, []entities.PeerLinksReplaced{{Subject: accounting, Unchanged: 2}}, replaced)
}
