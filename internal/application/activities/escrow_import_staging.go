package activities

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// stagedAuxTables are the tables of the base database that hold no registrar
// ID and are copied into the staged database as they are. A table the base
// database lacks is skipped, so one that exists only when its CSV was staged
// stays absent.
//
// Every table services.CSVToSQLiteService creates is staged by
// buildStagedDatabase or listed in TestBuildStagedDatabase_StagesEveryTable as
// left behind on purpose: an ingest step reads the staged database only, so a
// table missing from this list is data the import drops without a word.
var stagedAuxTables = []string{
	"host_addresses", "domain_hosts", "domain_statuses", services.StagedContactStatusesTable, "host_statuses",
	"domain_nameservers", "domain_rgp_statuses", "nndns", "registrars", "registrar_mapping", "registrar_postal_info",
	services.StagedDSRecordsTable, services.StagedContactPostalInfoTable, stagedContactRefilingsTable,
}

// buildStagedDatabase creates the staged database at stagedPath from the base
// database at srcPath: the tables that name a registrar with the deposit's IDs
// replaced by ClIDs from registrar_mapping, and stagedAuxTables as they are.
// The hosts are then made to follow the per-registrar host model
// (conformStagedHosts), which needs the TLD being imported to tell an
// internal host from an external one.
func buildStagedDatabase(ctx context.Context, srcPath, stagedPath, tld string, logger stagingLogger) error {
	db, err := sql.Open("sqlite", stagedPath)
	if err != nil {
		return fmt.Errorf("open staged db failed: %w", err)
	}
	defer db.Close()
	// The attached database and the mapping lookup belong to one connection.
	db.SetMaxOpenConns(1)

	// Attach Source DB
	if _, err := db.Exec(`ATTACH DATABASE ? AS src`, srcPath); err != nil {
		return fmt.Errorf("attach failed: %w", err)
	}

	// Build a pre-normalized mapping lookup table (once).
	// This eliminates the TRIM()/COLLATE NOCASE overhead that was defeating index
	// usage on the PRIMARY KEY. ~500 rows, instant to build.
	if _, err := db.Exec(`
		CREATE TEMP TABLE _mapping AS 
		SELECT TRIM(LOWER(escrow_id)) AS eid, registrar_clid 
		FROM src.registrar_mapping
		WHERE registrar_clid IS NOT NULL AND registrar_clid != ''
	`); err != nil {
		return fmt.Errorf("build mapping lookup failed: %w", err)
	}
	if _, err := db.Exec(`CREATE INDEX _idx_mapping_eid ON _mapping(eid)`); err != nil {
		return fmt.Errorf("index mapping lookup failed: %w", err)
	}

	stageTable := func(table string, strictCols []string, nullableCols []string) error {
		return stageMappedTable(db, logger, table, strictCols, nullableCols)
	}

	// Stage entity tables (single indexed-lookup UPDATE each)
	if err := stageTable("contacts", []string{"clID"}, []string{"crRr", "upRr"}); err != nil {
		return fmt.Errorf("stage contacts failed: %w", err)
	}
	if err := stageTable("hosts", []string{"clID"}, []string{"crRr", "upRr"}); err != nil {
		return fmt.Errorf("stage hosts failed: %w", err)
	}
	if err := stageTable("domains", []string{"clID"}, []string{"crRr", "upRr"}); err != nil {
		return fmt.Errorf("stage domains failed: %w", err)
	}

	// The deposit's transfer blocks, when they were staged: both registrars
	// of each become ClIDs, and one that is not mapped keeps the deposit's ID
	// so that QA can name it.
	if err := stageTable(services.StagedDomainTransfersTable, []string{"re_rr", "ac_rr"}, nil); err != nil {
		return fmt.Errorf("stage domain transfers failed: %w", err)
	}

	// Copy the tables that hold no registrar ID as they are.
	for _, t := range stagedAuxTables {
		// #nosec G201 -- t is a compile-time literal from stagedAuxTables
		if _, err := db.Exec(fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s AS SELECT * FROM src.%s", t, t)); err != nil {
			if strings.Contains(err.Error(), "no such table") {
				logger.Warn("⚠️ ApplyRegistrarMappings: missing aux table in source, skipping", "table", t)
				continue
			}
			return fmt.Errorf("stage aux table %s failed: %w", t, err)
		}
	}

	// The importer reads the DS records of a batch of domains by name, once a
	// batch. The copy carries no index, and without one every batch would scan
	// the table.
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_staged_domain_ds_records_domain ON ` + services.StagedDSRecordsTable + `(domain_name)`); err != nil && !strings.Contains(err.Error(), "no such table") {
		return fmt.Errorf("index staged DS records failed: %w", err)
	}

	// The same for a batch of contacts' postal info and statuses, by contact ID.
	for _, t := range []string{services.StagedContactPostalInfoTable, services.StagedContactStatusesTable} {
		// #nosec G201 -- t is a compile-time constant
		if _, err := db.Exec(fmt.Sprintf("CREATE INDEX IF NOT EXISTS idx_staged_%s_contact ON %s(contact_id)", t, t)); err != nil && !strings.Contains(err.Error(), "no such table") {
			return fmt.Errorf("index staged %s failed: %w", t, err)
		}
	}

	// A host name with an invisible character in it is staged without it,
	// before the hosts are made per registrar, so that the copies carry the
	// repaired name. The gate lists every repair to acknowledge.
	repaired, err := repairStagedHostNames(ctx, db)
	if err != nil {
		return err
	}
	for _, r := range repaired {
		logger.Info("ApplyRegistrarMappings: host name repaired",
			"inDeposit", r.Old, "stagedAs", r.New, "removed", strings.Join(r.Removed, " "),
			"links", r.Links, "domains", r.Domains, "merged", r.Merged)
	}

	// Hosts are per registrar here, whatever the deposit's registry does.
	conformed, err := conformStagedHosts(ctx, db, tld)
	if err != nil {
		return err
	}
	if err := recordHostConformance(ctx, db, conformed); err != nil {
		return err
	}
	logger.Info("ApplyRegistrarMappings: hosts made per registrar",
		"inDeposit", conformed.InDeposit, "created", conformed.Created,
		"droppedUnused", conformed.Dropped, "withoutAddresses", conformed.WithoutAddresses,
		"after", conformed.After)

	// Detach
	_, _ = db.Exec("DETACH DATABASE src") // best-effort cleanup of a scratch object

	// Close the DB to ensure WAL is flushed to the main file
	return db.Close()
}
