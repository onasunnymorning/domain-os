package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ICANNRepository is the interface for the ICANNRepository
type ICANNRepository interface {
	// List the spec5 labels from the ICANN Spec5 Registry
	ListSpec5Labels(ctx context.Context) ([]*entities.Spec5Label, error)
}
