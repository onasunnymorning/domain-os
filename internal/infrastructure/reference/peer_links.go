package reference

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// A reviewed peer file (ADR 0029, "Peer links") is a JSON document a person
// writes and another can read in a diff:
//
//	{
//	  "format": "explore-peer-links/1",
//	  "reviewedBy": "who stands behind every link in the file",
//	  "reviewedAt": "2026-12-21",
//	  "notes": "anything for the next reader; not stored",
//	  "subjects": [
//	    {
//	      "kind": "application",
//	      "id": "GEL2647T-T42189",
//	      "peers": [
//	        {
//	          "tld": "accountants",
//	          "state": "approved",
//	          "matching": ["one short statement per line"],
//	          "differences": ["…"],
//	          "evidence": "where the statements come from, and what was not checked"
//	        }
//	      ]
//	    }
//	  ]
//	}
//
// kind is "application" (id is the application ID) or "string" (id is the
// string, as an A-label or in Unicode). state is "approved", which is what
// it is when left out, or "rejected" for a TLD the reviewer says is not a
// peer. reviewedAt is a date or an RFC 3339 time. A subject with an empty
// peers list says the reviewer found none; a subject must have the list,
// so that leaving it out by mistake removes nothing.
//
// JSON and not CSV because what matches and what differs are lists, and a
// list in a CSV cell needs a second syntax that a spreadsheet does not
// show. A field the format does not have is refused, so that a misspelt
// "differences" is not a link without any.

// PeerLinkFileFormat is the one format this version reads.
const PeerLinkFileFormat = "explore-peer-links/1"

type peerLinkFileDocument struct {
	Format     string                    `json:"format"`
	ReviewedBy string                    `json:"reviewedBy"`
	ReviewedAt string                    `json:"reviewedAt"`
	Notes      string                    `json:"notes"`
	Subjects   []peerLinkSubjectDocument `json:"subjects"`
}

type peerLinkSubjectDocument struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// Peers is a pointer so that a subject written without the list is
	// told apart from one with an empty list: the first is a mistake, the
	// second removes the subject's reviewed links.
	Peers *[]peerLinkDocument `json:"peers"`
}

type peerLinkDocument struct {
	TLD         string   `json:"tld"`
	State       string   `json:"state"`
	Matching    []string `json:"matching"`
	Differences []string `json:"differences"`
	Evidence    string   `json:"evidence"`
}

// ParsePeerLinkFile reads a reviewed peer file. now is the time of the
// upload: a review dated after it is refused.
//
// A file over entities.PeerLinkFileUploadMax is refused with
// entities.ErrReferenceUploadLarge, and one that is not the JSON document
// above with entities.ErrReferenceMalformed. Every other refusal is
// entities.ErrPeerLinkInvalid beside the sentinel of the rule, and names
// the subject and the peer by their place in the file. One invalid link
// refuses the whole file.
func ParsePeerLinkFile(body []byte, now time.Time) (*entities.PeerLinkFile, error) {
	if len(body) > entities.PeerLinkFileUploadMax {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", entities.ErrReferenceUploadLarge, len(body), entities.PeerLinkFileUploadMax)
	}
	body = bytes.TrimPrefix(body, utf8BOM)
	if !utf8.Valid(body) {
		return nil, fmt.Errorf("%w: the peer file is not UTF-8 text", entities.ErrReferenceMalformed)
	}
	var doc peerLinkFileDocument
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: the peer file: %w", entities.ErrReferenceMalformed, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: the peer file has text after its document", entities.ErrReferenceMalformed)
	}
	if doc.Format != PeerLinkFileFormat {
		return nil, fmt.Errorf("%w: the peer file's format is %q, this version reads %q", entities.ErrReferenceMalformed, doc.Format, PeerLinkFileFormat)
	}

	reviewedAt, dateOnly, err := parsePeerLinkReviewTime(doc.ReviewedAt)
	if err != nil {
		return nil, fmt.Errorf("%w: %w: reviewedAt %q is not a date (2026-12-21) or an RFC 3339 time", entities.ErrPeerLinkInvalid, entities.ErrPeerLinkUnreviewed, doc.ReviewedAt)
	}
	// A date is midnight UTC, and the day it names begins up to fourteen
	// hours before that in the east: a reviewer's "today" is not refused
	// for being ahead of UTC.
	latest := now
	if dateOnly {
		latest = now.Add(peerLinkDateLead)
	}
	if reviewedAt.After(latest) {
		return nil, fmt.Errorf("%w: %w: reviewedAt %s is in the future", entities.ErrPeerLinkInvalid, entities.ErrPeerLinkUnreviewed, doc.ReviewedAt)
	}
	if strings.TrimSpace(doc.ReviewedBy) == "" {
		return nil, fmt.Errorf("%w: %w: the file has no reviewedBy", entities.ErrPeerLinkInvalid, entities.ErrPeerLinkUnreviewed)
	}

	subjects := make([]entities.ReviewedPeerLinks, 0, len(doc.Subjects))
	for i, s := range doc.Subjects {
		subject, err := entities.NewPeerLinkSubject(s.Kind, s.ID)
		if err != nil {
			return nil, fmt.Errorf("subject %d: %w", i+1, err)
		}
		if s.Peers == nil {
			return nil, fmt.Errorf("%w: subject %d (%s) has no peers list; write \"peers\": [] for a subject with no peer", entities.ErrReferenceMalformed, i+1, subject)
		}
		links := make([]entities.PeerLink, 0, len(*s.Peers))
		for j, p := range *s.Peers {
			state := entities.PeerLinkReviewState(strings.TrimSpace(p.State))
			if state == "" {
				state = entities.PeerLinkApproved
			}
			link, err := entities.NewReviewedPeerLink(subject, p.TLD, p.Matching, p.Differences, p.Evidence,
				entities.PeerLinkReview{State: state, By: doc.ReviewedBy, At: reviewedAt})
			if err != nil {
				return nil, fmt.Errorf("subject %d, peer %d: %w", i+1, j+1, err)
			}
			links = append(links, link)
		}
		set, err := entities.NewReviewedPeerLinks(subject, links)
		if err != nil {
			return nil, fmt.Errorf("subject %d: %w", i+1, err)
		}
		subjects = append(subjects, set)
	}
	return entities.NewPeerLinkFile(doc.ReviewedBy, reviewedAt, subjects)
}

// peerLinkDateLead is how far ahead of UTC a calendar day begins: the
// easternmost zone is UTC+14.
const peerLinkDateLead = 14 * time.Hour

// parsePeerLinkReviewTime reads a date, as midnight UTC, or an RFC 3339
// time, and says which it was.
func parsePeerLinkReviewTime(s string) (at time.Time, dateOnly bool, err error) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, true, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false, err
	}
	return t.UTC(), false, nil
}
