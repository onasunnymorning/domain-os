package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RegistryReportFetcher asks ICANN for one monthly registry report (ADR
// 0029 decision 8). *reference.RegistryReports satisfies it; tests use a
// fake. It is never called on a request path.
type RegistryReportFetcher interface {
	// Enabled reports whether the installation fetches the reports.
	Enabled() bool
	// Fetch makes one request for the report a reference names (a TLD's,
	// of one kind, for one month), reads it and returns it ready to be
	// stored, with its bytes as received. The implementation keeps the
	// publisher's crawl delay: a call waits until the least spacing has
	// passed since the request before it, whoever made that one and
	// whatever kind it asked for. registrar says whether an IANA ID is a
	// registrar (entities.RegistryReportRegistrars); the fetcher looks
	// nothing up, and asks it only for a transactions report.
	//
	// A month the publisher does not have is
	// entities.ErrRegistryReportNotPublished. A request that fails is
	// entities.ErrReferenceFetch. Anything else is a refusal of what was
	// received: entities.ErrReferenceResponseLarge, or one of the report's
	// own sentinels (entities.ErrRegistryReportHeader and the like).
	Fetch(ctx context.Context, ref entities.RegistryReportRef, registrar func(ianaID int) bool) (*entities.ReceivedRegistryReport, error)
}

// RegistryReportDelegations reads ICANN's entry for a gTLD from the stored
// reference data (ADR 0027), for the date the TLD was delegated: a backfill
// that asks for the earliest report starts there.
// repositories.ReferenceRepository satisfies it.
type RegistryReportDelegations interface {
	// GetGTLDContract returns the entry for a TLD by its A-label, nil when
	// the TLD is not listed.
	GetGTLDContract(ctx context.Context, name string) (*entities.GTLDContract, error)
}

// RegistryReportPlanner says which reports a selection asks for, without
// asking for any. The admin API checks a backfill against it before it
// starts a workflow, so that a selection the plan would refuse is refused
// at the launch, with the reason. RegistryReportService satisfies it.
type RegistryReportPlanner interface {
	// Plan is RegistryReportService.Plan.
	Plan(ctx context.Context, selection queries.RegistryReportSelection) (*queries.RegistryReportPlan, error)
}

// RegistryReportService fetches ICANN's monthly registry reports and
// stores them as versioned files (ADR 0029 decisions 4 and 8). The worker's
// activities go through it; nothing public does.
type RegistryReportService interface {
	// Plan says which reports a run asks for. A selection that names
	// nothing is the scheduled run: what is due for the TLDs that have a
	// report stored. It refuses a selection that cannot be asked for
	// (entities.ErrRegistryReportSelectionInvalid,
	// entities.ErrRegistryReportKindInvalid, entities.ErrReportMonthInvalid,
	// entities.ErrReferenceEntryInvalid). A selection from
	// entities.RegistryReportFromEarliest starts each TLD at the month the
	// stored reference data says it was delegated, and is refused for a TLD
	// that has no such date
	// and returns entities.ErrRegistryReportDirectoryEmpty while there is
	// no registrar directory to read a report against. With the source
	// turned off the plan is not enabled and lists nothing.
	Plan(ctx context.Context, selection queries.RegistryReportSelection) (*queries.RegistryReportPlan, error)
	// Refresh asks for one report and stores what it gets: a new version,
	// published or quarantined, or nothing when the bytes are stored
	// already. A month that is not published, a request that fails and a
	// file that is refused are outcomes, not errors: each leaves what is
	// published as it is. The error is for what a retry may cure: the
	// directory or the store could not be read or written.
	Refresh(ctx context.Context, ref entities.RegistryReportRef) (*queries.RegistryReportRefresh, error)
}

// RegistryReportAdminService shows an administrator what is stored of
// ICANN's monthly registry reports and lets them withdraw a version (ADR
// 0029 decision 4). The admin API goes through it; nothing public does.
type RegistryReportAdminService interface {
	// Series sums up what is stored per TLD and kind.
	Series(ctx context.Context) ([]entities.RegistryReportSeries, error)
	// Coverage lists every version stored for one TLD, per month and kind.
	// It returns entities.ErrReferenceEntryInvalid for a name that is not a
	// TLD; a TLD with nothing stored is an empty list.
	Coverage(ctx context.Context, tld string) ([]entities.RegistryReportCoverage, error)
	// File returns one version with the rows or fields read from it, or
	// entities.ErrRegistryReportFileNotFound.
	File(ctx context.Context, fileID int64) (*entities.RegistryReportFileDetail, error)
	// Original returns a version and its bytes as they were received, or
	// entities.ErrRegistryReportFileNotFound.
	Original(ctx context.Context, fileID int64) (*entities.RegistryReportFile, []byte, error)
	// Withdraw takes back a published version and publishes its
	// predecessor again, if it has one. It returns
	// entities.ErrRegistryReportFileNotFound for an ID that is not stored
	// and entities.ErrRegistryReportFileTransition for a version that is
	// not published.
	Withdraw(ctx context.Context, fileID int64) (*entities.RegistryReportWithdrawn, error)
}
