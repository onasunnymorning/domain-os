package postgres_test

import (
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// The repositories package imports the postgres one, so the port cannot be
// named beside its implementation.
var _ repositories.PeerLinkRepository = (*postgres.PeerLinkRepository)(nil)
