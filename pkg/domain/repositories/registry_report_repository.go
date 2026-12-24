package repositories

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistryReportRepository stores ICANN's monthly registry reports as
// versioned files (ADR 0029 decision 4): one version per file received for
// a TLD, month and kind, each with its rows (a transactions report's
// registrars, an activity report's fields) and its original bytes. Unlike
// every other reference source it is never replaced whole.
//
// Store and Withdraw each run in one transaction, under a lock for the
// report's TLD, month and kind, so two of them at once cannot leave two
// published versions or none where one was due.
type RegistryReportRepository interface {
	// Store keeps a received report. Bytes already stored for the TLD,
	// month and kind change nothing, whatever state that version is in:
	// the result is that version, with Created false. Otherwise the file
	// becomes the next version: quarantined when it has problems, leaving
	// the published version as it is; published when it has none, with the
	// version published until then superseded. at is when it is stored,
	// and becomes the publication time of a version that is published.
	//
	// Bytes are read once: storing them again with a newer parser version
	// is the same no-op, and leaves the rows and the parser version of the
	// first reading. Reading a stored version again from its original is
	// not something this port does yet. A received report that fails its
	// own Validate is refused with entities.ErrRegistryReportFileInvalid.
	Store(ctx context.Context, received *entities.ReceivedRegistryReport, at time.Time) (*entities.RegistryReportStored, error)
	// Withdraw takes back the published version with this ID and publishes
	// its predecessor again, the version it superseded; with none, the
	// month is left without a published version. It returns
	// entities.ErrRegistryReportFileNotFound for an ID that is not stored
	// and entities.ErrRegistryReportFileTransition for a version that is
	// not published.
	Withdraw(ctx context.Context, fileID int64, at time.Time) (*entities.RegistryReportWithdrawn, error)
	// PublishedTransactionsReports returns the published transactions
	// report of each of the TLDs that has one for the month, by TLD, with
	// every row in the class it was stored with and the version the rows
	// are of, read together. A TLD with no published version is left out;
	// entities.NewExploreComparison, which takes
	// entities.RegistryReportsOf the result, reports it as missing.
	PublishedTransactionsReports(ctx context.Context, tlds []string, month entities.ReportMonth) ([]entities.PublishedRegistryReport, error)
	// Coverage lists what is stored for the TLDs, per TLD, month and kind:
	// every version and its state. With no TLDs it lists every TLD.
	Coverage(ctx context.Context, tlds []string) ([]entities.RegistryReportCoverage, error)
	// Activity returns the fields of an activity report's version, in the
	// order of the report's header, whatever state the version is in. It
	// returns entities.ErrRegistryReportFileNotFound for an ID that is not
	// stored or is not an activity report's.
	Activity(ctx context.Context, fileID int64) (*entities.RegistryActivityReport, error)
	// Series sums up what is stored per TLD and kind, ordered by TLD and
	// then kind, without reading the versions themselves.
	Series(ctx context.Context) ([]entities.RegistryReportSeries, error)
	// Version returns one version, in whatever state it is, or
	// entities.ErrRegistryReportFileNotFound.
	Version(ctx context.Context, fileID int64) (*entities.RegistryReportFile, error)
	// Detail returns one version with the rows or the fields read from it,
	// in whatever state it is, or entities.ErrRegistryReportFileNotFound.
	Detail(ctx context.Context, fileID int64) (*entities.RegistryReportFileDetail, error)
	// Original returns a version's bytes as they were received, or
	// entities.ErrRegistryReportFileNotFound.
	Original(ctx context.Context, fileID int64) ([]byte, error)
}
