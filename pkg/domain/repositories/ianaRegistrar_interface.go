package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// IANARegistrarRepository reads the stored directory of IANA registrars.
// It is written whole by repositories.ReferenceRepository.ReplaceIANARegistrars,
// with its freshness.
type IANARegistrarRepository interface {
	List(ctx context.Context, pageSize int, pageCursor, nameSearchString, status string) ([]*entities.IANARegistrar, error)
	// GetByGurID returns the entry with this IANA ID; none is
	// entities.ErrDirectoryRegistrarNotFound.
	GetByGurID(ctx context.Context, gurID int) (*entities.IANARegistrar, error)
	Count(ctx context.Context) (int, error)
}
