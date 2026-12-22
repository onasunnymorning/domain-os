package interfaces

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ExploreService is what Explore's public binary reads (ADR 0029, "The
// public read service"). Every method only reads, and only reference data.
// What it returns is what the service knows, not what a visitor is shown:
// the adapter copies the public fields into response types of its own
// (ADR 0029 decision 2). Every share, rank, total and coverage figure in an
// answer comes from entities.NewExploreComparison.
type ExploreService interface {
	// Search finds applications, gTLDs, applicants, registry operators and
	// registrars for what a visitor typed: an exact application ID first,
	// then an exact IANA ID, then an exact A-label or U-label, then names
	// that start with the text, then names that hold it. A deactivated
	// application and one for a replacement string are never found (D8).
	// entities.ErrExploreSearchInvalid for a search that is not one. The
	// text is not logged or kept.
	Search(ctx context.Context, text string) (*ExploreSearchResults, error)
	// Application returns one application of the 2026 round by its ID,
	// whatever its status, or entities.ErrExploreNotFound.
	Application(ctx context.Context, applicationID string) (*ExploreApplicationProfile, error)
	// TLD returns one gTLD of ICANN's list by its A-label or U-label, or
	// entities.ErrExploreNotFound.
	TLD(ctx context.Context, name string) (*ExploreTLDProfile, error)
	// Organisation returns the applications and the gTLDs held under one
	// exact name, by the name's slug (entities.ExploreOrganisationSlug),
	// or entities.ErrExploreNotFound.
	Organisation(ctx context.Context, slug string) (*ExploreOrganisationProfile, error)
	// Registrar returns one entry of the registrar directory by its IANA
	// ID, or entities.ErrExploreNotFound.
	Registrar(ctx context.Context, ianaID int) (*ExploreRegistrarProfile, error)
	// Comparison compares the registrars of one to five gTLDs for one
	// month, "YYYY-MM"; with no month, for the latest month every selected
	// TLD has a published report for. entities.ErrExploreSelectionInvalid
	// and entities.ErrReportMonthInvalid refuse a selection or a month
	// that is not one. A selection that cannot be compared is an answer,
	// not an error.
	Comparison(ctx context.Context, tlds []string, month string) (*ExploreComparisonAnswer, error)
}

// ExploreMatch says how a search result matched.
type ExploreMatch string

const (
	ExploreMatchApplicationID ExploreMatch = "application_id"
	ExploreMatchIANAID        ExploreMatch = "iana_id"
	// ExploreMatchLabel: the text is the result's string, as A-label or
	// U-label.
	ExploreMatchLabel     ExploreMatch = "label"
	ExploreMatchPrefix    ExploreMatch = "prefix"
	ExploreMatchSubstring ExploreMatch = "substring"
)

// The groups of a search's results.
const (
	ExploreGroupApplications = "applications"
	ExploreGroupTLDs         = "tlds"
	ExploreGroupApplicants   = "applicants"
	ExploreGroupOperators    = "operators"
	ExploreGroupRegistrars   = "registrars"
)

// ExploreSearchResults are a search's results by group, each group in the
// order of the search and holding at most entities.ExploreSearchGroupMax.
type ExploreSearchResults struct {
	Applications []ExploreApplicationHit
	TLDs         []ExploreTLDHit
	Applicants   []ExploreOrganisationHit
	Operators    []ExploreOrganisationHit
	Registrars   []ExploreRegistrarHit
	// More names the groups that have more results than are returned.
	More []string
}

// ExploreApplicationHit is one application found. Competing applications
// for one string are one hit each.
type ExploreApplicationHit struct {
	Application entities.GTLDApplication
	Match       ExploreMatch
}

// ExploreTLDHit is one gTLD found.
type ExploreTLDHit struct {
	Contract entities.GTLDContract
	Match    ExploreMatch
}

// ExploreOrganisationHit is one applicant or registry operator found, by
// its exact name.
type ExploreOrganisationHit struct {
	Name  string
	Slug  string
	Match ExploreMatch
}

// ExploreRegistrarHit is one registrar found.
type ExploreRegistrarHit struct {
	Registrar entities.IANARegistrar
	Match     ExploreMatch
}

// ExploreApplicationProfile is one application of the 2026 round.
type ExploreApplicationProfile struct {
	Application entities.GTLDApplication
	// Listed is false when the stored list of applications no longer has
	// the application: Application is then its last observed state.
	Listed bool
	// ListAsOf is when the stored list of applications was uploaded: the
	// applications' age (ADR 0029, D7). Nil when none is stored.
	ListAsOf *time.Time
	// Observations are the states the application was observed in, oldest
	// first.
	Observations []entities.GTLDApplicationObservation
	// SameString are the other applications for the string that a search
	// finds.
	SameString []entities.GTLDApplication
	// Peers are the approved peer links of the application and of its
	// string, by peer, each peer once.
	Peers []ExplorePeer
	// Comparison is the comparison of the peers that can be opened: nil
	// when there are no peers or they share no month.
	Comparison *ExploreSuggestedComparison
}

// ExplorePeer is one approved peer link with the peer it names.
type ExplorePeer struct {
	Link entities.PeerLink
	// Contract is the peer in ICANN's list of gTLDs.
	Contract entities.GTLDContract
	// Reviewed is whether a person reviewed the link.
	Reviewed bool
	// LatestMonth is the peer's latest month with a published report.
	LatestMonth *entities.ReportMonth
}

// ExploreSuggestedComparison names a comparison that has numbers.
type ExploreSuggestedComparison struct {
	TLDs  []string
	Month entities.ReportMonth
}

// ExploreTLDProfile is one gTLD of ICANN's list.
type ExploreTLDProfile struct {
	Contract entities.GTLDContract
	// IANAManager is the organisation IANA's root data names for the TLD.
	// It is not the registry operator.
	IANAManager string
	// Months are the months with a published report, oldest first.
	Months []entities.ReportMonth
	// Leading is the comparison of this TLD alone for its latest month;
	// nil when it has no published report.
	Leading *ExploreComparisonAnswer
	// Applications are the applications of the 2026 round for the same
	// string that a search finds.
	Applications []entities.GTLDApplication
}

// ExploreOrganisationProfile is what is held under one exact name. The
// applications it applied for and the gTLDs it operates are two lists and
// are not merged: a name that is in both is the same spelling, and nothing
// here says it is the same company (ADR 0029, D6).
type ExploreOrganisationProfile struct {
	Name string
	Slug string
	// Applications are the applications a search finds whose applicant is
	// this name.
	Applications     []entities.GTLDApplication
	MoreApplications bool
	// TLDs are the gTLDs whose registry operator is this name.
	TLDs     []entities.GTLDContract
	MoreTLDs bool
}

// ExploreRegistrarProfile is one entry of the registrar directory.
type ExploreRegistrarProfile struct {
	Registrar entities.IANARegistrar
	// Names are the names and statuses the directory had over time, oldest
	// first.
	Names []entities.IANARegistrarName
	// TLDs are the registrar's rows in the latest published report of each
	// TLD that gives it domains. They may be of different months and are
	// not added up.
	TLDs     []entities.ExploreRegistrarTLD
	MoreTLDs bool
	// Related are the applications that have one of those TLDs as an
	// approved peer.
	Related []ExploreRelatedApplication
}

// ExploreRelatedApplication is an application a registrar's page leads to.
type ExploreRelatedApplication struct {
	Application entities.GTLDApplication
	// Peers are the registrar's TLDs that are peers of the application.
	Peers []string
}

// ExploreComparisonStatus says what a comparison's answer holds.
type ExploreComparisonStatus string

const (
	// ExploreAnswerComplete: the comparison has numbers.
	ExploreAnswerComplete ExploreComparisonStatus = "complete"
	// ExploreAnswerMonthChange: the selection has no numbers for the month
	// asked for and has them for another, which the answer names. Nothing
	// is calculated until that month is asked for.
	ExploreAnswerMonthChange ExploreComparisonStatus = "month_change_required"
	// ExploreAnswerUnavailable: the selection has no month it can be
	// compared for.
	ExploreAnswerUnavailable ExploreComparisonStatus = "unavailable"
)

// ExploreNameBasis says where the name shown for a registrar comes from.
type ExploreNameBasis string

const (
	// ExploreNameDirectory: the registrar directory had this name in the
	// month of the report.
	ExploreNameDirectory ExploreNameBasis = "directory"
	// ExploreNameDirectoryOtherTime: the directory's name at another time,
	// the nearest known; the directory was not seen in that month.
	ExploreNameDirectoryOtherTime ExploreNameBasis = "directory_other_time"
	// ExploreNameReported: the name as the registry's report writes it;
	// the directory does not have the IANA ID.
	ExploreNameReported ExploreNameBasis = "reported"
)

// ExploreRegistrarName is the name a registrar is shown under.
type ExploreRegistrarName struct {
	Name  string
	Basis ExploreNameBasis
}

// ExploreComparisonAnswer is the answer to a comparison.
type ExploreComparisonAnswer struct {
	Status ExploreComparisonStatus
	// Availability says which months the selected TLDs have, whatever the
	// status.
	Availability *entities.ExploreAvailability
	// Reason is why the answer is unavailable.
	Reason entities.ExploreAvailabilityReason

	// The rest is set only when the answer is complete.

	// Comparison is entities.NewExploreComparison's result.
	Comparison *entities.ExploreComparison
	// Files are the published versions the comparison was calculated
	// from, by TLD.
	Files map[string]entities.RegistryReportFile
	// Names are the names of the registrars with at least one domain, by
	// IANA ID.
	Names map[int]ExploreRegistrarName
}
