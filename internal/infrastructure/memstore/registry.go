package memstore

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// Registry is an in-memory registry of TLDs and their phases, registrars'
// accreditations, domains, contacts, hosts and reserved names: enough to
// run services.EPPDomainService and services.EPPHostService without a
// database. Its views implement
// only the repository methods that service calls; any other method panics,
// through the nil interface each view embeds.
//
// Register stands in for DomainService.RegisterDomain: it builds the domain
// with entities.RegisterDomain in the TLD's current GA phase and stores it.
// Pricing, events and persistence details belong to DomainService and are
// tested with it.
type Registry struct {
	mu         sync.Mutex
	err        error
	now        func() time.Time
	nextID     int64
	repository entities.RepositoryID
	phases     map[string][]*entities.Phase // by TLD
	accredited map[string]map[string]bool   // registrar → TLD
	domains    map[string]*entities.Domain
	contacts   map[string]*entities.Contact
	hosts      map[hostKey]*entities.Host
	reserved   map[string]bool
	knownTLDs  map[string]bool
	operators  map[string]string // TLD → its operator
	Registered []string          // names Register stored, in order
	// TrademarkRecords are the records of the signed marks sunrise
	// registrations rest on, in the order registered.
	TrademarkRecords []*entities.TrademarkRecord
	registerHook     func(*commands.RegisterDomainCommand) error
	// transfers are each domain's transfers, oldest first, by ROID.
	transfers map[entities.RoidType][]*entities.DomainTransfer
	// messages are the poll queues, in the order queued.
	messages []*entities.PollMessage
	// applications are the launch applications filed, by ID.
	applications map[string]*entities.LaunchApplication
}

// hostKey identifies a host object: each registrar has its own host object
// for a name.
type hostKey struct{ name, clid string }

// NewRegistry returns an empty registry that mints ROIDs with repository,
// as DomainService does with the configured one.
func NewRegistry(repository entities.RepositoryID) *Registry {
	return &Registry{
		now: time.Now, repository: repository, phases: map[string][]*entities.Phase{}, accredited: map[string]map[string]bool{},
		domains: map[string]*entities.Domain{}, contacts: map[string]*entities.Contact{},
		hosts: map[hostKey]*entities.Host{}, reserved: map[string]bool{}, knownTLDs: map[string]bool{}, operators: map[string]string{},
		transfers:    map[entities.RoidType][]*entities.DomainTransfer{},
		applications: map[string]*entities.LaunchApplication{},
	}
}

// GenerateID returns the next of the registry's IDs, so that a
// services.RoidService over the registry mints ROIDs that follow its own:
// the registry is a repositories.IDGenerator.
func (r *Registry) GenerateID() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	return r.nextID
}

// ListNode is the generator's node: the registry is the only one.
func (r *Registry) ListNode() int64 { return 0 }

// Fail makes every read and write return err; nil ends it.
func (r *Registry) Fail(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

// AddTLD adds a TLD, with a GA phase in force since an hour ago when open.
func (r *Registry) AddTLD(name string, open bool) *entities.Phase {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.knownTLDs[name] = true
	if !open {
		return nil
	}
	p, err := entities.NewPhase("GA-"+name, string(entities.PhaseTypeGA), r.now().Add(-time.Hour).UTC())
	if err != nil {
		panic(err)
	}
	r.nextID++
	p.ID = r.nextID
	p.TLDName = entities.DomainName(name)
	r.phases[name] = append(r.phases[name], p)
	return p
}

// AddLaunchPhase adds a launch phase to tld with the given settings, from
// starts until ends (nil for no end), as the admin API would create it.
func (r *Registry) AddLaunchPhase(tld, name string, settings entities.LaunchSettings, starts time.Time, ends *time.Time) *entities.Phase {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, err := entities.NewPhase(name, string(entities.PhaseTypeLaunch), starts.UTC())
	if err != nil {
		panic(err)
	}
	p.Launch = settings
	p.Ends = ends
	r.nextID++
	p.ID = r.nextID
	p.TLDName = entities.DomainName(tld)
	r.phases[tld] = append(r.phases[tld], p)
	return p
}

// SetPhase changes one phase of tld, as the registry's operator would.
func (r *Registry) SetPhase(tld, name string, fn func(*entities.Phase)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.phases[tld] {
		if p.Name.String() == name {
			fn(p)
		}
	}
}

// SetPolicy changes the policy of every phase of tld, as the registry's
// operator would.
func (r *Registry) SetPolicy(tld string, fn func(*entities.PhasePolicy)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.phases[tld] {
		fn(&p.Policy)
	}
}

// SetLifecycle changes the lifecycle settings of every phase of tld, as a
// policy change reaching the phases that name it would. Each phase gets a
// policy of its own to edit, starting from gtld-standard's settings.
func (r *Registry) SetLifecycle(tld string, fn func(*entities.LifecycleSettings)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.phases[tld] {
		if p.LifecyclePolicy == nil {
			p.SetLifecyclePolicy(entities.StandardLifecyclePolicy())
		}
		fn(&p.LifecyclePolicy.Settings)
	}
}

// Accredit accredits a registrar for a TLD.
func (r *Registry) Accredit(clid, tld string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.accredited[clid] == nil {
		r.accredited[clid] = map[string]bool{}
	}
	r.accredited[clid][tld] = true
}

// AddContact adds a valid contact sponsored by clid, with an international
// postal address in Brussels.
func (r *Registry) AddContact(id, clid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	roid, err := entities.NewRoidType(r.nextID, entities.RoidTypeContact, r.repository)
	if err != nil {
		panic(err) // a fixture's own mistake
	}
	c, err := entities.NewContact(id, roid.String(), "contact@"+id+".example.com", "Contact-Auth-1!", clid)
	if err != nil {
		panic(err)
	}
	addr, err := entities.NewAddress("Brussels", "BE")
	if err != nil {
		panic(err)
	}
	pi, err := entities.NewContactPostalInfo("int", "Test Contact", addr)
	if err != nil {
		panic(err)
	}
	if err := c.AddPostalInfo(pi); err != nil {
		panic(err)
	}
	c.CrRr = entities.ClIDType(clid)
	c.CreatedAt = r.now().UTC()
	r.contacts[id] = c
}

// Contact returns a copy of a stored contact, or nil.
func (r *Registry) Contact(id string) *entities.Contact {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.contacts[id]; ok {
		return copyContact(c)
	}
	return nil
}

// EditContact changes a stored contact in place, as an import that writes
// past the contact rules would: fn can leave it with an incomplete postal
// address.
func (r *Registry) EditContact(id string, fn func(*entities.Contact)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(r.contacts[id])
}

// SetContactStatus changes a contact's statuses, as the registry's operator
// would.
func (r *Registry) SetContactStatus(id string, fn func(*entities.ContactStatus)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(&r.contacts[id].Status)
}

// copyContact copies a contact and its postal addresses.
func copyContact(c *entities.Contact) *entities.Contact {
	cc := *c
	for i, pi := range c.PostalInfo {
		if pi != nil {
			p := *pi
			if pi.Address != nil {
				a := *pi.Address
				p.Address = &a
			}
			cc.PostalInfo[i] = &p
		}
	}
	return &cc
}

// AddHost adds a host object sponsored by clid, with addrs.
func (r *Registry) AddHost(name, clid string, addrs ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	roid, err := entities.NewRoidType(r.nextID, entities.RoidTypeHost, r.repository)
	if err != nil {
		panic(err) // a fixture's own mistake
	}
	h, err := entities.NewHost(name, roid.String(), clid)
	if err != nil {
		panic(err) // a fixture's own mistake
	}
	for _, a := range addrs {
		if _, err := h.AddAddress(a); err != nil {
			panic(err) // a fixture's own mistake
		}
	}
	h.CreatedAt = r.now().UTC()
	r.hosts[hostKey{name, clid}] = h
}

// Host returns a copy of clid's host object named name, or nil.
func (r *Registry) Host(name, clid string) *entities.Host {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok := r.hosts[hostKey{name, clid}]; ok {
		return h.DeepCopy()
	}
	return nil
}

// SetHostStatus changes the statuses of clid's host object named name, as
// the registry's operator would.
func (r *Registry) SetHostStatus(name, clid string, fn func(*entities.HostStatus)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(&r.hosts[hostKey{name, clid}].Status)
}

// Reserve puts a name on the reserved list.
func (r *Registry) Reserve(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reserved[name] = true
}

// AddDomain stores a domain as it is.
func (r *Registry) AddDomain(d *entities.Domain) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.domains[d.Name.String()] = d
}

// Domain returns a stored domain, or nil.
func (r *Registry) Domain(name string) *entities.Domain {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.domains[name]
}

// SetDomainStatus changes a stored domain's statuses, as the registry's
// operator would.
func (r *Registry) SetDomainStatus(name string, fn func(*entities.DomainStatus)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(&r.domains[name].Status)
}

// Domains is the registry as a repositories.DomainRepository.
func (r *Registry) Domains() repositories.DomainRepository { return registryDomains{r: r} }

// NNDNs is the registry as a repositories.NNDNRepository.
func (r *Registry) NNDNs() repositories.NNDNRepository { return registryNNDNs{r: r} }

// TLDs is the registry as a repositories.TLDRepository.
func (r *Registry) TLDs() repositories.TLDRepository { return registryTLDs{r: r} }

// Phases is the registry as a repositories.PhaseRepository.
func (r *Registry) Phases() repositories.PhaseRepository { return registryPhases{r: r} }

// Contacts is the registry as a repositories.ContactRepository.
func (r *Registry) Contacts() repositories.ContactRepository { return registryContacts{r: r} }

// Hosts is the registry as a repositories.HostRepository.
func (r *Registry) Hosts() repositories.HostRepository { return registryHosts{r: r} }

// Registrars is the registry as a repositories.RegistrarRepository.
func (r *Registry) Registrars() repositories.RegistrarRepository { return registryRegistrars{r: r} }

// RegisterDomain builds the domain in the TLD's current GA phase and
// stores it, failing if the name is taken.
func (r *Registry) RegisterDomain(_ context.Context, cmd *commands.RegisterDomainCommand) (*entities.Domain, error) {
	return r.register(cmd, nil)
}

// RegisterDomainOnMark registers the domain in a sunrise phase that
// registers at once, and keeps the record of the signed mark it rests on
// (TrademarkRecords), as DomainService.RegisterDomainOnMark does.
func (r *Registry) RegisterDomainOnMark(_ context.Context, cmd *commands.RegisterDomainCommand, evidence *entities.TrademarkRecord) (*entities.Domain, error) {
	if evidence == nil {
		return nil, entities.ErrInvalidTrademarkRecord
	}
	return r.register(cmd, evidence)
}

func (r *Registry) register(cmd *commands.RegisterDomainCommand, evidence *entities.TrademarkRecord) (*entities.Domain, error) {
	r.mu.Lock()
	hook := r.registerHook
	r.registerHook = nil
	r.mu.Unlock()
	if hook != nil {
		// Outside the lock: the hook may change the registry.
		if err := hook(cmd); err != nil {
			return nil, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	if _, ok := r.domains[cmd.Name]; ok {
		return nil, entities.ErrDomainAlreadyExists
	}
	dn := entities.DomainName(cmd.Name)
	t := entities.TLD{}
	for _, p := range r.phases[dn.ParentDomain()] {
		t.Phases = append(t.Phases, *p)
	}
	// As DomainService.RegisterDomain resolves it (ADR 0024): the GA phase
	// in force, or the active launch phase named, and one that admits
	// registrations.
	rc, err := t.RegistrationContextAt(entities.PhaseRef{Name: entities.ClIDType(cmd.PhaseName)}, r.now().UTC())
	if err != nil {
		return nil, err
	}
	phase := rc.Phase
	admits := phase.Launch.AdmitsRegistration
	if evidence != nil {
		admits = phase.Launch.AdmitsRegistrationOnMark
	}
	if err := admits(); err != nil {
		return nil, err
	}
	if evidence != nil && !evidence.Covers(dn, entities.ClIDType(cmd.ClID), phase) {
		return nil, entities.ErrInvalidTrademarkRecord
	}
	r.nextID++
	roid, err := entities.NewRoidType(r.nextID, entities.RoidTypeDomain, r.repository)
	if err != nil {
		return nil, err
	}
	dom, err := entities.RegisterDomain(roid.String(), cmd.Name, cmd.ClID, cmd.AuthInfo,
		cmd.RegistrantID, cmd.AdminID, cmd.TechID, cmd.BillingID, phase, cmd.Years)
	if err != nil {
		return nil, err
	}
	if err := dom.SetDSRecords(cmd.DSRecords); err != nil {
		return nil, err
	}
	for _, h := range cmd.HostNames {
		host, ok := r.hosts[hostKey{strings.ToLower(h), cmd.ClID}]
		if !ok {
			return nil, entities.ErrHostNotFound
		}
		if _, err := dom.AddHost(host, false); err != nil {
			return nil, err
		}
	}
	dom.CreatedAt = r.now().UTC()
	dom.ExpiryDate = dom.CreatedAt.AddDate(cmd.Years, 0, 0)
	// The record is made before anything is stored: a registration on a
	// mark is stored with its record or not at all.
	var record *entities.TrademarkRecord
	if evidence != nil {
		made := *evidence
		if err := made.Registered(dom.RoID, dom.CreatedAt); err != nil {
			return nil, err
		}
		record = &made
	}
	r.domains[cmd.Name] = dom
	r.Registered = append(r.Registered, cmd.Name)
	if record != nil {
		r.TrademarkRecords = append(r.TrademarkRecords, record)
	}
	return dom, nil
}

// OnRegister runs hook once, at the start of the next RegisterDomain and
// outside the registry's lock; an error from it fails that registration.
// It simulates a race.
func (r *Registry) OnRegister(hook func(*commands.RegisterDomainCommand) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registerHook = hook
}

type registryDomains struct {
	repositories.DomainRepository
	r *Registry
}

func (v registryDomains) GetDomainByName(_ context.Context, name string, _ bool) (*entities.Domain, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if d, ok := v.r.domains[name]; ok {
		return v.r.copyDomain(d), nil
	}
	return nil, entities.ErrDomainNotFound
}

// ExistingNames implements repositories.DomainRepository.
func (v registryDomains) ExistingNames(_ context.Context, names []string) ([]string, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	var found []string
	for _, n := range names {
		if _, ok := v.r.domains[n]; ok {
			found = append(found, n)
		}
	}
	return found, nil
}

// copyDomain copies a stored domain, with its nameservers as they are now:
// a renamed host shows its new name, as it does through the database's
// link table. The caller holds the lock.
func (r *Registry) copyDomain(d *entities.Domain) *entities.Domain {
	c := d.DeepCopy()
	for i, h := range c.Hosts {
		id, _ := h.RoID.Int64()
		if stored := r.hostByRoid(id); stored != nil {
			c.Hosts[i] = stored.DeepCopy()
		}
	}
	return c
}

// SaveDomainUpdate stands in for DomainService.SaveDomainUpdate: it stores
// after if the stored domain is still before's version.
func (r *Registry) SaveDomainUpdate(_ context.Context, _, after *entities.Domain, _ interface{}) (*entities.Domain, error) {
	return r.writeDomainAsRead(after)
}

// RenewDomainAsRead stands in for DomainService.RenewDomainAsRead: it renews
// dom in its TLD's current GA phase. Pricing belongs to DomainService.
func (r *Registry) RenewDomainAsRead(_ context.Context, dom *entities.Domain, years int) (*entities.Domain, error) {
	phase, err := r.governingPhase(dom)
	if err != nil {
		return nil, err
	}
	if err := dom.Renew(years, false, phase); err != nil {
		return nil, err
	}
	return r.writeDomainAsRead(dom)
}

// MarkDomainForDeletionAsRead stands in for
// DomainService.MarkDomainForDeletionAsRead.
func (r *Registry) MarkDomainForDeletionAsRead(_ context.Context, dom *entities.Domain) (*entities.Domain, error) {
	phase, err := r.governingPhase(dom)
	if err != nil {
		return nil, err
	}
	if err := dom.MarkForDeletion(phase); err != nil {
		return nil, err
	}
	return r.writeDomainAsRead(dom)
}

// RequestRestoreAsRead stands in for DomainService.RequestRestoreAsRead:
// it requests dom's restore in its TLD's current GA phase, and restores it
// at once if the phase requires no report. Pricing and events belong to
// DomainService.
func (r *Registry) RequestRestoreAsRead(_ context.Context, dom *entities.Domain, actor entities.ClIDType) (*entities.Domain, error) {
	phase, err := r.governingPhase(dom)
	if err != nil {
		return nil, err
	}
	now := r.now().UTC()
	if err := dom.RequestRestore(phase, now); err != nil {
		return nil, err
	}
	if !phase.Lifecycle().RequiresRestoreReport() {
		if _, err := dom.CompleteRestore(nil, phase, now); err != nil {
			return nil, err
		}
	}
	dom.UpRr = actor
	return r.writeDomainAsRead(dom)
}

// CompleteRestoreAsRead stands in for DomainService.CompleteRestoreAsRead.
func (r *Registry) CompleteRestoreAsRead(_ context.Context, dom *entities.Domain, report entities.RestoreReport, actor entities.ClIDType) (*entities.Domain, error) {
	phase, err := r.governingPhase(dom)
	if err != nil {
		return nil, err
	}
	if _, err := dom.CompleteRestore(&report, phase, r.now().UTC()); err != nil {
		return nil, err
	}
	dom.UpRr = actor
	return r.writeDomainAsRead(dom)
}

// governingPhase stands in for DomainService.governingPhase: the phase
// that governs dom now (entities.TLD.GoverningPhaseAt).
func (r *Registry) governingPhase(dom *entities.Domain) (*entities.Phase, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := entities.TLD{}
	for _, p := range r.phases[dom.Name.ParentDomain()] {
		t.Phases = append(t.Phases, *p)
	}
	return t.GoverningPhaseAt(dom, r.now().UTC())
}

// writeDomainAsRead stores d if the stored domain still has its version
// and sponsor (else ErrDomainChanged), with its nameservers as the stored
// hosts, as the link table holds them.
func (r *Registry) writeDomainAsRead(d *entities.Domain) (*entities.Domain, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	return r.writeDomainLocked(d, d.ClID)
}

// writeDomainLocked is writeDomainAsRead for a caller that holds the lock,
// with the sponsor the domain was read with.
func (r *Registry) writeDomainLocked(d *entities.Domain, readSponsor entities.ClIDType) (*entities.Domain, error) {
	stored, ok := r.domains[d.Name.String()]
	switch {
	case !ok:
		return nil, entities.ErrDomainNotFound
	case !stored.UpdatedAt.Equal(d.UpdatedAt) || stored.ClID != readSponsor:
		return nil, entities.ErrDomainChanged
	}
	next := d.DeepCopy()
	for i, h := range next.Hosts {
		id, _ := h.RoID.Int64()
		if host := r.hostByRoid(id); host != nil {
			next.Hosts[i] = host
		}
	}
	next.UpdatedAt = r.now().UTC()
	r.domains[d.Name.String()] = next
	return r.copyDomain(next), nil
}

type registryNNDNs struct {
	repositories.NNDNRepository
	r *Registry
}

func (v registryNNDNs) GetNNDN(_ context.Context, name string) (*entities.NNDN, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if v.r.reserved[name] {
		return &entities.NNDN{}, nil
	}
	return nil, entities.ErrNNDNNotFound
}

// ExistingNames implements repositories.NNDNRepository.
func (v registryNNDNs) ExistingNames(_ context.Context, names []string) ([]string, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	var found []string
	for _, n := range names {
		if v.r.reserved[n] {
			found = append(found, n)
		}
	}
	return found, nil
}

type registryTLDs struct {
	repositories.TLDRepository
	r *Registry
}

// SetOperator records which operator runs a TLD, for the scoped reads.
func (r *Registry) SetOperator(tld, ryid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.operators[tld] = ryid
}

// GetByNameForOperator returns the TLD only if scope operates it, as the
// Postgres repository does; another operator's, or an unknown one, is
// ErrTLDNotFound.
func (v registryTLDs) GetByNameForOperator(_ context.Context, scope entities.OperatorID, name string) (*entities.TLD, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if v.r.knownTLDs[name] && v.r.operators[name] == string(scope) {
		return &entities.TLD{Name: entities.DomainName(name), RyID: entities.ClIDType(scope)}, nil
	}
	return nil, entities.ErrTLDNotFound
}

func (v registryTLDs) GetByName(_ context.Context, name string, _ bool) (*entities.TLD, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if v.r.knownTLDs[name] {
		return &entities.TLD{Name: entities.DomainName(name)}, nil
	}
	return nil, entities.ErrTLDNotFound
}

type registryPhases struct {
	repositories.PhaseRepository
	r *Registry
}

// ListPhasesByTLD pages by ID, oldest first, as the Postgres repository does.
func (v registryPhases) ListPhasesByTLD(_ context.Context, tld string, pageSize int, cursor string) ([]*entities.Phase, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	var after int64
	if cursor != "" {
		var err error
		if after, err = strconv.ParseInt(cursor, 10, 64); err != nil {
			return nil, err
		}
	}
	var page []*entities.Phase
	for _, p := range v.r.phases[tld] {
		if p.ID > after && len(page) < pageSize {
			c := *p
			page = append(page, &c)
		}
	}
	return page, nil
}

type registryContacts struct {
	repositories.ContactRepository
	r *Registry
}

func (v registryContacts) GetContactByID(_ context.Context, id string) (*entities.Contact, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if c, ok := v.r.contacts[id]; ok {
		return copyContact(c), nil
	}
	return nil, entities.ErrContactNotFound
}

func (v registryContacts) CreateContact(_ context.Context, c *entities.Contact) (*entities.Contact, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if _, ok := v.r.contacts[c.ID.String()]; ok {
		return nil, entities.ErrContactAlreadyExists
	}
	stored := copyContact(c)
	stored.CreatedAt = v.r.now().UTC()
	v.r.contacts[c.ID.String()] = stored
	return copyContact(stored), nil
}

// UpdateContactIfUnchanged refuses a contact changed since c was read
// (ErrContactChanged), as the Postgres repository does.
func (v registryContacts) UpdateContactIfUnchanged(_ context.Context, c *entities.Contact) (*entities.Contact, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	stored, ok := v.r.contacts[c.ID.String()]
	if !ok {
		return nil, entities.ErrContactNotFound
	}
	if !stored.UpdatedAt.Equal(c.UpdatedAt) {
		return nil, entities.ErrContactChanged
	}
	updated := copyContact(c)
	updated.CreatedAt = stored.CreatedAt
	updated.UpdatedAt = v.r.now().UTC()
	v.r.contacts[c.ID.String()] = updated
	return copyContact(updated), nil
}

// DeleteContactIfUnchanged refuses a contact changed or replaced since c
// was read, as the Postgres repository does.
func (v registryContacts) DeleteContactIfUnchanged(_ context.Context, c *entities.Contact) error {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return v.r.err
	}
	stored, ok := v.r.contacts[c.ID.String()]
	switch {
	case !ok:
		return entities.ErrContactNotFound
	case stored.RoID != c.RoID || stored.ClID != c.ClID || !stored.UpdatedAt.Equal(c.UpdatedAt):
		return entities.ErrContactChanged
	}
	delete(v.r.contacts, c.ID.String())
	return nil
}

func (v registryContacts) DeleteContactByID(_ context.Context, id string) error {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return v.r.err
	}
	delete(v.r.contacts, id)
	return nil
}

func (v registryContacts) CountContactLinks(_ context.Context, id string) (int64, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return 0, v.r.err
	}
	var n int64
	for _, d := range v.r.domains {
		for _, ref := range []entities.ClIDType{d.RegistrantID, d.AdminID, d.TechID, d.BillingID} {
			if ref.String() == id {
				n++
				break
			}
		}
	}
	// Open applications name contacts too, as the Postgres repository counts.
	for _, a := range v.r.applications {
		if a.Status.IsFinal() {
			continue
		}
		for _, ref := range []entities.ClIDType{a.RegistrantID, a.AdminID, a.TechID, a.BillingID} {
			if ref.String() == id {
				n++
				break
			}
		}
	}
	return n, nil
}

type registryHosts struct {
	repositories.HostRepository
	r *Registry
}

func (v registryHosts) GetHostByNameAndClID(_ context.Context, name, clid string) (*entities.Host, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if h, ok := v.r.hosts[hostKey{name, clid}]; ok {
		return h.DeepCopy(), nil
	}
	return nil, entities.ErrHostNotFound
}

// hostByRoid returns the stored host with roid, or nil. The caller holds
// the lock.
func (r *Registry) hostByRoid(roid int64) *entities.Host {
	for _, h := range r.hosts {
		if id, _ := h.RoID.Int64(); id == roid {
			return h
		}
	}
	return nil
}

func (v registryHosts) GetHostByRoid(_ context.Context, roid int64) (*entities.Host, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if h := v.r.hostByRoid(roid); h != nil {
		return h.DeepCopy(), nil
	}
	return nil, entities.ErrHostNotFound
}

// BulkCreate stores the hosts, failing on the first a registrar already
// has by that name.
func (v registryHosts) BulkCreate(_ context.Context, hosts []*entities.Host) error {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return v.r.err
	}
	for _, h := range hosts {
		if _, ok := v.r.hosts[hostKey{h.Name.String(), h.ClID.String()}]; ok {
			return entities.ErrHostAlreadyExists
		}
	}
	for _, h := range hosts {
		c := h.DeepCopy()
		c.CreatedAt = v.r.now().UTC()
		v.r.hosts[hostKey{h.Name.String(), h.ClID.String()}] = c
	}
	return nil
}

// CreateHostUnder stores the host, under parent as the Postgres repository
// checks it.
func (v registryHosts) CreateHostUnder(_ context.Context, h *entities.Host, parent string) (*entities.Host, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if err := v.r.parentTakes(parent, h.ClID); err != nil {
		return nil, err
	}
	key := hostKey{h.Name.String(), h.ClID.String()}
	if _, ok := v.r.hosts[key]; ok {
		return nil, entities.ErrHostAlreadyExists
	}
	c := h.DeepCopy()
	c.CreatedAt = v.r.now().UTC()
	v.r.hosts[key] = c
	return c.DeepCopy(), nil
}

// parentTakes checks that a host of clid can be placed under the domain
// parent (none if empty). The caller holds the lock.
func (r *Registry) parentTakes(parent string, clid entities.ClIDType) error {
	if parent == "" {
		return nil
	}
	d, ok := r.domains[parent]
	switch {
	case !ok:
		return entities.ErrEPPSuperordinateDomainNotFound
	case d.ClID != clid:
		return entities.ErrEPPNotSponsor
	case d.Status.PendingDelete:
		return entities.ErrEPPSuperordinatePendingDelete
	}
	return nil
}

// UpdateHostAndAddresses replaces the stored host in place, so the domains
// that have it as a nameserver see the change, as they do through the
// database's link table. Like the Postgres repository, it refuses a host
// changed since h was read (ErrHostChanged).
func (v registryHosts) UpdateHostAndAddresses(_ context.Context, h *entities.Host, parent string) (*entities.Host, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	if err := v.r.parentTakes(parent, h.ClID); err != nil {
		return nil, err
	}
	id, _ := h.RoID.Int64()
	stored := v.r.hostByRoid(id)
	if stored == nil {
		return nil, entities.ErrHostNotFound
	}
	if !stored.UpdatedAt.Equal(h.UpdatedAt) {
		return nil, entities.ErrHostChanged
	}
	key := hostKey{h.Name.String(), h.ClID.String()}
	if other, ok := v.r.hosts[key]; ok && other != stored {
		return nil, entities.ErrHostAlreadyExists
	}
	delete(v.r.hosts, hostKey{stored.Name.String(), stored.ClID.String()})
	*stored = *h.DeepCopy()
	stored.UpdatedAt = v.r.now().UTC()
	v.r.hosts[key] = stored
	return stored.DeepCopy(), nil
}

// DeleteHostIfUnchanged refuses a host changed since h was read, as the
// Postgres repository does.
func (v registryHosts) DeleteHostIfUnchanged(_ context.Context, h *entities.Host) error {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return v.r.err
	}
	id, _ := h.RoID.Int64()
	stored := v.r.hostByRoid(id)
	switch {
	case stored == nil:
		return entities.ErrHostNotFound
	case stored.ClID != h.ClID || !stored.UpdatedAt.Equal(h.UpdatedAt):
		return entities.ErrHostChanged
	}
	delete(v.r.hosts, hostKey{stored.Name.String(), stored.ClID.String()})
	return nil
}

func (v registryHosts) DeleteHostByRoid(_ context.Context, roid int64) error {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return v.r.err
	}
	if h := v.r.hostByRoid(roid); h != nil {
		delete(v.r.hosts, hostKey{h.Name.String(), h.ClID.String()})
	}
	return nil
}

func (v registryHosts) ListHostsByName(_ context.Context, name string) ([]*entities.Host, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	var out []*entities.Host
	for k, h := range v.r.hosts {
		if k.name == name {
			out = append(out, h.DeepCopy())
		}
	}
	// Oldest first, then by ROID, as the Postgres repository orders them
	// (created_at, ro_id), so equal timestamps give the same order every
	// read.
	slices.SortFunc(out, func(a, b *entities.Host) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		ra, _ := a.RoID.Int64()
		rb, _ := b.RoID.Int64()
		return cmp.Compare(ra, rb)
	})
	return out, nil
}

func (v registryHosts) CountHostsByName(_ context.Context, name string) (int64, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return 0, v.r.err
	}
	var n int64
	for k := range v.r.hosts {
		if k.name == name {
			n++
		}
	}
	return n, nil
}

func (v registryHosts) ListHostNamesUnder(_ context.Context, clid, domain string) ([]string, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, v.r.err
	}
	var out []string
	for k := range v.r.hosts {
		if k.clid == clid && strings.HasSuffix(k.name, "."+domain) {
			out = append(out, k.name)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (v registryHosts) GetHostAssociationCount(_ context.Context, roid int64) (int64, error) {
	n, err := v.links(roid, func(*entities.Domain) bool { return true })
	if err != nil {
		return 0, err
	}
	// Open applications name their registrar's hosts too, as the Postgres
	// repository counts.
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if h := v.r.hostByRoid(roid); h != nil {
		for _, a := range v.r.applications {
			if !a.Status.IsFinal() && a.ClID == h.ClID && slices.Contains(a.HostNames, h.Name.String()) {
				n++
			}
		}
	}
	return n, nil
}

func (v registryHosts) CountHostLinksFromOtherSponsors(_ context.Context, roid int64, clid string) (int64, error) {
	return v.links(roid, func(d *entities.Domain) bool { return d.ClID.String() != clid })
}

// links counts the domains that match and have the host with roid as a
// nameserver.
func (v registryHosts) links(roid int64, match func(*entities.Domain) bool) (int64, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return 0, v.r.err
	}
	var n int64
	for _, d := range v.r.domains {
		if !match(d) {
			continue
		}
		for _, h := range d.Hosts {
			if id, _ := h.RoID.Int64(); id == roid {
				n++
				break
			}
		}
	}
	return n, nil
}

// ListHosts filters by ClidEquals, NameEquals and Search (a substring),
// ordered by name, cursor by name. It does not say how much uses a host.
func (v registryHosts) ListHosts(_ context.Context, q queries.ListItemsQuery) ([]*entities.HostListItem, string, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return nil, "", v.r.err
	}
	f, _ := q.Filter.(queries.ListHostsFilter)
	var all []*entities.HostListItem
	for _, h := range v.r.hosts {
		if (f.ClidEquals == "" || h.ClID.String() == f.ClidEquals) &&
			(f.NameEquals == "" || h.Name.String() == f.HostName()) &&
			strings.Contains(strings.ToLower(h.Name.String()), strings.ToLower(f.Search)) &&
			h.Name.String() > q.PageCursor {
			all = append(all, &entities.HostListItem{
				RoID: h.RoID, Name: h.Name, Addresses: slices.Clone(h.Addresses), ClID: h.ClID,
				CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt,
			})
		}
	}
	slices.SortFunc(all, func(a, b *entities.HostListItem) int { return strings.Compare(a.Name.String(), b.Name.String()) })
	if q.PageSize > 0 && len(all) > q.PageSize {
		return all[:q.PageSize], all[q.PageSize-1].Name.String(), nil
	}
	return all, "", nil
}

type registryRegistrars struct {
	repositories.RegistrarRepository
	r *Registry
}

func (v registryRegistrars) IsRegistrarAccreditedForTLD(_ context.Context, tld, clid string) (bool, error) {
	v.r.mu.Lock()
	defer v.r.mu.Unlock()
	if v.r.err != nil {
		return false, v.r.err
	}
	return v.r.accredited[clid][tld], nil
}
