package interfaces

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// RegistrarService is the interface for the registrar service
type RegistrarService interface {
	GetByClID(ctx context.Context, clid string, preloadTLDs bool) (*entities.Registrar, error)
	GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error)
	Create(ctx context.Context, rar *commands.CreateRegistrarCommand) (*entities.Registrar, error)
	// BulkCreate creates the registrars and returns the ClIDs that were actually
	// inserted, which can be fewer than requested when a row collides on a unique
	// constraint (such as a name that is already taken).
	BulkCreate(ctx context.Context, rars []*commands.CreateRegistrarCommand) ([]string, error)
	Update(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error)
	Delete(ctx context.Context, clid string) error
	List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error)
	Count(ctx context.Context) (int64, error)
	SetStatus(ctx context.Context, clid string, status entities.RegistrarStatus) error
	SetIANAStatus(ctx context.Context, clid string, status entities.IANARegistrarStatus) error
	// SetTMCHTested records when the registrar completed TMCH integration
	// testing (ADR 0026), or with nil that it has not, and returns the
	// registrar as stored. A date still to come is
	// entities.ErrInvalidTMCHTestedAt.
	SetTMCHTested(ctx context.Context, clid string, testedAt *time.Time) (*entities.Registrar, error)
	// SetConnection moves the registrar to another connection state (ADR
	// 0028) and returns it as stored. An unknown registrar is
	// entities.ErrRegistrarNotFound; a state that is not one of the three
	// is entities.ErrInvalidRegistrarConnection.
	SetConnection(ctx context.Context, clid string, connection entities.RegistrarConnection) (*entities.Registrar, error)
	// ProvisionFromDirectory makes the registrar with the command's IANA
	// ID exist, from its entry in the directory (ADR 0028), and reports
	// whether it created it: one that exists already is returned
	// untouched. An ID not in the directory is
	// entities.ErrDirectoryRegistrarNotFound, a reserved one
	// entities.ErrDirectoryRegistrarReserved, and details that do not
	// make a valid registrar entities.ErrInvalidRegistrar.
	ProvisionFromDirectory(ctx context.Context, cmd *commands.ProvisionRegistrarCommand) (*entities.Registrar, bool, error)
}
