package services

import (
	"context"
	"errors"
	"fmt"
	"github.com/Rhymond/go-money"
	"slices"
	"strings"
	"time"

	"log"

	"github.com/miekg/dns"
	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// DomainService immplements the DomainService interface
type DomainService struct {
	domainRepository repositories.DomainRepository
	hostRepository   repositories.HostRepository
	roidService      RoidService
	nndnRepo         repositories.NNDNRepository
	tldRepo          repositories.TLDRepository
	phaseRepo        repositories.PhaseRepository
	premiumLabelRepo repositories.PremiumLabelRepository
	fxRepo           repositories.FXRepository
	rarRepo          repositories.RegistrarRepository
	eventPublisher   repositories.EventPublisher
	tombstoneRepo    repositories.TombstoneRepository      // needed to purge (SetTombstoneRepo); nil in a process that never does
	transferRepo     repositories.DomainTransferRepository // optional — for the transfer writes (SetTransferRepo)
	// unconnectedRepo is optional: the rules that bound auto-renewal for
	// registrars that are not connected (SetUnconnectedRegistrarRepo).
	unconnectedRepo repositories.UnconnectedRegistrarRepository
	// trademarkRepo is optional: where a sunrise registration's signed
	// mark is recorded (SetTrademarkRecordRepo). Without it no
	// registration is made on a mark.
	trademarkRepo repositories.TrademarkRecordRepository
	// sunriseApplications is optional: it says whether a sunrise still has
	// an application to decide (SetSunriseApplications).
	sunriseApplications SunriseApplications
	// tx runs each domain change and its outbox events in one transaction.
	tx repositories.Transactor
}

// SunriseApplications says whether phases of a TLD hold an application
// that is not final: the part of repositories.LaunchApplicationRepository
// the rule that sunrise settles first asks.
type SunriseApplications interface {
	HasOpenApplications(ctx context.Context, tld string, phases []string) (bool, error)
}

// SetSunriseApplications sets where the rule that sunrise settles first
// (ADR 0026 decision 4) learns whether a sunrise that collects
// applications still has one to decide. A process that registers or
// allocates names needs it; without it, a registration in a TLD with such
// a sunrise is entities.ErrSunriseNotConfigured, since the rule could not
// be checked.
func (s *DomainService) SetSunriseApplications(a SunriseApplications) {
	s.sunriseApplications = a
}

// sunriseSettled applies the rule that sunrise settles first (ADR 0026
// decision 4, TMCH Requirements §2.2.4) to a registration or allocation in
// phase of tld by the registrar clid: entities.ErrSunriseUnsettled while a
// sunrise of the TLD is open or has an application that is not final,
// unless phase is itself a sunrise or the registrar is the operator's own.
// A TLD with no launch plan is not gated, and costs nothing here.
func (s *DomainService) sunriseSettled(ctx context.Context, tld *entities.TLD, phase *entities.Phase, clid string, now time.Time) error {
	if tld.LaunchPlan == nil || phase.IsSunrise() {
		return nil
	}
	open := false
	if phases := tld.SunriseApplicationPhases(now); len(phases) > 0 {
		if s.sunriseApplications == nil {
			return fmt.Errorf("%w: %s: nowhere to ask whether its sunrise applications are decided", entities.ErrSunriseNotConfigured, tld.Name)
		}
		names := make([]string, len(phases))
		for i, p := range phases {
			names[i] = p.String()
		}
		var err error
		if open, err = s.sunriseApplications.HasOpenApplications(ctx, tld.Name.String(), names); err != nil {
			return fmt.Errorf("read the sunrise applications of %s: %w", tld.Name, err)
		}
	}
	unsettled := tld.SunriseSettledFor(phase, nil, open, now)
	if unsettled == nil {
		return nil
	}
	// Only a refusal reads the registrar: the operator's own registrars
	// are exempt, and every other registration should not pay for asking.
	rar, err := s.rarRepo.GetByClID(ctx, clid, false)
	if err != nil {
		return fmt.Errorf("read registrar %s: %w", clid, err)
	}
	return tld.SunriseSettledFor(phase, rar, open, now)
}

// SetTrademarkRecordRepo sets where the evidence behind rights-protected
// registrations is recorded (ADR 0026). Only a process that takes sunrise
// registrations needs it: the EPP server.
func (s *DomainService) SetTrademarkRecordRepo(repo repositories.TrademarkRecordRepository) {
	s.trademarkRepo = repo
}

// SetTombstoneRepo sets where a purged domain's tombstone is written. A
// process that purges domains needs it (the admin API and the lifecycle
// worker): the tombstone is written in the purge's transaction, and without
// somewhere to write it a purge is entities.ErrTombstoneNotConfigured and
// deletes nothing. It is a setter because most processes that build a
// DomainService never purge.
func (s *DomainService) SetTombstoneRepo(repo repositories.TombstoneRepository) {
	s.tombstoneRepo = repo
}

// derivePurgeReason determines the purge reason based on the domain's current state.
func derivePurgeReason(dom *entities.Domain) string {
	if dom.Status.PendingDelete {
		return "expired"
	}
	return "admin_delete"
}

// NewDomainService returns a new instance of a DomainService
func NewDomainService(
	dRepo repositories.DomainRepository,
	hRepo repositories.HostRepository,
	roidService RoidService,
	nndrepo repositories.NNDNRepository,
	tldRepo repositories.TLDRepository,
	phr repositories.PhaseRepository,
	plr repositories.PremiumLabelRepository,
	fxr repositories.FXRepository,
	rRepo repositories.RegistrarRepository,
	ep repositories.EventPublisher,
	tx repositories.Transactor,
) *DomainService {
	return &DomainService{
		domainRepository: dRepo,
		hostRepository:   hRepo,
		roidService:      roidService,
		nndnRepo:         nndrepo,
		tldRepo:          tldRepo,
		phaseRepo:        phr,
		premiumLabelRepo: plr,
		fxRepo:           fxr,
		rarRepo:          rRepo,
		eventPublisher:   ep,
		tx:               tx,
	}
}

// begin opens a transaction for a domain change and its events, or joins
// the one ctx carries. done ends it, given the method's error: it rolls
// back if the method failed, an event could not be written, or the method
// panicked (re-panicking), and commits otherwise. Use it as
//
//	ctx, done := s.begin(ctx)
//	defer done(&err)
//
// in a method whose error result is named err.
func (s *DomainService) begin(ctx context.Context) (context.Context, func(*error)) {
	ctx, finish := s.tx.Begin(ctx)
	ctx, failures := appcontext.WithEventFailures(ctx)
	return ctx, func(errp *error) {
		if r := recover(); r != nil {
			_ = finish(fmt.Errorf("panic: %v", r))
			panic(r)
		}
		if *errp == nil {
			*errp = failures.Err()
		}
		*errp = finish(*errp)
	}
}

// atomically runs fn in a transaction, as begin does.
func (s *DomainService) atomically(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	return fn(ctx)
}

// Create creates a new domain using the provided CreateDomainCommand.
// It generates its RoID, sets optional fields from the command,
// validates the resulting domain entity, and persists it in the domain repository.
// Returns the created Domain or an error if validation fails or persistence is unsuccessful.
// It optionally validates the domain against the current GA phase polify if so stated in the command.
func (s *DomainService) Create(ctx context.Context, cmd *commands.CreateDomainCommand) (_ *entities.Domain, err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Every domain gets a new ROID of this registry's (ADR 0017).
	roid, err := s.roidService.GenerateRoid("domain")
	if err != nil {
		return nil, err
	}
	if err := entities.ValidateDomainAuthInfo(cmd.AuthInfo); err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}
	d, err := entities.NewDomain(roid.String(), cmd.Name, cmd.ClID, cmd.AuthInfo)
	if err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}
	// Set the optional fields
	if cmd.OriginalName != "" {
		d.OriginalName = entities.DomainName(strings.ToLower(cmd.OriginalName))
	}
	if cmd.UName != "" {
		d.UName = entities.DomainName(strings.ToLower(cmd.UName))
	}
	if cmd.RegistrantID != "" {
		d.RegistrantID = entities.ClIDType(cmd.RegistrantID)
	}
	if cmd.AdminID != "" {
		d.AdminID = entities.ClIDType(cmd.AdminID)
	}
	if cmd.TechID != "" {
		d.TechID = entities.ClIDType(cmd.TechID)
	}
	if cmd.BillingID != "" {
		d.BillingID = entities.ClIDType(cmd.BillingID)
	}
	if cmd.CrRr != "" {
		d.CrRr = entities.ClIDType(cmd.CrRr)
	}
	if cmd.UpRr != "" {
		d.UpRr = entities.ClIDType(cmd.UpRr)
	}
	if !cmd.ExpiryDate.IsZero() {
		d.ExpiryDate = cmd.ExpiryDate
	}
	if !cmd.CreatedAt.IsZero() {
		d.CreatedAt = cmd.CreatedAt
	}
	if !cmd.UpdatedAt.IsZero() {
		d.UpdatedAt = cmd.UpdatedAt
	}
	if !cmd.Status.IsNil() {
		d.Status = cmd.Status
	}
	if !cmd.RGPStatus.IsNil() {
		d.RGPStatus = cmd.RGPStatus
	}
	d.GrandFathering = cmd.GrandFathering
	d.RenewedYears = cmd.RenewedYears
	if err := d.SetDSRecords(cmd.DSRecords); err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}

	// Check if the domain is valid
	if err := d.Validate(); err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}

	// If the phase policy check is requested, check if the domain is valid in the phase
	if cmd.EnforcePhasePolicy {
		// Get the phase
		tld, err := s.tldRepo.GetByName(ctx, d.Name.ParentDomain(), true)
		if err != nil {
			return nil, err
		}
		phase, err := tld.GetCurrentGAPhase()
		if err != nil {
			return nil, err
		}

		// Check if the name is valid in this phase
		if !phase.Policy.LabelIsAllowed(d.Name.Label()) {
			return nil, errors.Join(entities.ErrInvalidDomain, entities.ErrLabelNotValidInPhase)
		}

		// Apply the contact data policy
		err = d.ApplyContactDataPolicy(phase.Policy.ContactDataPolicy)
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidDomain, err)
		}
	}

	// Save the domain
	createdDomain, err := s.domainRepository.Create(ctx, d)
	if err != nil {
		if errors.Is(err, entities.ErrDomainAlreadyExists) {
			return nil, errors.Join(entities.ErrInvalidDomain, err)
		}
		return nil, err
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		d.ClID.String(),
		"",
		d.Name.ParentDomain(),
		d.Name.String(),
		0,
		entities.TransactionTypeAdminCreate,
	)
	if err != nil {
		return nil, err
	}

	s.publishDomainEvent(ctx, "domain.admin_created", fmt.Sprintf("Domain %s ADMIN created", createdDomain.Name), event, cmd, createdDomain, nil)

	return createdDomain, nil
}

// Bulk Create new domains, useful when importing data, not for normal domain operations.
// If any of the domains fails to create, the operation is aborted (no domains are created) and the error is returned.
// Hosts are not created or associated with the domains.
// Hosts, Registrars and Contacts must exist before calling this method or the operation will fail if a reference is not found.
// It logs a domain lifecycle event for the bulk operation.
func (s *DomainService) BulkCreate(ctx context.Context, cmds []*commands.CreateDomainCommand) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	doms, err := s.bulkDomainFromCreateDomainCommands(cmds)
	if err != nil {
		return err
	}

	err = s.domainRepository.BulkCreate(ctx, doms)
	if err != nil {
		return err
	}

	// Log the domain lifecycle event
	event, err := entities.NewDomainLifeCycleEvent("SYSTEM", "", doms[0].TLDName.String(), "bulk.domain.import", 0, entities.TransactionTypeAdminCreate)
	if err != nil {
		return err
	}
	s.publishDomainEvent(ctx, "domain.bulk_created", fmt.Sprintf("bulk created %d domains", len(cmds)), event, nil, nil, nil)

	return nil
}

// UpdateDomain updates the details of an existing domain identified by its name.
// It retrieves the domain from the repository, applies the changes specified in upDom,
// optionally validates the domain against the current GA phase policy if so stated in the command,
func (s *DomainService) UpdateDomain(ctx context.Context, name string, upDom *commands.UpdateDomainCommand) (_ *entities.Domain, err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Look up the domain
	dom, err := s.domainRepository.GetDomainByName(ctx, name, false)
	if err != nil {
		return nil, err
	}

	// Make a copy of the original domain
	prevDom := dom.DeepCopy()

	// Make the changes
	if isIDN, _ := dom.Name.IsIDN(); isIDN {
		dom.OriginalName = entities.DomainName(upDom.OriginalName)
		dom.UName = entities.DomainName(upDom.UName)
	} else {
		dom.OriginalName = ""
		dom.UName = ""
	}
	dom.RegistrantID = entities.ClIDType(upDom.RegistrantID)
	dom.AdminID = entities.ClIDType(upDom.AdminID)
	dom.TechID = entities.ClIDType(upDom.TechID)
	dom.BillingID = entities.ClIDType(upDom.BillingID)
	dom.CrRr = entities.ClIDType(upDom.CrRr)
	dom.UpRr = entities.ClIDType(upDom.UpRr)
	dom.ExpiryDate = upDom.ExpiryDate
	// A code given is set, hashed (RFC 9154); none keeps the domain's code
	// as it is: the domain as read carries only whether one is set.
	if upDom.AuthInfo != "" {
		if err := entities.ValidateDomainAuthInfo(upDom.AuthInfo); err != nil {
			return nil, errors.Join(entities.ErrInvalidDomain, err)
		}
		if dom.AuthInfo, err = entities.HashAuthInfo(upDom.AuthInfo); err != nil {
			return nil, err
		}
	}
	if !upDom.CreatedAt.IsZero() {
		dom.CreatedAt = upDom.CreatedAt
	}
	// The caller's UpdatedAt is the version it read: the write below is made
	// only if the domain is still at it, and stamps a new one.
	if upDom.UpdatedAt.IsZero() {
		return nil, entities.ErrDomainVersionRequired
	}
	dom.UpdatedAt = upDom.UpdatedAt
	dom.Status = upDom.Status
	dom.RGPStatus = upDom.RGPStatus
	dom.GrandFathering = upDom.GrandFathering

	// Validate the domain
	if err := dom.Validate(); err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}

	// If the phase is provided, check if the domain contacts are valid in the phase
	if upDom.EnforcePhasePolicy {
		// The phase that governs the domain now (ADR 0030)
		tld, err := s.tldRepo.GetByName(ctx, dom.Name.ParentDomain(), true)
		if err != nil {
			return nil, err
		}
		phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
		if err != nil {
			return nil, err
		}
		// Since this is an update we don't check the validity of the label as it already exists and doesn't change

		// Apply the contact data policy
		err = dom.ApplyContactDataPolicy(phase.Policy.ContactDataPolicy)
		if err != nil {
			return nil, errors.Join(entities.ErrInvalidDomain, err)
		}
	}

	// Save and return. A domain changed since the caller read it is
	// ErrDomainChanged: the caller would otherwise write back what it read,
	// undoing the change (a renew, an expiry) it never saw.
	updatedDomain, err := s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return nil, err
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return nil, err
	}

	s.publishDomainEvent(ctx, "domain.updated", fmt.Sprintf("Domain %s updated", updatedDomain.Name), event, upDom, updatedDomain, prevDom)

	return updatedDomain, nil
}

// GetDomainByName retrieves a domain by its name from the repository
func (s *DomainService) GetDomainByName(ctx context.Context, name string, preloadHosts bool) (*entities.Domain, error) {
	return s.domainRepository.GetDomainByName(ctx, name, preloadHosts)
}

// ensureInScope refuses, before anything is changed, a domain in a TLD the
// scope may not act on. The repository delete enforces the same rule in SQL,
// but purge and drophosts change the domain first — its host links, an NNDN,
// a tombstone — and an out-of-scope request must leave no trace on another
// operator's domain (#415, ADR-0006). Out of scope reads as not found.
func (s *DomainService) ensureInScope(ctx context.Context, scope entities.RegistryScope, tld entities.DomainName) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	if scope.IsPlatform() {
		return nil
	}
	if _, err := s.tldRepo.GetByNameForOperator(ctx, scope.Operator(), tld.String()); err != nil {
		if errors.Is(err, entities.ErrTLDNotFound) {
			return entities.ErrDomainNotFound
		}
		return err
	}
	return nil
}

// DeleteDomainByName deletes a domain identified by its name.
// This is an admin delete and will remove the domain from the system unless the repository does not allow it.
// If you want to purge a domain as part of its normal domain lifecycle, use the PurgeDomain method.
// It takes a context for managing request-scoped values and cancellation,
// and the name of the domain to be deleted.
// It returns an error if the deletion fails.
//
// With dropHosts the domain's host links are removed first — after the scope
// check, so an out-of-scope request cannot strip another operator's domain.
func (s *DomainService) DeleteDomainByName(ctx context.Context, scope entities.RegistryScope, name string, dropHosts bool) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// We don't want to fail of a deleting a domain because it doesn't exist - idemp.
	prevState, _ := s.GetDomainByName(ctx, name, false)

	if prevState != nil {
		if err := s.ensureInScope(ctx, scope, prevState.TLDName); err != nil {
			return err
		}
	}
	if dropHosts {
		if err := s.RemoveAllDomainHosts(ctx, name); err != nil {
			return err
		}
	}

	err = s.domainRepository.DeleteDomainByName(ctx, scope, name)
	if err != nil {
		// Still idempotent for a domain that genuinely is not there. But one
		// that exists and was not deleted is outside the caller's scope, and
		// that must not come back as a success (#415, ADR-0006).
		if errors.Is(err, entities.ErrDomainNotFound) && prevState == nil {
			return nil
		}
		return err
	}

	// log a lifecycle event
	clid := "n/a" // in case the domain doesn't exist
	if prevState != nil {
		// if we have the information we use it
		clid = prevState.ClID.String()
	}
	dom := entities.DomainName(name)
	event, err := entities.NewDomainLifeCycleEvent(
		clid,
		"",
		dom.ParentDomain(),
		name,
		0,
		entities.TransactionTypeAdminDelete,
	)
	if err != nil {
		return err
	}

	msg := fmt.Sprintf("Domain %s ADMIN deleted", name)
	s.publishDomainEvent(ctx, "domain.admin_deleted", msg, event, nil, nil, prevState)

	return nil
}

// PurgeDomain purges a domain by its name, as the last step of its
// lifecycle: the domain must be purgeable (its purge date has passed and no
// restore is pending). What a purge does, and that all of it commits or
// none of it, is purge's.
func (s *DomainService) PurgeDomain(ctx context.Context, scope entities.RegistryScope, name string) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := s.GetDomainByName(ctx, name, true)
	if err != nil {
		return err
	}

	// Before any of the steps below touches the domain.
	if err := s.ensureInScope(ctx, scope, dom.TLDName); err != nil {
		return err
	}

	// Check if the domain can be purged
	if !dom.CanBePurged() {
		return errors.Join(entities.ErrDomainDeleteNotAllowed, errors.New("the purge date is in the future"))
	}

	return s.purge(ctx, scope, dom)
}

// purge removes dom, read with its hosts and already checked (in scope,
// purgeable), in the transaction ctx carries, which the caller opens and
// ends on the error returned here. Its steps:
//
// 1. The domain's hosts are dissociated.
//
// 2. A domain flagged for drop-catching leaves an NNDN.
//
// 3. The tombstone is written: the domain as it was read, hosts included.
//
// 4. The domain is deleted.
//
// 5. The domain.purged event is queued.
//
// A purged domain always leaves its tombstone: one that cannot be written
// fails the purge, and the caller's rollback keeps the domain. A domain
// gone since it was read is entities.ErrDomainNotFound, and nothing of the
// steps before the delete is kept.
func (s *DomainService) purge(ctx context.Context, scope entities.RegistryScope, dom *entities.Domain) error {
	if s.tombstoneRepo == nil {
		return fmt.Errorf("%w: %s", entities.ErrTombstoneNotConfigured, dom.Name)
	}
	name := dom.Name.String()
	if len(dom.Hosts) > 0 {
		if err := s.RemoveAllDomainHosts(ctx, name); err != nil {
			return fmt.Errorf("host removal failed: %w", err)
		}
	}
	var createdNNDN *entities.NNDN
	if dom.DropCatch {
		nndn, err := entities.NewNNDN(name)
		if err != nil {
			return fmt.Errorf("NNDN creation failed: %w", err)
		}
		nndn.Reason = "Domain.DropCatch is true"
		if createdNNDN, err = s.nndnRepo.CreateNNDN(ctx, nndn); err != nil {
			return fmt.Errorf("NNDN save failed: %w", err)
		}
	}
	if _, err := s.tombstoneRepo.CreateTombstone(ctx, tombstoneFor(dom, time.Now().UTC())); err != nil {
		return fmt.Errorf("tombstone save failed: %w", err)
	}
	if err := s.domainRepository.DeleteDomainByName(ctx, scope, name); err != nil {
		return fmt.Errorf("delete failed: %w", err)
	}
	event, err := entities.NewDomainLifeCycleEvent(dom.ClID.String(), "", dom.Name.ParentDomain(), name, 0, entities.TransactionTypePurge)
	if err != nil {
		return fmt.Errorf("purge event: %w", err)
	}
	event.DomainRoID = dom.RoID.String()
	s.publishDomainEvent(ctx, "domain.purged", fmt.Sprintf("Domain %s purged", name), event, nil, createdNNDN, dom)
	return nil
}

// tombstoneFor is the tombstone dom leaves when it is purged at now: its
// identity and dates, why it was purged, and the domain itself as the last
// snapshot. It is kept for operator audit, lifecycle browsing and linking
// events by ROID once the domain is gone, whether or not it is drop-caught.
func tombstoneFor(dom *entities.Domain, now time.Time) *entities.DomainTombstone {
	var expiredAt *time.Time
	if !dom.ExpiryDate.IsZero() && dom.ExpiryDate.Before(now) {
		expiredAt = &dom.ExpiryDate
	}
	return &entities.DomainTombstone{
		RoID:          dom.RoID,
		Name:          dom.Name,
		UName:         dom.UName,
		TLDName:       dom.TLDName,
		RegistrarClID: string(dom.ClID),
		RegisteredAt:  dom.CreatedAt,
		ExpiredAt:     expiredAt,
		PurgedAt:      now,
		PurgeReason:   derivePurgeReason(dom),
		DropCatch:     dom.DropCatch,
		LastSnapshot:  dom,
		CreatedAt:     now,
	}
}

// ListDomains returns a list of domains
func (s *DomainService) ListDomains(ctx context.Context, params queries.ListItemsQuery) ([]*entities.Domain, string, error) {
	return s.domainRepository.ListDomains(ctx, params)
}

// AddHostToDomain adds a host to a domain
func (s *DomainService) AddHostToDomain(ctx context.Context, name string, roid string, ignoreUpdateProhibitions bool) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := s.GetDomainByName(ctx, name, true)
	if err != nil {
		return err
	}

	// Make a copy of the original domain
	prevDom := dom.DeepCopy()

	// Get the host
	hRoid := entities.RoidType(roid)
	if err := hRoid.Validate(); err != nil {
		return err
	}
	if hRoid.ObjectIdentifier() != entities.HOST_ROID_ID {
		return entities.ErrInvalidHostRoID
	}
	hostRoidInt, err := hRoid.Int64()
	if err != nil {
		return err
	}

	host, err := s.hostRepository.GetHostByRoid(ctx, hostRoidInt)
	if err != nil {
		return err
	}

	// Add the host to the domain
	i, err := dom.AddHost(host, ignoreUpdateProhibitions)
	if err != nil {
		if errors.Is(err, entities.ErrDuplicateHost) {
			return nil // No error if the host is already associated, idempotent
		}
		return err
	}

	// Update the domain's own columns, then write the link explicitly. The
	// update used to carry the association along, which also meant it rewrote
	// the host rows themselves from this domain's copy of them — hosts are
	// shared across domains and TLDs, so that is not an update path's business
	// (#415). UpdateDomain no longer touches associations.
	_, err = s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return err
	}

	domRoidInt, err := dom.RoID.Int64()
	if err != nil {
		return err
	}
	linkedHostRoid, err := dom.Hosts[i].RoID.Int64()
	if err != nil {
		return err
	}
	if err := s.domainRepository.AddHostToDomain(ctx, domRoidInt, linkedHostRoid); err != nil {
		return err
	}

	// Update the host to set the linked flag
	_, err = s.hostRepository.UpdateHost(ctx, dom.Hosts[i])
	if err != nil {
		return err
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return err
	}

	s.publishDomainEvent(ctx, "domain.host_added", fmt.Sprintf("Host %s added to domain %s", host.Name, dom.Name), event, nil, dom, prevDom)

	return nil
}

// AddHostToDomainByHostName adds a host to a domain by host name
func (s *DomainService) AddHostToDomainByHostName(ctx context.Context, domainName, hostName string, ignoreUpdateProhibitions bool) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Normalize: trim trailing dots and whitespace for robustness
	domainName = strings.TrimRight(strings.TrimSpace(domainName), ".")
	hostName = strings.TrimRight(strings.TrimSpace(hostName), ".")

	// Get the domain
	dom, err := s.GetDomainByName(ctx, domainName, true)
	if err != nil {
		return err
	}

	// Make a copy of the original domain
	prevDom := dom.DeepCopy()

	// Get the host by host name and clid
	host, err := s.hostRepository.GetHostByNameAndClID(ctx, strings.ToLower(hostName), dom.ClID.String())
	if err != nil {
		return err
	}

	// Add the host to the domain
	i, err := dom.AddHost(host, ignoreUpdateProhibitions)
	if err != nil {
		if errors.Is(err, entities.ErrDuplicateHost) {
			return nil // No error if the host is already associated, idempotent
		}
		return err
	}

	// Update the domain's own columns, then write the link explicitly. The
	// update used to carry the association along, which also meant it rewrote
	// the host rows themselves from this domain's copy of them — hosts are
	// shared across domains and TLDs, so that is not an update path's business
	// (#415). UpdateDomain no longer touches associations.
	_, err = s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return err
	}

	domRoidInt, err := dom.RoID.Int64()
	if err != nil {
		return err
	}
	linkedHostRoid, err := dom.Hosts[i].RoID.Int64()
	if err != nil {
		return err
	}
	if err := s.domainRepository.AddHostToDomain(ctx, domRoidInt, linkedHostRoid); err != nil {
		return err
	}

	// Update the host to set the linked flag
	_, err = s.hostRepository.UpdateHost(ctx, dom.Hosts[i])
	if err != nil {
		return err
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return err
	}

	s.publishDomainEvent(ctx, "domain.host_added", fmt.Sprintf("Host %s added to domain %s", host.Name, dom.Name), event, nil, dom, prevDom)

	return nil
}

// RemoveAllDomainHosts purges/dissasociates all hosts from a domain. It does not delete the hosts
func (s *DomainService) RemoveAllDomainHosts(ctx context.Context, name string) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := s.GetDomainByName(ctx, name, true)
	if err != nil {
		return err
	}

	// Make a copy of the original domain
	prevDom := dom.DeepCopy()

	// Dissasociate all hosts. Over a copy: RemoveHost takes the host out of
	// dom.Hosts in place, and ranging over that slice while it shrinks
	// reads shifted elements, so that from three hosts on one already
	// removed came up again and failed as ErrHostNotFound.
	for _, h := range slices.Clone(dom.Hosts) {
		err := dom.RemoveHost(h)
		if err != nil {
			return err
		}
		domRoid, err := dom.RoID.Int64()
		if err != nil {
			return err
		}
		hostRoid, err := h.RoID.Int64()
		if err != nil {
			return err
		}
		err = s.domainRepository.RemoveHostFromDomain(ctx, domRoid, hostRoid)
		if err != nil {
			return err
		}
	}

	// Save the domain
	_, err = s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return err
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return err
	}

	s.publishDomainEvent(ctx, "domain.hosts_cleared", fmt.Sprintf("All hosts removed from domain %s", dom.Name), event, nil, dom, prevDom)

	return nil
}

// RemoveHostFromDomain removes a host from a domain
func (s *DomainService) RemoveHostFromDomain(ctx context.Context, name string, roid string) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := s.GetDomainByName(ctx, name, true)
	if err != nil {
		return err
	}

	// Make a copy of the original domain
	prevDom := dom.DeepCopy()

	domRoidInt, err := dom.RoID.Int64()
	if err != nil {
		return err
	}

	// Get the host
	hRoid := entities.RoidType(roid)
	if err := hRoid.Validate(); err != nil {
		return err
	}
	if hRoid.ObjectIdentifier() != entities.HOST_ROID_ID {
		return entities.ErrInvalidHostRoID
	}
	hostRoidInt, err := hRoid.Int64()
	if err != nil {
		return err
	}

	host, err := s.hostRepository.GetHostByRoid(ctx, hostRoidInt)
	if err != nil {
		return err
	}

	// Remove the host from the domain
	err = dom.RemoveHost(host)
	if err != nil {
		return err
	}

	// Remove tha association
	err = s.domainRepository.RemoveHostFromDomain(ctx, domRoidInt, hostRoidInt)
	if err != nil {
		return err
	}

	// Save the domain, this will update the association
	_, err = s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return err
	}
	// Check if the host is associated with any other domains
	count, err := s.hostRepository.GetHostAssociationCount(ctx, hostRoidInt)
	if err != nil {
		// Our operation is successful, but we can't determine if the host is associated with any other domains
		log.Printf("Failed to get host association count for host %s: %v", host.RoID.String(), err)
	}
	if count == 0 {
		// If not, unset the linked flag
		err := host.UnsetStatus(entities.HostStatusLinked)
		if err != nil {
			// Our operation is successful, but we can't unset the linked flag
			log.Printf("Failed to unset linked flag on host %s: %v", host.RoID.String(), err)
		}
		// Update the host
		_, err = s.hostRepository.UpdateHost(ctx, host)
		if err != nil {
			// Our operation is successful, but we can't update the host
			log.Printf("Failed to update host %s: %v", host.RoID.String(), err)
		}
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return err
	}

	s.publishDomainEvent(ctx, "domain.host_removed", fmt.Sprintf("Host %s removed from domain %s", host.Name, dom.Name), event, nil, dom, prevDom)

	return nil
}

// RemoveHostFromDomainByHostName removes a host from a domain
func (s *DomainService) RemoveHostFromDomainByHostName(ctx context.Context, domainName, hostName string) (err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := s.GetDomainByName(ctx, domainName, true)
	if err != nil {
		return err
	}

	// Make a copy of the original domain
	prevDom := dom.DeepCopy()

	domRoidInt, err := dom.RoID.Int64()
	if err != nil {
		return err
	}

	// Get the host
	host, err := s.hostRepository.GetHostByNameAndClID(ctx, strings.ToLower(hostName), dom.ClID.String())
	if err != nil {
		return err
	}
	hostRoidInt, err := host.RoID.Int64()
	if err != nil {
		return err
	}

	// Remove the host from the domain
	err = dom.RemoveHost(host)
	if err != nil {
		return err
	}

	// Remove tha association
	err = s.domainRepository.RemoveHostFromDomain(ctx, domRoidInt, hostRoidInt)
	if err != nil {
		return err
	}

	// Save the domain, this will update the association
	_, err = s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return err
	}
	// Check if the host is associated with any other domains
	count, err := s.hostRepository.GetHostAssociationCount(ctx, hostRoidInt)
	if err != nil {
		// Our operation is successful, but we can't determine if the host is associated with any other domains
		log.Printf("Failed to get host association count for host %s: %v", host.RoID.String(), err)
	}
	if count == 0 {
		// If not, unset the linked flag
		err := host.UnsetStatus(entities.HostStatusLinked)
		if err != nil {
			// Our operation is successful, but we can't unset the linked flag
			log.Printf("Failed to unset linked flag on host %s: %v", host.RoID.String(), err)
		}
		// Update the host
		_, err = s.hostRepository.UpdateHost(ctx, host)
		if err != nil {
			// Our operation is successful, but we can't update the host
			log.Printf("Failed to update host %s: %v", host.RoID.String(), err)
		}
	}

	// Log a lifecycle event
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return err
	}

	s.publishDomainEvent(ctx, "domain.host_removed", fmt.Sprintf("Host %s removed from domain %s", host.Name, dom.Name), event, nil, dom, prevDom)

	return nil
}

// CheckDomainExists checks if a domain exists. If the domain exists, the function returns true, otherwise it returns false. If an error occurs, it is returned.
func (svc *DomainService) CheckDomainExists(ctx context.Context, domainName string) (bool, error) {
	_, err := svc.domainRepository.GetDomainByName(ctx, domainName, false)
	if err != nil {
		if errors.Is(err, entities.ErrDomainNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// CheckDomainIsBlocked checks if a domain is blocked. If the domain is blocked, the function returns true, otherwise it returns false. If an error occurs, it is returned.
func (svc *DomainService) CheckDomainIsBlocked(ctx context.Context, domainName string) (bool, error) {
	_, err := svc.nndnRepo.GetNNDN(ctx, domainName)
	if err != nil {
		if errors.Is(err, entities.ErrNNDNNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// CheckDomainAvailability checks if a domain is available for registration.
// It performs the following checks:
// 1. Validates the domain name against the RFCs.
// 2. Checks if the domain already exists.
// 3. Checks if the domain is blocked.
// 4. Resolves the phase: the active launch phase named, else the current GA phase (ADR 0024).
// 5. Checks if the domain label is valid in that phase.
func (svc *DomainService) CheckDomainAvailability(ctx context.Context, domainName, phaseName string) (*queries.DomainCheckResult, error) {
	response := &queries.DomainCheckResult{
		TimeStamp:  time.Now().UTC(),
		Available:  false,
		Reason:     "",
		DomainName: domainName,
		PhaseName:  "n/a",
	}
	// NewDomainName will validate the domain name against the RFCs
	dom, err := entities.NewDomainName(domainName)
	if err != nil {
		response.Reason = err.Error()
		return response, err
	}

	// The TLD with its phases and nothing else (no prices, fees or counts:
	// an availability check must not grow with the TLD). The phase named
	// must be an active launch phase, else the GA phase in force applies
	// (ADR 0024), the rule RegisterDomain follows. This also errors if the
	// TLD does not exist.
	tld, err := svc.tldRepo.GetWithPhases(ctx, dom.ParentDomain())
	if err != nil {
		response.Reason = err.Error()
		return response, err
	}
	rc, err := tld.RegistrationContextAt(entities.PhaseRef{Name: entities.ClIDType(phaseName)}, time.Now().UTC())
	if err != nil {
		if phaseName != "" {
			response.PhaseName = phaseName
		}
		response.Reason = err.Error()
		return response, err
	}
	response.PhaseName = rc.Phase.Name.String()

	return svc.availabilityIn(ctx, response, dom, rc.Phase)
}

// availabilityIn is CheckDomainAvailability once the phase is known: the
// name must be neither registered nor reserved, and its label allowed in
// the phase. It fills response in, and returns it with the error, as
// CheckDomainAvailability does. RegisterDomain calls it with the phase it
// has already loaded, so the TLD is read once per registration.
func (svc *DomainService) availabilityIn(ctx context.Context, response *queries.DomainCheckResult, dom *entities.DomainName, phase *entities.Phase) (*queries.DomainCheckResult, error) {
	// Check if the domain exists
	exists, err := svc.CheckDomainExists(ctx, dom.String())
	if err != nil {
		response.Reason = err.Error()
		return response, err
	}
	if exists {
		response.Reason = entities.ErrDomainExists.Error()
		return response, nil
	}

	// Check if the domain is blocked
	blocked, err := svc.CheckDomainIsBlocked(ctx, dom.String())
	if err != nil {
		response.Reason = err.Error()
		return response, err
	}
	if blocked {
		response.Reason = entities.ErrDomainBlocked.Error()
		return response, nil
	}

	// Check if the domain label is valid in the current phase
	if !phase.Policy.LabelIsAllowed(dom.Label()) {
		response.Reason = entities.ErrLabelNotValidInPhase.Error()
		return response, errors.Join(entities.ErrInvalidDomain, entities.ErrLabelNotValidInPhase)
	}

	// If all checks pass, the domain is available
	response.Available = true
	return response, nil
}

// CheckDomain checks the availability of a domain name
// This was intended to mimic the EPP check command, but needs to be re-evaluated if that is the best approach
func (svc *DomainService) CheckDomain(ctx context.Context, q *queries.DomainCheckQuery) (*queries.DomainCheckResult, error) {
	// Make sure the currency is uppercased
	q.Currency = strings.ToUpper(q.Currency)

	// Check the availability of the domain in the phase or the current GA phase
	availability, err := svc.CheckDomainAvailability(ctx, q.DomainName.String(), q.PhaseName)
	if err != nil && !errors.Is(err, entities.ErrDomainExists) && !errors.Is(err, entities.ErrDomainBlocked) && !errors.Is(err, entities.ErrLabelNotValidInPhase) {
		return nil, err
	}
	// Create the result object
	result := queries.NewDomainCheckQueryResult(q.DomainName.String())
	// set the phase name
	result.PhaseName = q.PhaseName
	// set the availability and reason
	result.Available = availability.Available
	if !availability.Available {
		result.Reason = err.Error()
	}

	// So far so good, the domain doesn't exist and is not blocked
	// Return the result now if a quote is not requested
	if !q.GetQuote {
		return result, nil
	}

	// Get the quote
	quote, err := svc.GetQuote(ctx, &queries.QuoteRequest{
		DomainName:      q.DomainName.String(),
		ClID:            q.ClID.String(),
		TransactionType: entities.TransactionTypeRegistration,
		Currency:        q.Currency,
		Years:           1,
		PhaseName:       q.PhaseName,
	})
	if err != nil {
		return nil, err
	}
	result.Quote = quote

	// retrun the result
	return result, nil
}

// RegisterDomain registers a new domain based on the provided command parameters.
// It checks if the registrar is accredited for the TLD and the domain's availability, optionally validates fees (pending implementation), determines the
// relevant TLD and phase information, generates a unique ROID, creates the domain
// entity, attaches any specified hosts, and persists the resulting domain in the
// repository. It returns the created domain or an error if any step fails.
func (svc *DomainService) RegisterDomain(ctx context.Context, cmd *commands.RegisterDomainCommand) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	domainName, phase, err := svc.registrationPhase(ctx, cmd)
	if err != nil {
		return nil, err
	}
	// A phase that collects applications, or needs a signed mark verified,
	// takes no plain registration: it would claim a name the phase means
	// to allocate, or to give to a mark holder (RegisterDomainOnMark).
	if err := phase.Launch.AdmitsRegistration(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, phase.Name)
	}
	return svc.registerIn(ctx, cmd, domainName, phase, registration{})
}

// RegisterDomainOnMark registers a domain in a sunrise phase that
// registers at once, on the signed mark the caller verified for it (RFC
// 9361 §5.2.2), which evidence records. The record is stored with the
// domain, in the registration's transaction, and from then its report to
// the Clearinghouse is due (ADR 0026 decision 6): there is no sunrise
// registration without its record, and no record of one that failed.
// Evidence that is not for this name, registrar and phase is
// entities.ErrInvalidTrademarkRecord; a service with no record store
// (SetTrademarkRecordRepo) is entities.ErrSunriseNotConfigured.
func (svc *DomainService) RegisterDomainOnMark(ctx context.Context, cmd *commands.RegisterDomainCommand, evidence *entities.TrademarkRecord) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	domainName, phase, err := svc.registrationPhase(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if err := phase.Launch.AdmitsRegistrationOnMark(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, phase.Name)
	}
	if svc.trademarkRepo == nil {
		return nil, fmt.Errorf("%w: %s: nowhere to record the signed mark", entities.ErrSunriseNotConfigured, phase.Name)
	}
	if evidence == nil || evidence.Kind != entities.TrademarkRecordSunrise || !evidence.Covers(*domainName, entities.ClIDType(cmd.ClID), phase) {
		return nil, fmt.Errorf("%w: not a signed mark verified for %s by %s in %s", entities.ErrInvalidTrademarkRecord, domainName, cmd.ClID, phase.Name)
	}
	dom, err := svc.registerIn(ctx, cmd, domainName, phase, registration{})
	if err != nil {
		return nil, err
	}
	record := *evidence
	if err := record.Registered(dom.RoID, dom.CreatedAt); err != nil {
		return nil, err
	}
	if _, err := svc.trademarkRepo.CreateTrademarkRecord(ctx, &record); err != nil {
		return nil, fmt.Errorf("record the signed mark %s was registered on: %w", dom.Name, err)
	}
	return dom, nil
}

// registrationPhase is the start of every registration made at once: the
// registrar's accreditation for the TLD, and the phase that governs the
// registration, loaded with its prices.
func (svc *DomainService) registrationPhase(ctx context.Context, cmd *commands.RegisterDomainCommand) (*entities.DomainName, *entities.Phase, error) {
	// Check if the registrar is accredited for the TLD
	domName := entities.DomainName(cmd.Name)
	isAccredited, err := svc.rarRepo.IsRegistrarAccreditedForTLD(ctx, domName.ParentDomain(), cmd.ClID)
	if err != nil {
		return nil, nil, errors.Join(entities.ErrCouldNotDetermineAccreditation, err)
	}
	if !isAccredited {
		dom := entities.DomainName(cmd.Name)
		return nil, nil, errors.Join(entities.ErrRegistrarNotAccredited, fmt.Errorf("Registrar.ClID: %s, TLD: %s", cmd.ClID, dom.ParentDomain()))
	}

	// The TLD, with its phases, prices and fees, is read once here: the
	// availability check and the quote below work from the phase it gives.
	// Before 2026-10-27 each of them loaded it again, three round trips
	// apiece, on every registration.
	domainName, err := entities.NewDomainName(cmd.Name)
	if err != nil {
		return nil, nil, err
	}
	tld, err := svc.tldRepo.GetByName(ctx, domainName.ParentDomain(), true)
	if err != nil {
		return nil, nil, err
	}
	// One rule for which phase governs a registration (ADR 0024): the GA
	// phase in force, or the active launch phase named. Naming a GA phase,
	// a phase that has ended or one yet to start is refused.
	now := time.Now().UTC()
	rc, err := tld.RegistrationContextAt(entities.PhaseRef{Name: entities.ClIDType(cmd.PhaseName)}, now)
	if err != nil {
		return nil, nil, err
	}
	// Sunrise settles first: nothing is registered in another phase while
	// a sunrise of the TLD is open or has an application to decide.
	if err := svc.sunriseSettled(ctx, tld, rc.Phase, cmd.ClID, now); err != nil {
		return nil, nil, err
	}
	return domainName, rc.Phase, nil
}

// registration is what registerIn takes beyond the command when a
// registration is not priced and coded as it goes: the quote to bill and
// record instead of pricing the name now, and the transfer code's hash
// instead of a code to hash. An allocated application supplies both (ADR
// 0024 §3): its quote from when it was filed, and the code its applicant
// gave then, which the registry holds only hashed.
type registration struct {
	quote    *entities.Quote
	authInfo entities.AuthInfoHash
	// validated says the registration was validated before it is made (an
	// allocated application), so the phase's RequiresValidation does not
	// leave the domain pendingCreate.
	validated bool
}

// RegisterApplication registers the name of app, an application the
// operator allocates, to its applicant in phase, the application's phase
// loaded with its prices; the phase may have ended. The domain gets the
// application's contacts, nameservers, DS records, period and code, and the
// domain.registered event carries the quote from filing. The registrar's
// accreditation was checked when the application was filed. While a
// sunrise of the TLD is unsettled the allocation is
// entities.ErrSunriseUnsettled, and in an End-Date sunrise that has not
// closed entities.ErrSunriseStillOpen.
func (svc *DomainService) RegisterApplication(ctx context.Context, app *entities.LaunchApplication, phase *entities.Phase) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	if phase == nil || phase.Name != app.PhaseName {
		return nil, fmt.Errorf("%w: the application's phase is %s", entities.ErrPhaseNotProvided, app.PhaseName)
	}
	// An allocation is a registration to the rules of launch (ADR 0026
	// decision 4): an End-Date sunrise allocates nothing before it closes,
	// and no other phase allocates while a sunrise is unsettled. Both are
	// asked of the TLD as it stands now, inside the allocation's
	// transaction.
	tld, err := svc.tldRepo.GetByName(ctx, app.TLDName.String(), true)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if err := tld.SunriseAllocatesAt(phase, now); err != nil {
		return nil, err
	}
	if err := svc.sunriseSettled(ctx, tld, phase, app.ClID.String(), now); err != nil {
		return nil, err
	}
	quote := entities.NewQuote(app.Quote.Currency)
	quote.DomainName, quote.Clid, quote.Years, quote.Class = app.Name, app.ClID, app.Years, app.Quote.Class
	quote.TransactionType = entities.TransactionTypeRegistration
	quote.Price = money.New(app.Quote.Amount, app.Quote.Currency)
	quote.Phase = phase
	cmd := &commands.RegisterDomainCommand{
		Name: app.Name.String(), ClID: app.ClID.String(),
		RegistrantID: app.RegistrantID.String(), AdminID: app.AdminID.String(), TechID: app.TechID.String(), BillingID: app.BillingID.String(),
		Years: app.Years, HostNames: app.HostNames, PhaseName: app.PhaseName.String(), DSRecords: app.DSRecords,
	}
	return svc.registerIn(ctx, cmd, &app.Name, phase, registration{quote: quote, authInfo: app.AuthInfo, validated: true})
}

// registerIn is RegisterDomain once the phase is known: the availability
// check, the quote, the domain and its event, all under phase. Allocating
// a launch application calls it with the application's phase, which may
// have ended by then; everything else comes through RegisterDomain.
func (svc *DomainService) registerIn(ctx context.Context, cmd *commands.RegisterDomainCommand, domainName *entities.DomainName, phase *entities.Phase, reg registration) (*entities.Domain, error) {
	domName := entities.DomainName(cmd.Name)

	// Check if the domain is available
	checkResult, err := svc.availabilityIn(ctx, &queries.DomainCheckResult{
		TimeStamp: time.Now().UTC(), DomainName: cmd.Name, PhaseName: phase.Name.String(),
	}, domainName, phase)
	if err != nil {
		return nil, err
	}

	// If the domain is not available, return now. A name registered since
	// it was checked keeps its sentinel, so a caller can answer "exists".
	if !checkResult.Available {
		if checkResult.Reason == entities.ErrDomainExists.Error() {
			return nil, errors.Join(entities.ErrInvalidDomain, entities.ErrDomainExists)
		}
		return nil, errors.Join(entities.ErrInvalidDomain, errors.New(checkResult.Reason))
	}

	// Create a lifecycle event for logging
	event, err := entities.NewDomainLifeCycleEvent(
		cmd.ClID,
		"",
		domName.ParentDomain(),
		domName.String(),
		cmd.Years,
		entities.TransactionTypeRegistration,
	)
	if err != nil {
		return nil, err
	}

	// Get a quote
	var cur string
	// If the currency is not specified, use the base currency of the Registrar
	if cmd.Fee.Currency == "" {
		cur = phase.Policy.BaseCurrency
	} else {
		cur = cmd.Fee.Currency
	}
	// The name is unregistered (checked above), so the price engine gets a
	// bare domain, as GetQuote would build for it. An allocated application
	// brings the quote from its filing instead.
	quote := reg.quote
	if quote == nil {
		quote, err = svc.quoteIn(ctx, &queries.QuoteRequest{
			DomainName:      cmd.Name,
			ClID:            cmd.ClID,
			TransactionType: entities.TransactionTypeRegistration,
			Currency:        cur,
			Years:           cmd.Years,
			PhaseName:       cmd.PhaseName,
		}, phase, &entities.Domain{Name: *domainName})
		if err != nil {
			return nil, err
		}
	}
	event.Quote = *quote

	// Check the fee extension against the quote ONLY if it is provided
	if cmd.Fee.Currency != "" && cmd.Fee.Amount != 0 {
		if strings.ToUpper(cmd.Fee.Currency) != quote.Price.Currency().Code {
			return nil, errors.Join(entities.ErrInvalidRenewal, fmt.Errorf("currency mismatch: requested %s, got %s", strings.ToUpper(cmd.Fee.Currency), quote.Price.Currency().Code))
		}
		if cmd.Fee.Amount != quote.Price.Amount() {
			return nil, errors.Join(entities.ErrInvalidRenewal, fmt.Errorf("amount mismatch: requested %d, got %d", cmd.Fee.Amount, quote.Price.Amount()))
		}
	}

	// Generate a RoID for our new domain
	roid, err := svc.roidService.GenerateRoid(entities.RoidTypeDomain)
	if err != nil {
		return nil, err
	}
	event.DomainRoID = roid.String()

	if err := entities.ValidateDomainAuthInfo(cmd.AuthInfo); err != nil {
		return nil, err
	}
	dom, err := entities.RegisterDomain(roid.String(), cmd.Name, cmd.ClID, cmd.AuthInfo, cmd.RegistrantID, cmd.AdminID, cmd.TechID, cmd.BillingID, phase, cmd.Years)
	if err != nil {
		return nil, err
	}
	if reg.authInfo != "" {
		dom.AuthInfo = reg.authInfo // the applicant's code, held hashed since filing
	}
	// A phase that locks its renewal price has the domain keep it (ADR
	// 0030): a copy of today's price, the premium list's if the name is on
	// it.
	if phase.RenewalPricing.Locked() {
		premium, err := svc.premiumLabelsFor(ctx, phase, dom)
		if err != nil {
			return nil, err
		}
		if err := dom.LockRenewalPrice(phase, premium); err != nil {
			return nil, err
		}
	}
	if reg.validated && dom.Status.PendingCreate {
		dom.Status.PendingCreate = false
		dom.SetOKStatusIfNeeded()
	}

	if err := dom.SetDSRecords(cmd.DSRecords); err != nil {
		return nil, err
	}

	// Add the hosts if there are any
	for _, h := range cmd.HostNames {
		// Lookup the host
		host, err := svc.hostRepository.GetHostByNameAndClID(ctx, strings.ToLower(h), cmd.ClID)
		if err != nil {
			return nil, err
		}
		// Add the host to the domain
		_, err = dom.AddHost(host, false)
		if err != nil {
			return nil, err
		}
	}

	// Save the domain including optional host associations
	createdDomain, err := svc.domainRepository.Create(ctx, dom)
	if err != nil {
		return nil, err
	}

	// Log the domain registration
	msg := fmt.Sprintf("Domain %s registered by %s for %d years", cmd.Name, cmd.ClID, cmd.Years)
	svc.publishDomainEvent(ctx, "domain.registered", msg, event, cmd, createdDomain, nil)

	// return
	return createdDomain, nil

}

// RenewDomain renews a domain
func (svc *DomainService) RenewDomain(ctx context.Context, cmd *commands.RenewDomainCommand, force bool) (*entities.Domain, error) {
	// Get the domain wihtout the hosts
	dom, err := svc.GetDomainByName(ctx, cmd.Name, false)
	if err != nil {
		return nil, errors.Join(entities.ErrInvalidRenewal, err)
	}

	// Check if the Current Registrar ClID matches the command
	if dom.ClID != entities.ClIDType(cmd.ClID) {
		return nil, errors.Join(entities.ErrInvalidRenewal, entities.ErrInvalidRegistrar)
	}
	return svc.renew(ctx, dom, cmd, force, svc.domainRepository.UpdateDomain)
}

// RenewDomainAsRead renews dom, a domain the caller has read and checked,
// for years: priced and recorded as RenewDomain does, but written only if
// the stored domain is still as it was read (else entities.ErrDomainChanged).
// It is the EPP server's renew.
func (svc *DomainService) RenewDomainAsRead(ctx context.Context, dom *entities.Domain, years int) (*entities.Domain, error) {
	cmd := &commands.RenewDomainCommand{Name: dom.Name.String(), ClID: dom.ClID.String(), Years: years}
	return svc.renew(ctx, dom, cmd, false, svc.domainRepository.UpdateDomainIfUnchanged)
}

// renew renews dom as cmd says, and saves it with write.
func (svc *DomainService) renew(ctx context.Context, dom *entities.Domain, cmd *commands.RenewDomainCommand, force bool,
	write func(context.Context, *entities.Domain) (*entities.Domain, error)) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	// Get the TLD including the phases
	tld, err := svc.tldRepo.GetByName(ctx, dom.Name.ParentDomain(), true)
	if err != nil {
		return nil, err
	}

	// The phase that governs the domain now, never the one a renewal might name (ADR 0030).
	phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
	if err != nil {
		return nil, errors.Join(entities.ErrInvalidRenewal, err)
	}

	// Create a lifecycle event for logging
	domName := entities.DomainName(cmd.Name)
	event, err := entities.NewDomainLifeCycleEvent(
		cmd.ClID,
		"",
		domName.ParentDomain(),
		domName.String(),
		cmd.Years,
		entities.TransactionTypeRenewal,
	)
	if err != nil {
		return nil, err
	}

	// Get a quote
	var cur string
	// If the currency is not specified, use the base currency of the Registrar
	if cmd.Fee.Currency == "" {
		cur = phase.Policy.BaseCurrency
	} else {
		cur = cmd.Fee.Currency
	}
	quote, err := svc.quoteIn(ctx, &queries.QuoteRequest{
		DomainName:      cmd.Name,
		ClID:            cmd.ClID,
		TransactionType: entities.TransactionTypeRenewal,
		Currency:        cur,
		Years:           cmd.Years,
		PhaseName:       phase.Name.String(),
	}, phase, dom)
	if err != nil {
		return nil, err
	}
	event.Quote = *quote

	// Check the fee extension against the quote ONLY if it is provided
	if cmd.Fee.Currency != "" && cmd.Fee.Amount != 0 {
		if strings.ToUpper(cmd.Fee.Currency) != quote.Price.Currency().Code {
			return nil, errors.Join(entities.ErrInvalidRenewal, fmt.Errorf("currency mismatch: requested %s, got %s", strings.ToUpper(cmd.Fee.Currency), quote.Price.Currency().Code))
		}
		if cmd.Fee.Amount != quote.Price.Amount() {
			return nil, errors.Join(entities.ErrInvalidRenewal, fmt.Errorf("amount mismatch: requested %d, got %d", cmd.Fee.Amount, quote.Price.Amount()))
		}
	}

	// save the previous state
	prevState := dom.DeepCopy()

	// If the force flag is set, we will try to renew the domain anyway using the Domain.ForceRenew method avoiding possible errors due to the domain status
	if force {
		err := dom.ForceRenew(cmd.Years, false, phase)
		if err != nil {
			return nil, err
		}
	} else {
		// Renew the domain using our entity
		err = dom.Renew(cmd.Years, false, phase)
		if err != nil {
			return nil, err
		}
	}

	// Save the domain
	updatedDomain, err := write(ctx, dom)
	if err != nil {
		return nil, err
	}

	event.DomainRoID = updatedDomain.RoID.String()
	// Log the domain renewal
	msg := fmt.Sprintf("Domain %s renewed by %s for %d years", cmd.Name, cmd.ClID, cmd.Years)
	svc.publishDomainEvent(ctx, "domain.renewed", msg, event, cmd, updatedDomain, prevState)

	return updatedDomain, nil
}

// CanAutoRenew checks if a domain can be auto-renewed based on several conditions:
// 1. Retrieves the domain by its name without including the hosts.
// 2. Retrieves the TLD (Top-Level Domain) including its phases.
// 3. Uses the current General Availability (GA) phase policy to determine if auto-renewal is allowed.
// 4. Checks if the registrar has opted in for auto-renewal.
func (svc *DomainService) CanAutoRenew(ctx context.Context, domainName string) (bool, error) {
	// Get the domain wihtout the hosts
	dom, err := svc.GetDomainByName(ctx, domainName, false)
	if err != nil {
		return false, err
	}

	// Check if the domain status allows it to be renewed
	if !dom.CanBeRenewed() {
		return false, nil
	}

	// Get the TLD including the phases
	tld, err := svc.tldRepo.GetByName(ctx, dom.Name.ParentDomain(), true)
	if err != nil {
		return false, err
	}

	// The phase that governs the domain now, never the one a renewal might name (ADR 0030).
	phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
	if err != nil {
		return false, err
	}

	// Check if the current GA (General Availability) phase policy allows auto-renewal.
	if !phase.Lifecycle().AutoRenewAllowed() {
		return false, nil
	}

	// Get the Registrar and check if the registrar has opted in for auto renew
	rar, err := svc.rarRepo.GetByClID(ctx, dom.ClID.String(), false)
	if err != nil {
		return false, err
	}
	if !rar.Autorenew {
		return false, nil
	}

	return true, nil
}

// AutoRenewDomain renews a domain for a specified number of years automatically.
//
// It performs the following steps:
// 1. Retrieves the domain by its name without including the hosts.
// 2. Retrieves the TLD (Top-Level Domain) including the phases.
// 3. Checks if the current GA (General Availability) phase policy allows auto-renewal.
// 4. Retrieves the registrar and checks if the registrar has opted in for auto-renewal.
// 5. Renews the domain using the specified number of years.
// 6. Saves the updated domain.
func (svc *DomainService) AutoRenewDomain(ctx context.Context, name string, years int) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	// Get the domain wihtout the hosts
	dom, err := svc.GetDomainByName(ctx, name, false)
	if err != nil {
		return nil, err
	}

	// Get the TLD including the phases
	tld, err := svc.tldRepo.GetByName(ctx, dom.Name.ParentDomain(), true)
	if err != nil {
		return nil, err
	}

	// The phase that governs the domain now, never the one a renewal might name (ADR 0030).
	phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if !phase.Lifecycle().AutoRenewAllowed() {
		return nil, entities.ErrAutoRenewNotEnabledTLD
	}

	// Get the Registrar and check if the registrar has opted in for auto renew
	rar, err := svc.rarRepo.GetByClID(ctx, dom.ClID.String(), false)
	if err != nil {
		return nil, err
	}
	if !rar.Autorenew {
		return nil, entities.ErrAutoRenewNotEnabledRar
	}
	// A registrar that is not connected renews within bounds (ADR 0028).
	// This call only refuses: recording the hold here would be rolled
	// back with the refusal. The expiry loop's batch records it.
	allowed, err := svc.newUnconnectedGate(true).allow(ctx, rar)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, entities.ErrAutoRenewHeld
	}

	// Create a lifecycle event for logging
	event, err := entities.NewDomainLifeCycleEvent(
		rar.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		1,
		entities.TransactionTypeAutoRenewal,
	)
	if err != nil {
		return nil, err
	}

	// Get a quote
	quote, err := svc.quoteIn(ctx, &queries.QuoteRequest{
		DomainName:      dom.Name.String(),
		ClID:            rar.ClID.String(),
		TransactionType: entities.TransactionTypeAutoRenewal,
		Currency:        phase.Policy.BaseCurrency,
		Years:           1,
		PhaseName:       phase.Name.String(),
	}, phase, dom)
	if err != nil {
		return nil, err
	}
	event.Quote = *quote

	// Save the previous state
	prevState := dom.DeepCopy()

	// Renew the domain using our entity
	err = dom.Renew(years, true, phase)
	if err != nil {
		return nil, err
	}

	// Save the domain
	updatedDomain, err := svc.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return nil, err
	}
	event.DomainRoID = updatedDomain.RoID.String()
	if err := svc.recordUnconnectedAutoRenewal(ctx, rar); err != nil {
		return nil, err
	}

	// Log the domain auto renewal
	msg := fmt.Sprintf("Domain %s auto-renewed for %d years", name, years)
	svc.publishDomainEvent(ctx, "domain.auto_renewed", msg, event, nil, updatedDomain, prevState)

	return updatedDomain, nil
}

// MarkDomainForDeletion marks a domain for deletion by its name.
// It retrieves the domain, its TLD, and the current GA phase, then marks the domain for deletion (this sets all of the appropriate RGP statuses)
// and updates it in the repository.
// This is what you would use to process an EPP delete command. (should we rename this to EPPDeleteDomain?)
func (svc *DomainService) MarkDomainForDeletion(ctx context.Context, domainName string) (*entities.Domain, error) {
	// Get the domain
	dom, err := svc.GetDomainByName(ctx, domainName, false)
	if err != nil {
		return nil, err
	}
	return svc.markForDeletion(ctx, dom, svc.domainRepository.UpdateDomain)
}

// MarkDomainForDeletionAsRead starts the end of life of dom, a domain the
// caller has read and checked, as MarkDomainForDeletion does, but writes it
// only if the stored domain is still as it was read (else
// entities.ErrDomainChanged). It is the EPP server's delete.
func (svc *DomainService) MarkDomainForDeletionAsRead(ctx context.Context, dom *entities.Domain) (*entities.Domain, error) {
	return svc.markForDeletion(ctx, dom, svc.domainRepository.UpdateDomainIfUnchanged)
}

// markForDeletion marks dom for deletion and saves it with write.
func (svc *DomainService) markForDeletion(ctx context.Context, dom *entities.Domain,
	write func(context.Context, *entities.Domain) (*entities.Domain, error)) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	domainName := dom.Name.String()
	// Get the TLD and phases
	tld, err := svc.tldRepo.GetByName(ctx, dom.Name.ParentDomain(), true)
	if err != nil {
		return nil, err
	}

	// The phase that governs the domain now (ADR 0030)
	phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	// Create a lifecycle event for logging
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeDelete,
	)
	if err != nil {
		return nil, err
	}

	// Save the previous state
	prevState := dom.DeepCopy()

	// Mark the domain for deletion
	err = dom.MarkForDeletion(phase)
	if err != nil {
		return nil, err
	}

	// Save the domain
	updatedDomain, err := write(ctx, dom)
	if err != nil {
		return nil, err
	}

	event.DomainRoID = updatedDomain.RoID.String()

	// Log the domain deletion
	msg := fmt.Sprintf("Domain %s marked for deletion (starting EOL cycle)", domainName)
	svc.publishDomainEvent(ctx, "domain.marked_for_deletion", msg, event, nil, updatedDomain, prevState)

	return updatedDomain, nil
}

// SaveDomainUpdate writes after, an update of before that the caller has
// checked, if the stored domain is still before (else
// entities.ErrDomainChanged), and records it as a domain.updated event. It
// is the EPP server's update.
func (svc *DomainService) SaveDomainUpdate(ctx context.Context, before, after *entities.Domain, command interface{}) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	event, err := entities.NewDomainLifeCycleEvent(after.ClID.String(), "", after.Name.ParentDomain(), after.Name.String(), 0, entities.TransactionTypeUpdate)
	if err != nil {
		return nil, err
	}
	updated, err := svc.domainRepository.UpdateDomainIfUnchanged(ctx, after)
	if err != nil {
		return nil, err
	}
	event.DomainRoID = updated.RoID.String()
	svc.publishDomainEvent(ctx, "domain.updated", fmt.Sprintf("Domain %s updated by %s", updated.Name, updated.ClID), event, command, updated, before)
	return updated, nil
}

// ExpireDomain expires a domain by its name. It retrieves the domain,
// fetches the TLD and its current GA phase, and then uses the domain layer to expire the domain.
// Finally, it updates the domain in the repository.
func (svc *DomainService) ExpireDomain(ctx context.Context, domainName string) (_ *entities.Domain, err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := svc.GetDomainByName(ctx, domainName, false)
	if err != nil {
		return nil, err
	}

	// Get the TLD and phases
	tld, err := svc.tldRepo.GetByName(ctx, dom.Name.ParentDomain(), true)
	if err != nil {
		return nil, err
	}

	// The phase that governs the domain now (ADR 0030)
	phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	// Create a lifecycle event for logging
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeExpiry,
	)
	if err != nil {
		return nil, err
	}

	// Save the previous state
	prevState := dom.DeepCopy()

	// Expire the domain
	err = dom.Expire(phase)
	if err != nil {
		return nil, err
	}

	// Save the domain
	updatedDomain, err := svc.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return nil, err
	}
	event.DomainRoID = updatedDomain.RoID.String()

	// Log the domain expiration
	msg := fmt.Sprintf("Domain %s expired", domainName)
	svc.publishDomainEvent(ctx, "domain.expired", msg, event, nil, updatedDomain, prevState)

	return updatedDomain, nil
}

// DropCatch sets or unsets the DropCatch flag on a domain
func (svc *DomainService) DropCatchDomain(ctx context.Context, domainName string, dropcatch bool) (err error) {
	ctx, done := svc.begin(ctx)
	defer done(&err)
	// Get the domain
	dom, err := svc.GetDomainByName(ctx, domainName, false)
	if err != nil {
		return err
	}

	// Make a copy of the domain
	previousDom := dom.DeepCopy()

	// Set or unset the DropCatch flag
	if dropcatch {
		dom.DropCatch = true
	} else {
		dom.DropCatch = false
	}

	// Save the domain
	updatedDom, err := svc.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return err
	}

	// Log the domain update
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return err
	}

	svc.publishDomainEvent(ctx, "domain.dropcatch_updated", fmt.Sprintf("DropCatch flag set to %t for domain %s", dropcatch, domainName), event, nil, updatedDom, previousDom)

	return nil
}

// GetNSRecordsPerTLD gets NS records for a TLD
func (s *DomainService) GetNSRecordsPerTLD(ctx context.Context, params queries.ActiveDomainsWithHostsQuery) ([]dns.RR, error) {
	response, err := s.domainRepository.GetActiveDomainsWithHosts(ctx, params)
	if err != nil {
		return nil, err
	}
	return response, nil
}

// GetDSRecordsPerTLD gets the DS records of a TLD's delegated domains
func (s *DomainService) GetDSRecordsPerTLD(ctx context.Context, tld string) ([]dns.RR, error) {
	return s.domainRepository.GetActiveDomainDS(ctx, tld)
}

// GetGlueRecordsPerTLD gets Glue records for a TLD
func (s *DomainService) GetGlueRecordsPerTLD(ctx context.Context, tld string) ([]dns.RR, error) {
	response, err := s.domainRepository.GetActiveDomainGlue(ctx, tld)
	if err != nil {
		return nil, err
	}
	return response, nil
}

// CountMatching counts the domains a filter matches, as far as it is worth
// counting (capped, or an estimate when there is no filter).
func (s *DomainService) CountMatching(ctx context.Context, filter queries.ListDomainsFilter) (queries.DomainCount, error) {
	return s.domainRepository.CountMatching(ctx, filter)
}

// Count returns the number of domains
func (s *DomainService) Count(ctx context.Context, filter queries.ListDomainsFilter) (int64, error) {
	return s.domainRepository.Count(ctx, filter)
}

// ListExpiringDomains returns a list of expiring domains
func (s *DomainService) ListExpiringDomains(ctx context.Context, q *queries.ExpiringDomainsQuery, pageSize int, cursor string) ([]*entities.Domain, error) {
	return s.domainRepository.ListExpiringDomains(ctx, q.Before, pageSize, q.ClID.String(), q.TLD.String(), cursor, q.Held)
}

// CountExpiringDomains returns the number of expiring domains
func (s *DomainService) CountExpiringDomains(ctx context.Context, q *queries.ExpiringDomainsQuery) (int64, error) {
	return s.domainRepository.CountExpiringDomains(ctx, q.Before, q.ClID.String(), q.TLD.String(), q.Held)
}

// ListPurgeableDomains returns a list of purgeable domains. This means the domain has PendingDelete and the grace period has expired (RGPStatus.Purgedate is in the past)
func (s *DomainService) ListPurgeableDomains(ctx context.Context, q *queries.PurgeableDomainsQuery, pageSize int, cursor string) ([]*entities.Domain, error) {
	return s.domainRepository.ListPurgeableDomains(ctx, q.Before, pageSize, q.ClID.String(), q.TLD.String(), cursor)
}

// CountPurgeableDomains returns the number of purgeable domains
func (s *DomainService) CountPurgeableDomains(ctx context.Context, q *queries.PurgeableDomainsQuery) (int64, error) {
	return s.domainRepository.CountPurgeableDomains(ctx, q.Before, q.ClID.String(), q.TLD.String())
}

// ListRestoredDomains returns a list of domains that have pendingRestore status
func (s *DomainService) ListRestoredDomains(ctx context.Context, q *queries.RestoredDomainsQuery, pageSize int, cursor string) ([]*entities.Domain, error) {
	return s.domainRepository.ListRestoredDomains(ctx, pageSize, q.ClID.String(), q.TLD.String(), cursor)
}

// CountRestoredDomains returns the number of restored domains
func (s *DomainService) CountRestoredDomains(ctx context.Context, q *queries.RestoredDomainsQuery) (int64, error) {
	return s.domainRepository.CountRestoredDomains(ctx, q.ClID.String(), q.TLD.String())
}

// GetQuote retrieves a quote for a domain based on the provided QuoteRequest.
// It validates the request, retrieves the appropriate TLD and phase, and calculates
// the quote using the PriceEngine. It returns the quote or an error if any step fails.
func (s *DomainService) GetQuote(ctx context.Context, q *queries.QuoteRequest) (*entities.Quote, error) {
	// Validate the request and
	if err := q.Validate(); err != nil {
		return nil, err
	}
	domainName, err := entities.NewDomainName(q.DomainName)
	if err != nil {
		return nil, err
	}
	// Get a fully preloaded TLD
	tld, err := s.tldRepo.GetByName(ctx, domainName.ParentDomain(), true)
	if err != nil {
		return nil, err
	}

	domain, err := s.domainRepository.GetDomainByName(ctx, domainName.String(), false)
	registered := err == nil
	if err != nil {
		if !errors.Is(err, entities.ErrDomainNotFound) {
			// If there was an error other than domain not found, return it
			return nil, err
		}
		// An unregistered name: the price engine reads only the name and
		// grandfathering, so it needs no ROID, sponsor or transfer code.
		domain = &entities.Domain{Name: *domainName}
	}

	// One rule for the phase a quote is priced in (entities.TLD.QuotePhaseAt,
	// ADR 0030): a phase is named only for a registration; a registered
	// domain is priced by the phase that governs it.
	phase, err := tld.QuotePhaseAt(entities.ClIDType(q.PhaseName), q.TransactionType, domain, registered, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	return s.quoteIn(ctx, q, phase, domain)
}

// QuoteRegistration implements EPPDomainRegistrar: the price of registering
// name, unregistered, by clid for years in phase, in the phase's base
// currency. An application keeps it to be billed at allocation (ADR 0024
// §3).
func (s *DomainService) QuoteRegistration(ctx context.Context, name, clid string, years int, phase *entities.Phase) (*entities.Quote, error) {
	dn, err := entities.NewDomainName(name)
	if err != nil {
		return nil, err
	}
	return s.quoteIn(ctx, &queries.QuoteRequest{
		DomainName: dn.String(), ClID: clid, TransactionType: entities.TransactionTypeRegistration,
		Currency: phase.Policy.BaseCurrency, Years: years, PhaseName: phase.Name.String(),
	}, phase, &entities.Domain{Name: *dn})
}

// quoteIn is GetQuote once the phase and the domain are known: the premium
// labels and the FX rate are read, and the price engine runs. RegisterDomain
// calls it with the phase it has already loaded and the unregistered name,
// so the TLD and the domain are not read again.
func (s *DomainService) quoteIn(ctx context.Context, q *queries.QuoteRequest, phase *entities.Phase, domain *entities.Domain) (*entities.Quote, error) {
	err := q.Validate()
	if err != nil {
		return nil, err
	}

	pe, err := s.premiumLabelsFor(ctx, phase, domain)
	if err != nil {
		return nil, err
	}

	// Create a default FX
	fx := &entities.FX{
		BaseCurrency:   phase.Policy.BaseCurrency,
		TargetCurrency: phase.Policy.BaseCurrency,
		Rate:           1,
	}
	if q.Currency != phase.Policy.BaseCurrency {
		fx, err = s.fxRepo.GetByBaseAndTargetCurrency(ctx, phase.Policy.BaseCurrency, strings.ToUpper(q.Currency))
		if err != nil {
			// If we don't have an FX rate, and we need it, return an error
			return nil, errors.Join(entities.ErrMissingFXRate, err)
		}
	}

	// Instantiate a PriceEngine
	calc := entities.NewPriceEngine(*phase, *domain, *fx, pe)

	// Get/Return the quote
	return calc.GetQuote(*q.ToEntity())
}

// premiumLabelsFor is the phase's premium labels for the domain's label in
// all currencies; none when the phase has no premium list. The label is the
// domain's, normalised by NewDomainName, not a request's raw text.
func (s *DomainService) premiumLabelsFor(ctx context.Context, phase *entities.Phase, domain *entities.Domain) ([]*entities.PremiumLabel, error) {
	if phase.PremiumListName == nil {
		return []*entities.PremiumLabel{}, nil
	}
	pe, _, err := s.premiumLabelRepo.List(ctx, queries.ListItemsQuery{
		PageSize: 25,
		Filter: queries.ListPremiumLabelsFilter{
			PremiumListNameEquals: *phase.PremiumListName,
			LabelLike:             domain.Name.Label(),
		},
	})
	return pe, err
}

// publishDomainEvent publishes a domain lifecycle event to the event publisher.
// It extracts trace_id and correlation_id from the context if they exist and includes them in the event.
func (s *DomainService) publishDomainEvent(
	ctx context.Context,
	eventType string,
	msg string,
	event *entities.DomainLifeCycleEvent,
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

	source := "domain-os/api"
	if v, ok := appcontext.EventSource(ctx); ok {
		source = v
	}
	domainEvent := entities.NewDomainEvent(
		source,
		eventType,
		event.DomainName,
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
	domainEvent.RoID = event.DomainRoID

	if err := s.eventPublisher.Publish(ctx, domainEvent); err != nil {
		// In a transaction (begin), the change is rolled back with its
		// event. Every change publishes in one; outside one this is a
		// read path's event, logged.
		if f, ok := appcontext.EventFailuresOf(ctx); ok {
			f.Add(fmt.Errorf("record %s event: %w", eventType, err))
			return
		}
		log.Printf("failed to publish event %s: %v", eventType, err)
	}
}

// SetStatus sets the provided status value on the Domain.Status struct to true
func (s *DomainService) SetStatus(ctx context.Context, domainName, status string) (_ *entities.Domain, err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Fail early before making any DB calls
	if !slices.Contains(entities.ValidDomainStatuses, (status)) {
		return nil, errors.Join(entities.ErrCannotSetDomainStatus, entities.ErrInvalidDomainStatus)
	}
	// Get the domain
	dom, err := s.GetDomainByName(ctx, domainName, false)
	if err != nil {
		return nil, err
	}

	// Make a copy of the domain
	previousDom := dom.DeepCopy()

	// Set the status
	err = dom.SetStatus(status)
	if err != nil {
		return nil, errors.Join(entities.ErrCannotSetDomainStatus, err)
	}

	// Save the domain
	updatedDomain, err := s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return nil, err
	}

	// Log the domain update
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return nil, err
	}

	s.publishDomainEvent(ctx, "domain.status_set", fmt.Sprintf("Domain status %s set to true", status), event, nil, updatedDomain, previousDom)

	return updatedDomain, nil
}

// UnsetStatus sets the provided status value on the Domain.Status struct to false
func (s *DomainService) UnSetStatus(ctx context.Context, domainName, status string) (_ *entities.Domain, err error) {
	ctx, done := s.begin(ctx)
	defer done(&err)
	// Fail early before making any DB calls
	if !slices.Contains(entities.ValidDomainStatuses, status) {
		return nil, errors.Join(entities.ErrCannotSetDomainStatus, entities.ErrInvalidDomainStatus)
	}
	// Get the domain
	dom, err := s.GetDomainByName(ctx, domainName, false)
	if err != nil {
		return nil, err
	}

	// Make a copy of the domain
	previousDom := dom.DeepCopy()

	// Unset the status
	err = dom.UnSetStatus(status)
	if err != nil {
		return nil, errors.Join(entities.ErrCannotSetDomainStatus, err)
	}

	// Save the domain
	updatedDomain, err := s.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
	if err != nil {
		return nil, err
	}

	// Log the domain update
	event, err := entities.NewDomainLifeCycleEvent(
		dom.ClID.String(),
		"",
		dom.Name.ParentDomain(),
		dom.Name.String(),
		0,
		entities.TransactionTypeUpdate,
	)
	if err != nil {
		return nil, err
	}

	s.publishDomainEvent(ctx, "domain.status_unset", fmt.Sprintf("Domain status %s set to false", status), event, nil, updatedDomain, previousDom)

	return updatedDomain, nil
}

// domainFromCreateDomainCommand creates a domain entity from a CreateDomainCommand
func (s *DomainService) domainFromCreateDomainCommand(cmd *commands.CreateDomainCommand) (*entities.Domain, error) {
	// Every domain gets a new ROID of this registry's (ADR 0017).
	roid, err := s.roidService.GenerateRoid("domain")
	if err != nil {
		return nil, err
	}
	if err := entities.ValidateDomainAuthInfo(cmd.AuthInfo); err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}
	d, err := entities.NewDomain(roid.String(), cmd.Name, cmd.ClID, cmd.AuthInfo)
	if err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}
	// Set the optional fields
	if cmd.OriginalName != "" {
		d.OriginalName = entities.DomainName(strings.ToLower(cmd.OriginalName))
	}
	if cmd.UName != "" {
		d.UName = entities.DomainName(strings.ToLower(cmd.UName))
	}
	if cmd.RegistrantID != "" {
		d.RegistrantID = entities.ClIDType(cmd.RegistrantID)
	}
	if cmd.AdminID != "" {
		d.AdminID = entities.ClIDType(cmd.AdminID)
	}
	if cmd.TechID != "" {
		d.TechID = entities.ClIDType(cmd.TechID)
	}
	if cmd.BillingID != "" {
		d.BillingID = entities.ClIDType(cmd.BillingID)
	}
	if cmd.CrRr != "" {
		d.CrRr = entities.ClIDType(cmd.CrRr)
	}
	if cmd.UpRr != "" {
		d.UpRr = entities.ClIDType(cmd.UpRr)
	}
	if !cmd.ExpiryDate.IsZero() {
		d.ExpiryDate = cmd.ExpiryDate
	}
	if !cmd.CreatedAt.IsZero() {
		d.CreatedAt = cmd.CreatedAt
	}
	if !cmd.UpdatedAt.IsZero() {
		d.UpdatedAt = cmd.UpdatedAt
	}
	if !cmd.Status.IsNil() {
		d.Status = cmd.Status
	}
	if !cmd.RGPStatus.IsNil() {
		d.RGPStatus = cmd.RGPStatus
	}
	d.GrandFathering = cmd.GrandFathering
	d.RenewedYears = cmd.RenewedYears

	// Check if the domain is valid
	if err := d.Validate(); err != nil {
		return nil, errors.Join(entities.ErrInvalidDomain, err)
	}

	return d, nil
}

// bulkDomainFromCreateDomainCommands creates a slice of domain entities from a slice of CreateDomainCommands
func (s *DomainService) bulkDomainFromCreateDomainCommands(cmds []*commands.CreateDomainCommand) ([]*entities.Domain, error) {
	domains := make([]*entities.Domain, 0, len(cmds))
	for _, cmd := range cmds {
		d, err := s.domainFromCreateDomainCommand(cmd)
		if err != nil {
			return nil, err
		}
		domains = append(domains, d)
	}
	return domains, nil
}

// ListEventsByDomain lists events for the given domain name
func (s *DomainService) ListEventsByDomain(ctx context.Context, domainName string) ([]entities.DomainEvent, error) {
	events, err := s.domainRepository.ListEventsByDomain(ctx, domainName)
	if err != nil {
		return nil, fmt.Errorf("DomainService.ListEventsByDomain(domain=%s): %w", domainName, err)
	}
	return events, nil
}

// ListRecentEvents lists the most recent events across all entities
func (s *DomainService) ListRecentEvents(ctx context.Context, limit int) ([]entities.DomainEvent, error) {
	events, err := s.domainRepository.ListRecentEvents(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("DomainService.ListRecentEvents(limit=%d): %w", limit, err)
	}
	return events, nil
}

// BatchResult captures outcomes for batch operations.
//
// Skipped records domains for which the operation was a no-op because the
// domain is already in the target state (or no longer exists). This is what
// makes batch lifecycle operations safe to retry: Temporal re-executes the
// whole activity on timeout/failure, and any domain processed by an earlier
// partial attempt lands in Skipped instead of being transitioned twice.
type BatchResult struct {
	Succeeded []string       `json:"succeeded"`
	Skipped   []string       `json:"skipped,omitempty"`
	Failed    []BatchFailure `json:"failed"`
	// Held lists the domains an auto-renew batch neither renewed nor
	// failed: their registrar is not connected and has passed a bound
	// (ADR 0028). They leave the expiry listing with the hold.
	Held []string `json:"held,omitempty"`
}

// BatchFailure records a single failure in a batch operation.
type BatchFailure struct {
	DomainName string `json:"domainName"`
	Error      string `json:"error"`
}

// BatchExpireDomains expires multiple domains in a single batch, grouping by TLD
// to amortize TLD+phase lookups. Individual domain failures do not stop the batch.
//
// Idempotent under retries: domains that are already pendingDelete (expired by
// a previous partial attempt) and domains that no longer exist are reported as
// Skipped, not re-transitioned and not failed.
func (svc *DomainService) BatchExpireDomains(ctx context.Context, names []string) BatchResult {
	result := BatchResult{Succeeded: make([]string, 0, len(names)), Failed: make([]BatchFailure, 0)}

	if len(names) == 0 {
		return result
	}

	// Fetch all domains in one query
	domains, err := svc.domainRepository.GetDomainsByNames(ctx, names, false)
	if err != nil {
		for _, n := range names {
			result.Failed = append(result.Failed, BatchFailure{DomainName: n, Error: fmt.Sprintf("batch fetch failed: %v", err)})
		}
		return result
	}

	// Index by name for fast lookup
	domMap := make(map[string]*entities.Domain, len(domains))
	for _, d := range domains {
		domMap[d.Name.String()] = d
	}

	// Group names by TLD to cache phase lookups
	byTLD := make(map[string][]string)
	for _, n := range names {
		dom, ok := domMap[n]
		if !ok {
			// The domain was deleted between listing and processing (or by an
			// earlier retry of this batch) — nothing left to expire.
			result.Skipped = append(result.Skipped, n)
			continue
		}
		if dom.Status.PendingDelete {
			// Already expired — an earlier (partially completed) attempt got here.
			result.Skipped = append(result.Skipped, n)
			continue
		}
		tldName := dom.Name.ParentDomain()
		byTLD[tldName] = append(byTLD[tldName], n)
	}

	// Process each TLD group
	for tldName, tldNames := range byTLD {
		// Lookup TLD+phase once per group
		tld, err := svc.tldRepo.GetByName(ctx, tldName, true)
		if err != nil {
			for _, n := range tldNames {
				result.Failed = append(result.Failed, BatchFailure{DomainName: n, Error: fmt.Sprintf("TLD lookup failed: %v", err)})
			}
			continue
		}
		for _, name := range tldNames {
			dom := domMap[name]

			// The phase that governs the domain now: the GA phase in
			// force, else the one it was registered in (ADR 0030).
			phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("GA phase lookup failed: %v", err)})
				continue
			}

			// Create lifecycle event
			event, err := entities.NewDomainLifeCycleEvent(
				dom.ClID.String(),
				"",
				dom.Name.ParentDomain(),
				dom.Name.String(),
				0,
				entities.TransactionTypeExpiry,
			)
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("lifecycle event creation failed: %v", err)})
				continue
			}

			// Save previous state
			prevState := dom.DeepCopy()

			// Expire the domain
			if err := dom.Expire(phase); err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("expire failed: %v", err)})
				continue
			}

			// Save the domain and its event, in one transaction
			err = svc.atomically(ctx, func(ctx context.Context) error {
				updatedDomain, err := svc.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
				if err != nil {
					return err
				}
				event.DomainRoID = updatedDomain.RoID.String()
				svc.publishDomainEvent(ctx, "domain.expired", fmt.Sprintf("Domain %s expired", name), event, nil, updatedDomain, prevState)
				return nil
			})
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("update failed: %v", err)})
				continue
			}

			result.Succeeded = append(result.Succeeded, name)
		}
	}

	return result
}

// BatchAutoRenewDomains auto-renews multiple domains in a single batch, grouping
// by TLD and caching registrar lookups by ClID. Individual domain failures do not
// stop the batch.
//
// A domain whose registrar is not connected and has passed a bound (ADR 0028)
// is not renewed: the registrar's expiry processing is held, an event is
// raised once, and the domain is reported as Held. The expiry loop passes the
// domains its partition found held through here for that reason.
//
// Idempotent under retries: callers only feed this method domains whose expiry
// date has passed, so a domain whose expiry date is in the future was already
// renewed by an earlier (partially completed) attempt. Such domains — and
// domains that no longer exist — are reported as Skipped rather than renewed
// again. This guard is what prevents a retried activity from stacking extra
// renewal years (and duplicate billing events) onto the same domain.
func (svc *DomainService) BatchAutoRenewDomains(ctx context.Context, names []string, years int) BatchResult {
	result := BatchResult{Succeeded: make([]string, 0, len(names)), Failed: make([]BatchFailure, 0)}

	if len(names) == 0 {
		return result
	}

	// Fetch all domains in one query
	domains, err := svc.domainRepository.GetDomainsByNames(ctx, names, false)
	if err != nil {
		for _, n := range names {
			result.Failed = append(result.Failed, BatchFailure{DomainName: n, Error: fmt.Sprintf("batch fetch failed: %v", err)})
		}
		return result
	}

	// Index by name for fast lookup
	domMap := make(map[string]*entities.Domain, len(domains))
	for _, d := range domains {
		domMap[d.Name.String()] = d
	}

	// Group names by TLD
	byTLD := make(map[string][]string)
	for _, n := range names {
		dom, ok := domMap[n]
		if !ok {
			// The domain was deleted between listing and processing — nothing to renew.
			result.Skipped = append(result.Skipped, n)
			continue
		}
		if dom.ExpiryDate.After(time.Now().UTC()) {
			// Idempotency guard: callers only feed expired domains into this
			// method. An expiry date in the future means an earlier (partially
			// completed) attempt already renewed this domain — do not stack
			// another renewal (and another billing event) on top.
			result.Skipped = append(result.Skipped, n)
			continue
		}
		tldName := dom.Name.ParentDomain()
		byTLD[tldName] = append(byTLD[tldName], n)
	}

	// Cache registrar lookups by ClID
	rarCache := make(map[string]*entities.Registrar)
	// Registrars that are not connected renew within bounds (ADR 0028).
	gate := svc.newUnconnectedGate(false)

	// Process each TLD group
	for tldName, tldNames := range byTLD {
		// Lookup TLD+phase once per group
		tld, err := svc.tldRepo.GetByName(ctx, tldName, true)
		if err != nil {
			for _, n := range tldNames {
				result.Failed = append(result.Failed, BatchFailure{DomainName: n, Error: fmt.Sprintf("TLD lookup failed: %v", err)})
			}
			continue
		}
		for _, name := range tldNames {
			dom := domMap[name]

			// The phase that governs the domain now: the GA phase in
			// force, else the one it was registered in (ADR 0030).
			phase, err := tld.GoverningPhaseAt(dom, time.Now().UTC())
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("GA phase lookup failed: %v", err)})
				continue
			}
			if !phase.Lifecycle().AutoRenewAllowed() {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: entities.ErrAutoRenewNotEnabledTLD.Error()})
				continue
			}

			// Lookup registrar (cached by ClID)
			clid := dom.ClID.String()
			rar, ok := rarCache[clid]
			if !ok {
				rar, err = svc.rarRepo.GetByClID(ctx, clid, false)
				if err != nil {
					result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("registrar lookup failed: %v", err)})
					continue
				}
				rarCache[clid] = rar
			}
			if !rar.Autorenew {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: entities.ErrAutoRenewNotEnabledRar.Error()})
				continue
			}
			// The partition allowed this renewal; the registrar may have
			// passed a bound since, in this batch or in another worker's.
			allowed, err := gate.allow(ctx, rar)
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: err.Error()})
				continue
			}
			if !allowed {
				result.Held = append(result.Held, name)
				continue
			}

			// Create lifecycle event
			event, err := entities.NewDomainLifeCycleEvent(
				rar.ClID.String(),
				"",
				dom.Name.ParentDomain(),
				dom.Name.String(),
				1,
				entities.TransactionTypeAutoRenewal,
			)
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("lifecycle event creation failed: %v", err)})
				continue
			}

			// Get quote
			quote, err := svc.quoteIn(ctx, &queries.QuoteRequest{
				DomainName:      dom.Name.String(),
				ClID:            rar.ClID.String(),
				TransactionType: entities.TransactionTypeAutoRenewal,
				Currency:        phase.Policy.BaseCurrency,
				Years:           1,
				PhaseName:       phase.Name.String(),
			}, phase, dom)
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("quote failed: %v", err)})
				continue
			}
			event.Quote = *quote

			// Save previous state
			prevState := dom.DeepCopy()

			// Renew the domain
			if err := dom.Renew(years, true, phase); err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("renew failed: %v", err)})
				continue
			}

			// Save the domain and its event, in one transaction
			err = svc.atomically(ctx, func(ctx context.Context) error {
				updatedDomain, err := svc.domainRepository.UpdateDomainColumnsIfUnchanged(ctx, dom)
				if err != nil {
					return err
				}
				event.DomainRoID = updatedDomain.RoID.String()
				if err := svc.recordUnconnectedAutoRenewal(ctx, rar); err != nil {
					return err
				}
				svc.publishDomainEvent(ctx, "domain.auto_renewed", fmt.Sprintf("Domain %s auto-renewed for %d years", name, years), event, nil, updatedDomain, prevState)
				return nil
			})
			if err != nil {
				result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("update failed: %v", err)})
				continue
			}
			gate.count(rar)

			result.Succeeded = append(result.Succeeded, name)
		}
	}

	return result
}

// BatchPurgeDomains purges multiple domains in a single batch, with hosts
// preloaded. Individual domain failures do not stop the batch.
//
// Idempotent under retries: a domain that no longer exists was purged by an
// earlier (partially completed) attempt or deleted concurrently — it is
// reported as Skipped, not failed.
func (svc *DomainService) BatchPurgeDomains(ctx context.Context, scope entities.RegistryScope, names []string) BatchResult {
	result := BatchResult{Succeeded: make([]string, 0, len(names)), Failed: make([]BatchFailure, 0)}

	if len(names) == 0 {
		return result
	}

	// Fetch all domains in one query with hosts preloaded
	domains, err := svc.domainRepository.GetDomainsByNames(ctx, names, true)
	if err != nil {
		for _, n := range names {
			result.Failed = append(result.Failed, BatchFailure{DomainName: n, Error: fmt.Sprintf("batch fetch failed: %v", err)})
		}
		return result
	}

	// Index by name for fast lookup
	domMap := make(map[string]*entities.Domain, len(domains))
	for _, d := range domains {
		domMap[d.Name.String()] = d
	}

	for _, name := range names {
		dom, ok := domMap[name]
		if !ok {
			// Already purged (by an earlier retry) or deleted concurrently.
			result.Skipped = append(result.Skipped, name)
			continue
		}

		// Before any of the steps below touches the domain. A no-op for the
		// platform scope the purge loop runs with.
		if err := svc.ensureInScope(ctx, scope, dom.TLDName); err != nil {
			result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: fmt.Sprintf("not in scope %s: %v", scope, err)})
			continue
		}

		// Check if the domain can be purged
		if !dom.CanBePurged() {
			result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: "not purgeable: the purge date is in the future, or a restore is pending"})
			continue
		}

		// Purge it: hosts, NNDN, tombstone, delete and event in one transaction.
		skipped, err := svc.purgeListed(ctx, scope, dom)
		switch {
		case skipped:
			result.Skipped = append(result.Skipped, name)
		case err != nil:
			result.Failed = append(result.Failed, BatchFailure{DomainName: name, Error: err.Error()})
		default:
			result.Succeeded = append(result.Succeeded, name)
		}
	}

	return result
}

// purgeListed purges dom, listed by BatchPurgeDomains, in one transaction
// of its own (see purge). A domain gone since it was listed (an earlier
// retry or a concurrent purge got it) is skipped: the transaction is rolled
// back, so it leaves no NNDN and no second tombstone (ADR 0004 decision 1).
func (svc *DomainService) purgeListed(ctx context.Context, scope entities.RegistryScope, dom *entities.Domain) (skipped bool, err error) {
	err = svc.atomically(ctx, func(ctx context.Context) error {
		return svc.purge(ctx, scope, dom)
	})
	if errors.Is(err, entities.ErrDomainNotFound) {
		return true, nil
	}
	return false, err
}

// EligibilityPartition is the outcome of partitioning a set of expired domains
// into their next lifecycle transition.
type EligibilityPartition struct {
	// EligibleForAutoRenew lists domains that should be auto-renewed.
	EligibleForAutoRenew []string `json:"eligibleForAutoRenew"`
	// EligibleForExpiry lists domains that should be expired (moved to pendingDelete).
	EligibleForExpiry []string `json:"eligibleForExpiry"`
	// Skipped lists domains that need no transition (already renewed, already
	// pendingDelete, or no longer existing).
	Skipped []string `json:"skipped,omitempty"`
	// Failures lists domains whose eligibility could not be determined.
	Failures []BatchFailure `json:"failures,omitempty"`
	// Held lists domains that are neither renewed nor expired: their
	// registrar is not connected and has passed a bound (ADR 0028).
	Held []string `json:"held,omitempty"`
}

// PartitionExpiredDomains decides, for a batch of expired domains, whether each
// should be auto-renewed or expired. It applies the same rules as CanAutoRenew
// (domain status allows renewal, GA phase policy allows auto-renew, registrar
// has opted in) but resolves them with batched lookups: one domain fetch, one
// TLD+phase lookup per TLD, and one registrar lookup per ClID — replacing the
// previous per-domain HTTP round-trips.
//
// Domains that need no transition (already renewed by a previous attempt,
// already pendingDelete, or deleted concurrently) are reported as Skipped.
func (svc *DomainService) PartitionExpiredDomains(ctx context.Context, names []string) EligibilityPartition {
	result := EligibilityPartition{
		EligibleForAutoRenew: []string{},
		EligibleForExpiry:    []string{},
		Skipped:              []string{},
		Failures:             []BatchFailure{},
		Held:                 []string{},
	}

	if len(names) == 0 {
		return result
	}

	// Fetch all domains in one query
	domains, err := svc.domainRepository.GetDomainsByNames(ctx, names, false)
	if err != nil {
		for _, n := range names {
			result.Failures = append(result.Failures, BatchFailure{DomainName: n, Error: fmt.Sprintf("batch fetch failed: %v", err)})
		}
		return result
	}

	// Index by name for fast lookup
	domMap := make(map[string]*entities.Domain, len(domains))
	for _, d := range domains {
		domMap[d.Name.String()] = d
	}

	// Caches to amortize lookups across the batch
	type phaseLookup struct {
		tld *entities.TLD
		err error
	}
	phaseCache := make(map[string]phaseLookup)
	rarCache := make(map[string]*entities.Registrar)
	gate := svc.newUnconnectedGate(true)

	now := time.Now().UTC()

	for _, name := range names {
		dom, ok := domMap[name]
		if !ok {
			result.Skipped = append(result.Skipped, name)
			continue
		}
		// Already renewed (expiry in the future) or already expired
		// (pendingDelete) — no transition needed.
		if dom.ExpiryDate.After(now) || dom.Status.PendingDelete {
			result.Skipped = append(result.Skipped, name)
			continue
		}

		// A domain whose status prohibits renewal moves to expiry —
		// mirrors CanAutoRenew returning false.
		if !dom.CanBeRenewed() {
			result.EligibleForExpiry = append(result.EligibleForExpiry, name)
			continue
		}

		// The phase that governs the domain now: the GA phase in force,
		// else the one it was registered in (ADR 0030). The TLD is cached.
		tldName := dom.Name.ParentDomain()
		pl, ok := phaseCache[tldName]
		if !ok {
			tld, err := svc.tldRepo.GetByName(ctx, tldName, true)
			if err != nil {
				pl = phaseLookup{err: fmt.Errorf("TLD lookup failed: %w", err)}
			} else {
				pl = phaseLookup{tld: tld}
			}
			phaseCache[tldName] = pl
		}
		if pl.err != nil {
			result.Failures = append(result.Failures, BatchFailure{DomainName: name, Error: pl.err.Error()})
			continue
		}
		phase, err := pl.tld.GoverningPhaseAt(dom, now)
		if err != nil {
			result.Failures = append(result.Failures, BatchFailure{DomainName: name, Error: fmt.Sprintf("GA phase lookup failed: %v", err)})
			continue
		}

		// Phase policy must allow auto-renew
		if !phase.Lifecycle().AutoRenewAllowed() {
			result.EligibleForExpiry = append(result.EligibleForExpiry, name)
			continue
		}

		// Registrar must have opted in to auto-renew (cached per ClID)
		clid := dom.ClID.String()
		rar, ok := rarCache[clid]
		if !ok {
			rar, err = svc.rarRepo.GetByClID(ctx, clid, false)
			if err != nil {
				result.Failures = append(result.Failures, BatchFailure{DomainName: name, Error: fmt.Sprintf("registrar lookup failed: %v", err)})
				continue
			}
			rarCache[clid] = rar
		}
		if !rar.Autorenew {
			result.EligibleForExpiry = append(result.EligibleForExpiry, name)
			continue
		}

		// A registrar that is not connected renews within bounds; past
		// them the domain is held, not expired (ADR 0028). Each renewal
		// planned here counts, so one batch does not plan past the limit.
		// Nothing is written here: the caller hands the held domains to
		// BatchAutoRenewDomains, which records the hold.
		allowed, err := gate.allow(ctx, rar)
		if err != nil {
			result.Failures = append(result.Failures, BatchFailure{DomainName: name, Error: err.Error()})
			continue
		}
		if !allowed {
			result.Held = append(result.Held, name)
			continue
		}
		gate.count(rar)

		result.EligibleForAutoRenew = append(result.EligibleForAutoRenew, name)
	}

	return result
}
