package services

import (
	"context"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// Auto-renewal for registrars that are not connected (ADR 0028, decision 5).
//
// Such a registrar's domains go on auto-renewing within the bounds of
// entities.UnconnectedRegistrarRules. Past a bound its expiry processing is
// held: the registrar is marked, an event is raised once, and the expiry
// listing leaves its domains out, so they are neither renewed nor expired
// until the registrar is connected or the bounds are changed.

// SetUnconnectedRegistrarRepo sets where the rules for registrars that are
// not connected are kept. Only the processes that auto-renew (the worker's
// lifecycle activities and the admin API) need it; without it no registrar
// is bounded.
func (s *DomainService) SetUnconnectedRegistrarRepo(repo repositories.UnconnectedRegistrarRepository) {
	s.unconnectedRepo = repo
}

// unconnectedGate answers, within one call of the service, whether one more
// auto-renewal may be made for a registrar. It reads the rules and each
// registrar's count once, and counts the renewals the call itself makes or
// plans, so a batch does not run past the limit.
type unconnectedGate struct {
	svc *DomainService
	// decideOnly is set where the caller only sorts domains and must
	// change nothing (the expiry partition, which a dry run also uses): a
	// refusal then holds nothing and raises nothing. The auto-renew batch
	// that follows is given the same domains and records the hold.
	decideOnly bool
	now        time.Time
	rules      *entities.UnconnectedRegistrarRules
	states     map[string]*unconnectedGateState
}

type unconnectedGateState struct {
	renewals int
	held     bool
}

func (s *DomainService) newUnconnectedGate(decideOnly bool) *unconnectedGate {
	return &unconnectedGate{svc: s, decideOnly: decideOnly, now: time.Now().UTC(), states: map[string]*unconnectedGateState{}}
}

// allow reports whether one more auto-renewal may be made for rar. The
// first refusal for a registrar holds it and raises the event, unless the
// gate only decides. An error
// means the rules or the registrar's state could not be read or the hold
// could not be recorded: the caller must then neither renew nor expire.
func (g *unconnectedGate) allow(ctx context.Context, rar *entities.Registrar) (bool, error) {
	repo := g.svc.unconnectedRepo
	if repo == nil || rar.IsConnected() {
		return true, nil
	}
	clid := rar.ClID.String()
	st, ok := g.states[clid]
	if !ok {
		if g.rules == nil {
			rules, err := repo.GetRules(ctx)
			if err != nil {
				return false, fmt.Errorf("read the rules for registrars that are not connected: %w", err)
			}
			g.rules = &rules
		}
		stored, err := repo.State(ctx, clid)
		if err != nil {
			return false, fmt.Errorf("read the auto-renew state of registrar %s: %w", clid, err)
		}
		st = &unconnectedGateState{renewals: stored.AutoRenewals, held: stored.HeldAt != nil}
		g.states[clid] = st
	}
	if st.held {
		return false, nil
	}
	hold := g.rules.AutoRenewDecision(rar, st.renewals, g.now)
	if !hold.Held {
		return true, nil
	}
	if !g.decideOnly {
		if err := g.svc.holdAutoRenew(ctx, rar, hold.Reason, st.renewals, g.now); err != nil {
			return false, err
		}
	}
	st.held = true
	return false, nil
}

// count adds one auto-renewal, made or planned, to the registrar's count
// within this call. A connected registrar has no count.
func (g *unconnectedGate) count(rar *entities.Registrar) {
	if st, ok := g.states[rar.ClID.String()]; ok {
		st.renewals++
	}
}

// recordUnconnectedAutoRenewal counts an auto-renewal against a registrar
// that is not connected. It is called in the renewal's transaction.
func (s *DomainService) recordUnconnectedAutoRenewal(ctx context.Context, rar *entities.Registrar) error {
	if s.unconnectedRepo == nil || rar.IsConnected() {
		return nil
	}
	if err := s.unconnectedRepo.RecordAutoRenewal(ctx, rar.ClID.String()); err != nil {
		return fmt.Errorf("count the auto-renewal for registrar %s: %w", rar.ClID, err)
	}
	return nil
}

// autoRenewHeldData is the payload of registrar.auto_renew_held.
type autoRenewHeldData struct {
	ClID         string `json:"clid"`
	Connection   string `json:"connection"`
	Reason       string `json:"reason"`
	AutoRenewals int    `json:"autoRenewals"`
}

// holdAutoRenew holds the registrar's expiry processing and raises
// registrar.auto_renew_held, in one transaction. A registrar that is held
// already raises nothing: the event is raised once per hold.
func (s *DomainService) holdAutoRenew(ctx context.Context, rar *entities.Registrar, reason string, renewals int, at time.Time) error {
	clid := rar.ClID.String()
	return s.atomically(ctx, func(ctx context.Context) error {
		newly, err := s.unconnectedRepo.Hold(ctx, clid, reason, at)
		if err != nil {
			return fmt.Errorf("hold auto-renew for registrar %s: %w", clid, err)
		}
		if !newly {
			return nil
		}
		source := "domain-os/api"
		if v, ok := appcontext.EventSource(ctx); ok {
			source = v
		}
		data := autoRenewHeldData{ClID: clid, Connection: rar.Connection.OrProvisioned().String(), Reason: reason, AutoRenewals: renewals}
		event := entities.NewDomainEvent(source, entities.RegistrarEventAutoRenewHeld, clid,
			"auto-renew held: "+reason+"; its domains are neither renewed nor expired until it is connected or the bounds are changed", data)
		event.AfterState = data
		if traceID, ok := appcontext.TraceID(ctx); ok {
			event.TraceID = traceID
		}
		if correlationID, ok := appcontext.CorrelationID(ctx); ok {
			event.CorrelationID = correlationID
		}
		if err := s.eventPublisher.Publish(ctx, event); err != nil {
			return fmt.Errorf("publish %s: %w", entities.RegistrarEventAutoRenewHeld, err)
		}
		return nil
	})
}
