package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/onasunnymorning/domain-os/internal/buildinfo"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/bootstrap"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/snowflakeidgenerator"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/storage"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"gorm.io/gorm"
)

// workerMinOpenConns is the smallest DB_MAX_OPEN_CONNS the worker accepts:
// the GORM pool's minimum plus one connection for the escrow importers.
const workerMinOpenConns = postgres.MinMaxOpenConns + 1

func main() {
	log.Printf("unified-worker version=%s sha=%s", buildinfo.Version, buildinfo.GitSHA)

	// Refuse to run activities against a schema older than this build,
	// before anything polls a queue. The lifecycle, TLD-cleanup and
	// escrow-import activities mint or show ROIDs, so the worker does not
	// start without the installation's repository ID (ADR 0017). The one
	// pool opened here is shared by every activity: each constructor used to
	// open its own, a dozen unbounded pools on one database.
	repositoryID, err := config.LoadRepositoryID()
	if err != nil {
		log.Fatalf("Refusing to start: %v", err)
	}
	// Both pools live as long as the process, like the Temporal client's
	// connections: nothing closes them on the way out.
	db, importPool := openDB(repositoryID)
	log.Printf("unified-worker ROID repository ID %s", repositoryID)
	// The lifecycle and import activities mint ROIDs on the process's node.
	if id, set, err := config.LoadSnowflakeNodeID(); err != nil {
		log.Fatalf("Refusing to start: %v", err)
	} else if set {
		if err := snowflakeidgenerator.SetNodeID(id); err != nil {
			log.Fatalf("Refusing to start: %v", err)
		}
		log.Printf("unified-worker snowflake node %d (from SNOWFLAKE_NODE_ID)", id)
	} else {
		log.Printf("unified-worker snowflake node derived from the host; set SNOWFLAKE_NODE_ID per replica")
	}
	// Create a shared Temporal client
	cfg := temporal.NewClientConfigFromEnv("")

	client, err := temporal.GetTemporalClient(cfg)
	if err != nil {
		log.Fatalln("unable to create Temporal client", err)
	}
	defer client.Close()

	// Self-healing infrastructure: ensure all schedules exist.
	// Idempotent — safe to run on every startup/deploy.
	sweepInterval, err := config.EscrowIntakeSweepInterval()
	if err != nil {
		log.Printf("WARNING: %v", err) // #nosec G706 -- the value is quoted with %q, which escapes control characters
	}
	tmchCfg, err := config.LoadTMCH()
	if err != nil {
		log.Printf("WARNING: %v", err) // #nosec G706 -- the value is quoted with %q, which escapes control characters
	}
	referenceCfg, err := config.LoadReference()
	if err != nil {
		log.Printf("WARNING: %v", err) // #nosec G706 -- the value is quoted with %q, which escapes control characters
	}
	bootstrap.EnsureTemporalInfrastructure(client, bootstrap.Options{EscrowIntakeSweepInterval: sweepInterval, TMCHRefreshInterval: tmchCfg.RefreshInterval, ReferenceRefreshInterval: referenceCfg.RefreshInterval, RegistryReportsInterval: referenceCfg.RegistryReportsInterval})

	// Self-healing infrastructure: ensure all storage buckets exist.
	// Idempotent — safe to run on every startup/deploy.
	storage.EnsureBuckets(context.Background())

	// --- Workers Setup ---

	// 1. fast-ops worker (queue: fast-ops)
	// Low-latency, sub-minute activities.
	fastOpsWorker := worker.New(client, temporal.QueueFastOps, worker.Options{
		MaxConcurrentWorkflowTaskPollers:   5,
		MaxConcurrentActivityTaskPollers:   5,
		MaxConcurrentActivityExecutionSize: 50,
	})

	// 2. scheduled worker (queue: scheduled)
	// Periodic background work.
	scheduledWorker := worker.New(client, temporal.QueueScheduled, worker.Options{
		MaxConcurrentWorkflowTaskPollers:   4,
		MaxConcurrentActivityTaskPollers:   4,
		MaxConcurrentActivityExecutionSize: 20,
	})

	// 3. heavy-batch worker (queue: heavy-batch)
	// Multi-hour, resource-intensive operations.
	heavyBatchWorker := worker.New(client, temporal.QueueHeavyBatch, worker.Options{
		MaxConcurrentWorkflowTaskPollers:   3,
		MaxConcurrentActivityTaskPollers:   3,
		MaxConcurrentActivityExecutionSize: 5,
	})

	// 4. lifecycle worker (queue: lifecycle)
	// Domain state-machine transitions.
	lifecycleWorker := worker.New(client, temporal.QueueLifecycle, worker.Options{
		MaxConcurrentWorkflowTaskPollers:   4,
		MaxConcurrentActivityTaskPollers:   4,
		MaxConcurrentActivityExecutionSize: 30,
	})

	// 5. drainDataWorker (queue: data-pipeline - DEPRECATED)
	// Temporary worker to drain in-flight workflows on the old data queue.
	drainDataWorker := worker.New(client, temporal.QueueData, worker.Options{
		MaxConcurrentWorkflowTaskPollers: 2,
		MaxConcurrentActivityTaskPollers: 2,
	})

	// 6. drainLifecycleWorker (queue: object-lifecycle - DEPRECATED)
	// Temporary worker to drain in-flight workflows on the old lifecycle queue.
	drainLifecycleWorker := worker.New(client, temporal.QueueLifecycleDeprecated, worker.Options{
		MaxConcurrentWorkflowTaskPollers: 2,
		MaxConcurrentActivityTaskPollers: 2,
	})

	// --- Workflows Registration ---
	//
	// Workflows whose function name ends in "Workflow" register under an explicit
	// type name without the suffix (see workflows/workflow_type_names.go). The
	// drain workers must use the same names as the live ones: a workflow's type
	// is persisted in its history, and every worker that polls its queue has to
	// agree on it.

	// Fast Ops
	fastOpsWorker.RegisterWorkflowWithOptions(workflows.CheckSerialDriftWorkflow, workflow.RegisterOptions{Name: workflows.CheckSerialDriftTypeName})
	fastOpsWorker.RegisterWorkflow(workflows.UpdateFX)

	// Scheduled
	scheduledWorker.RegisterWorkflowWithOptions(workflows.SyncSpec5Workflow, workflow.RegisterOptions{Name: workflows.SyncSpec5TypeName})
	scheduledWorker.RegisterWorkflow(workflows.EventRelay)
	scheduledWorker.RegisterWorkflow(workflows.EventPrune)
	scheduledWorker.RegisterWorkflow(workflows.RefreshTMCH)
	scheduledWorker.RegisterWorkflow(workflows.RefreshReferenceData)
	scheduledWorker.RegisterWorkflow(workflows.RefreshHostNames)
	scheduledWorker.RegisterWorkflow(workflows.RefreshRegistryReports)
	scheduledWorker.RegisterWorkflow(workflows.LookupRegistrarReference)
	scheduledWorker.RegisterWorkflow(workflows.ExportList)
	scheduledWorker.RegisterWorkflowWithOptions(workflows.Spec5SweepWorkflow, workflow.RegisterOptions{Name: workflows.Spec5SweepTypeName})
	scheduledWorker.RegisterWorkflow(workflows.ReconcileRegistrars)
	scheduledWorker.RegisterWorkflowWithOptions(workflows.EscrowIntakeSweepWorkflow, workflow.RegisterOptions{Name: workflows.EscrowIntakeSweepTypeName})

	// Heavy Batch
	heavyBatchWorker.RegisterWorkflowWithOptions(workflows.EscrowImportWorkflow, workflow.RegisterOptions{Name: workflows.EscrowImportTypeName})
	heavyBatchWorker.RegisterWorkflowWithOptions(workflows.EscrowValidationWorkflow, workflow.RegisterOptions{Name: workflows.EscrowValidationTypeName})
	heavyBatchWorker.RegisterWorkflowWithOptions(workflows.EscrowKeyProbeWorkflow, workflow.RegisterOptions{Name: workflows.EscrowKeyProbeTypeName})
	heavyBatchWorker.RegisterWorkflowWithOptions(workflows.EscrowSanitizeWorkflow, workflow.RegisterOptions{Name: workflows.EscrowSanitizeTypeName})
	heavyBatchWorker.RegisterWorkflowWithOptions(workflows.EscrowIntakeWorkflow, workflow.RegisterOptions{Name: workflows.EscrowIntakeTypeName})
	heavyBatchWorker.RegisterWorkflowWithOptions(workflows.TLDCleanupWorkflow, workflow.RegisterOptions{Name: workflows.TLDCleanupTypeName})

	// Lifecycle
	lifecycleWorker.RegisterWorkflow(workflows.ExpiryLoop)
	lifecycleWorker.RegisterWorkflow(workflows.PurgeLoop)
	lifecycleWorker.RegisterWorkflowWithOptions(workflows.RestoreWorkflow, workflow.RegisterOptions{Name: workflows.RestoreTypeName})
	lifecycleWorker.RegisterWorkflow(workflows.TransferApprovalLoop)
	lifecycleWorker.RegisterWorkflow(workflows.TombstoneBackfill)

	// Drain Data (Deprecated data-pipeline)
	drainDataWorker.RegisterWorkflowWithOptions(workflows.EscrowImportWorkflow, workflow.RegisterOptions{Name: workflows.EscrowImportTypeName})
	drainDataWorker.RegisterWorkflowWithOptions(workflows.TLDCleanupWorkflow, workflow.RegisterOptions{Name: workflows.TLDCleanupTypeName})
	drainDataWorker.RegisterWorkflow(workflows.UpdateFX)
	drainDataWorker.RegisterWorkflowWithOptions(workflows.SyncSpec5Workflow, workflow.RegisterOptions{Name: workflows.SyncSpec5TypeName})
	drainDataWorker.RegisterWorkflowWithOptions(workflows.Spec5SweepWorkflow, workflow.RegisterOptions{Name: workflows.Spec5SweepTypeName})
	drainDataWorker.RegisterWorkflow(workflows.EventRelay)
	drainDataWorker.RegisterWorkflow(workflows.EventPrune)
	drainDataWorker.RegisterWorkflow(workflows.TombstoneBackfill)
	drainDataWorker.RegisterWorkflowWithOptions(workflows.CheckSerialDriftWorkflow, workflow.RegisterOptions{Name: workflows.CheckSerialDriftTypeName})

	// Drain Lifecycle (Deprecated object-lifecycle)
	drainLifecycleWorker.RegisterWorkflow(workflows.ExpiryLoop)
	drainLifecycleWorker.RegisterWorkflow(workflows.PurgeLoop)
	drainLifecycleWorker.RegisterWorkflowWithOptions(workflows.RestoreWorkflow, workflow.RegisterOptions{Name: workflows.RestoreTypeName})

	// --- Activities Registration ---

	// 1. Basic/Standalone Activities

	// UpdateFX (Fast Ops + Drain Data)
	// activities.UpdateFX (HTTP) is deprecated — registered only to drain
	// in-flight executions. New runs use FXActivities.UpdateFXRates below.
	fastOpsWorker.RegisterActivity(activities.UpdateFX)   //nolint:staticcheck // SA1019: registering the deprecated activity is the point — in-flight executions on the drain queues cannot complete without it.
	drainDataWorker.RegisterActivity(activities.UpdateFX) //nolint:staticcheck // SA1019: registering the deprecated activity is the point — in-flight executions on the drain queues cannot complete without it.

	// FX Rates Activities (Fast Ops + Drain Data)
	fxActs, err := activities.NewFXActivities(db)
	if err != nil {
		log.Printf("WARNING: FX activities not available (DB not configured): %v", err)
	} else {
		fastOpsWorker.RegisterActivity(fxActs)
		drainDataWorker.RegisterActivity(fxActs)
	}

	// TMCH data (ADR 0024 §4): the feed's URLs and credentials come from the
	// environment (INV-17); without credentials the refresh does nothing.
	scheduledWorker.RegisterActivity(activities.NewTMCHActivities(db, tmch.Config{
		CertificatesURL: tmchCfg.CertificatesURL, CRLURL: tmchCfg.CRLURL, SMDRLURL: tmchCfg.SMDRLURL, DNLURL: tmchCfg.DNLURL,
		Username: tmchCfg.Username, Password: tmchCfg.Password,
	}))
	// Ecosystem reference data (ADR 0027): the sources' URLs come from the
	// environment (INV-17); a source set to off is not fetched.
	scheduledWorker.RegisterActivity(activities.NewReferenceActivities(db, reference.Config{
		GTLDsURL: referenceCfg.GTLDsURL, RootTLDsURL: referenceCfg.RootTLDsURL, RDAPBootstrapURL: referenceCfg.RDAPBootstrapURL, RootRDAPURL: referenceCfg.RootRDAPURL,
		PublicSuffixListURL: referenceCfg.PublicSuffixListURL, AccreditedRegistrarsURL: referenceCfg.ICANNRegistrarsURL,
	}, referenceCfg.RootRDAPInterval, reference.RegistrarLookupConfig{
		RDAP: referenceCfg.RegistrarLookupRDAP, WHOISServer: referenceCfg.RegistrarLookupWHOISServer,
	}, referenceCfg.RegistrarLookupInterval))
	if !referenceCfg.RegistrarLookupRDAP {
		log.Printf("unified-worker registrar lookups ask no RDAP service (REGISTRAR_LOOKUP_RDAP=off)")
	}
	if referenceCfg.RegistrarLookupWHOISServer == "" {
		log.Printf("unified-worker registrar lookups ask no WHOIS service (REGISTRAR_LOOKUP_WHOIS_SERVER is off or not a host)")
	}
	for _, off := range []struct{ source, url, setting string }{
		{"icann-gtlds", referenceCfg.GTLDsURL, "ICANN_GTLDS_URL"},
		{"iana-tlds", referenceCfg.RootTLDsURL, "IANA_TLDS_URL"},
		{"iana-rdap-bootstrap", referenceCfg.RDAPBootstrapURL, "IANA_RDAP_BOOTSTRAP_URL"},
		{"iana-rdap", referenceCfg.RootRDAPURL, "IANA_RDAP_URL or IANA_RDAP_INTERVAL"},
		{"public-suffix-list", referenceCfg.PublicSuffixListURL, "PUBLIC_SUFFIX_LIST_URL"},
		{"icann-registrars", referenceCfg.ICANNRegistrarsURL, "ICANN_REGISTRARS_URL"},
	} {
		if off.url == "" {
			log.Printf("unified-worker reference source %s is off (%s=off); refresh-reference-data does not fetch it", off.source, off.setting)
		}
	}

	// ICANN's monthly registry reports (ADR 0029): one request at a time,
	// the crawl delay kept across workers through the database. The address,
	// the contact sent with a request and the spacing come from the
	// environment (INV-17).
	scheduledWorker.RegisterActivity(activities.NewRegistryReportActivities(db, reference.RegistryReportsConfig{
		BaseURL: referenceCfg.RegistryReportsURL, Contact: referenceCfg.RegistryReportsContact, Spacing: referenceCfg.RegistryReportsSpacing,
	}))
	if referenceCfg.RegistryReportsURL == "" {
		log.Printf("unified-worker registry reports are off (ICANN_REGISTRY_REPORTS_URL=off); refresh-registry-reports asks for nothing")
	} else {
		log.Printf("unified-worker registry reports: refresh-registry-reports runs every %s, requests %s apart", referenceCfg.RegistryReportsInterval, referenceCfg.RegistryReportsSpacing)
	}

	if tmchCfg.Configured() {
		log.Printf("unified-worker TMCH feed configured; refresh-tmch runs every %s", tmchCfg.RefreshInterval)
	} else {
		log.Printf("unified-worker TMCH feed not configured (TMCH_USERNAME/TMCH_PASSWORD unset); refresh-tmch does nothing")
	}

	// List exports (ADR 0031): the exports too large for the API to answer
	// in a request are written here.
	scheduledWorker.RegisterActivity(activities.NewExportActivities(db, repositoryID))
	// The figures kept per host name (ADR 0034).
	scheduledWorker.RegisterActivity(activities.NewHostNameActivities(db))

	// The IANA registrar directory with the reconcile against it (ADR
	// 0028), and the Specification 5 labels: fetched and stored on the
	// worker's own database connection. A source set to off is not fetched.
	directoryActs := activities.NewDirectoryActivities(db, reference.Config{
		RegistrarsURL: referenceCfg.IANARegistrarsURL, Spec5URL: referenceCfg.ICANNSpec5URL,
	})
	scheduledWorker.RegisterActivity(directoryActs)
	drainDataWorker.RegisterActivity(directoryActs)

	// Escrow Import (Heavy Batch + Drain Data). The importer's driver has a
	// pool apart from the GORM one; both come out of the same budget.
	escrowImportActs := &activities.EscrowImportActivities{RepositoryID: repositoryID, ImportPool: importPool}
	heavyBatchWorker.RegisterActivity(escrowImportActs)
	drainDataWorker.RegisterActivity(escrowImportActs)

	// Escrow Validation / EVE (Heavy Batch). Declines to register when its
	// database or object stores are not configured; keys come from the key
	// registry per run (issue #412, ADR-0007; issue #429, ADR-0009).
	eveActs, err := activities.NewEscrowValidationActivities(db)
	if err != nil {
		log.Printf("WARNING: escrow validation activities not available: %v", err)
	} else {
		heavyBatchWorker.RegisterActivity(eveActs)
	}

	// Escrow sFTP intake. The sweep lists the inbox on Scheduled; each intake
	// claims and settles its pair on Heavy Batch, beside the validation it
	// starts. Registered even when ESCROW_INTAKE_SFTP_ENABLED is off, so the
	// always-present schedule finds nothing to do rather than failing.
	if intakeActs, err := newEscrowIntakeActivities(db); err != nil {
		log.Printf("WARNING: escrow intake activities not available: %v", err)
	} else {
		scheduledWorker.RegisterActivity(intakeActs)
		heavyBatchWorker.RegisterActivity(intakeActs)
	}

	// Escrow key registry probe (Heavy Batch, where the escrow activities that
	// use the keys run). Registers without a key store: public keys still
	// probe, and a private one records KEY_STORE_NOT_CONFIGURED (issue #429).
	keyActs, err := activities.NewEscrowKeyActivities(db)
	if err != nil {
		log.Printf("WARNING: escrow key activities not available: %v", err)
	} else {
		heavyBatchWorker.RegisterActivity(keyActs)
	}

	// Escrow derivative sanitization (Heavy Batch). The pseudonymisation key is
	// resolved per run from the key registry (issue #429); a run that finds no
	// usable key records TOKEN_KEY_UNAVAILABLE rather than producing anything.
	sanitizeActs, err := activities.NewEscrowSanitizeActivities(db)
	if err != nil {
		log.Printf("WARNING: escrow sanitization activities not available: %v", err)
	} else {
		heavyBatchWorker.RegisterActivity(sanitizeActs)
	}

	// Registrar & Basic Lifecycle activities
	// These are split between Scheduled/Lifecycle (new) and Drain Lifecycle (deprecated)

	// Lifecycle Basic Activities
	lifecycleBasicActs := []interface{}{
		activities.CheckDomainCanAutoRenew,  //nolint:staticcheck // SA1019: registering the deprecated activity is the point — in-flight executions on the drain queues cannot complete without it.
		activities.CheckDomainsCanAutoRenew, //nolint:staticcheck // SA1019: registering the deprecated activity is the point — in-flight executions on the drain queues cannot complete without it.
		activities.GetExpiredDomainCount,
		activities.ListExpiringDomains,
		activities.AutoRenewDomain,
		activities.ExpireDomain,
		activities.PurgeDomain,
		activities.GetPurgeableDomainCount,
		activities.ListPurgeableDomains,
		activities.ReleaseOffset,
		activities.ShuffleForRelease,
		activities.ListRestoredDomains,
		activities.GetDomain,
		activities.RenewDomain,
		activities.SetDomainStatus,
		activities.UnSetDomainStatus,
	}
	for _, act := range lifecycleBasicActs {
		lifecycleWorker.RegisterActivity(act)
		drainLifecycleWorker.RegisterActivity(act)
	}

	// 2. Resource-Dependent Activities (requiring DB and/or S3)

	// Lifecycle Batch Activities (Lifecycle + Drain Lifecycle)
	lifecycleActs, err := activities.NewLifecycleActivities(db, repositoryID)
	if err != nil {
		log.Printf("WARNING: Lifecycle batch activities not available (DB not configured): %v", err)
	} else {
		lifecycleWorker.RegisterActivity(lifecycleActs)
		drainLifecycleWorker.RegisterActivity(lifecycleActs)
	}

	// TLD Cleanup Activities (Heavy Batch + Drain Data)
	tldActs, err := activities.NewTLDCleanupActivities(db, repositoryID)
	if err != nil {
		log.Printf("WARNING: TLD cleanup activities not available (DB/S3 not configured): %v", err)
	} else {
		heavyBatchWorker.RegisterActivity(tldActs.CheckTLDCanBeDeleted)
		heavyBatchWorker.RegisterActivity(tldActs.PlanTLDCleanup)
		heavyBatchWorker.RegisterActivity(tldActs.BackupTLDAssets)
		heavyBatchWorker.RegisterActivity(tldActs.DeleteTLDAssets)

		drainDataWorker.RegisterActivity(tldActs.CheckTLDCanBeDeleted)
		drainDataWorker.RegisterActivity(tldActs.PlanTLDCleanup)
		drainDataWorker.RegisterActivity(tldActs.BackupTLDAssets)
		drainDataWorker.RegisterActivity(tldActs.DeleteTLDAssets)
	}

	// Spec5 Sweep Activities (Scheduled + Drain Data)
	spec5SweepActs, err := activities.NewSpec5SweepActivities(db)
	if err != nil {
		log.Printf("WARNING: Spec5 sweep activities not available (DB/S3 not configured): %v", err)
	} else {
		scheduledWorker.RegisterActivity(spec5SweepActs.SweepSpec5Labels)
		drainDataWorker.RegisterActivity(spec5SweepActs.SweepSpec5Labels)
	}

	// Event Relay Activities (Scheduled + Drain Data)
	eventRelayActs, err := activities.NewEventRelayActivities(db)
	if err != nil {
		log.Printf("WARNING: Event relay activities not available (DB/S3 not configured): %v", err)
	} else {
		scheduledWorker.RegisterActivity(eventRelayActs)
		drainDataWorker.RegisterActivity(eventRelayActs)
	}

	// Tombstone Backfill Activities (Lifecycle + Drain Data)
	backfillActs, err := activities.NewTombstoneBackfillActivities(db)
	if err != nil {
		log.Printf("WARNING: Tombstone backfill activities not available (DB not configured): %v", err)
	} else {
		lifecycleWorker.RegisterActivity(backfillActs)
		drainDataWorker.RegisterActivity(backfillActs)
	}

	// Serial Drift Activities (Fast Ops + Drain Data)
	driftActs, err := activities.NewSerialDriftActivities(db)
	if err != nil {
		log.Printf("WARNING: Serial drift activities not available (DB not configured): %v", err)
	} else {
		fastOpsWorker.RegisterActivity(driftActs)
		drainDataWorker.RegisterActivity(driftActs)
	}

	// Start all workers concurrently. worker.InterruptCh() returns a channel
	// that is closed on SIGINT/SIGTERM, which gracefully stops all workers.
	interruptCh := worker.InterruptCh()

	errCh := make(chan error, 6)
	go func() { errCh <- fastOpsWorker.Run(interruptCh) }()
	go func() { errCh <- scheduledWorker.Run(interruptCh) }()
	go func() { errCh <- heavyBatchWorker.Run(interruptCh) }()
	go func() { errCh <- lifecycleWorker.Run(interruptCh) }()
	go func() { errCh <- drainDataWorker.Run(interruptCh) }()
	go func() { errCh <- drainLifecycleWorker.Run(interruptCh) }()

	// Wait for any worker to exit (error or interrupt)
	if err := <-errCh; err != nil {
		log.Println("worker exited with error:", err)
		// os.Exit skips defers, so close the Temporal client explicitly. The
		// deferred Close never runs on this path, so it is not closed twice.
		client.Close()
		os.Exit(1) //nolint:gocritic // exitAfterDefer: the deferred Close is what the line above just did explicitly, precisely because os.Exit skips it.
	}
}

// newEscrowIntakeActivities wires the sFTP intake activities from the
// environment (INV-17): its configuration, the database holding validation
// runs, and the escrow bucket.
func newEscrowIntakeActivities(db *gorm.DB) (*activities.EscrowIntakeActivities, error) {
	cfg, err := config.LoadEscrowIntake()
	if err != nil {
		return nil, err
	}
	store, err := storage.NewS3ClientFromEnv()
	if err != nil {
		return nil, fmt.Errorf("escrow bucket: %w", err)
	}
	return activities.NewEscrowIntakeActivities(store, postgres.NewEscrowValidationRunRepository(db), activities.EscrowIntakeConfig{
		Enabled: cfg.Enabled, AllowPlaintext: cfg.AllowPlaintext, Prefix: cfg.Prefix,
	})
}

// openDB opens the worker's one GORM pool and runs the schema guard
// (docs/adr/0010-database-migrations.md) on it, exiting when the guard
// refuses. A connection failure is fatal too: a worker that cannot reach the
// database cannot do useful work, and failing here names the cause instead of
// failing every activity later. It also opens the one pool the escrow
// importers share, out of the same budget.
func openDB(repositoryID entities.RepositoryID) (db *gorm.DB, importPool *services.ImportPool) {
	dbCfg, err := config.LoadDatabase()
	if err != nil {
		log.Fatalf("Refusing to start: %v", err)
	}
	// One budget, DB_MAX_OPEN_CONNS, split between the GORM pool every
	// activity shares and the escrow importers' one shared (go-pg) pool: a
	// quarter of it, at least one and at most DefaultImportConns, for the
	// importers, the rest for GORM. The sum never exceeds the budget, so
	// the budget must leave GORM its minimum beside one import connection.
	if dbCfg.MaxOpenConns < workerMinOpenConns {
		log.Fatalf("Refusing to start: DB_MAX_OPEN_CONNS=%d is below %d, the least the worker needs (%d for its shared pool and one for the escrow importer)", dbCfg.MaxOpenConns, workerMinOpenConns, postgres.MinMaxOpenConns)
	}
	importConns := min(services.DefaultImportConns, max(1, dbCfg.MaxOpenConns/4))
	gormCfg := dbCfg
	gormCfg.MaxOpenConns = dbCfg.MaxOpenConns - importConns
	db, err = postgres.NewConnection(postgres.Config(gormCfg))
	if err != nil {
		log.Fatalf("schema guard: cannot connect to the database: %v", err)
	}
	importPool, err = services.OpenImportPool(dbCfg.DSN(), importConns)
	if err != nil {
		log.Fatalf("escrow import pool: %v", err)
	}
	// The guard logs its own refusal.
	if err := postgres.EnforceSchemaGuard(db, buildinfo.Version, postgres.SchemaGuardModeFromEnv(), log.Printf); err != nil {
		os.Exit(1)
	}
	if err := postgres.CheckRepositoryID(context.Background(), db, repositoryID); err != nil {
		log.Printf("Refusing to start: %v", err)
		os.Exit(1)
	}
	return db, importPool
}
