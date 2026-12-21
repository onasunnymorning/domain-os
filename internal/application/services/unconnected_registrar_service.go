package services

import (
	"context"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// UnconnectedRegistrarService is the application side of the rules for
// registrars that are not connected (ADR 0028, decision 5). The bound on
// auto-renewal itself is applied by DomainService, where renewals are made.
type UnconnectedRegistrarService struct {
	repo        repositories.UnconnectedRegistrarRepository
	tx          repositories.Transactor
	events      repositories.EventPublisher
	eventSource string
}

// NewUnconnectedRegistrarService wires the service.
func NewUnconnectedRegistrarService(repo repositories.UnconnectedRegistrarRepository, tx repositories.Transactor, events repositories.EventPublisher, eventSource string) *UnconnectedRegistrarService {
	return &UnconnectedRegistrarService{repo: repo, tx: tx, events: events, eventSource: eventSource}
}

// Rules implements interfaces.UnconnectedRegistrarService.
func (s *UnconnectedRegistrarService) Rules(ctx context.Context) (entities.UnconnectedRegistrarRules, error) {
	return s.repo.GetRules(ctx)
}

// SetRules implements interfaces.UnconnectedRegistrarService. The rules,
// the release of the holds and the event are one transaction.
func (s *UnconnectedRegistrarService) SetRules(ctx context.Context, rules entities.UnconnectedRegistrarRules) (_ entities.UnconnectedRegistrarRules, err error) {
	if err := rules.Validate(); err != nil {
		return entities.UnconnectedRegistrarRules{}, err
	}
	txCtx, finish := s.tx.Begin(ctx)
	defer func() { err = finish(err) }()

	before, err := s.repo.GetRules(txCtx)
	if err != nil {
		return entities.UnconnectedRegistrarRules{}, err
	}
	if err := s.repo.SetRules(txCtx, rules); err != nil {
		return entities.UnconnectedRegistrarRules{}, fmt.Errorf("store the rules for registrars that are not connected: %w", err)
	}
	after, err := s.repo.GetRules(txCtx)
	if err != nil {
		return entities.UnconnectedRegistrarRules{}, err
	}
	msg := fmt.Sprintf("rules for registrars that are not connected set to %d days, %d auto-renewals, poll warning at %d; every auto-renew hold released",
		after.AutoRenewDays, after.AutoRenewLimit, after.PollQueueWarning)
	event := s.newEvent(ctx, entities.RegistrarEventUnconnectedRulesUpdated, "unconnected-registrar-rules", msg, after)
	event.BeforeState = before
	if err := s.events.Publish(txCtx, event); err != nil {
		return entities.UnconnectedRegistrarRules{}, fmt.Errorf("publish %s: %w", entities.RegistrarEventUnconnectedRulesUpdated, err)
	}
	return after, nil
}

func (s *UnconnectedRegistrarService) newEvent(ctx context.Context, eventType, subject, msg string, data any) entities.DomainEvent {
	event := entities.NewDomainEvent(s.eventSource, eventType, subject, msg, data)
	event.AfterState = data
	if traceID, ok := appcontext.TraceID(ctx); ok {
		event.TraceID = traceID
	}
	if correlationID, ok := appcontext.CorrelationID(ctx); ok {
		event.CorrelationID = correlationID
	}
	if actor, ok := appcontext.UserID(ctx); ok {
		event.Actor = actor
	}
	return event
}

// Standing implements interfaces.UnconnectedRegistrarService.
func (s *UnconnectedRegistrarService) Standing(ctx context.Context) (*queries.UnconnectedRegistrarStanding, error) {
	rules, err := s.repo.GetRules(ctx)
	if err != nil {
		return nil, err
	}
	held, err := s.repo.ListHeld(ctx)
	if err != nil {
		return nil, err
	}
	depths, err := s.repo.PollQueueDepths(ctx, 1)
	if err != nil {
		return nil, err
	}
	standing := &queries.UnconnectedRegistrarStanding{
		PollQueueWarning: rules.PollQueueWarning, Held: make([]queries.HeldRegistrar, 0, len(held)), PollQueues: depths,
	}
	for _, h := range held {
		standing.Held = append(standing.Held, queries.HeldRegistrar{
			ClID: h.ClID, HeldAt: h.HeldAt.UTC().Format(time.RFC3339), Reason: h.HeldReason, AutoRenewals: h.AutoRenewals, ExpiredDomains: h.ExpiredDomains,
		})
	}
	return standing, nil
}

// WarnPollQueues implements interfaces.UnconnectedRegistrarService. It is
// run daily, so a queue that stays at the threshold is reported every day
// until the registrar connects and reads it. An event that cannot be
// recorded fails the call: the warning is the point of it.
func (s *UnconnectedRegistrarService) WarnPollQueues(ctx context.Context) ([]queries.RegistrarPollQueueDepth, error) {
	rules, err := s.repo.GetRules(ctx)
	if err != nil {
		return nil, err
	}
	deep, err := s.repo.PollQueueDepths(ctx, rules.PollQueueWarning)
	if err != nil {
		return nil, fmt.Errorf("read the poll queues of registrars that are not connected: %w", err)
	}
	for _, q := range deep {
		msg := fmt.Sprintf("registrar %s is %s and has %d poll messages waiting, at or past the warning threshold of %d",
			q.ClID, q.Connection, q.Depth, rules.PollQueueWarning)
		if err := s.events.Publish(ctx, s.newEvent(ctx, entities.RegistrarEventPollQueueWarning, q.ClID, msg, q)); err != nil {
			return deep, fmt.Errorf("publish %s for %s: %w", entities.RegistrarEventPollQueueWarning, q.ClID, err)
		}
	}
	return deep, nil
}
