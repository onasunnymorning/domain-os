package workflows

import (
	"embed"
	"io/fs"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
)

//go:embed *.doc.md
var docFS embed.FS

// WorkflowStep represents a step in a workflow for UI progress visualization
type WorkflowStep struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	ActivityName string `json:"activityName,omitempty"` // Temporal activity name for progress tracking
}

// WorkflowMeta defines UI-facing metadata for a workflow type
type WorkflowMeta struct {
	Key          string         `json:"key"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Queue        string         `json:"queue"`
	Category     string         `json:"category"` // "data" | "lifecycle"
	Tags         []string       `json:"tags"`
	HasSignal    bool           `json:"hasSignal"`
	SignalName   string         `json:"signalName,omitempty"`
	Scheduled    bool           `json:"scheduled"`
	ScheduleInfo string         `json:"scheduleInfo,omitempty"` // e.g., "Every hour"
	ScheduleID   string         `json:"scheduleId,omitempty"`   // Temporal schedule ID for UI deep-links
	Steps        []WorkflowStep `json:"steps"`
	DocMarkdown  string         `json:"docMarkdown,omitempty"`
	docFile      string
}

// GetWorkflowRegistry returns metadata for all available workflow types.
// This is the single source of truth used by the Launchpad UI.
func GetWorkflowRegistry() []WorkflowMeta {
	registry := []WorkflowMeta{
		{
			Key:         "escrow-import",
			Name:        "TLD Import",
			Description: "Unified workflow to parse, stage, QA, and ingest escrow deposit data after confirmation",
			Queue:       temporal.QueueHeavyBatch,
			Category:    "data",
			Tags:        []string{"data", "GO"},
			HasSignal:   true,
			SignalName:  "ConfirmEscrowImport",
			Steps: []WorkflowStep{
				{Key: "validate-escrow-source", Label: "Validate Escrow Source", ActivityName: "ValidateEscrowSource"},
				{Key: "parse-extract-assets", Label: "Parse & Extract Assets", ActivityName: "ParseAndExtractAssets"},
				{Key: "build-staging-database", Label: "Build Staging Database", ActivityName: "BuildStagingDatabase"},
				{Key: "clean-orphaned-contacts", Label: "Clean Orphaned Contacts", ActivityName: "CleanOrphanedContacts"},
				{Key: "resolve-registrars", Label: "Resolve Registrars", ActivityName: "ResolveRegistrars"},
				{Key: "await-registrar-overrides", Label: "Await Registrar Overrides"},
				{Key: "apply-registrar-mappings", Label: "Apply Registrar Mappings", ActivityName: "ApplyRegistrarMappings"},
				{Key: "qa-staged-database", Label: "QA Staged Database", ActivityName: "QAStagedDatabase"},
				{Key: "await-registrar-acknowledgement", Label: "Await Registrar Readiness Acknowledgement"},
				{Key: "await-confirmation", Label: "Await Ingest Confirmation"},
				{Key: "ingest-contacts", Label: "Ingest Contacts", ActivityName: "IngestContacts"},
				{Key: "validate-registrant-refs", Label: "Validate Contact References", ActivityName: "ValidateRegistrantRefs"},
				{Key: "ingest-hosts", Label: "Ingest Hosts", ActivityName: "IngestHosts"},
				{Key: "ingest-domains", Label: "Ingest Domains", ActivityName: "IngestDomains"},
				{Key: "ingest-nndns", Label: "Ingest NNDNs", ActivityName: "IngestNNDNs"},
				{Key: "link-domain-hosts", Label: "Link Domain Hosts", ActivityName: "LinkDomainHosts"},
				{Key: "accredit-registrars", Label: "Accredit Registrars", ActivityName: "AccreditRegistrars"},
				{Key: "persist-import-summary", Label: "Persist Import Summary", ActivityName: "PersistImportSummary"},
				{Key: "verify-ingestion", Label: "Verify Ingestion", ActivityName: "VerifyIngestion"},
			},
			docFile: "escrowImport.doc.md",
		},
		{
			Key:         "escrow-validation",
			Name:        "Escrow Validation (EVE)",
			Description: "Verifies a signed and encrypted RDE deposit (.ryde + .sig): signature, decryption, safe unpack, strict XML checks, DVPN/DVFN notification. Never imports.",
			Queue:       temporal.QueueHeavyBatch,
			Category:    "data",
			Tags:        []string{"data", "escrow", "eve", "GO"},
			Steps: []WorkflowStep{
				{Key: "bind-deposit", Label: "Bind Deposit", ActivityName: "BindDeposit"},
				{Key: "validate-artifacts", Label: "Verify, Decrypt & Validate", ActivityName: "ValidateArtifacts"},
				{Key: "emit-report", Label: "Emit Report & Notification", ActivityName: "EmitReportAndNotification"},
				{Key: "finalize-run", Label: "Finalize Run", ActivityName: "FinalizeValidationRun"},
			},
			docFile: "escrowValidation.doc.md",
		},
		{
			Key:         "escrow-sanitize",
			Name:        "Escrow Derivative Sanitization",
			Description: "Derives a sanitized-pseudonymized copy of an accepted RDE deposit for internal analytics and non-production testing. Never modifies the deposit, never writes registry data, and refuses any field the versioned profile does not classify.",
			Queue:       temporal.QueueHeavyBatch,
			Category:    "data",
			Tags:        []string{"data", "escrow", "eve", "privacy"},
			Steps: []WorkflowStep{
				{Key: "bind-source", Label: "Bind accepted source", ActivityName: "BindSanitizationSource"},
				{Key: "produce-derivative", Label: "Produce derivative", ActivityName: "ProduceDerivative"},
				{Key: "verify-derivative", Label: "Verify and publish", ActivityName: "VerifyDerivative"},
				{Key: "finalize-run", Label: "Finalize run", ActivityName: "FinalizeSanitizationRun"},
			},
			docFile: "escrowSanitize.doc.md",
		},
		{
			Key:          "escrow-intake-sweep",
			Name:         "Escrow sFTP Intake Sweep",
			Description:  "Finds complete deposits that Registry Operators uploaded over sFTP (.ryde/.sig pairs, and unsigned .xml/.xml.gz when plaintext intake is allowed) and starts one intake per deposit, which claims it, validates it with Escrow Validation (EVE) and settles the uploaded copy.",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "escrow", "eve", "sftp", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Every 2 minutes (ESCROW_INTAKE_SWEEP_INTERVAL)",
			ScheduleID:   "escrow-intake-sweep",
			Steps: []WorkflowStep{
				{Key: "list-intake-pairs", Label: "List inbox deposits", ActivityName: "ListIntakePairs"},
				{Key: "start-intakes", Label: "Start one intake per deposit"},
			},
			docFile: "escrowIntakeSweep.doc.md",
		},
		{
			Key:         "tld-cleanup",
			Name:        "TLD Cleanup",
			Description: "Backs up and removes all assets associated with a TLD after confirmation",
			Queue:       temporal.QueueHeavyBatch,
			Category:    "lifecycle",
			Tags:        []string{"lifecycle", "GO"},
			HasSignal:   true,
			SignalName:  "ConfirmTLDCleanup",
			Steps: []WorkflowStep{
				{Key: "check-eligibility", Label: "Check Eligibility", ActivityName: "CheckTLDCanBeDeleted"},
				{Key: "plan-cleanup", Label: "Plan Cleanup", ActivityName: "PlanTLDCleanup"},
				{Key: "await-confirmation", Label: "Await Confirmation"}, // Signal wait, no activity
				{Key: "backup-assets", Label: "Backup Assets", ActivityName: "BackupTLDAssets"},
				{Key: "delete-assets", Label: "Delete Assets", ActivityName: "DeleteTLDAssets"},
			},
			docFile: "tldCleanupWorkflow.doc.md",
		},
		{
			Key:          "reconcile-registrars",
			Name:         "Reconcile Registrars",
			Description:  "Refreshes the directory of IANA registrars and reconciles the registrars that have an IANA ID against it: records IANA's status, proposes changed names and opens a termination case for a new termination. Creates no registrar and changes no registrar's status (ADR 0028)",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Daily",
			ScheduleID:   "reconcile-registrars",
			Steps: []WorkflowStep{
				{Key: "reconcile-registrars", Label: "Refresh the directory and reconcile registrars against it", ActivityName: "ReconcileRegistrars"},
			},
			docFile: "reconcileRegistrars.doc.md",
		},
		{
			Key:          "update-fx",
			Name:         "Update FX Rates",
			Description:  "Fetches exchange rates from Frankfurter for every phase base currency and replaces them atomically",
			Queue:        temporal.QueueFastOps,
			Category:     "data",
			Tags:         []string{"data", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Daily at 18:00 UTC",
			ScheduleID:   "update-fx",
			Steps: []WorkflowStep{
				{Key: "update-fx-rates", Label: "Update FX Rates (fetch → replace per base)", ActivityName: "UpdateFXRates"},
			},
			docFile: "updateFX.doc.md",
		},
		{
			Key:          "refresh-tmch",
			Name:         "Refresh TMCH Data",
			Description:  "Fetches the Trademark Clearinghouse CA bundle, its certificate revocation list, the SMD revocation list and the DNL list and stores each newer generation (ADR 0024 §4, ADR 0026)",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "launch", "tmch"},
			Scheduled:    true,
			ScheduleInfo: "Every TMCH_REFRESH_INTERVAL (default 6h)",
			ScheduleID:   "refresh-tmch",
			Steps: []WorkflowStep{
				{Key: "refresh-tmch-data", Label: "Refresh TMCH data (fetch → replace newer sets)", ActivityName: "RefreshTMCHData"},
			},
			docFile: "refreshTMCH.doc.md",
		},
		{
			Key:          "refresh-host-names",
			Name:         "Refresh Host Names",
			Description:  "Counts, for every name a host carries, how many registrars hold a host of that name and how many domains use them, a range of names at a time; the host names list reads the figures (ADR 0034)",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "hosts"},
			Scheduled:    true,
			ScheduleInfo: "Daily at 07:00 UTC",
			ScheduleID:   "refresh-host-names",
			Steps: []WorkflowStep{
				{Key: "count-host-names", Label: "Count host names (a range at a time → write what changed)", ActivityName: "CountHostNames"},
			},
			docFile: "refreshHostNames.doc.md",
		},
		{
			Key:          "refresh-reference-data",
			Name:         "Refresh Reference Data",
			Description:  "Fetches what ICANN and IANA publish about TLDs and operators (gtlds.json, the root list, the RDAP bootstrap file, IANA's RDAP record of each TLD) and stores each newer generation; used only for suggestions (ADR 0027)",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "reference", "icann", "iana"},
			Scheduled:    true,
			ScheduleInfo: "Every REFERENCE_REFRESH_INTERVAL (default 24h)",
			ScheduleID:   "refresh-reference-data",
			Steps: []WorkflowStep{
				{Key: "refresh-reference-data", Label: "Refresh reference data (conditional fetch → replace newer sources)", ActivityName: "RefreshReferenceData"},
				{Key: "refresh-root-rdap", Label: "Walk IANA's RDAP service (records older than IANA_RDAP_INTERVAL, one request a second)", ActivityName: "RefreshRootRDAP"},
			},
			docFile: "refreshReferenceData.doc.md",
		},
		{
			Key:          "refresh-registry-reports",
			Name:         "Refresh Registry Reports",
			Description:  "Fetches ICANN's two monthly registry reports (per-registrar transactions, registry functions activity), one request at a time and at least ten seconds apart, and stores each file as a version: published, or quarantined when a transactions report does not add up. On the schedule it asks for the months that are due for the TLDs that already have a report; launched with TLDs and a month range it is the backfill (ADR 0029)",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "reference", "icann", "explore"},
			Scheduled:    true,
			ScheduleInfo: "Every ICANN_REGISTRY_REPORTS_INTERVAL (default 168h)",
			ScheduleID:   "refresh-registry-reports",
			Steps: []WorkflowStep{
				{Key: "plan-registry-reports", Label: "Plan (the selection given, or the months due for the TLDs followed)", ActivityName: "PlanRegistryReports"},
				{Key: "fetch-registry-report", Label: "Fetch each report (one request, crawl delay, parse → store a version)", ActivityName: "FetchRegistryReport"},
			},
			docFile: "refreshRegistryReports.doc.md",
		},
		{
			Key:          "sync-spec5",
			Name:         "Sync Spec5 Labels",
			Description:  "Replaces the stored Specification 5 reserved labels with the list ICANN publishes; an empty or shrunken file is refused and what was stored stands",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "spec5", "sync", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Daily",
			ScheduleID:   "sync-spec5",
			Steps: []WorkflowStep{
				{Key: "sync-spec5", Label: "Refresh Specification 5 labels", ActivityName: "RefreshSpec5Labels"},
			},
			docFile: "syncSpec5Workflow.doc.md",
		},
		{
			Key:          "expiry-loop",
			Name:         "Expire Domains",
			Description:  "Processes expired domains for auto-renew or expiration. Returns structured result with counts and failure details.",
			Queue:        temporal.QueueLifecycle,
			Category:     "lifecycle",
			Tags:         []string{"lifecycle", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Every hour",
			ScheduleID:   "expiry-loop",
			Steps: []WorkflowStep{
				{Key: "lock-reference-time", Label: "Lock Reference Time"},
				{Key: "count-expired", Label: "Count Expired", ActivityName: "GetExpiredDomainCount"},
				{Key: "list-expiring", Label: "List Expiring", ActivityName: "ListExpiringDomains"},
				{Key: "batch-check-autorenew", Label: "Batch Check Auto-Renew", ActivityName: "BatchCheckAutoRenewEligibility"},
				{Key: "batch-auto-renew", Label: "Batch Auto-Renew", ActivityName: "BatchAutoRenewDomains"},
				{Key: "batch-expire", Label: "Batch Expire", ActivityName: "BatchExpireDomains"},
			},
			docFile: "expiryLoop.doc.md",
		},
		{
			Key:          "purge-loop",
			Name:         "Purge Domains",
			Description:  "Purges domains that have completed their redemption grace period",
			Queue:        temporal.QueueLifecycle,
			Category:     "lifecycle",
			Tags:         []string{"lifecycle", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Every hour",
			ScheduleID:   "purge-loop",
			Steps: []WorkflowStep{
				{Key: "release-offset", Label: "Random Release Offset", ActivityName: "ReleaseOffset"},
				{Key: "count-purgeable", Label: "Count Purgeable", ActivityName: "GetPurgeableDomainCount"},
				{Key: "list-purgeable", Label: "List Purgeable", ActivityName: "ListPurgeableDomains"},
				{Key: "shuffle-release", Label: "Shuffle Release Order", ActivityName: "ShuffleForRelease"},
				{Key: "batch-purge", Label: "Batch Purge", ActivityName: "BatchPurgeDomains"},
			},
			docFile: "purgeLoop.doc.md",
		},
		{
			Key:          "restore-workflow",
			Name:         "Revert Lapsed Restores",
			Description:  "Returns to redemption the deleted domains whose restore report was not sent by the end of the pending restore period (RFC 3915)",
			Queue:        temporal.QueueLifecycle,
			Category:     "lifecycle",
			Tags:         []string{"lifecycle", "restores"},
			Scheduled:    true,
			ScheduleInfo: "Every hour",
			ScheduleID:   "restore-loop",
			Steps: []WorkflowStep{
				{Key: "list-lapsed", Label: "List Lapsed Restores", ActivityName: "ListLapsedRestores"},
				{Key: "batch-revert", Label: "Batch Revert", ActivityName: "BatchRevertLapsedRestores"},
			},
			docFile: "restoreWorkflow.doc.md",
		},
		{
			Key:          "transfer-approval-loop",
			Name:         "Approve Due Transfers",
			Description:  "Approves, as the registry, domain transfers the losing registrar has not answered by the end of the pending transfer period",
			Queue:        temporal.QueueLifecycle,
			Category:     "lifecycle",
			Tags:         []string{"lifecycle", "transfers", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Every hour",
			ScheduleID:   "transfer-approval-loop",
			Steps: []WorkflowStep{
				{Key: "list-due-transfers", Label: "List Due Transfers", ActivityName: "ListDueTransfers"},
				{Key: "batch-approve", Label: "Batch Approve", ActivityName: "BatchApproveDueTransfers"},
			},
			docFile: "transferApprovalLoop.doc.md",
		},
		{
			Key:         "spec5-sweep",
			Name:        "Spec5 Domain Sweep",
			Description: "Sweeps the domain inventory to return a list of Spec5 labels that exist as registered domains",
			Queue:       temporal.QueueScheduled,
			Category:    "operations",
			Tags:        []string{"operations", "spec5", "sweep", "GO"},
			Steps: []WorkflowStep{
				{Key: "spec5-sweep", Label: "Spec5 Sweep", ActivityName: "SweepSpec5Labels"},
			},
			docFile: "spec5Sweep.doc.md",
		},
		{
			Key:          "event-relay",
			Name:         "Event Relay",
			Description:  "Relays unpublished domain events to S3 archives in batches",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "events", "relay", "s3", "cloud", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Every 5 minutes",
			ScheduleID:   "event-relay",
			Steps: []WorkflowStep{
				{Key: "relay-batch", Label: "Relay Event Batch (fetch → archive → mark)", ActivityName: "RelayEventBatch"},
				{Key: "count-remaining", Label: "Count Remaining", ActivityName: "CountUnpublishedEvents"},
				{Key: "count-remaining", Label: "Count Remaining", ActivityName: "CountUnpublishedEvents"},
			},
			docFile: "eventRelay.doc.md",
		},
		{
			Key:          "event-prune",
			Name:         "Event Prune",
			Description:  "Prunes old domain events past the retention window in batches",
			Queue:        temporal.QueueScheduled,
			Category:     "data",
			Tags:         []string{"data", "events", "prune", "cleanup", "cloud", "GO"},
			Scheduled:    true,
			ScheduleInfo: "Daily",
			ScheduleID:   "event-prune",
			Steps: []WorkflowStep{
				{Key: "count-prunable", Label: "Count Prunable Events", ActivityName: "CountPrunableEvents"},
				{Key: "prune-events", Label: "Prune Events", ActivityName: "PruneEvents"},
			},
			docFile: "eventPrune.doc.md",
		},
		{
			Key:         "tombstone-backfill",
			Name:        "Tombstone Backfill",
			Description: "Backfills tombstone records for historically purged domains by scanning domain.purged events",
			Queue:       temporal.QueueLifecycle,
			Category:    "operations",
			Tags:        []string{"operations", "tombstone", "backfill", "domain", "archival"},
			Steps: []WorkflowStep{
				{Key: "count-purge-events", Label: "Count Purge Events", ActivityName: "CountPurgeEvents"},
				{Key: "backfill-batch", Label: "Backfill Batch", ActivityName: "BackfillTombstonesBatch"},
				{Key: "count-remaining", Label: "Count Remaining", ActivityName: "CountPurgeEventsWithoutTombstones"},
			},
			docFile: "tombstoneBackfill.doc.md",
		},
		{
			Key:         "serial-drift",
			Name:        "Serial Drift Monitor",
			Description: "Queries master and slave nameservers for SOA serials, evaluates drift, and alerts on stalled propagation",
			Queue:       temporal.QueueFastOps,
			Category:    "operations",
			Tags:        []string{"operations", "dns", "serial", "drift", "monitoring", "GO"},
			Steps: []WorkflowStep{
				{Key: "get-slaving-config", Label: "Get Slaving Config", ActivityName: "GetSlavingConfig"},
				{Key: "get-recent-history", Label: "Get Recent History", ActivityName: "GetRecentHistory"},
				{Key: "fan-out-dns-queries", Label: "Fan-Out DNS Queries", ActivityName: "QuerySOASerial"},
				{Key: "evaluate-drift", Label: "Evaluate Drift"},
				{Key: "persist-observations", Label: "Persist Observations", ActivityName: "PersistObservations"},
				{Key: "raise-alert", Label: "Raise Alert", ActivityName: "RaiseAlert"},
			},
			docFile: "serialDrift.doc.md",
		},
	}

	for i := range registry {
		if registry[i].docFile != "" {
			data, err := fs.ReadFile(docFS, registry[i].docFile)
			if err == nil {
				registry[i].DocMarkdown = string(data)
			}
		}
	}

	return registry
}

// GetWorkflowMeta looks up a workflow type by its key.
// Returns the metadata and true if found, or a zero value and false otherwise.
func GetWorkflowMeta(key string) (WorkflowMeta, bool) {
	for _, wf := range GetWorkflowRegistry() {
		if wf.Key == key {
			return wf, true
		}
	}
	return WorkflowMeta{}, false
}

// BuildActivityStepMap creates a mapping from Temporal activity name → step key
// for a given workflow type key. Used when parsing workflow execution history
// to determine which step is active.
func BuildActivityStepMap(workflowTypeKey string) map[string]string {
	meta, ok := GetWorkflowMeta(workflowTypeKey)
	if !ok {
		return nil
	}
	m := make(map[string]string, len(meta.Steps))
	for _, step := range meta.Steps {
		if step.ActivityName != "" {
			m[step.ActivityName] = step.Key
		}
	}
	return m
}
