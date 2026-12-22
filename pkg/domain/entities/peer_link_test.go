package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var peerLinkReviewedAt = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

func peerLinkReview(state PeerLinkReviewState) PeerLinkReview {
	return PeerLinkReview{State: state, By: "A. Reviewer", At: peerLinkReviewedAt}
}

func peerLinkApplication(t *testing.T) PeerLinkSubject {
	t.Helper()
	s, err := NewPeerLinkSubject("application", "GEL2647T-T42189")
	require.NoError(t, err)
	return s
}

func TestNewPeerLinkSubject(t *testing.T) {
	t.Run("an application ID is kept as written", func(t *testing.T) {
		s, err := NewPeerLinkSubject(" application ", " GEL2647T-T42189 ")
		require.NoError(t, err)
		assert.Equal(t, PeerLinkSubject{Kind: PeerLinkSubjectApplication, ID: "GEL2647T-T42189"}, s)
		assert.Equal(t, "application GEL2647T-T42189", s.String())
	})
	t.Run("a string becomes its A-label", func(t *testing.T) {
		s, err := NewPeerLinkSubject("string", ".Accounting")
		require.NoError(t, err)
		assert.Equal(t, PeerLinkSubject{Kind: PeerLinkSubjectString, ID: "accounting"}, s)
		s, err = NewPeerLinkSubject("string", "москва")
		require.NoError(t, err)
		assert.Equal(t, "xn--80adxhks", s.ID)
	})
	for name, c := range map[string][2]string{
		"an unknown kind":            {"tld", "accounting"},
		"no kind":                    {"", "accounting"},
		"no application ID":          {"application", "  "},
		"an application ID in two":   {"application", "GEL2647T T42189"},
		"an application ID too long": {"application", strings.Repeat("A", 33)},
		"a string that is a domain":  {"string", "accounting.example"},
		"no string":                  {"string", "."},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewPeerLinkSubject(c[0], c[1])
			require.ErrorIs(t, err, ErrPeerLinkSubjectInvalid)
			assert.ErrorIs(t, err, ErrPeerLinkInvalid)
		})
	}
}

func TestNewReviewedPeerLink(t *testing.T) {
	subject := peerLinkApplication(t)
	matching := []string{" Same profession ", "Open to any registrant"}
	differences := []string{"Plural form"}

	t.Run("a reviewed link is normalised and carries its review", func(t *testing.T) {
		at := time.Date(2026, 12, 21, 1, 0, 0, 0, time.FixedZone("CET", 3600))
		l, err := NewReviewedPeerLink(subject, ".Accountants", matching, differences, " gtlds.json of 2026-12-20 ",
			PeerLinkReview{State: PeerLinkApproved, By: " A. Reviewer ", At: at})
		require.NoError(t, err)
		assert.Equal(t, "accountants", l.PeerTLD)
		assert.Equal(t, []string{"Same profession", "Open to any registrant"}, l.Matching)
		assert.Equal(t, differences, l.Differences)
		assert.Equal(t, "gtlds.json of 2026-12-20", l.Evidence)
		assert.Equal(t, PeerLinkReviewed, l.Origin)
		assert.Equal(t, PeerLinkApproved, l.ReviewState)
		assert.Equal(t, "A. Reviewer", l.ReviewedBy)
		require.NotNil(t, l.ReviewedAt)
		assert.Equal(t, peerLinkReviewedAt, *l.ReviewedAt)
		assert.Equal(t, time.UTC, l.ReviewedAt.Location())
	})

	t.Run("a rejected link needs nothing that matches, and its lists are never nil", func(t *testing.T) {
		l, err := NewReviewedPeerLink(subject, "bank", nil, nil, "Regulated sector, not a peer.", peerLinkReview(PeerLinkRejected))
		require.NoError(t, err)
		assert.Equal(t, []string{}, l.Matching)
		assert.Equal(t, []string{}, l.Differences)
	})

	refusals := map[string]struct {
		peer        string
		matching    []string
		differences []string
		evidence    string
		review      PeerLinkReview
		want        error
	}{
		"no reviewer":                    {"accountants", matching, nil, "e", PeerLinkReview{State: PeerLinkApproved, At: peerLinkReviewedAt}, ErrPeerLinkUnreviewed},
		"no time of review":              {"accountants", matching, nil, "e", PeerLinkReview{State: PeerLinkApproved, By: "A. Reviewer"}, ErrPeerLinkUnreviewed},
		"no evidence":                    {"accountants", matching, nil, "  ", peerLinkReview(PeerLinkApproved), ErrPeerLinkEvidenceMissing},
		"evidence too long":              {"accountants", matching, nil, strings.Repeat("e", PeerLinkEvidenceMax+1), peerLinkReview(PeerLinkApproved), ErrPeerLinkEvidenceMissing},
		"pending":                        {"accountants", matching, nil, "e", peerLinkReview(PeerLinkPending), ErrPeerLinkReviewStateInvalid},
		"an unknown state":               {"accountants", matching, nil, "e", peerLinkReview("maybe"), ErrPeerLinkReviewStateInvalid},
		"approved with nothing matching": {"accountants", nil, differences, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkAttributeInvalid},
		"an empty statement":             {"accountants", []string{"a", " "}, nil, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkAttributeInvalid},
		"a repeated statement":           {"accountants", []string{"a", "a"}, nil, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkAttributeInvalid},
		"a statement of two lines":       {"accountants", []string{"a\nb"}, nil, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkAttributeInvalid},
		"a statement too long":           {"accountants", matching, []string{strings.Repeat("d", PeerLinkAttributeMax+1)}, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkAttributeInvalid},
		"too many statements":            {"accountants", strings.Split(strings.Repeat("a,", PeerLinkAttributesMax+1), ","), nil, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkAttributeInvalid},
		"a peer that is not a TLD":       {"accountants.example", matching, nil, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkPeerInvalid},
		"no peer":                        {"", matching, nil, "e", peerLinkReview(PeerLinkApproved), ErrPeerLinkPeerInvalid},
	}
	for name, c := range refusals {
		t.Run(name, func(t *testing.T) {
			_, err := NewReviewedPeerLink(subject, c.peer, c.matching, c.differences, c.evidence, c.review)
			require.ErrorIs(t, err, c.want)
			assert.ErrorIs(t, err, ErrPeerLinkInvalid)
			assert.Contains(t, err.Error(), "application GEL2647T-T42189", "a refusal names the subject")
		})
	}

	t.Run("a string is not its own peer, however it is written", func(t *testing.T) {
		str, err := NewPeerLinkSubject("string", "accounting")
		require.NoError(t, err)
		_, err = NewReviewedPeerLink(str, ".ACCOUNTING", matching, nil, "e", peerLinkReview(PeerLinkApproved))
		require.ErrorIs(t, err, ErrPeerLinkSelf)
		_, err = NewReviewedPeerLink(str, "accountants", matching, nil, "e", peerLinkReview(PeerLinkApproved))
		require.NoError(t, err)
	})
}

func TestNewInferredPeerLink(t *testing.T) {
	subject := peerLinkApplication(t)
	l, err := NewInferredPeerLink(subject, "accountants", []string{"Shares the stem \"account\""}, nil, "")
	require.NoError(t, err)
	assert.Equal(t, PeerLinkInferred, l.Origin)
	assert.Equal(t, PeerLinkPending, l.ReviewState)
	assert.Empty(t, l.ReviewedBy)
	assert.Nil(t, l.ReviewedAt)

	t.Run("read back, a pending link with a reviewer is refused", func(t *testing.T) {
		bad := l
		bad.ReviewedBy = "A. Reviewer"
		_, err := RestorePeerLink(bad)
		require.ErrorIs(t, err, ErrPeerLinkUnreviewed)
	})
	t.Run("read back, an inferred link a person approved is a link", func(t *testing.T) {
		ok := l
		ok.ReviewState, ok.ReviewedBy, ok.ReviewedAt = PeerLinkApproved, "A. Reviewer", &peerLinkReviewedAt
		got, err := RestorePeerLink(ok)
		require.NoError(t, err)
		assert.True(t, got.Same(ok))
	})
	t.Run("read back, an unknown origin is refused", func(t *testing.T) {
		bad := l
		bad.Origin = "guessed"
		_, err := RestorePeerLink(bad)
		require.ErrorIs(t, err, ErrPeerLinkOriginInvalid)
	})
}

func TestPeerLink_Same(t *testing.T) {
	subject := peerLinkApplication(t)
	build := func(evidence string, at time.Time, matching ...string) PeerLink {
		l, err := NewReviewedPeerLink(subject, "accountants", matching, nil, evidence, PeerLinkReview{State: PeerLinkApproved, By: "A. Reviewer", At: at})
		require.NoError(t, err)
		return l
	}
	a := build("e", peerLinkReviewedAt, "m")
	assert.True(t, a.Same(build("e", peerLinkReviewedAt.In(time.FixedZone("CET", 3600)), "m")), "the same instant in another zone")
	assert.False(t, a.Same(build("f", peerLinkReviewedAt, "m")))
	assert.False(t, a.Same(build("e", peerLinkReviewedAt.Add(time.Second), "m")))
	assert.False(t, a.Same(build("e", peerLinkReviewedAt, "m", "n")))
	assert.False(t, a.Same(build("e", peerLinkReviewedAt, "n")))
}

func TestNewReviewedPeerLinks(t *testing.T) {
	subject := peerLinkApplication(t)
	link := func(s PeerLinkSubject, peer string) PeerLink {
		l, err := NewReviewedPeerLink(s, peer, []string{"m"}, nil, "e", peerLinkReview(PeerLinkApproved))
		require.NoError(t, err)
		return l
	}

	set, err := NewReviewedPeerLinks(subject, []PeerLink{link(subject, "accountants"), link(subject, "accountant")})
	require.NoError(t, err)
	require.Len(t, set.Links, 2)
	assert.Equal(t, "accountant", set.Links[0].PeerTLD, "sorted by peer")

	empty, err := NewReviewedPeerLinks(subject, nil)
	require.NoError(t, err, "a subject with no peer is a statement")
	assert.Equal(t, []PeerLink{}, empty.Links)

	_, err = NewReviewedPeerLinks(subject, []PeerLink{link(subject, "accountants"), link(subject, "ACCOUNTANTS.")})
	require.ErrorIs(t, err, ErrPeerLinkDuplicate)
	assert.ErrorIs(t, err, ErrPeerLinkInvalid)

	other, err := NewPeerLinkSubject("string", "gym")
	require.NoError(t, err)
	_, err = NewReviewedPeerLinks(subject, []PeerLink{link(other, "fitness")})
	require.ErrorIs(t, err, ErrPeerLinkSubjectInvalid)

	inferred, err := NewInferredPeerLink(subject, "accountants", nil, nil, "")
	require.NoError(t, err)
	_, err = NewReviewedPeerLinks(subject, []PeerLink{inferred})
	require.ErrorIs(t, err, ErrPeerLinkOriginInvalid)
}

func TestNewPeerLinkFile(t *testing.T) {
	app := peerLinkApplication(t)
	str, err := NewPeerLinkSubject("string", "gym")
	require.NoError(t, err)

	f, err := NewPeerLinkFile(" A. Reviewer ", peerLinkReviewedAt, []ReviewedPeerLinks{{Subject: str}, {Subject: app}})
	require.NoError(t, err)
	assert.Equal(t, "A. Reviewer", f.ReviewedBy)
	assert.Equal(t, app, f.Subjects[0].Subject, "sorted by kind, then ID")

	_, err = NewPeerLinkFile("A. Reviewer", peerLinkReviewedAt, nil)
	require.ErrorIs(t, err, ErrPeerLinkInvalid)

	_, err = NewPeerLinkFile("A. Reviewer", peerLinkReviewedAt, []ReviewedPeerLinks{{Subject: app}, {Subject: str}, {Subject: app}})
	require.ErrorIs(t, err, ErrPeerLinkDuplicate)
}
