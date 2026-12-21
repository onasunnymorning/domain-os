package entities

import "fmt"

// The events the reconcile job raises about a registrar (ADR 0028).
const (
	// RegistrarEventIANAStatusUpdated: the directory says something new
	// about the registrar's accreditation and IANAStatus now records it.
	RegistrarEventIANAStatusUpdated = "registrar.iana_status_updated"
	// RegistrarEventAccreditationTerminated: IANA lists the accreditation
	// as terminated and a termination case was opened.
	RegistrarEventAccreditationTerminated = "registrar.accreditation_terminated"
)

// DirectoryNameWithID is the name a registrar gets when another registrar
// already holds the directory's name for it: IANA does not keep its names
// unique and this registry does.
func DirectoryNameWithID(name string, gurID int) string {
	return fmt.Sprintf("%s (IANA %d)", NormalizeString(name), gurID)
}

// RegistrarReconciliation is what comparing a registrar with its entry in
// the directory found (ADR 0028, decision 7). The zero value is "nothing
// to do".
type RegistrarReconciliation struct {
	// IANAStatus is the status to record, empty when it is already
	// recorded. It is a fact about the source; the registrar's own Status
	// is never derived from it here.
	IANAStatus IANARegistrarStatus
	// Terminated is true when IANAStatus is a termination the registrar
	// did not carry before: the one moment a termination case is opened.
	Terminated bool
	// ProposedName is the directory's name when the registrar goes by
	// another, empty otherwise. It is a proposal for an operator; nothing
	// renames a registrar on the strength of a fetched file.
	ProposedName string
}

// Changed reports whether there is anything to record or to propose.
func (r RegistrarReconciliation) Changed() bool {
	return r.IANAStatus != "" || r.ProposedName != ""
}

// ReconcileRegistrar compares a registrar with its directory entry. The
// name is not proposed when the registrar carries the entry's name with
// its IANA ID appended, which is how a second holder of a name is told
// apart.
func ReconcileRegistrar(name string, ianaStatus IANARegistrarStatus, entry IANARegistrar) RegistrarReconciliation {
	var r RegistrarReconciliation
	if entry.Status != "" && entry.Status != ianaStatus {
		r.IANAStatus = entry.Status
		r.Terminated = entry.Status == IANARegistrarStatusTerminated
	}
	listed := NormalizeString(entry.Name)
	if listed != "" && name != listed && name != DirectoryNameWithID(entry.Name, entry.GurID) {
		r.ProposedName = listed
	}
	return r
}
