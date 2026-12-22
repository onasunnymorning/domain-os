package services

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// PeerLinkService is the interfaces.PeerLinkService: it reads a reviewed
// peer file, checks it against what the reference data knows and stores
// it.
type PeerLinkService struct {
	repo  repositories.PeerLinkRepository
	parse interfaces.PeerLinkFileParser
	now   func() time.Time
}

// NewPeerLinkService returns the service on repo, reading files with parse.
func NewPeerLinkService(repo repositories.PeerLinkRepository, parse interfaces.PeerLinkFileParser) *PeerLinkService {
	return &PeerLinkService{repo: repo, parse: parse, now: time.Now}
}

// UploadReviewed stores a reviewed peer file.
func (s *PeerLinkService) UploadReviewed(ctx context.Context, file string, body []byte) (*queries.PeerLinksUploadResult, error) {
	if len(body) > entities.PeerLinkFileUploadMax {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", entities.ErrReferenceUploadLarge, len(body), entities.PeerLinkFileUploadMax)
	}
	parsed, err := s.parse(body, s.now())
	if err != nil {
		return nil, err
	}
	notes, err := s.check(ctx, parsed)
	if err != nil {
		return nil, err
	}
	replaced, err := s.repo.ReplaceReviewed(ctx, parsed.Subjects)
	if err != nil {
		return nil, fmt.Errorf("store the peer file %s: %w", file, err)
	}
	result := &queries.PeerLinksUploadResult{
		File: file, ReviewedBy: parsed.ReviewedBy, ReviewedAt: parsed.ReviewedAt, Subjects: replaced, Notes: notes,
	}
	for _, r := range replaced {
		result.Stored += r.Stored
		result.Unchanged += r.Unchanged
		result.Removed += r.Removed
	}
	return result, nil
}

// check holds a file against the stored reference data. An application is
// not its own string's peer, which only the stored applications can tell:
// that refuses the file. What the data does not have, an application ID or
// a peer, is a note and not a refusal: the file may be ahead of the data,
// and nothing public is shown for a subject or a peer the data lacks.
func (s *PeerLinkService) check(ctx context.Context, file *entities.PeerLinkFile) ([]string, error) {
	var applicationIDs, peers []string
	seenPeer := map[string]bool{}
	for _, subject := range file.Subjects {
		if subject.Subject.Kind == entities.PeerLinkSubjectApplication {
			applicationIDs = append(applicationIDs, subject.Subject.ID)
		}
		for _, l := range subject.Links {
			if !seenPeer[l.PeerTLD] {
				seenPeer[l.PeerTLD] = true
				peers = append(peers, l.PeerTLD)
			}
		}
	}
	sort.Strings(peers)
	stringOf, err := s.repo.ApplicationStrings(ctx, applicationIDs)
	if err != nil {
		return nil, fmt.Errorf("check the peer file's applications: %w", err)
	}
	contracted, err := s.repo.ContractedTLDs(ctx, peers)
	if err != nil {
		return nil, fmt.Errorf("check the peer file's peers: %w", err)
	}

	notes := []string{}
	for _, subject := range file.Subjects {
		if subject.Subject.Kind != entities.PeerLinkSubjectApplication {
			continue
		}
		applied, known := stringOf[subject.Subject.ID]
		if !known {
			notes = append(notes, fmt.Sprintf("application %s is not among the stored 2026 round applications", subject.Subject.ID))
			continue
		}
		for _, l := range subject.Links {
			if l.PeerTLD == applied {
				return nil, fmt.Errorf("%w: %w: %s applies for %q, which is listed as its peer",
					entities.ErrPeerLinkInvalid, entities.ErrPeerLinkSelf, subject.Subject, applied)
			}
		}
	}
	for _, peer := range peers {
		if !contracted[peer] {
			notes = append(notes, fmt.Sprintf("peer %s is not a gTLD in the stored gtlds.json", peer))
		}
	}
	return notes, nil
}

// ListBySubject returns one subject's links.
func (s *PeerLinkService) ListBySubject(ctx context.Context, kind, id string) (*queries.PeerLinksOfSubject, error) {
	subject, err := entities.NewPeerLinkSubject(kind, id)
	if err != nil {
		return nil, err
	}
	links, err := s.repo.ListBySubject(ctx, subject)
	if err != nil {
		return nil, err
	}
	if links == nil {
		links = []entities.PeerLink{}
	}
	return &queries.PeerLinksOfSubject{Subject: subject, Links: links}, nil
}
