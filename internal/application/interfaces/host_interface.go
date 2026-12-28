package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// HostService is the interface for the HostService
type HostService interface {
	// CreateHost creates a new host including its optional addresses
	CreateHost(ctx context.Context, h *commands.CreateHostCommand) (*entities.Host, error)
	GetHostByRoID(ctx context.Context, roidString string) (*entities.Host, error)
	// GetHostByNameAndClID gets a host by its name and clid
	GetHostByNameAndClID(ctx context.Context, name, clid string) (*entities.Host, error)
	DeleteHostByRoID(ctx context.Context, roidString string) error
	// ListHosts reads one page of the hosts list (ADR 0034).
	ListHosts(ctx context.Context, params queries.ListItemsQuery) ([]*entities.HostListItem, string, error)
	AddHostAddress(ctx context.Context, roidString, ip string) (*entities.Host, error)
	RemoveHostAddress(ctx context.Context, roidString, ip string) (*entities.Host, error)
	// BulkCreate creates multiple hosts in a single transaction. If addresses are provided, they will be created as well
	// Should one of the hosts fail to be created, the operation fails and no hosts are created, the error will be returned
	BulkCreate(ctx context.Context, cmds []*commands.CreateHostCommand) error
	// CountMatching counts the hosts a filter matches, as far as it is
	// worth counting (entities.HostCountCap).
	CountMatching(ctx context.Context, filter queries.ListHostsFilter) (queries.HostCount, error)
	// HostUsage says where a host is used.
	HostUsage(ctx context.Context, roidString string) (*entities.HostUsage, error)
}

// HostNameService reads the figures kept per host name (ADR 0034): how
// many registrars hold a host of a name and how many domains use them.
type HostNameService interface {
	// ListHostNames reads one page of the host names list and says when
	// the figures were last counted.
	ListHostNames(ctx context.Context, filter queries.ListHostNamesFilter, pageSize int, cursor string) (*queries.HostNamePage, error)
	// GetHostName reads the figures kept for one name, or
	// entities.ErrHostNameNotCounted.
	GetHostName(ctx context.Context, name string) (*entities.HostNameUsage, error)
	// CountAll counts every host name, a range at a time, and records the
	// pass. It starts where from left off (the zero value for the start).
	// progress, when not nil, is called after each range.
	CountAll(ctx context.Context, from queries.HostNameProgress, progress func(queries.HostNameProgress)) (entities.HostNameCount, error)
}
