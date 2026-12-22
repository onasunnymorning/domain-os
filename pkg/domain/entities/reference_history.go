package entities

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// History of two reference sources (ADR 0029). An applications upload and a
// refresh of IANA's registrar list each replace what is stored (ADR 0027
// decision 5), so the stored list only has a present. What it said before
// is kept beside it as periods: one row per state a thing was seen in, from
// the first sighting of that state to the last. A sighting that changes
// nothing only moves the end of the open period; a changed one opens a new
// period and leaves the old one as it was. Nothing is ever deleted: a thing
// a later list no longer has keeps its periods, and its last one stops
// where it was last seen.

var (
	// ErrReferenceOutOfOrder refuses a list older than the one stored, for
	// the two sources that keep a history: nothing is written, the fetch
	// time included. It is not ErrReferenceStale, which a refresh reports as
	// "unchanged": here something was refused.
	ErrReferenceOutOfOrder = errors.New("the reference data is older than what is stored, and a history cannot be extended backwards")
	// ErrGTLDApplicationObservationInvalid refuses an observation without
	// an application ID, a status or a time, or one that ends before it
	// starts.
	ErrGTLDApplicationObservationInvalid = errors.New("invalid gTLD application observation")
	// ErrIANARegistrarNameInvalid refuses a name period without a time, or
	// one that ends before it starts.
	ErrIANARegistrarNameInvalid = errors.New("invalid IANA registrar name period")
)

// HistoryTime is a sighting's time as the history keeps it: UTC, to the
// microsecond, which is what the database holds. Times are compared after
// this, so one read back equals the one written.
func HistoryTime(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

// GTLDApplicationState is what an observation records of an application:
// the fields Explore shows (ADR 0029 decision 2). Two uploads that agree on
// all of them observed the same state.
type GTLDApplicationState struct {
	// Name is the applied-for string as an A-label.
	Name            string `json:"name"`
	ULabel          string `json:"uLabel,omitempty"`
	Applicant       string `json:"applicant"`
	Type            string `json:"type,omitempty"`
	Status          string `json:"status"`
	ProcessingStage string `json:"processingStage,omitempty"`
}

// ObservedState returns what an observation of this application records.
func (a GTLDApplication) ObservedState() GTLDApplicationState {
	return GTLDApplicationState{Name: a.Name, ULabel: a.ULabel, Applicant: a.Applicant, Type: a.Type, Status: a.Status, ProcessingStage: a.ProcessingStage}
}

// GTLDApplicationObservation is one state an application was observed in,
// and for how long: every upload from ObservedAt to LastObservedAt listed
// the application in this state. The times are upload times, since the
// export does not say when ICANN generated it.
type GTLDApplicationObservation struct {
	ApplicationID string `json:"applicationId"`
	GTLDApplicationState
	// ObservedAt is the upload that first showed this state.
	ObservedAt time.Time `json:"observedAt"`
	// LastObservedAt is the latest upload that still showed it. It is
	// ObservedAt when one upload did.
	LastObservedAt time.Time `json:"lastObservedAt"`
}

// NewGTLDApplicationObservation validates an observation (INV-08): the
// application ID, the status and both times are required, and the period
// may not end before it starts.
func NewGTLDApplicationObservation(applicationID string, state GTLDApplicationState, observedAt, lastObservedAt time.Time) (*GTLDApplicationObservation, error) {
	o := GTLDApplicationObservation{ApplicationID: strings.TrimSpace(applicationID), GTLDApplicationState: state, ObservedAt: HistoryTime(observedAt), LastObservedAt: HistoryTime(lastObservedAt)}
	switch {
	case o.ApplicationID == "":
		return nil, fmt.Errorf("%w: no application ID", ErrGTLDApplicationObservationInvalid)
	case o.Status == "":
		return nil, fmt.Errorf("%w: %s has no status", ErrGTLDApplicationObservationInvalid, o.ApplicationID)
	case observedAt.IsZero() || lastObservedAt.IsZero():
		return nil, fmt.Errorf("%w: %s has no observation time", ErrGTLDApplicationObservationInvalid, o.ApplicationID)
	case o.LastObservedAt.Before(o.ObservedAt):
		return nil, fmt.Errorf("%w: %s was last observed before it was first observed", ErrGTLDApplicationObservationInvalid, o.ApplicationID)
	}
	return &o, nil
}

// GTLDApplicationObservationPlan is what one upload does to the
// observations kept: the repository writes it in the transaction that
// replaces the applications, under the source's lock.
type GTLDApplicationObservationPlan struct {
	// At is the upload's time.
	At time.Time
	// PreviousAt is the time of the upload it replaces; zero when there
	// was none.
	PreviousAt time.Time
	// Seed are observations at PreviousAt for applications that were
	// stored before any observation of them was kept.
	Seed []GTLDApplicationObservation
	// Open are the new observations at At: applications the upload shows
	// for the first time, again after an upload without them, or in
	// another state.
	Open []GTLDApplicationObservation
	// Extend are the applications the upload shows as the one before did:
	// the last observation of each now ends at At.
	Extend []string
}

// PlanGTLDApplicationObservations decides what an upload adds to the
// observations kept. stored is the set it replaces with its upload time
// (zero when there is none), and recorded the last observation kept of
// each application. An upload older than the one it would replace is
// refused with ErrReferenceOutOfOrder: a history cannot be extended backwards.
// One at the same instant is taken as a correction of it.
func PlanGTLDApplicationObservations(stored []GTLDApplication, storedAt time.Time, recorded []GTLDApplicationObservation, set *GTLDApplicationSet) (*GTLDApplicationObservationPlan, error) {
	plan := &GTLDApplicationObservationPlan{At: HistoryTime(set.UploadedAt)}
	if set.UploadedAt.IsZero() {
		return nil, fmt.Errorf("%w: the upload has no time", ErrGTLDApplicationObservationInvalid)
	}
	was := make([]sighting[string, GTLDApplicationState], 0, len(stored))
	if !storedAt.IsZero() {
		plan.PreviousAt = HistoryTime(storedAt)
		if plan.At.Before(plan.PreviousAt) {
			return nil, fmt.Errorf("%w: uploaded %s, the stored applications were uploaded %s", ErrReferenceOutOfOrder, plan.At.Format(time.RFC3339Nano), plan.PreviousAt.Format(time.RFC3339Nano))
		}
		for _, a := range stored {
			was = append(was, sighting[string, GTLDApplicationState]{a.ApplicationID, a.ObservedState()})
		}
	}
	kept := make(map[string]GTLDApplicationState, len(recorded))
	for _, o := range recorded {
		kept[o.ApplicationID] = o.GTLDApplicationState
	}
	is := make([]sighting[string, GTLDApplicationState], 0, len(set.Applications))
	for _, a := range set.Applications {
		is = append(is, sighting[string, GTLDApplicationState]{a.ApplicationID, a.ObservedState()})
	}
	seed, open, extend := planSightings(was, kept, is)
	for _, s := range seed {
		o, err := NewGTLDApplicationObservation(s.key, s.state, plan.PreviousAt, plan.PreviousAt)
		if err != nil {
			return nil, err
		}
		plan.Seed = append(plan.Seed, *o)
	}
	for _, s := range open {
		o, err := NewGTLDApplicationObservation(s.key, s.state, plan.At, plan.At)
		if err != nil {
			return nil, err
		}
		plan.Open = append(plan.Open, *o)
	}
	plan.Extend = extend
	sort.Strings(plan.Extend)
	return plan, nil
}

// IANARegistrarNameState is what the history records of a registrar in
// IANA's list: its name and its status, as IANA wrote them.
type IANARegistrarNameState struct {
	Name   string              `json:"name"`
	Status IANARegistrarStatus `json:"status"`
}

// IANARegistrarName is one name and status IANA's list had for an ID, and
// for how long: every refresh from FirstSeen to LastSeen read the entry
// this way. An entry IANA marks Reserved is kept like any other.
type IANARegistrarName struct {
	GurID int `json:"gurId"`
	IANARegistrarNameState
	// FirstSeen is the refresh that first read the entry this way.
	FirstSeen time.Time `json:"firstSeen"`
	// LastSeen is the latest refresh that still did.
	LastSeen time.Time `json:"lastSeen"`
}

// NewIANARegistrarName validates a name period (INV-08): both times are
// required, and the period may not end before it starts. The ID, the name
// and the status are kept as IANA's list had them, whatever they are: the
// directory stores every entry the list has, and a history that refused
// one would fail the refresh the registry depends on.
func NewIANARegistrarName(gurID int, state IANARegistrarNameState, firstSeen, lastSeen time.Time) (*IANARegistrarName, error) {
	n := IANARegistrarName{GurID: gurID, IANARegistrarNameState: state, FirstSeen: HistoryTime(firstSeen), LastSeen: HistoryTime(lastSeen)}
	switch {
	case firstSeen.IsZero() || lastSeen.IsZero():
		return nil, fmt.Errorf("%w: IANA ID %d has no time", ErrIANARegistrarNameInvalid, gurID)
	case n.LastSeen.Before(n.FirstSeen):
		return nil, fmt.Errorf("%w: IANA ID %d was last seen before it was first seen", ErrIANARegistrarNameInvalid, gurID)
	}
	return &n, nil
}

// IANARegistrarNameAt returns the name one registrar had at a time, from
// its periods in any order. seen is true when a refresh between the
// period's first and last sighting covers the time: the name is what IANA's
// list said then. Otherwise the answer is the nearest one known and seen is
// false: the earliest name for a time before any was kept, and the last
// name before it for a time after the period ended (the registrar left the
// list, or no refresh has run since). ok is false only when there are no
// periods.
func IANARegistrarNameAt(periods []IANARegistrarName, at time.Time) (name IANARegistrarName, seen, ok bool) {
	if len(periods) == 0 {
		return IANARegistrarName{}, false, false
	}
	sorted := make([]IANARegistrarName, len(periods))
	copy(sorted, periods)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].FirstSeen.Before(sorted[j].FirstSeen) })
	at = HistoryTime(at)
	name = sorted[0]
	for _, p := range sorted {
		if p.FirstSeen.After(at) {
			break
		}
		name = p
	}
	return name, !at.Before(name.FirstSeen) && !at.After(name.LastSeen), true
}

// IANARegistrarNameIn returns the name one registrar had at the end of a
// report month, the moment a monthly report counts: see
// IANARegistrarNameAt.
func IANARegistrarNameIn(periods []IANARegistrarName, month ReportMonth) (name IANARegistrarName, seen, ok bool) {
	end := time.Date(month.Year, month.Month+1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Microsecond)
	return IANARegistrarNameAt(periods, end)
}

// IANARegistrarNamePlan is what one refresh of IANA's list does to the
// names kept: the repository writes it in the transaction that replaces
// the directory, under the source's lock.
type IANARegistrarNamePlan struct {
	// At is when the list was fetched.
	At time.Time
	// PreviousAt is when the stored list was last fetched, a fetch that
	// found it unchanged included; zero when there was none.
	PreviousAt time.Time
	// Seed are periods at PreviousAt for entries that were stored before
	// any period of them was kept.
	Seed []IANARegistrarName
	// Open are the new periods at At: entries new to the list, back in it,
	// or with another name or status.
	Open []IANARegistrarName
	// Extend are the IANA IDs the list has as the stored one did: the last
	// period of each now ends at At.
	Extend []int
}

// PlanIANARegistrarNames decides what a refresh adds to the names kept.
// stored is the directory it replaces with the time it was last fetched
// (zero when unknown), and recorded the last period kept of each ID. A
// list fetched before the stored one was last fetched is refused with
// ErrReferenceOutOfOrder; one at the same instant is taken as a correction.
func PlanIANARegistrarNames(stored []*IANARegistrar, storedAt time.Time, recorded []IANARegistrarName, set *IANARegistrarSet) (*IANARegistrarNamePlan, error) {
	plan := &IANARegistrarNamePlan{At: HistoryTime(set.FetchedAt)}
	if set.FetchedAt.IsZero() {
		return nil, fmt.Errorf("%w: the list has no fetch time", ErrIANARegistrarNameInvalid)
	}
	state := func(r *IANARegistrar) IANARegistrarNameState {
		return IANARegistrarNameState{Name: r.Name, Status: r.Status}
	}
	was := make([]sighting[int, IANARegistrarNameState], 0, len(stored))
	if !storedAt.IsZero() {
		plan.PreviousAt = HistoryTime(storedAt)
		if plan.At.Before(plan.PreviousAt) {
			return nil, fmt.Errorf("%w: fetched %s, the stored registrar list was fetched %s", ErrReferenceOutOfOrder, plan.At.Format(time.RFC3339Nano), plan.PreviousAt.Format(time.RFC3339Nano))
		}
		for _, r := range stored {
			was = append(was, sighting[int, IANARegistrarNameState]{r.GurID, state(r)})
		}
	}
	kept := make(map[int]IANARegistrarNameState, len(recorded))
	for _, n := range recorded {
		kept[n.GurID] = n.IANARegistrarNameState
	}
	is := make([]sighting[int, IANARegistrarNameState], 0, len(set.Registrars))
	for _, r := range set.Registrars {
		is = append(is, sighting[int, IANARegistrarNameState]{r.GurID, state(r)})
	}
	seed, open, extend := planSightings(was, kept, is)
	for _, s := range seed {
		n, err := NewIANARegistrarName(s.key, s.state, plan.PreviousAt, plan.PreviousAt)
		if err != nil {
			return nil, err
		}
		plan.Seed = append(plan.Seed, *n)
	}
	for _, s := range open {
		n, err := NewIANARegistrarName(s.key, s.state, plan.At, plan.At)
		if err != nil {
			return nil, err
		}
		plan.Open = append(plan.Open, *n)
	}
	plan.Extend = extend
	sort.Ints(plan.Extend)
	return plan, nil
}

// sighting is one thing in a list and the state the list shows it in.
type sighting[K comparable, S comparable] struct {
	key   K
	state S
}

// planSightings compares the list that is stored (was), the last state the
// history kept of each thing (kept) and the list that replaces it (is).
//
//   - seed: stored things the history does not have in their stored state.
//     They get a period at the stored list's time, so the state that is
//     about to be replaced is not lost. This is what a first run after the
//     history was introduced does for the whole list.
//   - extend: things the new list shows exactly as the stored one did.
//   - open: everything else in the new list. A thing the stored list did
//     not have opens a period even when the history's last state of it is
//     the same: it was absent in between, and the gap is kept.
//
// A thing only the stored list has is in none of them: its last period
// simply ends at the stored list's time.
func planSightings[K comparable, S comparable](was []sighting[K, S], kept map[K]S, is []sighting[K, S]) (seed, open []sighting[K, S], extend []K) {
	previous := make(map[K]S, len(was))
	for _, w := range was {
		previous[w.key] = w.state
		if state, ok := kept[w.key]; !ok || state != w.state {
			seed = append(seed, w)
		}
	}
	for _, i := range is {
		if state, ok := previous[i.key]; ok && state == i.state {
			extend = append(extend, i.key)
			continue
		}
		open = append(open, i)
	}
	return seed, open, extend
}
