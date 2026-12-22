package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// PeerLinkRepository stores Explore's peer links (ADR 0029, "Peer links"):
// reference_peer_links, one row per subject and peer.
type PeerLinkRepository interface {
	// ReplaceReviewed stores what a reviewed file says of each subject it
	// names, in one transaction: all of it or none. For each subject the
	// file's links take the place of the reviewed links stored for it. A
	// link stored as the file has it is left untouched; a reviewed link
	// the file no longer has is removed; a link for the same peer of any
	// origin is overwritten. Inferred links for other peers, and every
	// link of a subject the file does not name, stay as they are. Two
	// files naming one subject at once are stored one after the other,
	// never mixed. The result has one entry per subject, in the file's
	// order.
	ReplaceReviewed(ctx context.Context, subjects []entities.ReviewedPeerLinks) ([]entities.PeerLinksReplaced, error)
	// ListBySubject returns every link of one subject, of any origin and
	// review state, by peer. A subject with none is an empty list.
	ListBySubject(ctx context.Context, subject entities.PeerLinkSubject) ([]entities.PeerLink, error)
	// ApplicationStrings returns the string of each of the given
	// application IDs that the stored 2026 round applications have, by
	// application ID. An ID that is not stored is absent.
	ApplicationStrings(ctx context.Context, applicationIDs []string) (map[string]string, error)
	// ContractedTLDs returns which of the given A-labels the stored
	// gtlds.json has. A name that is not stored is absent.
	ContractedTLDs(ctx context.Context, names []string) (map[string]bool, error)
}
