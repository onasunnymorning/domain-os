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
