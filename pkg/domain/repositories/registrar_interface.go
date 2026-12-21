package repositories

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/stretchr/testify/mock"
)

// RegistrarRepository is the interface for the registrar repository
type RegistrarRepository interface {
	GetByClID(ctx context.Context, clid string, preloadTLDs bool) (*entities.Registrar, error)
	GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error)
	Create(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error)
	// BulkCreate inserts the registrars and returns the ClIDs that were actually
	// inserted. Rows that violate a unique constraint (e.g. a name that is already
	// taken) are skipped without error, so the result can be shorter than the input.
	BulkCreate(ctx context.Context, cmds []*entities.Registrar) ([]string, error)
	// Update writes the registrar's profile and status. It never writes
	// TMCHTestedAt or Connection, whatever rar carries: each has one
	// writer (SetTMCHTestedAt, SetConnection), so a profile save that read
	// the registrar before one of them changed cannot put the old value
	// back.
	Update(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error)
	// SetTMCHTestedAt writes when the registrar completed TMCH integration
	// testing (nil: it has not) and nothing else of the registrar, and
	// returns the registrar as stored. An unknown registrar is
	// entities.ErrRegistrarNotFound.
	SetTMCHTestedAt(ctx context.Context, clid string, testedAt *time.Time) (*entities.Registrar, error)
	// SetConnection writes the registrar's connection state (ADR 0028) and
	// nothing else of the registrar, and returns the registrar as stored.
	// An unknown registrar is entities.ErrRegistrarNotFound; a state that
	// is not one of the three is entities.ErrInvalidRegistrarConnection.
	SetConnection(ctx context.Context, clid string, connection entities.RegistrarConnection) (*entities.Registrar, error)
	// NameTaken reports whether a registrar already has name as its name
	// or its nickname, both of which are unique.
	NameTaken(ctx context.Context, name string) (bool, error)
	Delete(ctx context.Context, clid string) error
	List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error)
	Count(ctx context.Context) (int64, error)
	IsRegistrarAccreditedForTLD(ctx context.Context, tldName, rarClID string) (bool, error)
}

// MockRegistrarRepository is the mock implementation of the RegistrarRepository
type MockRegistrarRepository struct {
	mock.Mock
}

// GetByClID retrieves a registrar by its clid
func (m *MockRegistrarRepository) GetByClID(ctx context.Context, clid string, preloadTLDs bool) (*entities.Registrar, error) {
	args := m.Called(ctx, clid, preloadTLDs)
	return args.Get(0).(*entities.Registrar), args.Error(1)
}

// GetByGurID retrieves a registrar by its gurid
func (m *MockRegistrarRepository) GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error) {
	args := m.Called(ctx, gurID)
	return args.Get(0).(*entities.Registrar), args.Error(1)
}

// Create creates a new registrar
func (m *MockRegistrarRepository) Create(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	args := m.Called(ctx, rar)
	return args.Get(0).(*entities.Registrar), args.Error(1)
}

// BulkCreate creates multiple registrars
func (m *MockRegistrarRepository) BulkCreate(ctx context.Context, cmds []*entities.Registrar) ([]string, error) {
	args := m.Called(ctx, cmds)
	inserted, _ := args.Get(0).([]string)
	return inserted, args.Error(1)
}

// Update updates a registrar
func (m *MockRegistrarRepository) Update(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	args := m.Called(ctx, rar)
	return args.Get(0).(*entities.Registrar), args.Error(1)
}

// SetTMCHTestedAt sets or clears a registrar's TMCH test date
func (m *MockRegistrarRepository) SetTMCHTestedAt(ctx context.Context, clid string, testedAt *time.Time) (*entities.Registrar, error) {
	args := m.Called(ctx, clid, testedAt)
	rar, _ := args.Get(0).(*entities.Registrar)
	return rar, args.Error(1)
}

// SetConnection sets a registrar's connection state
func (m *MockRegistrarRepository) SetConnection(ctx context.Context, clid string, connection entities.RegistrarConnection) (*entities.Registrar, error) {
	args := m.Called(ctx, clid, connection)
	rar, _ := args.Get(0).(*entities.Registrar)
	return rar, args.Error(1)
}

// NameTaken reports whether a registrar holds the name
func (m *MockRegistrarRepository) NameTaken(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

// Delete deletes a registrar by its clid
func (m *MockRegistrarRepository) Delete(ctx context.Context, clid string) error {
	args := m.Called(ctx, clid)
	return args.Error(0)
}

// List lists all registrars
func (m *MockRegistrarRepository) List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error) {
	args := m.Called(ctx, params)
	return args.Get(0).([]*entities.RegistrarListItem), "", args.Error(1)
}

// Count counts the number of registrars
func (m *MockRegistrarRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

// IsRegistrarAccreditedForTLD checks if a registrar is accredited for a tld
func (m *MockRegistrarRepository) IsRegistrarAccreditedForTLD(ctx context.Context, clid, tld string) (bool, error) {
	args := m.Called(ctx, clid, tld)
	return args.Bool(0), args.Error(1)
}
