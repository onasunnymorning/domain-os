package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// Spec5LabelRepository is the interface for the Spec5LabelRepository
// This is our own internal repository
type Spec5LabelRepository interface {
	// UpdateAll replaces the stored labels with labels, in one
	// transaction: on any failure the stored labels are as they were. A
	// list that is empty or much shorter than the stored one is refused
	// with entities.ErrReferenceShrunk
	// (entities.CheckReferenceReplacement); allowShrink lets a shorter,
	// non-empty list through.
	UpdateAll(ctx context.Context, labels []*entities.Spec5Label, allowShrink bool) error
	List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.Spec5Label, string, error)
}
