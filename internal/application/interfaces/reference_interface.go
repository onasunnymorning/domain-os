package interfaces

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceFetcher downloads the ecosystem reference sources (ADR 0027).
// *reference.Sources satisfies it; tests use a fake.
type ReferenceFetcher interface {
	// Enabled reports whether the installation fetches this source.
	Enabled(source string) bool
	// FetchGTLDContracts downloads ICANN's gtlds.json. stored is what the
	// installation holds of it, nil when nothing; a publisher with nothing
	// newer answers entities.ErrReferenceNotModified.
	FetchGTLDContracts(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.GTLDContractSet, error)
	// FetchRootTLDList downloads IANA's list of delegated TLDs, as
	// conditionally as FetchGTLDContracts.
	FetchRootTLDList(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.RootTLDList, error)
	// FetchRDAPBootstrap downloads IANA's RDAP bootstrap file for domains,
	// as conditionally as FetchGTLDContracts.
	FetchRDAPBootstrap(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.RDAPBootstrap, error)
	// FetchPublicSuffixList downloads the Public Suffix List and keeps its
	// ICANN section. stored is what the installation holds of it: with it
	// the request carries the validator the server gave last time, and an
	// unchanged list is entities.ErrReferenceNotModified. One request: the
	// caller keeps the list's once-a-day rule.
	FetchPublicSuffixList(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.PublicSuffixSet, error)
	// FetchIANARegistrars downloads IANA's registrar ID registry, as
	// conditionally as FetchGTLDContracts.
	FetchIANARegistrars(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.IANARegistrarSet, error)
	// FetchAccreditedRegistrars downloads ICANN's list of accredited
	// registrars. Its publisher dates nothing, so the request is never
	// conditional. One request: the caller keeps the list's once-a-day
	// rule.
	FetchAccreditedRegistrars(ctx context.Context) (*entities.AccreditedRegistrarSet, error)
	// FetchSpec5Labels downloads ICANN's reserved names of Specification 5
	// and adds the lists ICANN does not publish as a file, as conditionally
	// as FetchGTLDContracts.
	FetchSpec5Labels(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.Spec5LabelSet, error)
	// FetchRootTLDRecord asks IANA's RDAP service for one TLD's record: one
	// request, which the caller paces.
	FetchRootTLDRecord(ctx context.Context, name string) (*entities.RootTLDRecord, error)
	// RootRDAPSource is where FetchRootTLDRecord asks, as a status shows it.
	RootRDAPSource() string
}

// RegistrarLookupFetcher asks the public services about one registrar (ADR
// 0027, "What is asked about one registrar"). *reference.RegistrarLookups
// satisfies it; tests use a fake. Each method is one request, which the
// caller paces, and returns the answer as the service gave it: the caller
// names the service and entities.NewRegistrarLookupAnswer decides what the
// answer is worth.
type RegistrarLookupFetcher interface {
	// Enabled reports whether the installation lets a lookup ask this
	// service (one of entities.RegistrarLookupSources).
	Enabled(source string) bool
	// FetchRegistrarFromRDAP asks the RDAP service at base for domain's
	// record and returns what it says about the sponsoring registrar.
	// entities.ErrReferenceNotFound when the service has no such domain or
	// the record names no registrar; entities.ErrRegistrarLookupAddress
	// when base is not an address the worker may ask.
	FetchRegistrarFromRDAP(ctx context.Context, base, domain string) (*entities.RegistrarLookupAnswer, error)
	// FetchRegistrarFromWHOIS asks the registry WHOIS service for its
	// record of the registrar with this name. entities.ErrReferenceNotFound
	// when it has none, or more than one.
	FetchRegistrarFromWHOIS(ctx context.Context, name string) (*entities.RegistrarLookupAnswer, error)
}

// ReferenceService keeps the reference data fresh and answers from it. The
// refresh workflow and the admin API both go through it. What it returns
// suggests and never decides (ADR 0027 decision 2).
type ReferenceService interface {
	// Status reports every known source: whether it is enabled and what is
	// stored of it.
	Status(ctx context.Context) ([]entities.ReferenceSourceStatus, error)
	// Refresh fetches every enabled source and stores each one its
	// publisher has regenerated since it was last stored. A source its
	// publisher asks to be fetched no more than once a day
	// (entities.ReferenceSourceDaily) is left alone when it was already
	// asked today, and reported as skipped. One source
	// failing does not stop the others; the result says what each did, and
	// the error joins the failures.
	Refresh(ctx context.Context) (*queries.ReferenceRefreshResult, error)
	// RefreshSource refreshes one source now and reports what it did, as
	// Refresh does for each. entities.ErrReferenceSourceUnknown when this
	// version does not know the source. force is for a guarded list
	// (entities.ReferenceSourceGuarded) only: it asks the publisher
	// unconditionally and lets a list much shorter than the stored one
	// replace it (never an empty one). Without it such a list is refused
	// with entities.ErrReferenceShrunk and what is stored stands.
	RefreshSource(ctx context.Context, source string, force bool) (*queries.ReferenceSourceRefresh, error)
	// RefreshRootRDAP walks IANA's RDAP service: it fetches the record of
	// every delegated TLD whose stored record is missing or older than the
	// walk interval, one request at a time and no more than one a second,
	// and never on a request path. after resumes a walk that was
	// interrupted: the TLDs up to and including it are skipped. progress,
	// when not nil, is called with each TLD's name once it has been dealt
	// with. A TLD whose request fails keeps its stored record and does not
	// fail the walk; the walk fails only when the service stops answering.
	RefreshRootRDAP(ctx context.Context, after string, progress func(name string)) (*queries.ReferenceSourceRefresh, error)
	// LookupTLD returns what the sources say about a TLD, given as an
	// A-label or in Unicode. A TLD no source lists is not an error: its
	// facts are nil. The name may also be a zone below a TLD (co.uk): the
	// Public Suffix List is then the only source that answers.
	// entities.ErrReferenceEntryInvalid when name is not a domain name.
	LookupTLD(ctx context.Context, name string) (*entities.TLDReference, error)
	// LookupRegistrar returns what the sources say about a registrar, by
	// its IANA ID, from what is stored. A registrar no source lists is not
	// an error: its facts are nil. entities.ErrReferenceEntryInvalid when
	// the ID is not positive.
	LookupRegistrar(ctx context.Context, gurID int) (*entities.RegistrarReference, error)
	// RefreshRegistrarLookup asks the public services about one registrar
	// and stores what they say, in place of the lookup stored for it. It is
	// for the worker: it makes outbound requests, one at a time and a second
	// apart, and is never called on a request path. A lookup that is not due
	// (entities.RegistrarLookup.DueAt) is left alone and reported as
	// skipped; force asks for one that is not due and still waits out
	// entities.RegistrarLookupSpacing. A service that fails does not fail
	// the lookup: its answer says so, and what it said before stands.
	// entities.ErrReferenceEntryInvalid when the ID is not positive,
	// entities.ErrReferenceRegistrarUnknown when IANA's list has no such
	// registrar.
	RefreshRegistrarLookup(ctx context.Context, gurID int, force bool) (*queries.RegistrarLookupRefresh, error)
	// SuggestRegistrar returns what to fill in when the registrar with this
	// IANA ID is onboarded, from what is stored. It asks nobody. A
	// registrar nothing is known of gets a suggestion that proposes
	// nothing. entities.ErrReferenceEntryInvalid when the ID is not
	// positive.
	SuggestRegistrar(ctx context.Context, gurID int) (*queries.RegistrarSuggestion, error)
	// RequestRegistrarLookup hands the worker a lookup of one registrar and
	// returns without waiting for it. A registrar looked up within
	// entities.RegistrarLookupSpacing is not looked up again: the request
	// is skipped. force asks the worker for a lookup that is not due.
	// entities.ErrReferenceEntryInvalid when the ID is not positive,
	// entities.ErrReferenceRegistrarUnknown when IANA's list has no such
	// registrar, entities.ErrRegistrarLookupNotStarted when the worker
	// could not be reached.
	RequestRegistrarLookup(ctx context.Context, gurID int, force bool) (*queries.RegistrarLookupRequest, error)
	// SearchOperators returns one page of the organisations the sources
	// know, by name, with one item past the page size when there is a next
	// page: contracted operators, and applicants of the 2026 round marked
	// as not contracted.
	SearchOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error)
	// UploadGTLDApplications stores the 2026 round applications from the
	// CSV that ICANN's site exports, in place of the set stored. file is
	// the uploaded file's name. A file that is too large, is not the
	// export or holds no usable rows is refused with the sentinel that says
	// which, and what is stored stands.
	UploadGTLDApplications(ctx context.Context, file string, body []byte) (*queries.ReferenceUploadResult, error)
}

// GTLDApplicationsParser reads an uploaded export of the 2026 round
// applications. reference.ParseGTLDApplicationsCSV satisfies it. A fetcher
// can replace the upload later by producing the same set.
type GTLDApplicationsParser func(body []byte, file string, now time.Time) (*entities.GTLDApplicationSet, error)

// RegistrarLookupStarter hands the worker a lookup of one registrar. A
// lookup of that registrar that is already running is joined, not doubled:
// the run returned is then marked Running. An error wraps
// entities.ErrRegistrarLookupNotStarted.
type RegistrarLookupStarter interface {
	StartRegistrarLookup(ctx context.Context, gurID int, force bool) (queries.RegistrarLookupRun, error)
}
