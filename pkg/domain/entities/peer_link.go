package entities

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A peer link says that a delegated gTLD resembles something a visitor of
// Explore came for (ADR 0029, "Peer links"): an application of the 2026
// round, or a string. It is what Explore suggests a comparison from, and it
// decides nothing: no registry path reads it (ADR 0027 decision 2).
//
// A link is evidence, so it says where it came from. One that a person
// wrote down and stands behind is reviewed; one that a rule produced is
// inferred, and stays pending until a person has looked at it.

var (
	// ErrPeerLinkInvalid is in every refusal of a peer link or of a file
	// of them, beside the sentinel that says which rule was broken.
	ErrPeerLinkInvalid = errors.New("invalid peer link")
	// ErrPeerLinkSubjectInvalid refuses a subject that is not an
	// application ID or a string.
	ErrPeerLinkSubjectInvalid = errors.New("the subject of a peer link is an application or a string")
	// ErrPeerLinkPeerInvalid refuses a peer that is not a TLD name.
	ErrPeerLinkPeerInvalid = errors.New("the peer of a peer link is a top-level domain")
	// ErrPeerLinkSelf refuses a subject as its own peer.
	ErrPeerLinkSelf = errors.New("a subject is not its own peer")
	// ErrPeerLinkOriginInvalid refuses an origin this version does not know.
	ErrPeerLinkOriginInvalid = errors.New("a peer link is reviewed or inferred")
	// ErrPeerLinkReviewStateInvalid refuses a review state this version
	// does not know, or one its origin cannot have.
	ErrPeerLinkReviewStateInvalid = errors.New("invalid review state of a peer link")
	// ErrPeerLinkUnreviewed refuses a link said to be reviewed that does
	// not say by whom and when, and a pending one that does.
	ErrPeerLinkUnreviewed = errors.New("a reviewed peer link names its reviewer and the time of the review")
	// ErrPeerLinkEvidenceMissing refuses a reviewed link without evidence.
	ErrPeerLinkEvidenceMissing = errors.New("a reviewed peer link carries its evidence")
	// ErrPeerLinkAttributeInvalid refuses what a link says matches or
	// differs when it is empty, too long, too many, or missing where the
	// link is approved.
	ErrPeerLinkAttributeInvalid = errors.New("invalid matching attribute or difference of a peer link")
	// ErrPeerLinkDuplicate refuses a second link for one subject and peer,
	// and a subject named twice in one file.
	ErrPeerLinkDuplicate = errors.New("one peer link per subject and peer")
)

// PeerLinkSubjectKind is what a peer link is about.
type PeerLinkSubjectKind string

const (
	// PeerLinkSubjectApplication is one application of the 2026 round, by
	// its application ID.
	PeerLinkSubjectApplication PeerLinkSubjectKind = "application"
	// PeerLinkSubjectString is a string, by its A-label: every application
	// for it, and the TLD it becomes.
	PeerLinkSubjectString PeerLinkSubjectKind = "string"
)

// PeerLinkOrigin is where a link came from.
type PeerLinkOrigin string

const (
	// PeerLinkReviewed is a link a person wrote down in a peer file.
	PeerLinkReviewed PeerLinkOrigin = "reviewed"
	// PeerLinkInferred is a link a rule produced.
	PeerLinkInferred PeerLinkOrigin = "inferred"
)

// PeerLinkReviewState is what a person has said of a link.
type PeerLinkReviewState string

const (
	// PeerLinkPending is an inferred link nobody has looked at.
	PeerLinkPending PeerLinkReviewState = "pending"
	// PeerLinkApproved is a link a reviewer stands behind.
	PeerLinkApproved PeerLinkReviewState = "approved"
	// PeerLinkRejected is a link a reviewer has said is not a peer. It is
	// kept so that the same suggestion is not made again.
	PeerLinkRejected PeerLinkReviewState = "rejected"
)

// The bounds of a link's text. They are those of something a person reads
// on one screen, not of a document.
const (
	PeerLinkAttributesMax = 20
	PeerLinkAttributeMax  = 500
	PeerLinkEvidenceMax   = 4000
	PeerLinkReviewerMax   = 255
)

// PeerLinkSubject is what a link is about: a kind and the identifier that
// kind is known by.
type PeerLinkSubject struct {
	Kind PeerLinkSubjectKind `json:"kind"`
	// ID is the application ID as ICANN writes it, or the string's A-label.
	ID string `json:"id"`
}

// NewPeerLinkSubject validates a subject. An application ID is kept as
// written, trimmed; a string is normalised to its A-label.
func NewPeerLinkSubject(kind, id string) (PeerLinkSubject, error) {
	switch PeerLinkSubjectKind(strings.TrimSpace(kind)) {
	case PeerLinkSubjectApplication:
		id = strings.TrimSpace(id)
		if id == "" || len(id) > gtldApplicationIDMax ||
			strings.IndexFunc(id, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return PeerLinkSubject{}, fmt.Errorf("%w: %w: %q is not an application ID", ErrPeerLinkInvalid, ErrPeerLinkSubjectInvalid, id)
		}
		return PeerLinkSubject{Kind: PeerLinkSubjectApplication, ID: id}, nil
	case PeerLinkSubjectString:
		name, err := NormalizeReferenceTLDName(id)
		if err != nil {
			return PeerLinkSubject{}, fmt.Errorf("%w: %w: %w", ErrPeerLinkInvalid, ErrPeerLinkSubjectInvalid, err)
		}
		return PeerLinkSubject{Kind: PeerLinkSubjectString, ID: name}, nil
	default:
		return PeerLinkSubject{}, fmt.Errorf("%w: %w: kind %q", ErrPeerLinkInvalid, ErrPeerLinkSubjectInvalid, kind)
	}
}

// String names the subject as a refusal or a log line does.
func (s PeerLinkSubject) String() string { return string(s.Kind) + " " + s.ID }

// PeerLink is one suggestion: PeerTLD resembles Subject.
type PeerLink struct {
	Subject PeerLinkSubject `json:"subject"`
	// PeerTLD is the peer's A-label.
	PeerTLD string `json:"peerTld"`
	// Matching is what the subject and the peer have in common, and
	// Differences what they do not, each as short statements. Neither is
	// ever nil.
	Matching    []string `json:"matching"`
	Differences []string `json:"differences"`
	// Evidence is where the statements come from, and what was not
	// checked.
	Evidence    string              `json:"evidence"`
	Origin      PeerLinkOrigin      `json:"origin"`
	ReviewState PeerLinkReviewState `json:"reviewState"`
	// ReviewedBy and ReviewedAt are empty and nil on a pending link.
	ReviewedBy string     `json:"reviewedBy"`
	ReviewedAt *time.Time `json:"reviewedAt"`
}

// PeerLinkReview is a person's word on a link: who, when and which way.
type PeerLinkReview struct {
	State PeerLinkReviewState
	By    string
	At    time.Time
}

// NewReviewedPeerLink is a link from a reviewed peer file. It needs a
// reviewer, the time of the review and evidence; an approved one also says
// at least one thing that matches. A subject is not its own peer.
func NewReviewedPeerLink(subject PeerLinkSubject, peerTLD string, matching, differences []string, evidence string, review PeerLinkReview) (PeerLink, error) {
	at := review.At.UTC()
	return newPeerLink(PeerLink{
		Subject: subject, PeerTLD: peerTLD, Matching: matching, Differences: differences, Evidence: evidence,
		Origin: PeerLinkReviewed, ReviewState: review.State, ReviewedBy: review.By, ReviewedAt: &at,
	})
}

// NewInferredPeerLink is a link a rule produced: pending, with no reviewer.
// Its evidence is the rule's and may be empty.
func NewInferredPeerLink(subject PeerLinkSubject, peerTLD string, matching, differences []string, evidence string) (PeerLink, error) {
	return newPeerLink(PeerLink{
		Subject: subject, PeerTLD: peerTLD, Matching: matching, Differences: differences, Evidence: evidence,
		Origin: PeerLinkInferred, ReviewState: PeerLinkPending,
	})
}

// RestorePeerLink is a stored link read back. It applies every rule the
// constructors do, so a row that could not have been written is an error
// and not a link.
func RestorePeerLink(l PeerLink) (PeerLink, error) { return newPeerLink(l) }

func newPeerLink(l PeerLink) (PeerLink, error) {
	subject, err := NewPeerLinkSubject(string(l.Subject.Kind), l.Subject.ID)
	if err != nil {
		return PeerLink{}, err
	}
	l.Subject = subject
	refuse := func(sentinel error, format string, args ...any) (PeerLink, error) {
		return PeerLink{}, fmt.Errorf("%w: %w: %s, peer %q: %s", ErrPeerLinkInvalid, sentinel, subject, l.PeerTLD, fmt.Sprintf(format, args...))
	}
	peer, err := NormalizeReferenceTLDName(l.PeerTLD)
	if err != nil {
		return refuse(ErrPeerLinkPeerInvalid, "%s", err)
	}
	l.PeerTLD = peer
	if subject.Kind == PeerLinkSubjectString && subject.ID == peer {
		return refuse(ErrPeerLinkSelf, "the string and the peer are the same TLD")
	}
	if l.Matching, err = peerLinkAttributes(l.Matching); err != nil {
		return refuse(ErrPeerLinkAttributeInvalid, "matching: %s", err)
	}
	if l.Differences, err = peerLinkAttributes(l.Differences); err != nil {
		return refuse(ErrPeerLinkAttributeInvalid, "differences: %s", err)
	}
	l.Evidence = strings.TrimSpace(l.Evidence)
	if !peerLinkText(l.Evidence) || len(l.Evidence) > PeerLinkEvidenceMax {
		return refuse(ErrPeerLinkEvidenceMissing, "the evidence is longer than %d bytes or is not text", PeerLinkEvidenceMax)
	}
	l.ReviewedBy = strings.TrimSpace(l.ReviewedBy)

	switch l.Origin {
	case PeerLinkReviewed:
		if l.ReviewState != PeerLinkApproved && l.ReviewState != PeerLinkRejected {
			return refuse(ErrPeerLinkReviewStateInvalid, "a reviewed link is %s or %s, not %q", PeerLinkApproved, PeerLinkRejected, l.ReviewState)
		}
		if l.Evidence == "" {
			return refuse(ErrPeerLinkEvidenceMissing, "no evidence")
		}
	case PeerLinkInferred:
		switch l.ReviewState {
		case PeerLinkPending, PeerLinkApproved, PeerLinkRejected:
		default:
			return refuse(ErrPeerLinkReviewStateInvalid, "%q", l.ReviewState)
		}
	default:
		return refuse(ErrPeerLinkOriginInvalid, "%q", l.Origin)
	}

	if l.ReviewState == PeerLinkPending {
		if l.ReviewedBy != "" || l.ReviewedAt != nil {
			return refuse(ErrPeerLinkUnreviewed, "a pending link has no reviewer")
		}
		return l, nil
	}
	if l.ReviewedBy == "" || !peerLinkText(l.ReviewedBy) || len(l.ReviewedBy) > PeerLinkReviewerMax {
		return refuse(ErrPeerLinkUnreviewed, "no reviewer, or one longer than %d bytes", PeerLinkReviewerMax)
	}
	if l.ReviewedAt == nil || l.ReviewedAt.IsZero() {
		return refuse(ErrPeerLinkUnreviewed, "no time of review")
	}
	at := l.ReviewedAt.UTC()
	l.ReviewedAt = &at
	if l.ReviewState == PeerLinkApproved && len(l.Matching) == 0 {
		return refuse(ErrPeerLinkAttributeInvalid, "an approved link says at least one thing that matches")
	}
	return l, nil
}

// peerLinkText reports whether s is text a page can show: valid UTF-8
// without control characters other than a line break.
func peerLinkText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) < 0
}

func peerLinkAttributes(in []string) ([]string, error) {
	if len(in) > PeerLinkAttributesMax {
		return nil, fmt.Errorf("%d statements, the limit is %d", len(in), PeerLinkAttributesMax)
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for i, a := range in {
		a = strings.TrimSpace(a)
		switch {
		case a == "":
			return nil, fmt.Errorf("statement %d is empty", i+1)
		case len(a) > PeerLinkAttributeMax:
			return nil, fmt.Errorf("statement %d is longer than %d bytes", i+1, PeerLinkAttributeMax)
		case !peerLinkText(a) || strings.Contains(a, "\n"):
			return nil, fmt.Errorf("statement %d is not one line of text", i+1)
		case seen[a]:
			return nil, fmt.Errorf("statement %d repeats an earlier one", i+1)
		}
		seen[a] = true
		out = append(out, a)
	}
	return out, nil
}

// Same reports whether two links say the same thing. It is what makes
// uploading a file a second time change nothing.
func (l PeerLink) Same(o PeerLink) bool {
	if l.Subject != o.Subject || l.PeerTLD != o.PeerTLD || l.Evidence != o.Evidence ||
		l.Origin != o.Origin || l.ReviewState != o.ReviewState || l.ReviewedBy != o.ReviewedBy {
		return false
	}
	if (l.ReviewedAt == nil) != (o.ReviewedAt == nil) || (l.ReviewedAt != nil && !l.ReviewedAt.Equal(*o.ReviewedAt)) {
		return false
	}
	same := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	return same(l.Matching, o.Matching) && same(l.Differences, o.Differences)
}

// ReviewedPeerLinks is everything one reviewed file says of one subject:
// its links, which take the place of the reviewed links stored for it. An
// empty list is a statement too: the reviewer found no peer, and the
// subject's reviewed links are removed.
type ReviewedPeerLinks struct {
	Subject PeerLinkSubject
	// Links are sorted by peer, one per peer.
	Links []PeerLink
}

// NewReviewedPeerLinks checks that every link is a reviewed one about
// subject and that no peer is linked twice.
func NewReviewedPeerLinks(subject PeerLinkSubject, links []PeerLink) (ReviewedPeerLinks, error) {
	out := make([]PeerLink, 0, len(links))
	peers := make(map[string]bool, len(links))
	for _, l := range links {
		switch {
		case l.Subject != subject:
			return ReviewedPeerLinks{}, fmt.Errorf("%w: %w: a link about %s among those of %s", ErrPeerLinkInvalid, ErrPeerLinkSubjectInvalid, l.Subject, subject)
		case l.Origin != PeerLinkReviewed:
			return ReviewedPeerLinks{}, fmt.Errorf("%w: %w: %s, peer %q: %q in a reviewed file", ErrPeerLinkInvalid, ErrPeerLinkOriginInvalid, subject, l.PeerTLD, l.Origin)
		case peers[l.PeerTLD]:
			return ReviewedPeerLinks{}, fmt.Errorf("%w: %w: %s has peer %q twice", ErrPeerLinkInvalid, ErrPeerLinkDuplicate, subject, l.PeerTLD)
		}
		peers[l.PeerTLD] = true
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PeerTLD < out[j].PeerTLD })
	return ReviewedPeerLinks{Subject: subject, Links: out}, nil
}

// PeerLinkFileUploadMax bounds an uploaded peer file. A file a person has
// reviewed line by line is far below it.
const PeerLinkFileUploadMax = 1 << 20

// PeerLinkFile is a reviewed peer file as read: who reviewed it, when, and
// what it says of each subject it names.
type PeerLinkFile struct {
	ReviewedBy string
	ReviewedAt time.Time
	// Subjects are sorted by kind and ID, each named once.
	Subjects []ReviewedPeerLinks
}

// NewPeerLinkFile checks that a file names at least one subject and none
// twice.
func NewPeerLinkFile(reviewedBy string, reviewedAt time.Time, subjects []ReviewedPeerLinks) (*PeerLinkFile, error) {
	if len(subjects) == 0 {
		return nil, fmt.Errorf("%w: %w: the file names no subject", ErrPeerLinkInvalid, ErrPeerLinkSubjectInvalid)
	}
	out := make([]ReviewedPeerLinks, len(subjects))
	copy(out, subjects)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Subject.Kind != out[j].Subject.Kind {
			return out[i].Subject.Kind < out[j].Subject.Kind
		}
		return out[i].Subject.ID < out[j].Subject.ID
	})
	for i := 1; i < len(out); i++ {
		if out[i].Subject == out[i-1].Subject {
			return nil, fmt.Errorf("%w: %w: %s is named twice", ErrPeerLinkInvalid, ErrPeerLinkDuplicate, out[i].Subject)
		}
	}
	return &PeerLinkFile{ReviewedBy: strings.TrimSpace(reviewedBy), ReviewedAt: reviewedAt.UTC(), Subjects: out}, nil
}

// PeerLinksReplaced is what storing one subject's reviewed links did.
type PeerLinksReplaced struct {
	Subject PeerLinkSubject `json:"subject"`
	// Stored counts the links written, new or changed; Unchanged those
	// already stored as the file has them; Removed the reviewed links the
	// file no longer has.
	Stored    int `json:"stored"`
	Unchanged int `json:"unchanged"`
	Removed   int `json:"removed"`
}
