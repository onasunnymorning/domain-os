package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/onasunnymorning/domain-os/cmd/api/ry-admin/config"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	sharedconfig "github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// connectForCommand opens the database for a one-off command. No migration
// here: the app has run or will run it.
func connectForCommand(logger *zap.Logger) *gorm.DB {
	dbCfg, err := sharedconfig.LoadDatabase()
	if err != nil {
		logger.Fatal("Database configuration is invalid", zap.Error(err))
	}
	gormDB, err := postgres.NewConnection(postgres.Config(dbCfg))
	if err != nil {
		logger.Fatal("Failed to connect to the database", zap.Error(err))
	}
	return gormDB
}

// runInitRegistrars makes the reserved registrars exist: the three IANA
// IDs every gTLD registry keeps an account for (pre-delegation testing #1
// and #2, and ICANN's SLA monitoring). It is everything a new installation
// starts with; every other registrar is provisioned from the directory
// when something needs it (ADR 0028). It reaches no network and running it
// again changes nothing.
func runInitRegistrars(cfg *config.AdminApiConfig, logger *zap.Logger) {
	gormDB := connectForCommand(logger)
	registrarRepo := postgres.NewGormRegistrarRepository(gormDB)
	registrarService := services.NewRegistrarService(registrarRepo, postgres.NewPostgresEventPublisher(gormDB, logger, cfg.LogEvents))

	created, err := ensureReservedRegistrars(context.Background(), registrarService)
	if err != nil {
		logger.Fatal("Failed to create the reserved registrars", zap.Error(err))
	}
	logger.Info("Reserved registrars are in place", zap.Strings("created", created), zap.Int("reserved", len(entities.SpecialReservedGurIDs)))
}

// reservedRegistrarCreator is the part of the registrar service the
// reserved registrars are made with.
type reservedRegistrarCreator interface {
	GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error)
	Create(ctx context.Context, cmd *commands.CreateRegistrarCommand) (*entities.Registrar, error)
}

// ensureReservedRegistrars creates each reserved registrar that does not
// exist yet and returns the ClIDs it created. They are ICANN's accounts,
// so they carry ICANN's public address; they are created provisioned, and
// an operator connects one when its testing or monitoring starts.
func ensureReservedRegistrars(ctx context.Context, svc reservedRegistrarCreator) ([]string, error) {
	gurIDs := make([]int, 0, len(entities.SpecialReservedGurIDs))
	for gurID := range entities.SpecialReservedGurIDs {
		gurIDs = append(gurIDs, gurID)
	}
	sort.Ints(gurIDs)

	created := []string{}
	for _, gurID := range gurIDs {
		if _, err := svc.GetByGurID(ctx, gurID); err == nil {
			continue
		} else if !errors.Is(err, entities.ErrRegistrarNotFound) {
			return created, fmt.Errorf("look up reserved registrar %d: %w", gurID, err)
		}
		clid, _ := entities.SpecialReservedClID(gurID)
		addr, err := entities.NewAddress("Los Angeles", "US")
		if err != nil {
			return created, err
		}
		postal, err := entities.NewRegistrarPostalInfo("int", addr)
		if err != nil {
			return created, err
		}
		if _, err := svc.Create(ctx, &commands.CreateRegistrarCommand{
			ClID: clid, Name: entities.SpecialReservedGurIDs[gurID], GurID: gurID,
			Email:      "globalsupport@icann.org",
			PostalInfo: [2]*entities.RegistrarPostalInfo{postal, nil},
			Status:     string(entities.RegistrarStatusOK),
			IANAStatus: entities.IANARegistrarStatusReserved,
		}); err != nil {
			return created, fmt.Errorf("create reserved registrar %s: %w", clid, err)
		}
		created = append(created, clid)
	}
	return created, nil
}

// runPruneRegistrars deletes the registrars the old first sync created
// that nothing uses (ADR 0028). Without --apply it only lists them.
func runPruneRegistrars(logger *zap.Logger, args []string) {
	apply := len(args) > 0 && args[0] == "--apply"
	if len(args) > 0 && !apply {
		logger.Fatal("prune-registrars takes no argument, or --apply to delete", zap.Strings("args", args))
	}
	clids, err := postgres.PruneUnusedRegistrars(context.Background(), connectForCommand(logger), apply)
	if err != nil {
		logger.Fatal("Failed to prune registrars", zap.Error(err))
	}
	for _, clid := range clids {
		fmt.Fprintln(os.Stdout, clid)
	}
	if apply {
		logger.Info("Deleted the registrars nothing uses", zap.Int("deleted", len(clids)))
		return
	}
	logger.Info("Dry run: these registrars would be deleted; run again with --apply to delete them", zap.Int("unused", len(clids)))
}
