package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// IANARepository is the interface for the IANARepository
type IANARepository interface {
	// List the registrars from the IANA Registrar List
	ListRegistrars(ctx context.Context) ([]*entities.IANARegistrar, error)
}
