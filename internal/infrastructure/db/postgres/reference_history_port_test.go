package postgres_test

import (
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// The repositories package imports this one, so the ports cannot be
// asserted beside their implementations: they are asserted here.
var (
	_ repositories.GTLDApplicationHistoryRepository = (*postgres.ReferenceRepository)(nil)
	_ repositories.IANARegistrarNameRepository      = (*postgres.IANARegistrarRepository)(nil)
)
