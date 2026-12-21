package queries

import (
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Outcomes of asking for one registry report (ADR 0029 decisions 4 and 8).
// Only the first two store anything.
const (
	// RegistryReportPublished: a new version was stored and is the
	// published one; the version published until then is superseded.
	RegistryReportPublished = "published"
	// RegistryReportQuarantined: a new version was stored with its
	// problems. It is never shown, and the published version stands.
	RegistryReportQuarantined = "quarantined"
	// RegistryReportUnchanged: the publisher still has bytes that are
	// stored. Nothing was written; State says where that version stands.
	RegistryReportUnchanged = "unchanged"
	// RegistryReportNotPublished: the publisher has no report for the
	// month yet (entities.ErrRegistryReportNotPublished). Nothing is
	// stored.
	RegistryReportNotPublished = "not_published"
	// RegistryReportRefused: what was received is not a report (too
	// large, the wrong header, a row that cannot be read). It gets no
	// version, and the published version stands.
	RegistryReportRefused = "refused"
	// RegistryReportFailed: the request or the store failed. The
	// published version stands.
	RegistryReportFailed = "failed"
	// RegistryReportSkipped: not asked for, because an earlier month of
	// the same TLD is not published yet.
	RegistryReportSkipped = "skipped"
)

// RegistryReportSelection says which reports a run asks for. With no TLD
// and no month it is the scheduled run: what is due for the TLDs that are
// followed (entities.RegistryReportsDue). Otherwise it is a backfill:
// every month from From to To, both included, for every TLD.
type RegistryReportSelection struct {
	TLDs []string `json:"tlds,omitempty"`
	// From and To are months as entities.ParseReportMonth reads them. To
	// is From when left empty.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// Scheduled reports whether the selection names nothing, and so asks for
// what is due.
func (s RegistryReportSelection) Scheduled() bool {
	return len(s.TLDs) == 0 && s.From == "" && s.To == ""
}

// RegistryReportPlan is what a run will ask for.
type RegistryReportPlan struct {
	// Enabled is false when the installation turned the source off; the
	// run then asks for nothing.
	Enabled bool `json:"enabled"`
	// StopAtUnpublished is set for a scheduled run: once a TLD's month is
	// not published, its later months are not asked for.
	StopAtUnpublished bool                         `json:"stopAtUnpublished"`
	Reports           []entities.RegistryReportRef `json:"reports"`
}

// RegistryReportRefresh is what asking for one report did.
type RegistryReportRefresh struct {
	TLD     string               `json:"tld"`
	Month   entities.ReportMonth `json:"month"`
	Outcome string               `json:"outcome"`
	Error   string               `json:"error,omitempty"`
	// What follows describes the stored version, for the outcomes that
	// have one: the new version, or the one that already had these bytes.
	FileID  int64                            `json:"fileId,omitempty"`
	Version int                              `json:"version,omitempty"`
	State   entities.RegistryReportFileState `json:"state,omitempty"`
	// ReportedTotal is the total-domains of the file's Totals row.
	ReportedTotal int64 `json:"reportedTotal,omitempty"`
	// SupersededVersion is the version the new one took the place of.
	SupersededVersion int `json:"supersededVersion,omitempty"`
	// Problems are why a new version was quarantined.
	Problems []string `json:"problems,omitempty"`
}
