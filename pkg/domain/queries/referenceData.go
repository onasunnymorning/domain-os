package queries

import (
	"net/url"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ListReferenceOperatorsQuery filters and pages the operators known from
// the reference sources (ADR 0027). Search matches anywhere in the name,
// case-insensitively; PageCursor is the last name of the page before.
type ListReferenceOperatorsQuery struct {
	Search     string
	PageSize   int
	PageCursor string
}

// ToQueryParams is the filter as the next page's link carries it.
func (q ListReferenceOperatorsQuery) ToQueryParams() string {
	if q.Search == "" {
		return ""
	}
	return "&search=" + url.QueryEscape(q.Search)
}

// Outcomes of refreshing one reference source.
const (
	ReferenceRefreshed = "refreshed" // a newer generation was fetched and stored
	ReferenceUnchanged = "unchanged" // the publisher still has the stored generation
	ReferenceDisabled  = "disabled"  // the installation turned the source off
	ReferenceFailed    = "failed"    // the fetch or the store failed; what was stored stands
	// ReferenceDeferred is a source fetched one entry at a time by the
	// worker's walk (entities.ReferenceSourceWalked): a refresh on request
	// leaves it to the worker, and reports what is stored.
	ReferenceDeferred = "deferred"
	// ReferenceUploaded is a source an administrator uploads
	// (entities.ReferenceSourceUploaded): no refresh fetches it, and it
	// reports what is stored.
	ReferenceUploaded = "uploaded"
	// ReferenceSkipped is a source asked no more than once a day
	// (entities.ReferenceSourceDaily) that was already asked today: no
	// request was made, and it reports what is stored.
	ReferenceSkipped = "skipped"
)

// ReferenceSourceRefresh is one source's outcome in a refresh run.
type ReferenceSourceRefresh struct {
	Source  string                       `json:"source"`
	Outcome string                       `json:"outcome"`
	Error   string                       `json:"error,omitempty"`
	Status  *entities.ReferenceSetStatus `json:"status,omitempty"`
	// Fetched and Missed count the entries of a walked source this run
	// stored and could not get; an entry missed keeps what was stored of it.
	Fetched int `json:"fetched,omitempty"`
	Missed  int `json:"missed,omitempty"`
}

// ReferenceRefreshResult is a refresh run over every source: what each one
// did, with the status now stored.
type ReferenceRefreshResult struct {
	StartedAt   time.Time                `json:"startedAt"`
	CompletedAt time.Time                `json:"completedAt"`
	Sources     []ReferenceSourceRefresh `json:"sources"`
}

// Failed counts the sources whose refresh failed.
func (r ReferenceRefreshResult) Failed() int { return r.count(ReferenceFailed) }

// Refreshed counts the sources replaced by a newer generation.
func (r ReferenceRefreshResult) Refreshed() int { return r.count(ReferenceRefreshed) }

func (r ReferenceRefreshResult) count(outcome string) int {
	n := 0
	for _, s := range r.Sources {
		if s.Outcome == outcome {
			n++
		}
	}
	return n
}

// ReferenceUploadResult is what an upload of a reference source stored:
// how many entries were kept, how many rows of the file were left out and
// why for the first few, and the source's status now.
type ReferenceUploadResult struct {
	Source   string `json:"source"`
	Stored   int    `json:"stored"`
	Rejected int    `json:"rejected"`
	// Problems describes the first rejected rows, each with its line in
	// the file; empty when none was rejected.
	Problems []string                     `json:"problems"`
	Status   *entities.ReferenceSetStatus `json:"status"`
}

// PeerLinksUploadResult is what an upload of a reviewed peer file did: per
// subject the file names, how many links were written, were already stored
// as the file has them, and were removed.
type PeerLinksUploadResult struct {
	// File is the uploaded file's name.
	File       string    `json:"file"`
	ReviewedBy string    `json:"reviewedBy"`
	ReviewedAt time.Time `json:"reviewedAt"`
	// Subjects are in the file's order once sorted by kind and ID.
	Subjects  []entities.PeerLinksReplaced `json:"subjects"`
	Stored    int                          `json:"stored"`
	Unchanged int                          `json:"unchanged"`
	Removed   int                          `json:"removed"`
	// Notes say what the stored reference data does not know of the file:
	// an application ID that is not among the stored applications, a peer
	// that gtlds.json does not have. They refuse nothing, since the file
	// may be ahead of the data; they are there for a typing mistake to be
	// seen. Never nil.
	Notes []string `json:"notes"`
}

// PeerLinksOfSubject is the answer to a listing of one subject's links.
type PeerLinksOfSubject struct {
	Subject entities.PeerLinkSubject `json:"subject"`
	// Links are of every origin and review state, by peer. Never nil.
	Links []entities.PeerLink `json:"links"`
}

// RegistrarLookupRefresh is what a request to look one registrar up did:
// ReferenceRefreshed when the services were asked and their answers stored,
// ReferenceSkipped when the stored lookup is not due yet, ReferenceDisabled
// when the installation lets a lookup ask no service.
type RegistrarLookupRefresh struct {
	GurID   int    `json:"gurId"`
	Outcome string `json:"outcome"`
	// DueAt is when the registrar may be looked up again, for a lookup
	// that was skipped.
	DueAt *time.Time `json:"dueAt,omitempty"`
	// Lookup is what is stored now, nil when the registrar was never
	// looked up.
	Lookup *entities.RegistrarLookup `json:"lookup"`
}

// What became of a request to have a registrar looked up.
const (
	// RegistrarLookupStarted: the worker was handed the lookup.
	RegistrarLookupStarted = "started"
	// RegistrarLookupRunning: a lookup of the registrar was already running,
	// and the request joined it.
	RegistrarLookupRunning = "running"
)

// RegistrarLookupRun names the workflow run that looks a registrar up.
type RegistrarLookupRun struct {
	WorkflowID string `json:"workflowId"`
	RunID      string `json:"runId"`
	// Running says the run was already there when it was asked for.
	Running bool `json:"-"`
}

// RegistrarLookupRequest is what a request to have a registrar looked up
// did: RegistrarLookupStarted, RegistrarLookupRunning, ReferenceSkipped
// when the registrar was looked up within entities.RegistrarLookupSpacing,
// or ReferenceDisabled when this process cannot start a lookup.
type RegistrarLookupRequest struct {
	GurID   int    `json:"gurId"`
	Outcome string `json:"outcome"`
	// DueAt is when a lookup will next be accepted, for a request that was
	// skipped.
	DueAt *time.Time `json:"dueAt,omitempty"`
	// Run is the workflow run, for a request that started or joined one.
	Run *RegistrarLookupRun `json:"run,omitempty"`
}

// RegistrarSuggestion is what to fill in when a registrar is onboarded,
// with what it was worked out from.
type RegistrarSuggestion struct {
	// Known says IANA's list has a registrar with this ID.
	Known bool `json:"known"`
	// Suggestion is one proposal per field of the onboarding form.
	Suggestion *entities.RegistrarOnboardingSuggestion `json:"suggestion"`
	// Reference is what the sources say, which the suggestion is worked
	// out from: ICANN's entry and the stored lookup.
	Reference *entities.RegistrarReference `json:"reference"`
	// LookupAllowedAt is when a request to look the registrar up will next
	// be accepted; nil when one would be accepted now.
	LookupAllowedAt *time.Time `json:"lookupAllowedAt"`
}
