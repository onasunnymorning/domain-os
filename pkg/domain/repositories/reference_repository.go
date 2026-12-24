package repositories

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceRepository stores the ecosystem reference data (ADR 0027): one
// header per source and one typed table per source's entries. A source is
// replaced whole.
//
// A Replace decides under the source's lock whether the fetched set
// supersedes the stored one (entities.ReferenceSetStatus.Supersedes). When
// it does not, it records the fetch time and returns
// entities.ErrReferenceStale without writing anything else, so two
// refreshes at once cannot put an older generation back.
type ReferenceRepository interface {
	// ReplaceGTLDContracts stores gtlds.json in place of the one stored.
	ReplaceGTLDContracts(ctx context.Context, set *entities.GTLDContractSet) error
	// GetGTLDContract returns the entry for a TLD by its A-label, nil when
	// the TLD is not listed.
	GetGTLDContract(ctx context.Context, name string) (*entities.GTLDContract, error)
	// ListGTLDOperators returns the organisations holding an agreement in
	// force and those with an active application of the 2026 round, by
	// name, each with its TLDs and its active applications. One holding no
	// agreement is returned as not contracted. It pages by cursor (INV-11):
	// the cursor is the last name of the page before.
	ListGTLDOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error)

	// ReplaceRootTLDList stores IANA's list of delegated TLDs in place of
	// the one stored. A TLD still listed keeps its RDAP base URL and its
	// record; one no longer listed stops being a root TLD.
	ReplaceRootTLDList(ctx context.Context, list *entities.RootTLDList) error
	// ReplaceRDAPBootstrap stores the RDAP base URL of every TLD the
	// bootstrap file lists, and clears it for every other.
	ReplaceRDAPBootstrap(ctx context.Context, bootstrap *entities.RDAPBootstrap) error
	// GetRootTLD returns what IANA publishes about a delegated TLD by its
	// A-label, nil when the TLD is not in the root list.
	GetRootTLD(ctx context.Context, name string) (*entities.RootTLD, error)
	// ListRootTLDsWithoutRecordSince returns the delegated TLDs whose RDAP
	// record was never fetched or was fetched before the given time, by
	// name. It pages by cursor (INV-11): after is the last name of the page
	// before, and limit bounds the page.
	ListRootTLDsWithoutRecordSince(ctx context.Context, before time.Time, after string, limit int) ([]string, error)
	// SaveRootTLDRecord stores one TLD's RDAP record in place of the one
	// stored. A TLD that is not in the root list is left alone.
	SaveRootTLDRecord(ctx context.Context, record *entities.RootTLDRecord) error
	// RecordRootRDAPWalk records a walk of IANA's RDAP service: when it
	// ended and from where. The entries it stores are counted here: the
	// delegated TLDs that have a record. rejected is how many TLDs the walk
	// asked for and got no usable record of.
	RecordRootRDAPWalk(ctx context.Context, url string, endedAt time.Time, rejected int) (*entities.ReferenceSetStatus, error)

	// ReplaceGTLDApplications stores an uploaded export of the 2026 round
	// applications in place of the one stored, and records what it
	// observed of each application (GTLDApplicationHistoryRepository). An
	// upload is the latest word and its age is the upload time; one older
	// than the stored upload is refused with entities.ErrReferenceOutOfOrder
	// and writes nothing.
	ReplaceGTLDApplications(ctx context.Context, set *entities.GTLDApplicationSet) error
	// ListGTLDApplications returns every application for a string, by its
	// A-label, whatever its status: active ones first, then by applicant.
	// Empty when nobody applied for it.
	ListGTLDApplications(ctx context.Context, name string) ([]entities.GTLDApplication, error)

	// ReplacePublicSuffixes stores the Public Suffix List's ICANN section in
	// place of the one stored.
	ReplacePublicSuffixes(ctx context.Context, set *entities.PublicSuffixSet) error
	// ListPublicSuffixRules returns the rules about any of the given names
	// (A-labels), whatever their kind, by suffix. Empty when the list
	// mentions none of them.
	ListPublicSuffixRules(ctx context.Context, names []string) ([]entities.PublicSuffix, error)
	// ListPublicSuffixZones returns the second-level zones the list has
	// under a top-level domain: its normal rules of two labels, by suffix,
	// at most entities.PublicSuffixZonesMax of them.
	ListPublicSuffixZones(ctx context.Context, tld string) ([]entities.PublicSuffix, error)

	// ReplaceIANARegistrars stores IANA's registrar list in place of the
	// directory stored, with its header, in one transaction: on any failure
	// both are as they were. A list that is empty or much shorter than the
	// stored one is refused with entities.ErrReferenceShrunk
	// (entities.CheckReferenceReplacement); allowShrink lets a shorter,
	// non-empty list through. A list that was fetched is the latest word:
	// there is no generation check. The names and statuses it has are
	// recorded with it (IANARegistrarNameRepository); a list fetched before
	// the stored one was last fetched is refused with
	// entities.ErrReferenceOutOfOrder and writes nothing.
	ReplaceIANARegistrars(ctx context.Context, set *entities.IANARegistrarSet, allowShrink bool) error
	// ReplaceSpec5Labels does the same for the Specification 5 labels.
	ReplaceSpec5Labels(ctx context.Context, set *entities.Spec5LabelSet, allowShrink bool) error

	// ReplaceAccreditedRegistrars stores ICANN's list of accredited
	// registrars in place of the one stored.
	ReplaceAccreditedRegistrars(ctx context.Context, set *entities.AccreditedRegistrarSet) error
	// GetAccreditedRegistrar returns the list's entry for an IANA ID, nil
	// when the registrar is not on the list.
	GetAccreditedRegistrar(ctx context.Context, gurID int) (*entities.AccreditedRegistrar, error)

	// SaveRegistrarLookup stores what the public services said about one
	// registrar, in place of the lookup stored for it.
	SaveRegistrarLookup(ctx context.Context, lookup *entities.RegistrarLookup) error
	// GetRegistrarLookup returns the lookup stored for an IANA ID, nil when
	// the registrar was never looked up.
	GetRegistrarLookup(ctx context.Context, gurID int) (*entities.RegistrarLookup, error)
	// GetIANARegistrar returns the directory's entry for an IANA ID, nil
	// when IANA's list has none.
	GetIANARegistrar(ctx context.Context, gurID int) (*entities.IANARegistrar, error)

	// MarkFetched records that a source was fetched at fetchedAt and found
	// unchanged; nothing else changes. A source never stored is left alone.
	MarkFetched(ctx context.Context, source string, fetchedAt time.Time) error
	// SourceStatus returns one source's stored freshness, nil when it was
	// never fetched.
	SourceStatus(ctx context.Context, source string) (*entities.ReferenceSetStatus, error)
	// Status returns the stored freshness of every source that was fetched.
	Status(ctx context.Context) ([]entities.ReferenceSetStatus, error)
}
