package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

type MockRegistrarRepository struct {
	Registrars   map[string]*entities.Registrar
	UpdateCalled bool
	// TMCHTestedAtSet counts the writes of the TMCH test date alone.
	ConnectionSet   int
	TMCHTestedAtSet int
	// ConflictClIDs simulates rows the database skips on a unique constraint.
	ConflictClIDs map[string]bool
}

func (m *MockRegistrarRepository) GetByClID(ctx context.Context, clid string, preloadTLDs bool) (*entities.Registrar, error) {
	if rar, ok := m.Registrars[clid]; ok {
		return rar, nil
	}
	return nil, entities.ErrRegistrarNotFound
}

func (m *MockRegistrarRepository) GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error) {
	for _, rar := range m.Registrars {
		if rar.GurID == gurID {
			return rar, nil
		}
	}
	return nil, entities.ErrRegistrarNotFound
}

func (m *MockRegistrarRepository) List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error) {
	return nil, "", nil
}

func (m *MockRegistrarRepository) Count(ctx context.Context) (int64, error) {
	return int64(len(m.Registrars)), nil
}

func (m *MockRegistrarRepository) Create(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	m.Registrars[rar.ClID.String()] = rar
	return rar, nil
}

func (m *MockRegistrarRepository) BulkCreate(ctx context.Context, rars []*entities.Registrar) ([]string, error) {
	inserted := []string{}
	for _, rar := range rars {
		if m.ConflictClIDs[rar.ClID.String()] {
			continue
		}
		m.Registrars[rar.ClID.String()] = rar
		inserted = append(inserted, rar.ClID.String())
	}
	return inserted, nil
}

func (m *MockRegistrarRepository) Update(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	m.UpdateCalled = true
	m.Registrars[rar.ClID.String()] = rar
	return rar, nil
}

func (m *MockRegistrarRepository) NameTaken(ctx context.Context, name string) (bool, error) {
	for _, rar := range m.Registrars {
		if rar.Name == name || rar.NickName == name {
			return true, nil
		}
	}
	return false, nil
}

func (m *MockRegistrarRepository) SetConnection(ctx context.Context, clid string, connection entities.RegistrarConnection) (*entities.Registrar, error) {
	rar, ok := m.Registrars[clid]
	if !ok {
		return nil, entities.ErrRegistrarNotFound
	}
	m.ConnectionSet++
	stored := *rar
	stored.Connection = connection
	m.Registrars[clid] = &stored
	return &stored, nil
}

func (m *MockRegistrarRepository) SetTMCHTestedAt(ctx context.Context, clid string, testedAt *time.Time) (*entities.Registrar, error) {
	rar, ok := m.Registrars[clid]
	if !ok {
		return nil, entities.ErrRegistrarNotFound
	}
	m.TMCHTestedAtSet++
	stored := *rar
	stored.TMCHTestedAt = testedAt
	m.Registrars[clid] = &stored
	return &stored, nil
}

func (m *MockRegistrarRepository) Delete(ctx context.Context, clid string) error {
	delete(m.Registrars, clid)
	return nil
}

func (m *MockRegistrarRepository) IsRegistrarAccreditedForTLD(ctx context.Context, tldName string, rarClID string) (bool, error) {
	return false, nil
}

// TestRegistrarService_Update_PreservesCreatedAt verifies that we don't accidentally
// null out the CreatedAt date when the frontend sends an update without it.
func TestRegistrarService_Update_PreservesCreatedAt(t *testing.T) {
	ctx := context.Background()

	// 1. Create a dummy registrar with a specific created at date in the mock repository
	originalCreatedAt := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)

	clid := "test-registrar"
	rar := &entities.Registrar{
		ClID:      entities.ClIDType(clid),
		Name:      "Test Registrar",
		CreatedAt: originalCreatedAt,
	}

	repo := &MockRegistrarRepository{
		Registrars: map[string]*entities.Registrar{
			clid: rar,
		},
	}

	service := NewRegistrarService(repo, &noopPublisher{})

	// 2. Simulate an incoming update payload where CreatedAt is zero
	incomingUpdate := &entities.Registrar{
		ClID:      entities.ClIDType(clid),
		Name:      "Updated Registrar Name",
		CreatedAt: time.Time{}, // zero value, representing missing or nulled field from JSON
	}

	// 3. Call Update
	updatedRar, err := service.Update(ctx, incomingUpdate)
	if err != nil {
		t.Fatalf("unexpected error during update: %v", err)
	}

	// 4. Verify that the previous CreatedAt was preserved, instead of being overwritten with zero
	if updatedRar.CreatedAt.IsZero() {
		t.Errorf("expected CreatedAt to be preserved, but it was set to zero value")
	}

	if !updatedRar.CreatedAt.Equal(originalCreatedAt) {
		t.Errorf("expected CreatedAt to equal %v, got %v", originalCreatedAt, updatedRar.CreatedAt)
	}

	if !repo.UpdateCalled {
		t.Errorf("expected Update to be called on repository")
	}
}

// countingPublisher records how many events were published so tests can assert
// that no-op operations stay silent.
type countingPublisher struct {
	published int
}

func (c *countingPublisher) Publish(ctx context.Context, events ...entities.DomainEvent) error {
	c.published += len(events)
	return nil
}

// capturingPublisher stores published events so tests can inspect their payload.
type capturingPublisher struct {
	events []entities.DomainEvent
}

func (c *capturingPublisher) Publish(ctx context.Context, events ...entities.DomainEvent) error {
	c.events = append(c.events, events...)
	return nil
}

// TestRegistrarService_BulkCreate_RecordsClientIDs verifies that the
// registrar.bulk_created event payload lists every created registrar's ClID,
// so operators can see which registrars a batch touched from the event alone.
func TestRegistrarService_BulkCreate_RecordsClientIDs(t *testing.T) {
	ctx := context.Background()

	pi, err := entities.NewRegistrarPostalInfo(entities.PostalInfoEnumTypeINT, mustAddress(t))
	if err != nil {
		t.Fatalf("unexpected error building postal info: %v", err)
	}

	cmds := []*commands.CreateRegistrarCommand{
		{ClID: "9995-pdt-1", Name: "PDT 1", Email: "a@b.co", GurID: 9995, PostalInfo: [2]*entities.RegistrarPostalInfo{pi}},
		{ClID: "9996-pdt-2", Name: "PDT 2", Email: "a@b.co", GurID: 9996, PostalInfo: [2]*entities.RegistrarPostalInfo{pi}},
		{ClID: "9997-sla-monitor", Name: "SLA", Email: "a@b.co", GurID: 9997, PostalInfo: [2]*entities.RegistrarPostalInfo{pi}},
	}

	repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{}}
	pub := &capturingPublisher{}
	service := NewRegistrarService(repo, pub)

	created, err := service.BulkCreate(ctx, cmds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(created) != len(cmds) {
		t.Fatalf("expected %d created ClIDs, got %d (%v)", len(cmds), len(created), created)
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.events))
	}

	payload, ok := pub.events[0].Data.(*entities.RegistrarLifecycleEvent)
	if !ok {
		t.Fatalf("expected payload of type *RegistrarLifecycleEvent, got %T", pub.events[0].Data)
	}

	want := []string{"9995-pdt-1", "9996-pdt-2", "9997-sla-monitor"}
	if len(payload.ClientIDs) != len(want) {
		t.Fatalf("expected %d ClientIDs, got %d (%v)", len(want), len(payload.ClientIDs), payload.ClientIDs)
	}
	for i, clid := range want {
		if payload.ClientIDs[i] != clid {
			t.Errorf("ClientIDs[%d]: got %q, want %q", i, payload.ClientIDs[i], clid)
		}
	}
}

// bulkCreateFixture builds three valid registrar create commands.
func bulkCreateFixture(t *testing.T) []*commands.CreateRegistrarCommand {
	t.Helper()
	pi, err := entities.NewRegistrarPostalInfo(entities.PostalInfoEnumTypeINT, mustAddress(t))
	if err != nil {
		t.Fatalf("unexpected error building postal info: %v", err)
	}
	return []*commands.CreateRegistrarCommand{
		{ClID: "9995-pdt-1", Name: "PDT 1", Email: "a@b.co", GurID: 9995, PostalInfo: [2]*entities.RegistrarPostalInfo{pi}},
		{ClID: "9996-pdt-2", Name: "PDT 2", Email: "a@b.co", GurID: 9996, PostalInfo: [2]*entities.RegistrarPostalInfo{pi}},
		{ClID: "9997-sla-monitor", Name: "SLA", Email: "a@b.co", GurID: 9997, PostalInfo: [2]*entities.RegistrarPostalInfo{pi}},
	}
}

// TestRegistrarService_BulkCreate_NothingInsertedEmitsNoEvent guards the daily
// sync noise: when every row is skipped on a unique constraint, nothing was
// created, so no registrar.bulk_created event may be published.
func TestRegistrarService_BulkCreate_NothingInsertedEmitsNoEvent(t *testing.T) {
	cmds := bulkCreateFixture(t)
	conflicts := map[string]bool{}
	for _, c := range cmds {
		conflicts[c.ClID] = true
	}
	repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{}, ConflictClIDs: conflicts}
	pub := &capturingPublisher{}
	service := NewRegistrarService(repo, pub)

	created, err := service.BulkCreate(context.Background(), cmds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(created) != 0 {
		t.Fatalf("expected no created ClIDs, got %v", created)
	}
	if len(pub.events) != 0 {
		t.Fatalf("expected no events when nothing was inserted, got %d", len(pub.events))
	}
}

// TestRegistrarService_BulkCreate_PartialInsertReportsOnlyInserted verifies the
// event and the returned ClIDs describe the rows that landed, not the request.
func TestRegistrarService_BulkCreate_PartialInsertReportsOnlyInserted(t *testing.T) {
	cmds := bulkCreateFixture(t)
	repo := &MockRegistrarRepository{
		Registrars:    map[string]*entities.Registrar{},
		ConflictClIDs: map[string]bool{"9996-pdt-2": true},
	}
	pub := &capturingPublisher{}
	service := NewRegistrarService(repo, pub)

	created, err := service.BulkCreate(context.Background(), cmds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"9995-pdt-1", "9997-sla-monitor"}
	if len(created) != len(want) || created[0] != want[0] || created[1] != want[1] {
		t.Fatalf("created: got %v, want %v", created, want)
	}

	if len(pub.events) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.events))
	}
	if got := pub.events[0].Description; got != "bulk created 2 registrars" {
		t.Errorf("description: got %q, want %q", got, "bulk created 2 registrars")
	}
	payload, ok := pub.events[0].Data.(*entities.RegistrarLifecycleEvent)
	if !ok {
		t.Fatalf("expected payload of type *RegistrarLifecycleEvent, got %T", pub.events[0].Data)
	}
	if len(payload.ClientIDs) != 2 || payload.ClientIDs[0] != want[0] || payload.ClientIDs[1] != want[1] {
		t.Errorf("ClientIDs: got %v, want %v", payload.ClientIDs, want)
	}
}

// mustAddress builds a minimal valid address for test fixtures.
func mustAddress(t *testing.T) *entities.Address {
	t.Helper()
	a, err := entities.NewAddress("Test City", "US")
	if err != nil {
		t.Fatalf("unexpected error building address: %v", err)
	}
	return a
}

// TestRegistrarService_SetStatus_NoOpIsSilent verifies that setting a registrar's
// status to the value it already holds does not touch the repository or emit a
// lifecycle event. This is what keeps idempotent sync runs (e.g. the special
// reserved registrars re-forced to "ok") from spamming the event feed.
func TestRegistrarService_SetStatus_NoOpIsSilent(t *testing.T) {
	ctx := context.Background()
	clid := "9995-pdt-1"

	rar := &entities.Registrar{
		ClID:   entities.ClIDType(clid),
		Name:   "Pre-Delegation Testing",
		Status: entities.RegistrarStatusOK,
	}

	repo := &MockRegistrarRepository{
		Registrars: map[string]*entities.Registrar{clid: rar},
	}
	pub := &countingPublisher{}
	service := NewRegistrarService(repo, pub)

	// Set the status to the value it already has (case-insensitively).
	if err := service.SetStatus(ctx, clid, "OK"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.UpdateCalled {
		t.Errorf("expected no repository Update for a no-op status change")
	}
	if pub.published != 0 {
		t.Errorf("expected no events published for a no-op status change, got %d", pub.published)
	}
}

// TestRegistrarService_SetStatus_RealChangeIsApplied verifies that a genuine
// status change still writes and publishes exactly one event.
func TestRegistrarService_SetStatus_RealChangeIsApplied(t *testing.T) {
	ctx := context.Background()
	clid := "test-registrar"

	rar := &entities.Registrar{
		ClID:   entities.ClIDType(clid),
		Name:   "Test Registrar",
		Status: entities.RegistrarStatusOK,
	}

	repo := &MockRegistrarRepository{
		Registrars: map[string]*entities.Registrar{clid: rar},
	}
	pub := &countingPublisher{}
	service := NewRegistrarService(repo, pub)

	if err := service.SetStatus(ctx, clid, entities.RegistrarStatusReadonly); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.UpdateCalled {
		t.Errorf("expected repository Update to be called for a real status change")
	}
	if pub.published != 1 {
		t.Errorf("expected exactly 1 event published for a real status change, got %d", pub.published)
	}
	if repo.Registrars[clid].Status != entities.RegistrarStatusReadonly {
		t.Errorf("expected status readonly, got %q", repo.Registrars[clid].Status)
	}
}

// TestRegistrarService_Update_KeepsTMCHTestedAt: a profile update neither
// clears nor sets the registrar's TMCH testing marker.
func TestRegistrarService_Update_KeepsTMCHTestedAt(t *testing.T) {
	ctx := context.Background()
	tested := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	later := tested.AddDate(0, 1, 0)
	for name, tt := range map[string]struct{ stored, sent, want *time.Time }{
		"an update that leaves it out keeps it":       {stored: &tested, sent: nil, want: &tested},
		"an update that carries another keeps it":     {stored: &tested, sent: &later, want: &tested},
		"an update cannot mark an untested registrar": {stored: nil, sent: &later, want: nil},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{
				"test-registrar": {ClID: "test-registrar", Name: "Test Registrar", TMCHTestedAt: tt.stored},
			}}
			updated, err := NewRegistrarService(repo, &noopPublisher{}).Update(ctx, &entities.Registrar{ClID: "test-registrar", Name: "Renamed", TMCHTestedAt: tt.sent})
			if err != nil {
				t.Fatalf("unexpected error during update: %v", err)
			}
			switch {
			case tt.want == nil && updated.TMCHTestedAt != nil:
				t.Errorf("expected no marker, got %v", updated.TMCHTestedAt)
			case tt.want != nil && (updated.TMCHTestedAt == nil || !updated.TMCHTestedAt.Equal(*tt.want)):
				t.Errorf("expected %v, got %v", tt.want, updated.TMCHTestedAt)
			}
			if updated.Name != "Renamed" {
				t.Errorf("the update itself was lost: %s", updated.Name)
			}
		})
	}
}

// TestRegistrarService_SetTMCHTested: the marker is set, moved and cleared
// through its own command, each change is one write and one event, and
// what is already stored is neither.
func TestRegistrarService_SetTMCHTested(t *testing.T) {
	ctx := context.Background()
	clid := "test-registrar"
	repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{clid: {ClID: entities.ClIDType(clid), Name: "Test Registrar"}}}
	pub := &countingPublisher{}
	service := NewRegistrarService(repo, pub)
	tested := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Second)

	// Clearing what is not set changes nothing.
	rar, err := service.SetTMCHTested(ctx, clid, nil)
	if err != nil || rar.TMCHTested() || repo.TMCHTestedAtSet != 0 || pub.published != 0 {
		t.Fatalf("clearing an untested registrar: err %v, tested %v, writes %d, events %d", err, rar.TMCHTested(), repo.TMCHTestedAtSet, pub.published)
	}

	rar, err = service.SetTMCHTested(ctx, clid, &tested)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !rar.TMCHTested() || !rar.TMCHTestedAt.Equal(tested) || pub.published != 1 {
		t.Fatalf("expected the date stored and one event, got %v and %d", rar.TMCHTestedAt, pub.published)
	}

	// The same date again is neither a write nor an event.
	if _, err = service.SetTMCHTested(ctx, clid, &tested); err != nil || repo.TMCHTestedAtSet != 1 || pub.published != 1 {
		t.Fatalf("the same date again: err %v, writes %d, events %d", err, repo.TMCHTestedAtSet, pub.published)
	}

	// Nor is the same date written more finely than it is kept.
	finer := tested.Add(123456789 * time.Nanosecond)
	if _, err = service.SetTMCHTested(ctx, clid, &finer); err != nil || repo.TMCHTestedAtSet != 1 || pub.published != 1 {
		t.Fatalf("the same date with nanoseconds: err %v, writes %d, events %d", err, repo.TMCHTestedAtSet, pub.published)
	}

	// A date still to come is refused and leaves the stored one.
	future := time.Now().Add(time.Hour)
	if _, err = service.SetTMCHTested(ctx, clid, &future); !errors.Is(err, entities.ErrInvalidTMCHTestedAt) {
		t.Fatalf("expected ErrInvalidTMCHTestedAt, got %v", err)
	}
	if got := repo.Registrars[clid].TMCHTestedAt; got == nil || !got.Equal(tested) {
		t.Fatalf("a refused date changed the stored one: %v", got)
	}

	rar, err = service.SetTMCHTested(ctx, clid, nil)
	if err != nil || rar.TMCHTested() || pub.published != 2 {
		t.Fatalf("clearing: err %v, tested %v, events %d", err, rar.TMCHTested(), pub.published)
	}
	// The date is written on its own, never with a whole-registrar save.
	if repo.UpdateCalled || repo.TMCHTestedAtSet != 2 {
		t.Fatalf("expected two writes of the date alone, got %d and a registrar save: %v", repo.TMCHTestedAtSet, repo.UpdateCalled)
	}
}

// TestRegistrarService_SetConnection: the connection state moves through
// its own command, each change is one write and one event, the state the
// registrar is already in is neither, and a profile update does not move it.
func TestRegistrarService_SetConnection(t *testing.T) {
	ctx := context.Background()
	clid := "test-registrar"
	stored, err := entities.NewRegistrar(clid, "Test Registrar", "abuse@registrar.example", 0, [2]*entities.RegistrarPostalInfo{
		{Type: "int", Address: &entities.Address{City: "Amsterdam", CountryCode: "NL"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{clid: stored}}
	pub := &countingPublisher{}
	service := NewRegistrarService(repo, pub)

	// A new registrar is provisioned; setting that again changes nothing.
	rar, err := service.SetConnection(ctx, clid, entities.RegistrarConnectionProvisioned)
	if err != nil || rar.Connection != entities.RegistrarConnectionProvisioned || repo.ConnectionSet != 0 || pub.published != 0 {
		t.Fatalf("the same state again: err %v, state %q, writes %d, events %d", err, rar.Connection, repo.ConnectionSet, pub.published)
	}

	rar, err = service.SetConnection(ctx, clid, entities.RegistrarConnectionConnected)
	if err != nil || !rar.IsConnected() || repo.ConnectionSet != 1 || pub.published != 1 {
		t.Fatalf("connecting: err %v, state %q, writes %d, events %d", err, rar.Connection, repo.ConnectionSet, pub.published)
	}

	// A state that is not one of the three is refused and nothing is written.
	if _, err = service.SetConnection(ctx, clid, "live"); !errors.Is(err, entities.ErrInvalidRegistrarConnection) {
		t.Fatalf("expected ErrInvalidRegistrarConnection, got %v", err)
	}
	if repo.ConnectionSet != 1 || pub.published != 1 || !repo.Registrars[clid].IsConnected() {
		t.Fatalf("a refused state wrote something: writes %d, events %d", repo.ConnectionSet, pub.published)
	}

	// A profile update that says provisioned leaves the registrar connected.
	profile := repo.Registrars[clid].DeepCopy()
	profile.Name = "Renamed"
	profile.Connection = entities.RegistrarConnectionProvisioned
	updated, err := service.Update(ctx, &profile)
	if err != nil || !updated.IsConnected() || updated.Name != "Renamed" {
		t.Fatalf("a profile update: err %v, state %q, name %q", err, updated.Connection, updated.Name)
	}

	if _, err = service.SetConnection(ctx, "no-such-registrar", entities.RegistrarConnectionConnected); !errors.Is(err, entities.ErrRegistrarNotFound) {
		t.Fatalf("expected ErrRegistrarNotFound, got %v", err)
	}
}

// fakeDirectory is the IANA registrar list as ProvisionFromDirectory reads it.
type fakeDirectory struct {
	repositories.IANARegistrarRepository
	entries map[int]*entities.IANARegistrar
}

func (d *fakeDirectory) GetByGurID(_ context.Context, gurID int) (*entities.IANARegistrar, error) {
	if e, ok := d.entries[gurID]; ok {
		return e, nil
	}
	return nil, entities.ErrDirectoryRegistrarNotFound
}

// TestRegistrarService_ProvisionFromDirectory: a registrar is made from its
// directory entry once, provisioned, with one event; asking again returns
// it untouched; and what is not a registrar in the directory is refused.
func TestRegistrarService_ProvisionFromDirectory(t *testing.T) {
	ctx := context.Background()
	directory := &fakeDirectory{entries: map[int]*entities.IANARegistrar{
		292:  {GurID: 292, Name: "MarkMonitor Inc.", Status: entities.IANARegistrarStatusAccredited, RdapURL: "https://rdap.markmonitor.com/rdap/"},
		293:  {GurID: 293, Name: "MarkMonitor Inc.", Status: entities.IANARegistrarStatusAccredited, RdapURL: "not a url"},
		381:  {GurID: 381, Name: "Gone Registrar LLC", Status: entities.IANARegistrarStatusTerminated},
		9999: {GurID: 9999, Name: "Reserved", Status: entities.IANARegistrarStatusReserved},
	}}
	repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{}}
	pub := &countingPublisher{}
	service := NewRegistrarService(repo, pub, WithRegistrarDirectory(directory))
	cmd := func(gurID int) *commands.ProvisionRegistrarCommand {
		return &commands.ProvisionRegistrarCommand{GurID: gurID, Email: "abuse@registrar.example", PostalInfo: [2]*entities.RegistrarPostalInfo{
			{Type: "int", Address: &entities.Address{City: "Amsterdam", CountryCode: "NL"}},
		}}
	}

	rar, created, err := service.ProvisionFromDirectory(ctx, cmd(292))
	if err != nil || !created {
		t.Fatalf("provisioning: created %v, err %v", created, err)
	}
	if rar.ClID != "292-markmonitor" || rar.Name != "MarkMonitor Inc." || rar.GurID != 292 ||
		rar.Status != entities.RegistrarStatusOK || rar.IANAStatus != entities.IANARegistrarStatusAccredited ||
		rar.Connection != entities.RegistrarConnectionProvisioned || rar.RdapBaseURL != "https://rdap.markmonitor.com/rdap/" {
		t.Fatalf("the registrar is not what the directory says: %+v", rar)
	}
	if pub.published != 1 {
		t.Fatalf("expected one event, got %d", pub.published)
	}

	// Again, with other details: the registrar that exists is returned as it is.
	again := cmd(292)
	again.Email, again.Connection = "other@registrar.example", "onboarding"
	rar, created, err = service.ProvisionFromDirectory(ctx, again)
	if err != nil || created || rar.Email != "abuse@registrar.example" || rar.Connection != entities.RegistrarConnectionProvisioned || pub.published != 1 || len(repo.Registrars) != 1 {
		t.Fatalf("provisioning again: created %v, err %v, registrar %+v, events %d", created, err, rar, pub.published)
	}

	// A second registrar under a name already held is told apart by its ID,
	// straight into onboarding; a malformed RDAP URL is left out.
	second := cmd(293)
	second.Connection = "onboarding"
	rar, created, err = service.ProvisionFromDirectory(ctx, second)
	if err != nil || !created || rar.Name != "MarkMonitor Inc. (IANA 293)" || rar.Connection != entities.RegistrarConnectionOnboarding || rar.RdapBaseURL != "" {
		t.Fatalf("a second holder of a name: created %v, err %v, registrar %+v", created, err, rar)
	}

	// A terminated registrar is a sponsor of record that may not transact.
	rar, created, err = service.ProvisionFromDirectory(ctx, cmd(381))
	if err != nil || !created || rar.Status != entities.RegistrarStatusTerminated || rar.IANAStatus != entities.IANARegistrarStatusTerminated {
		t.Fatalf("a terminated registrar: created %v, err %v, registrar %+v", created, err, rar)
	}

	before, events := len(repo.Registrars), pub.published
	if _, _, err = service.ProvisionFromDirectory(ctx, cmd(123456)); !errors.Is(err, entities.ErrDirectoryRegistrarNotFound) {
		t.Fatalf("expected ErrDirectoryRegistrarNotFound, got %v", err)
	}
	if _, _, err = service.ProvisionFromDirectory(ctx, cmd(9999)); !errors.Is(err, entities.ErrDirectoryRegistrarReserved) {
		t.Fatalf("expected ErrDirectoryRegistrarReserved, got %v", err)
	}
	connected := cmd(381)
	connected.Connection = "connected"
	if _, _, err = service.ProvisionFromDirectory(ctx, connected); !errors.Is(err, entities.ErrProvisionedConnected) || !errors.Is(err, entities.ErrInvalidRegistrar) {
		t.Fatalf("expected ErrProvisionedConnected, got %v", err)
	}
	noEmail := cmd(293)
	noEmail.GurID, noEmail.Email = 381, ""
	directory.entries[500] = &entities.IANARegistrar{GurID: 500, Name: "No Email Ltd", Status: entities.IANARegistrarStatusAccredited}
	noEmail.GurID = 500
	if _, _, err = service.ProvisionFromDirectory(ctx, noEmail); !errors.Is(err, entities.ErrInvalidRegistrar) {
		t.Fatalf("expected ErrInvalidRegistrar, got %v", err)
	}
	if len(repo.Registrars) != before || pub.published != events {
		t.Fatalf("a refusal wrote something: registrars %d (was %d), events %d (was %d)", len(repo.Registrars), before, pub.published, events)
	}

	// Without a directory nothing is provisioned.
	if _, _, err = NewRegistrarService(repo, pub).ProvisionFromDirectory(ctx, cmd(292)); err == nil {
		t.Fatal("expected an error without a directory")
	}
}

// holdReleaser records the registrars whose auto-renew hold was released.
type holdReleaser struct {
	released []string
	err      error
}

func (h *holdReleaser) Release(_ context.Context, clid string) error {
	h.released = append(h.released, clid)
	return h.err
}

// Connecting a registrar releases the auto-renew hold it may have from the
// time it was not connected (ADR 0028, decision 5); no other state does.
func TestRegistrarService_SetConnectionReleasesAutoRenewHold(t *testing.T) {
	ctx := context.Background()
	clid := "test-registrar"
	stored, err := entities.NewRegistrar(clid, "Test Registrar", "abuse@registrar.example", 0, [2]*entities.RegistrarPostalInfo{
		{Type: "int", Address: &entities.Address{City: "Amsterdam", CountryCode: "NL"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	repo := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{clid: stored}}
	holds := &holdReleaser{}
	service := NewRegistrarService(repo, &countingPublisher{}, WithAutoRenewHolds(holds))

	if _, err := service.SetConnection(ctx, clid, entities.RegistrarConnectionOnboarding); err != nil || len(holds.released) != 0 {
		t.Fatalf("onboarding releases nothing: err %v, released %v", err, holds.released)
	}
	if _, err := service.SetConnection(ctx, clid, entities.RegistrarConnectionConnected); err != nil || len(holds.released) != 1 {
		t.Fatalf("connecting releases the hold: err %v, released %v", err, holds.released)
	}
	// Repeated, it releases again: a call retried after a failure heals.
	if _, err := service.SetConnection(ctx, clid, entities.RegistrarConnectionConnected); err != nil || len(holds.released) != 2 {
		t.Fatalf("connecting again: err %v, released %v", err, holds.released)
	}

	// A release that fails leaves the registrar as it was.
	stored2, _ := entities.NewRegistrar("other-registrar", "Other Registrar", "abuse@other.example", 0, [2]*entities.RegistrarPostalInfo{
		{Type: "int", Address: &entities.Address{City: "Amsterdam", CountryCode: "NL"}},
	})
	repo.Registrars["other-registrar"] = stored2
	holds.err = errors.New("db down")
	writes := repo.ConnectionSet
	if _, err := service.SetConnection(ctx, "other-registrar", entities.RegistrarConnectionConnected); err == nil || repo.ConnectionSet != writes {
		t.Fatalf("a failed release: err %v, writes %d (was %d)", err, repo.ConnectionSet, writes)
	}
}
