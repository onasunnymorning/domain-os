package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// IANARegistrarRepository is the interface for the IANARegistrarRepository
type IANARegistrarRepository interface {
	// UpdateAll replaces the stored list with registrars, in one
	// transaction: on any failure the stored list is as it was. A list
	// that is empty or much shorter than the stored one is refused with
	// entities.ErrReferenceShrunk (entities.CheckReferenceReplacement);
	// allowShrink lets a shorter, non-empty list through.
	UpdateAll(ctx context.Context, registrars []*entities.IANARegistrar, allowShrink bool) error
	List(ctx context.Context, pageSize int, pageCursor, nameSearchString, status string) ([]*entities.IANARegistrar, error)
	// GetByGurID returns the entry with this IANA ID; none is
	// entities.ErrDirectoryRegistrarNotFound.
	GetByGurID(ctx context.Context, gurID int) (*entities.IANARegistrar, error)
	Count(ctx context.Context) (int, error)
}
