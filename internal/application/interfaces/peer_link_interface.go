package interfaces

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// PeerLinkService keeps Explore's peer links (ADR 0029, "Peer links"): which
// delegated gTLDs resemble an application or a string, and on what
// evidence. What it returns suggests and never decides (ADR 0027 decision
// 2).
type PeerLinkService interface {
	// UploadReviewed stores a reviewed peer file. file is the uploaded
	// file's name. The file's links take the place of the reviewed links of
	// each subject it names; other subjects are left alone, and the same
	// file again changes nothing. A file that is too large
	// (entities.ErrReferenceUploadLarge), is not a peer file
	// (entities.ErrReferenceMalformed) or holds one invalid link
	// (entities.ErrPeerLinkInvalid, naming the subject and the peer) is
	// refused whole, and what is stored stands.
	UploadReviewed(ctx context.Context, file string, body []byte) (*queries.PeerLinksUploadResult, error)
	// ListBySubject returns the links of one subject, of every origin and
	// review state, by peer. kind is "application" or "string", id the
	// application ID or the string. entities.ErrPeerLinkInvalid when they
	// do not name a subject; a subject with no link is an empty list.
	ListBySubject(ctx context.Context, kind, id string) (*queries.PeerLinksOfSubject, error)
}

// PeerLinkFileParser reads an uploaded reviewed peer file. now is the time
// of the upload. reference.ParsePeerLinkFile satisfies it.
type PeerLinkFileParser func(body []byte, now time.Time) (*entities.PeerLinkFile, error)
