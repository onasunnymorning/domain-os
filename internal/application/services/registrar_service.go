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
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// RegistrarService implements the RegistrarService interface
type RegistrarService struct {
	registrarRepository repositories.RegistrarRepository
	eventPublisher      repositories.EventPublisher
	// directory is the IANA registrar list registrars are provisioned
	// from; nil where nothing provisions (WithRegistrarDirectory).
	directory repositories.IANARegistrarRepository
	// holds is where an auto-renew hold on a registrar that is not
	// connected is released when it connects; nil where no registrar is
	// connected (WithAutoRenewHolds).
	holds AutoRenewHoldReleaser
}

// AutoRenewHoldReleaser ends the auto-renew hold a registrar may have from
// the time it was not connected (ADR 0028, decision 5).
type AutoRenewHoldReleaser interface {
	Release(ctx context.Context, clid string) error
}

// WithAutoRenewHolds makes SetConnection release a registrar's auto-renew
// hold when it becomes connected.
func WithAutoRenewHolds(holds AutoRenewHoldReleaser) RegistrarServiceOption {
	return func(s *RegistrarService) { s.holds = holds }
}

// RegistrarServiceOption configures a RegistrarService.
type RegistrarServiceOption func(*RegistrarService)

// WithRegistrarDirectory gives the service the directory of IANA registrars
// that ProvisionFromDirectory reads (ADR 0028).
func WithRegistrarDirectory(directory repositories.IANARegistrarRepository) RegistrarServiceOption {
	return func(s *RegistrarService) { s.directory = directory }
}

// NewRegistrarService creates a new RegistrarService
func NewRegistrarService(registrarRepository repositories.RegistrarRepository, ep repositories.EventPublisher, opts ...RegistrarServiceOption) *RegistrarService {
	s := &RegistrarService{
		registrarRepository: registrarRepository,
		eventPublisher:      ep,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ProvisionFromDirectory makes the registrar with this IANA ID exist on the
// platform, from its entry in the directory (ADR 0028), and reports whether
// it created it. It is the one act that creates a registrar from the
// directory, and it is idempotent: a registrar that already has the ID is
// returned as it is, untouched, whatever the command carries.
//
// The entry decides the name, the ClID and the statuses; an ID that is not
// in the directory is entities.ErrDirectoryRegistrarNotFound and a reserved
// one entities.ErrDirectoryRegistrarReserved. The registrar is created
// provisioned unless the command says onboarding.
func (s *RegistrarService) ProvisionFromDirectory(ctx context.Context, cmd *commands.ProvisionRegistrarCommand) (*entities.Registrar, bool, error) {
	if s.directory == nil {
		return nil, false, errors.New("registrar service: no directory to provision from")
	}
	connection, err := entities.ProvisionConnection(cmd.Connection)
	if err != nil {
		return nil, false, errors.Join(entities.ErrInvalidRegistrar, err)
	}
	entry, err := s.directory.GetByGurID(ctx, cmd.GurID)
	if err != nil {
		return nil, false, err
	}
	provision, err := entry.Provision()
	if err != nil {
		return nil, false, err
	}
	existing, err := s.registrarRepository.GetByGurID(ctx, entry.GurID)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, entities.ErrRegistrarNotFound) {
		return nil, false, err
	}

	// IANA does not keep its names unique and this registry does. The
	// first holder keeps a name; a later one is told apart by its ID.
	name := entry.Name
	taken, err := s.registrarRepository.NameTaken(ctx, entities.NormalizeString(name))
	if err != nil {
		return nil, false, err
	}
	if taken {
		name = entities.DirectoryNameWithID(entry.Name, entry.GurID)
	}
	create := &commands.CreateRegistrarCommand{
		ClID: provision.ClID.String(), Name: name, GurID: entry.GurID,
		Email: cmd.Email, PostalInfo: cmd.PostalInfo, Voice: cmd.Voice, Fax: cmd.Fax, URL: cmd.URL, WhoisInfo: cmd.WhoisInfo,
		Status: provision.Status.String(), IANAStatus: provision.IANAStatus,
	}
	// The directory's RDAP base URL is kept when it is one; a malformed
	// one is IANA's to fix and no reason to refuse the registrar.
	if _, err := entities.NewURL(entry.RdapURL); err == nil {
		create.RdapBaseURL = entry.RdapURL
	}
	newRar, err := rarFromCmd(create)
	if err != nil {
		return nil, false, err
	}
	newRar.Connection = connection

	createdRar, err := s.registrarRepository.Create(ctx, newRar)
	if err != nil {
		// Two callers provisioning the same ID race to one insert: the
		// loser finds the winner's registrar.
		if existing, lookupErr := s.registrarRepository.GetByGurID(ctx, entry.GurID); lookupErr == nil {
			return existing, false, nil
		}
		return nil, false, err
	}
	event := entities.NewRegistrarLifecycleEvent(createdRar.ClID.String(), entities.RegistrarEventTypeCreate)
	msg := fmt.Sprintf("registrar %s provisioned from the directory (IANA ID %d) as %s", createdRar.ClID, entry.GurID, connection)
	s.publishRegistrarEvent(ctx, "registrar.provisioned", msg, event, cmd, createdRar, nil)
	return createdRar, true, nil
}

// Create creates a new registrar
func (s *RegistrarService) Create(ctx context.Context, cmd *commands.CreateRegistrarCommand) (*entities.Registrar, error) {
	newRar, err := rarFromCmd(cmd)
	if err != nil {
		return nil, err
	}

	createdRar, err := s.registrarRepository.Create(ctx, newRar)
	if err != nil {
		return nil, err
	}

	// Log the registrar lifecycle event
	event := entities.NewRegistrarLifecycleEvent(createdRar.ClID.String(), entities.RegistrarEventTypeCreate)
	s.publishRegistrarEvent(ctx, "registrar.created", fmt.Sprintf("registrar %s created", cmd.ClID), event, cmd, createdRar, nil)

	return createdRar, nil
}

// Bulk Create new registrars
func (s *RegistrarService) BulkCreate(ctx context.Context, cmds []*commands.CreateRegistrarCommand) ([]string, error) {
	rars, err := bulkRarFromCmd(cmds)
	if err != nil {
		return nil, err
	}

	inserted, err := s.registrarRepository.BulkCreate(ctx, rars)
	if err != nil {
		return nil, err
	}

	// The repository skips rows that collide on a unique constraint, so only
	// announce what was actually created.
	if skipped := len(cmds) - len(inserted); skipped > 0 {
		fmt.Printf("registrar bulk create: %d of %d registrars were not inserted (unique constraint conflict)\n", skipped, len(cmds))
	}
	if len(inserted) == 0 {
		return inserted, nil
	}

	// Log the registrar lifecycle events, recording which registrars were
	// created so the batch is auditable from the event payload alone.
	insertedSet := make(map[string]struct{}, len(inserted))
	for _, clid := range inserted {
		insertedSet[clid] = struct{}{}
	}
	createdCmds := make([]*commands.CreateRegistrarCommand, 0, len(inserted))
	createdRars := make([]*entities.Registrar, 0, len(inserted))
	for i, rar := range rars {
		if _, ok := insertedSet[rar.ClID.String()]; ok {
			createdCmds = append(createdCmds, cmds[i])
			createdRars = append(createdRars, rar)
		}
	}
	event := entities.NewRegistrarLifecycleEvent("", entities.RegistrarEventTypeCreate)
	event.ClientIDs = inserted
	s.publishRegistrarEvent(ctx, "registrar.bulk_created", fmt.Sprintf("bulk created %d registrars", len(inserted)), event, createdCmds, createdRars, nil)

	return inserted, nil
}

// GetByClID returns a registrar by its ClID
func (s *RegistrarService) GetByClID(ctx context.Context, clid string, preloadTLDs bool) (*entities.Registrar, error) {
	return s.registrarRepository.GetByClID(ctx, clid, preloadTLDs)
}

// GetByGurID returns a registrar by its GurID
func (s *RegistrarService) GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error) {
	return s.registrarRepository.GetByGurID(ctx, gurID)
}

// List returns a list of registrars
func (s *RegistrarService) List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error) {
	return s.registrarRepository.List(ctx, params)
}

// Update updates a registrar
func (s *RegistrarService) Update(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	// get the registrar
	registrar, err := s.registrarRepository.GetByClID(ctx, rar.ClID.String(), false)
	if err != nil {
		return nil, err
	}

	// make a copy of the original
	previousRar := registrar.DeepCopy()

	// preserve read-only metadata fields from the previous state
	rar.CreatedAt = previousRar.CreatedAt
	// A profile update does not say whether the registrar passed TMCH
	// testing: the marker stays as it was, whatever the update carries
	// (ADR 0026). The repository never writes it on an update either, so
	// this only keeps the event's states true to what is stored.
	rar.TMCHTestedAt = previousRar.TMCHTestedAt
	// Nor does it move the registrar to another connection state (ADR
	// 0028): that has its own writer, SetConnection.
	rar.Connection = previousRar.Connection

	// update the registrar
	updatedRar, err := s.registrarRepository.Update(ctx, rar)
	if err != nil {
		return nil, err
	}

	// Log the registrar lifecycle event
	event := entities.NewRegistrarLifecycleEvent(rar.ClID.String(), entities.RegistrarEventTypeUpdate)
	s.publishRegistrarEvent(ctx, "registrar.updated", fmt.Sprintf("registrar %s updated", rar.ClID), event, rar, updatedRar, previousRar)

	return updatedRar, nil
}

// Delete deletes a registrar by its ClID
func (s *RegistrarService) Delete(ctx context.Context, clid string) error {
	// get the registrar
	previousRar, err := s.registrarRepository.GetByClID(ctx, clid, false)
	if err != nil {
		return err
	}

	// delete the registrar
	err = s.registrarRepository.Delete(ctx, clid)
	if err != nil {
		return err
	}

	// Log the registrar lifecycle event
	event := entities.NewRegistrarLifecycleEvent(clid, entities.RegistrarEventTypeDelete)
	s.publishRegistrarEvent(ctx, "registrar.deleted", fmt.Sprintf("registrar %s deleted", clid), event, nil, nil, previousRar)

	return nil
}

// Count returns the number of registrars
func (s *RegistrarService) Count(ctx context.Context) (int64, error) {
	return s.registrarRepository.Count(ctx)
}

// SetStatus sets the status of a registrar
func (s *RegistrarService) SetStatus(ctx context.Context, clid string, status entities.RegistrarStatus) error {
	// get the registrar
	registrar, err := s.registrarRepository.GetByClID(ctx, clid, false)
	if err != nil {
		return err
	}

	// No-op guard: if the status already matches, skip the write and the
	// lifecycle event. Avoids redundant "status set to X" events on every
	// idempotent sync run (e.g. special reserved registrars re-forced to ok).
	if strings.EqualFold(registrar.Status.String(), string(status)) {
		return nil
	}

	// make a copy of the original
	previousRar := registrar.DeepCopy()

	// set the status using domain logic
	err = registrar.SetStatus(status)
	if err != nil {
		return err
	}

	// save the registrar
	updatedRar, err := s.registrarRepository.Update(ctx, registrar)
	if err != nil {
		return err
	}

	// Log the registrar lifecycle event
	event := entities.NewRegistrarLifecycleEvent(clid, entities.RegistrarEventTypeUpdate)
	s.publishRegistrarEvent(ctx, "registrar.status_updated", fmt.Sprintf("registrar %s status set to %s", clid, status), event, registrar, updatedRar, previousRar)

	return nil
}

// SetTMCHTested records when the registrar completed TMCH integration
// testing, or with nil that it has not (ADR 0026): a registration under
// claims from a registrar without the date is refused. Setting what is
// already stored writes nothing and records no event.
func (s *RegistrarService) SetTMCHTested(ctx context.Context, clid string, testedAt *time.Time) (*entities.Registrar, error) {
	registrar, err := s.registrarRepository.GetByClID(ctx, clid, false)
	if err != nil {
		return nil, err
	}
	previousRar := registrar.DeepCopy()
	if testedAt == nil {
		registrar.ClearTMCHTested()
	} else if err := registrar.MarkTMCHTested(*testedAt, time.Now()); err != nil {
		return nil, err
	}
	was, is := previousRar.TMCHTestedAt, registrar.TMCHTestedAt
	if (was == nil && is == nil) || (was != nil && is != nil && was.Equal(*is)) {
		return registrar, nil
	}
	// The date alone is written: a whole-registrar save here could undo a
	// profile or status change made since the read above, and one made
	// elsewhere could put the old date back.
	updatedRar, err := s.registrarRepository.SetTMCHTestedAt(ctx, clid, is)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("registrar %s marked as not TMCH tested", clid)
	if is != nil {
		msg = fmt.Sprintf("registrar %s marked as TMCH tested on %s", clid, is.Format(time.RFC3339))
	}
	event := entities.NewRegistrarLifecycleEvent(clid, entities.RegistrarEventTypeUpdate)
	s.publishRegistrarEvent(ctx, "registrar.tmch_tested_updated", msg, event, registrar, updatedRar, previousRar)
	return updatedRar, nil
}

// SetConnection moves the registrar to another connection state (ADR
// 0028). Only a connected registrar logs in over EPP, so taking one out of
// connected refuses its next login; sessions already open are not ended.
// Setting the state it is already in writes nothing and records no event.
func (s *RegistrarService) SetConnection(ctx context.Context, clid string, connection entities.RegistrarConnection) (*entities.Registrar, error) {
	registrar, err := s.registrarRepository.GetByClID(ctx, clid, false)
	if err != nil {
		return nil, err
	}
	previousRar := registrar.DeepCopy()
	if err := registrar.SetConnection(connection); err != nil {
		return nil, err
	}
	// A connected registrar is not bound by the rules for registrars that
	// are not connected, so a hold it got before ends here: left in place
	// it would apply again, with no new event, if the registrar were ever
	// taken out of connected. It is released first and whether or not the
	// state changes, so a call repeated after a failure still releases it.
	if registrar.Connection == entities.RegistrarConnectionConnected && s.holds != nil {
		if err := s.holds.Release(ctx, clid); err != nil {
			return nil, fmt.Errorf("release the auto-renew hold of registrar %s: %w", clid, err)
		}
	}
	if previousRar.Connection.OrProvisioned() == registrar.Connection {
		return registrar, nil
	}
	// The state alone is written: a whole-registrar save here could undo a
	// profile or status change made since the read above.
	updatedRar, err := s.registrarRepository.SetConnection(ctx, clid, registrar.Connection)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("registrar %s connection set to %s (was %s)", clid, registrar.Connection, previousRar.Connection.OrProvisioned())
	event := entities.NewRegistrarLifecycleEvent(clid, entities.RegistrarEventTypeUpdate)
	s.publishRegistrarEvent(ctx, "registrar.connection_updated", msg, event, registrar, updatedRar, previousRar)
	return updatedRar, nil
}

// SetIANAStatus sets the IANA status of a registrar
func (s *RegistrarService) SetIANAStatus(ctx context.Context, clid string, status entities.IANARegistrarStatus) error {
	// get the registrar
	registrar, err := s.registrarRepository.GetByClID(ctx, clid, false)
	if err != nil {
		return err
	}

	// make a copy of the original
	previousRar := registrar.DeepCopy()

	// set the IANA status if valid
	if !status.IsValid() {
		return entities.ErrInvalidRegistrarIANAStatus
	}
	registrar.IANAStatus = status

	// save the registrar
	updatedRar, err := s.registrarRepository.Update(ctx, registrar)
	if err != nil {
		return err
	}

	// Log the registrar lifecycle event
	event := entities.NewRegistrarLifecycleEvent(clid, entities.RegistrarEventTypeUpdate)
	s.publishRegistrarEvent(ctx, "registrar.iana_status_updated", fmt.Sprintf("registrar %s IANA status set to %s", clid, status), event, registrar, updatedRar, previousRar)

	return nil
}

// bulkRarFromCmd creates a slice of registrars from a slice of Create Registrar Commands
func bulkRarFromCmd(cmds []*commands.CreateRegistrarCommand) ([]*entities.Registrar, error) {
	var rars []*entities.Registrar
	for _, cmd := range cmds {
		newRar, err := rarFromCmd(cmd)
		if err != nil {
			return nil, err
		}
		rars = append(rars, newRar)
	}
	return rars, nil
}

// registrarFromCommand creates a registrar from a Create Registrar Command
func rarFromCmd(cmd *commands.CreateRegistrarCommand) (*entities.Registrar, error) {
	newRar, err := entities.NewRegistrar(cmd.ClID, cmd.Name, cmd.Email, cmd.GurID, cmd.PostalInfo)
	if err != nil {
		return nil, errors.Join(entities.ErrInvalidRegistrar, err)
	}

	// Add the optional fields
	if cmd.Voice != "" {
		v, err := entities.NewE164Type(cmd.Voice)
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidRegistrar, err)
		}
		newRar.Voice = *v
	}
	if cmd.Fax != "" {
		f, err := entities.NewE164Type(cmd.Fax)
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidRegistrar, err)
		}
		newRar.Fax = *f
	}
	if cmd.URL != "" {
		url, err := entities.NewURL(cmd.URL)
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidRegistrar, err)
		}
		newRar.URL = *url
	}
	if cmd.RdapBaseURL != "" {
		rdapBaseURL, err := entities.NewURL(cmd.RdapBaseURL)
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidRegistrar, err)
		}
		newRar.RdapBaseURL = *rdapBaseURL
	}
	if cmd.WhoisInfo != nil {
		wi, err := entities.NewWhoisInfo(cmd.WhoisInfo.Name.String(), cmd.WhoisInfo.URL.String())
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidRegistrar, err)
		}
		newRar.WhoisInfo = *wi
	}

	// Optional: set initial statuses if provided
	if cmd.Status != "" {
		// normalize and validate
		st := entities.RegistrarStatus(strings.ToLower(cmd.Status))
		if !(&st).IsValid() {
			return nil, errors.Join(entities.ErrInvalidRegistrar, entities.ErrInvalidRegistrarStatus)
		}
		newRar.Status = st
	}
	if cmd.IANAStatus != "" {
		if !cmd.IANAStatus.IsValid() {
			return nil, errors.Join(entities.ErrInvalidRegistrar, entities.ErrInvalidRegistrarIANAStatus)
		}
		newRar.IANAStatus = cmd.IANAStatus
	}

	// Check if the registrar is valid
	if err := newRar.Validate(); err != nil {
		return nil, errors.Join(entities.ErrInvalidRegistrar, err)
	}

	return newRar, nil
}

func (s *RegistrarService) publishRegistrarEvent(
	ctx context.Context,
	eventType string,
	msg string,
	event *entities.RegistrarLifecycleEvent,
	command interface{},
	newState interface{},
	previousState interface{},
) {
	if event == nil {
		return
	}
	// Populate trace_id and correlation_id if they exist
	if traceID, ok := appcontext.TraceID(ctx); ok {
		event.TraceID = traceID
	}
	if correlationID, ok := appcontext.CorrelationID(ctx); ok {
		event.CorrelationID = correlationID
	}

	domainEvent := entities.NewDomainEvent(
		"domain-os/api",
		eventType,
		event.ClientID,
		msg,
		event,
	)
	domainEvent.TraceID = event.TraceID
	domainEvent.CorrelationID = event.CorrelationID
	domainEvent.Command = command
	domainEvent.BeforeState = previousState
	domainEvent.AfterState = newState
	if actor, ok := appcontext.UserID(ctx); ok {
		domainEvent.Actor = actor
	}

	if domainEvent.Subject == "" {
		domainEvent.Subject = "bulk"
	}

	if err := s.eventPublisher.Publish(ctx, domainEvent); err != nil {
		fmt.Printf("failed to publish registrar event %s: %v\n", eventType, err)
	}
}
