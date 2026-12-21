package queries

import (
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarIANAStatusChange is one registrar whose IANAStatus the reconcile
// run brought in step with the directory.
type RegistrarIANAStatusChange struct {
	ClID string                       `json:"clId"`
	From entities.IANARegistrarStatus `json:"from"`
	To   entities.IANARegistrarStatus `json:"to"`
}

// RegistrarNameProposal is a registrar the directory names differently.
// Nothing was renamed: an operator accepts it by updating the registrar.
type RegistrarNameProposal struct {
	ClID     string `json:"clId"`
	GurID    int    `json:"gurId"`
	Current  string `json:"current"`
	Proposed string `json:"proposed"`
}

// RegistrarTermination is a registrar whose accreditation the run found
// terminated, with the case that tracks it. Opened is false when the
// registrar already had an open case.
type RegistrarTermination struct {
	ClID    string `json:"clId"`
	GurID   int    `json:"gurId"`
	CaseID  int64  `json:"caseId"`
	Domains int64  `json:"domains"`
	Opened  bool   `json:"opened"`
}

// RegistrarReconcileFailure is a registrar the run could not reconcile.
type RegistrarReconcileFailure struct {
	ClID  string `json:"clId"`
	Error string `json:"error"`
}

// RegistrarReconcileResult is one run of the reconcile job (ADR 0028,
// decision 7): what the refresh of the directory did, and what comparing
// each registrar that has an IANA ID with its entry found. The run creates
// no registrar and changes no registrar's Status.
type RegistrarReconcileResult struct {
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	// DirectoryRefreshed is false when the directory was not replaced this
	// run; DirectoryNote says why (the source is off, the fetch failed, the
	// file was refused). The comparison then ran against what was stored.
	DirectoryRefreshed bool   `json:"directoryRefreshed"`
	DirectoryNote      string `json:"directoryNote,omitempty"`
	DirectoryEntries   int    `json:"directoryEntries"`
	// Registrars is how many registrars with an IANA ID were compared.
	Registrars     int                         `json:"registrars"`
	Unchanged      int                         `json:"unchanged"`
	StatusChanges  []RegistrarIANAStatusChange `json:"statusChanges"`
	NameProposals  []RegistrarNameProposal     `json:"nameProposals"`
	Terminations   []RegistrarTermination      `json:"terminations"`
	NotInDirectory []string                    `json:"notInDirectory"`
	Failures       []RegistrarReconcileFailure `json:"failures"`
	// PollQueueWarnings are the registrars that are not connected and
	// whose poll queue has reached the warning threshold (ADR 0028,
	// decision 5); an event was raised for each.
	PollQueueWarnings []RegistrarPollQueueDepth `json:"pollQueueWarnings"`
}
