package services

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

const (
	// hostNameBatchSize is how many host names one range of the count
	// holds: one short transaction each.
	hostNameBatchSize = 2000
	// hostNameBatchPause is how long the count waits between ranges, so a
	// pass over a large registry leaves the database room for its other
	// work. They are constants, not settings (ADR 0018): nothing about an
	// installation changes what they should be.
	hostNameBatchPause = 100 * time.Millisecond
)

// HostNameService reads and counts the figures kept per host name
// (ADR 0034).
type HostNameService struct {
	names repositories.HostNameUsageRepository
	now   func() time.Time
	pause time.Duration
	size  int
}

var _ interfaces.HostNameService = (*HostNameService)(nil)

// NewHostNameService returns a new HostNameService.
func NewHostNameService(names repositories.HostNameUsageRepository) *HostNameService {
	return &HostNameService{
		names: names,
		now:   func() time.Time { return time.Now().UTC() },
		pause: hostNameBatchPause,
		size:  hostNameBatchSize,
	}
}

// ListHostNames reads one page of the host names list.
func (s *HostNameService) ListHostNames(ctx context.Context, filter queries.ListHostNamesFilter, pageSize int, cursor string) (*queries.HostNamePage, error) {
	names, next, err := s.names.ListHostNames(ctx, filter, pageSize, cursor)
	if err != nil {
		return nil, err
	}
	counted, err := s.names.LastHostNameCount(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		countedBy(n, counted)
	}
	return &queries.HostNamePage{Names: names, Cursor: next, Counted: counted}, nil
}

// GetHostName reads the figures kept for one name.
func (s *HostNameService) GetHostName(ctx context.Context, name string) (*entities.HostNameUsage, error) {
	usage, err := s.names.GetHostName(ctx, name)
	if err != nil {
		return nil, err
	}
	counted, err := s.names.LastHostNameCount(ctx)
	if err != nil {
		return nil, err
	}
	countedBy(usage, counted)
	return usage, nil
}

// countedBy sets when a name's figures were last counted. The count writes
// a row only when its figures change, so the row's own time is when they
// last changed; a complete pass since then counted the name again and
// found them the same.
func countedBy(usage *entities.HostNameUsage, last *entities.HostNameCount) {
	if last != nil && last.CompletedAt.After(usage.CountedAt) {
		usage.CountedAt = last.CompletedAt
	}
}

// CountAll counts every host name, a range at a time with a pause between,
// and records the pass when it reaches the end. A pass that stops part way
// has written the ranges it counted and records nothing: started again
// from the progress it last gave, it goes on from there.
func (s *HostNameService) CountAll(ctx context.Context, from queries.HostNameProgress, progress func(queries.HostNameProgress)) (entities.HostNameCount, error) {
	at := from
	if at.Count.StartedAt.IsZero() {
		at = queries.HostNameProgress{Count: entities.HostNameCount{StartedAt: s.now()}}
	}
	for {
		batch, err := s.names.CountHostNames(ctx, at.After, s.size, s.now())
		if err != nil {
			return at.Count, err
		}
		at.Count.Names += batch.Names
		at.Count.Changed += batch.Changed
		at.Count.Removed += batch.Removed
		if batch.Next != "" {
			at.After = batch.Next
		}
		if progress != nil {
			progress(at)
		}
		if batch.Done {
			break
		}
		select {
		case <-ctx.Done():
			return at.Count, ctx.Err()
		case <-time.After(s.pause):
		}
	}
	at.Count.CompletedAt = s.now()
	if err := s.names.RecordHostNameCount(ctx, at.Count); err != nil {
		return at.Count, err
	}
	return at.Count, nil
}
