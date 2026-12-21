package entities

import "time"

// Two lists the registry reads from IANA and ICANN are older than the
// reference data and are not suggestions: the directory of IANA registrars
// (ADR 0028) and the reserved labels of Specification 5, which registration
// reads. They are fetched, stored whole and reported like every other
// source, and keep their own tables.
const (
	// ReferenceSourceIANARegistrars is IANA's registrar ID registry: the
	// directory of registrars that could be connected.
	ReferenceSourceIANARegistrars = "iana-registrars"
	// ReferenceSourceICANNSpec5 is ICANN's reserved names of Specification
	// 5, with the lists of it that ICANN does not publish as a file.
	ReferenceSourceICANNSpec5 = "icann-spec5"
)

// ReferenceSourceGuarded reports whether a source is a list the registry
// acts on, replaced only when the fetched list is not empty or much shorter
// than the stored one (CheckReferenceReplacement). Only such a source can
// be forced, by an operator who has looked at the shorter list.
func ReferenceSourceGuarded(source string) bool {
	return source == ReferenceSourceIANARegistrars || source == ReferenceSourceICANNSpec5
}

// IANARegistrarSet is IANA's registrar ID registry as fetched.
type IANARegistrarSet struct {
	Registrars []*IANARegistrar
	// GeneratedAt is when IANA last changed the file: what its server says,
	// else the date in the file, else the fetch time.
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
	// Rejected counts the records left out: those whose ID is not a number.
	Rejected int
}

// Status is the set's header.
func (s *IANARegistrarSet) Status() ReferenceSetStatus {
	return ReferenceSetStatus{
		Source: ReferenceSourceIANARegistrars, GeneratedAt: s.GeneratedAt, FetchedAt: s.FetchedAt,
		URL: s.URL, Entries: len(s.Registrars), Rejected: s.Rejected,
	}
}

// Spec5LabelSet is the reserved labels of Specification 5 as fetched, the
// lists ICANN does not publish as a file included.
type Spec5LabelSet struct {
	Labels []*Spec5Label
	// GeneratedAt is when ICANN last changed the file: what its server
	// says, else the date in the file, else the fetch time.
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
}

// Status is the set's header.
func (s *Spec5LabelSet) Status() ReferenceSetStatus {
	return ReferenceSetStatus{
		Source: ReferenceSourceICANNSpec5, GeneratedAt: s.GeneratedAt, FetchedAt: s.FetchedAt,
		URL: s.URL, Entries: len(s.Labels),
	}
}
