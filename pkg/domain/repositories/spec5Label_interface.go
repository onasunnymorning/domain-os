package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// Spec5LabelRepository reads the stored Specification 5 labels. They are
// written whole by repositories.ReferenceRepository.ReplaceSpec5Labels, with
// their freshness.
type Spec5LabelRepository interface {
	List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.Spec5Label, string, error)
}
