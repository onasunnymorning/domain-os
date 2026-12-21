package repositories

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// UnconnectedRegistrarRepository stores the rules for registrars that are
// not connected, and what they keep about each one (ADR 0028, decision 5).
type UnconnectedRegistrarRepository interface {
	// GetRules returns the rules, the defaults when none were set.
	GetRules(ctx context.Context) (entities.UnconnectedRegistrarRules, error)
	// SetRules stores the rules and releases every hold, so that the next
	// expiry run decides each registrar again under the new bounds.
	SetRules(ctx context.Context, rules entities.UnconnectedRegistrarRules) error
	// State returns what is kept about a registrar; the zero state for
	// one nothing is kept about.
	State(ctx context.Context, clid string) (entities.UnconnectedRegistrarState, error)
	// RecordAutoRenewal counts one auto-renewal made for a registrar that
	// is not connected.
	RecordAutoRenewal(ctx context.Context, clid string) error
	// Hold holds the registrar's expiry processing. It reports whether
	// this call set the hold: false when the registrar was held already.
	Hold(ctx context.Context, clid, reason string, at time.Time) (bool, error)
	// Release ends the registrar's hold, if it has one. Its count stays.
	Release(ctx context.Context, clid string) error
	// ListHeld returns the registrars that are held and not connected.
	ListHeld(ctx context.Context) ([]entities.UnconnectedRegistrarState, error)
	// PollQueueDepths returns, for each registrar that is not connected
	// and has at least atLeast poll messages queued, how many it has, deepest
	// first.
	PollQueueDepths(ctx context.Context, atLeast int) ([]queries.RegistrarPollQueueDepth, error)
}
