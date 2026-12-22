package postgres

import (
	"context"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// PeerLinkRecord is one peer link: reference_peer_links (ADR 0029,
// "Peer links"). The key is the subject and the peer, so there is one link per pair
// whatever its origin. The table is additive (ADR 0010) and, as for every
// reference source, no events are written (ADR 0027 decision 8).
//
// The checks are lists of values, which SQLite reads too: AutoMigrate also
// builds the SQLite databases some tests run on.
type PeerLinkRecord struct {
	SubjectKind string `gorm:"primaryKey;size:16;check:chk_reference_peer_links_subject_kind,subject_kind IN ('application','string')"`
	SubjectID   string `gorm:"primaryKey;size:63;column:subject_id"`
	PeerTLD     string `gorm:"primaryKey;size:63;column:peer_tld;index"`
	// Matching and Differences are JSON lists of short statements.
	Matching    []string `gorm:"serializer:json;type:text;not null"`
	Differences []string `gorm:"serializer:json;type:text;not null"`
	Evidence    string   `gorm:"type:text;not null"`
	Origin      string   `gorm:"size:16;not null;check:chk_reference_peer_links_origin,origin IN ('reviewed','inferred')"`
	ReviewState string   `gorm:"size:16;not null;check:chk_reference_peer_links_review_state,review_state IN ('pending','approved','rejected')"`
	ReviewedBy  string   `gorm:"size:255;not null"`
	ReviewedAt  *time.Time
}

func (PeerLinkRecord) TableName() string { return "reference_peer_links" }

func toPeerLinkRecord(l entities.PeerLink) PeerLinkRecord {
	return PeerLinkRecord{
		SubjectKind: string(l.Subject.Kind), SubjectID: l.Subject.ID, PeerTLD: l.PeerTLD,
		Matching: l.Matching, Differences: l.Differences, Evidence: l.Evidence,
		Origin: string(l.Origin), ReviewState: string(l.ReviewState), ReviewedBy: l.ReviewedBy, ReviewedAt: utcPtr(l.ReviewedAt),
	}
}

// toEntity reads a row back through the entity's own rules: a row that
// could not have been written is an error, not a link.
func (r PeerLinkRecord) toEntity() (entities.PeerLink, error) {
	l, err := entities.RestorePeerLink(entities.PeerLink{
		Subject: entities.PeerLinkSubject{Kind: entities.PeerLinkSubjectKind(r.SubjectKind), ID: r.SubjectID}, PeerTLD: r.PeerTLD,
		Matching: r.Matching, Differences: r.Differences, Evidence: r.Evidence,
		Origin: entities.PeerLinkOrigin(r.Origin), ReviewState: entities.PeerLinkReviewState(r.ReviewState),
		ReviewedBy: r.ReviewedBy, ReviewedAt: utcPtr(r.ReviewedAt),
	})
	if err != nil {
		return entities.PeerLink{}, fmt.Errorf("stored peer link of %s %s, peer %s: %w", r.SubjectKind, r.SubjectID, r.PeerTLD, err)
	}
	return l, nil
}

// PeerLinkRepository is the Postgres repositories.PeerLinkRepository.
type PeerLinkRepository struct{ db *gorm.DB }

// NewPeerLinkRepository returns a repository on db.
func NewPeerLinkRepository(db *gorm.DB) *PeerLinkRepository { return &PeerLinkRepository{db: db} }

func ofPeerLinkSubject(tx *gorm.DB, subject entities.PeerLinkSubject) *gorm.DB {
	return tx.Where("subject_kind = ? AND subject_id = ?", string(subject.Kind), subject.ID)
}

func listPeerLinks(tx *gorm.DB, subject entities.PeerLinkSubject) ([]entities.PeerLink, error) {
	var records []PeerLinkRecord
	if err := ofPeerLinkSubject(tx, subject).Order("peer_tld").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read the peer links of %s: %w", subject, err)
	}
	links := make([]entities.PeerLink, 0, len(records))
	for _, rec := range records {
		l, err := rec.toEntity()
		if err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, nil
}

// ReplaceReviewed stores a reviewed file's links, subject by subject, in
// one transaction. Each subject is locked for the transaction, in one order
// whatever order the file names them in, so two files that share subjects
// wait for each other and cannot deadlock.
func (r *PeerLinkRepository) ReplaceReviewed(ctx context.Context, subjects []entities.ReviewedPeerLinks) ([]entities.PeerLinksReplaced, error) {
	keys := make([]string, 0, len(subjects))
	for _, s := range subjects {
		keys = append(keys, "reference:peer-links:"+string(s.Subject.Kind)+":"+s.Subject.ID)
	}
	sort.Strings(keys)

	results := make([]entities.PeerLinksReplaced, 0, len(subjects))
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			for _, key := range keys {
				if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; err != nil {
					return fmt.Errorf("lock %s: %w", key, err)
				}
			}
		}
		for _, s := range subjects {
			replaced, err := replaceReviewedPeerLinks(tx, s)
			if err != nil {
				return err
			}
			results = append(results, replaced)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

func replaceReviewedPeerLinks(tx *gorm.DB, s entities.ReviewedPeerLinks) (entities.PeerLinksReplaced, error) {
	result := entities.PeerLinksReplaced{Subject: s.Subject}
	// The stored rows are read as rows, not as links: one that no longer
	// passes the entity's rules must not stop the file that corrects it.
	// Such a row is never the same as a link of the file, so it is
	// overwritten, or removed when it is a reviewed one the file lacks.
	var stored []PeerLinkRecord
	if err := ofPeerLinkSubject(tx, s.Subject).Find(&stored).Error; err != nil {
		return result, fmt.Errorf("read the peer links of %s: %w", s.Subject, err)
	}
	byPeer := make(map[string]PeerLinkRecord, len(stored))
	for _, rec := range stored {
		byPeer[rec.PeerTLD] = rec
	}
	for _, l := range s.Links {
		if l.Subject != s.Subject || l.Origin != entities.PeerLinkReviewed {
			return result, fmt.Errorf("%w: a link that is not a reviewed link of %s", entities.ErrPeerLinkInvalid, s.Subject)
		}
		was, known := byPeer[l.PeerTLD]
		delete(byPeer, l.PeerTLD)
		if known {
			if same, err := was.toEntity(); err == nil && same.Same(l) {
				result.Unchanged++
				continue
			}
		}
		rec := toPeerLinkRecord(l)
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&rec).Error; err != nil {
			return result, fmt.Errorf("write the peer link of %s, peer %s: %w", s.Subject, l.PeerTLD, err)
		}
		result.Stored++
	}
	// What is left was stored and is not in the file. Only reviewed links
	// are the file's to remove.
	for peer, was := range byPeer {
		if was.Origin != string(entities.PeerLinkReviewed) {
			continue
		}
		if err := ofPeerLinkSubject(tx, s.Subject).Where("peer_tld = ?", peer).Delete(&PeerLinkRecord{}).Error; err != nil {
			return result, fmt.Errorf("remove the peer link of %s, peer %s: %w", s.Subject, peer, err)
		}
		result.Removed++
	}
	return result, nil
}

// ListBySubject returns a subject's links, by peer.
func (r *PeerLinkRepository) ListBySubject(ctx context.Context, subject entities.PeerLinkSubject) ([]entities.PeerLink, error) {
	return listPeerLinks(dbFrom(ctx, r.db), subject)
}

// ApplicationStrings returns the string of each stored application among
// applicationIDs.
func (r *PeerLinkRepository) ApplicationStrings(ctx context.Context, applicationIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(applicationIDs))
	if len(applicationIDs) == 0 {
		return out, nil
	}
	var records []ReferenceGTLDApplicationRecord
	if err := dbFrom(ctx, r.db).Select("application_id", "name").Where("application_id IN ?", applicationIDs).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read the strings of %d applications: %w", len(applicationIDs), err)
	}
	for _, rec := range records {
		out[rec.ApplicationID] = rec.Name
	}
	return out, nil
}

// ContractedTLDs returns which of names gtlds.json has, as stored.
func (r *PeerLinkRepository) ContractedTLDs(ctx context.Context, names []string) (map[string]bool, error) {
	out := make(map[string]bool, len(names))
	if len(names) == 0 {
		return out, nil
	}
	var stored []string
	if err := dbFrom(ctx, r.db).Model(&ReferenceGTLDContractRecord{}).Where("name IN ?", names).Pluck("name", &stored).Error; err != nil {
		return nil, fmt.Errorf("read %d contracted TLDs: %w", len(names), err)
	}
	for _, name := range stored {
		out[name] = true
	}
	return out, nil
}
