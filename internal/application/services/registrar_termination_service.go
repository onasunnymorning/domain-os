package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// DirectoryProvisioner creates a registrar from the directory of IANA
// registrars when none has the IANA ID yet (RegistrarService).
type DirectoryProvisioner interface {
	ProvisionFromDirectory(ctx context.Context, cmd *commands.ProvisionRegistrarCommand) (*entities.Registrar, bool, error)
}

// RegistrarTerminationService records where a terminated registrar's gTLD
// domains are to land (ADR 0028, decision 8, step 3). It moves no domain:
// the bulk transfer that does is a workflow of its own, started from the
// event raised here.
type RegistrarTerminationService struct {
	cases       repositories.RegistrarReconcileRepository
	registrars  repositories.RegistrarRepository
	provisioner DirectoryProvisioner
	tx          repositories.Transactor
	events      repositories.EventPublisher
	eventSource string
	now         func() time.Time
}

// NewRegistrarTerminationService wires the service.
func NewRegistrarTerminationService(
	cases repositories.RegistrarReconcileRepository,
	registrars repositories.RegistrarRepository,
	provisioner DirectoryProvisioner,
	tx repositories.Transactor,
	events repositories.EventPublisher,
	eventSource string,
) *RegistrarTerminationService {
	return &RegistrarTerminationService{
		cases: cases, registrars: registrars, provisioner: provisioner, tx: tx, events: events,
		eventSource: eventSource, now: time.Now,
	}
}

// SetDestination records the gaining registrar or registrars of the case,
// replacing what was recorded before, and raises
// registrar.termination_destination_set. A gaining registrar that is not
// on the platform is provisioned from the directory when the command
// carries what that needs, and refused otherwise. The registrars
// provisioned, the case and the event are one transaction.
func (s *RegistrarTerminationService) SetDestination(ctx context.Context, caseID int64, cmd *commands.SetTerminationDestinationCommand) (_ *entities.RegistrarTerminationCase, err error) {
	txCtx, finish := s.tx.Begin(ctx)
	defer func() { err = finish(err) }()

	c, err := s.cases.GetTerminationCase(txCtx, caseID)
	if err != nil {
		return nil, err
	}
	if !c.IsOpen() {
		return nil, entities.ErrTerminationCaseClosed
	}
	before := *c

	destinations := make([]entities.TerminationDestination, 0, len(cmd.Destinations))
	var provisioned []string
	for _, d := range cmd.Destinations {
		gaining, created, err := s.gainingRegistrar(txCtx, d)
		if err != nil {
			return nil, err
		}
		if created {
			provisioned = append(provisioned, gaining.ClID.String())
		}
		destinations = append(destinations, entities.TerminationDestination{
			GurID: gaining.GurID, ClID: gaining.ClID, RegistrarName: gaining.Name, TLDs: d.TLDs,
		})
	}

	actor, _ := appcontext.UserID(ctx)
	if err := c.SetDestinations(destinations, actor, s.now()); err != nil {
		return nil, err
	}
	if err := s.cases.SaveTerminationDestinations(txCtx, c); err != nil {
		return nil, err
	}

	names := make([]string, len(c.Destinations))
	for i, d := range c.Destinations {
		names[i] = fmt.Sprintf("%s (IANA %d): %s", d.ClID, d.GurID, strings.Join(d.TLDs, ", "))
	}
	msg := fmt.Sprintf("destination of terminated registrar %s's gTLD domains set to %s; nothing has moved", c.ClID, strings.Join(names, "; "))
	if len(provisioned) > 0 {
		msg += "; provisioned " + strings.Join(provisioned, ", ")
	}
	event := entities.NewDomainEvent(s.eventSource, entities.RegistrarEventTerminationDestinationSet, c.ClID.String(), msg, c)
	event.BeforeState = before
	event.AfterState = c
	event.Command = cmd
	event.Actor = actor
	if traceID, ok := appcontext.TraceID(ctx); ok {
		event.TraceID = traceID
	}
	if correlationID, ok := appcontext.CorrelationID(ctx); ok {
		event.CorrelationID = correlationID
	}
	if err := s.events.Publish(txCtx, event); err != nil {
		return nil, fmt.Errorf("publish %s: %w", entities.RegistrarEventTerminationDestinationSet, err)
	}
	return c, nil
}

// gainingRegistrar finds the registrar with the destination's IANA ID,
// provisioning it from the directory when it is not here and the command
// carries what that needs. A registrar IANA lists as terminated gains
// nothing.
func (s *RegistrarTerminationService) gainingRegistrar(ctx context.Context, d commands.TerminationDestinationCommand) (*entities.Registrar, bool, error) {
	if d.GurID <= 0 {
		return nil, false, fmt.Errorf("%w: a gaining registrar is named by its IANA ID", entities.ErrInvalidTerminationDestination)
	}
	rar, err := s.registrars.GetByGurID(ctx, d.GurID)
	created := false
	switch {
	case err == nil:
	case !errors.Is(err, entities.ErrRegistrarNotFound):
		return nil, false, err
	case d.Provision == nil:
		return nil, false, fmt.Errorf("%w: IANA ID %d; onboard it from the directory first, or send its contact details with the destination",
			entities.ErrTerminationDestinationNotOnPlatform, d.GurID)
	default:
		provision := *d.Provision
		provision.GurID = d.GurID
		provision.Connection = ""
		rar, created, err = s.provisioner.ProvisionFromDirectory(ctx, &provision)
		if err != nil {
			return nil, false, err
		}
	}
	if rar.IANAStatus == entities.IANARegistrarStatusTerminated || rar.Status == entities.RegistrarStatusTerminated {
		return nil, false, fmt.Errorf("%w: %s (IANA ID %d) is itself terminated", entities.ErrInvalidTerminationDestination, rar.ClID, d.GurID)
	}
	return rar, created, nil
}
