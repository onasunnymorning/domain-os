package postgres_test

import (
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// The repositories package imports the postgres one, so the port cannot be
// named beside its implementation. No service takes it yet; until one
// does, this is what fails when the two drift apart.
var _ repositories.RegistryReportRepository = (*postgres.RegistryReportRepository)(nil)
