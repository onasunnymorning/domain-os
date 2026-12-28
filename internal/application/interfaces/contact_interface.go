package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type ContactService interface {
	CreateContact(ctx context.Context, c *commands.CreateContactCommand) (*entities.Contact, error)
	GetContactByID(ctx context.Context, id string) (*entities.Contact, error)
	UpdateContact(ctx context.Context, c *entities.Contact) (*entities.Contact, error)
	DeleteContactByID(ctx context.Context, id string) error
	ListContacts(ctx context.Context, params queries.ListItemsQuery) ([]*entities.ContactListItem, string, error)
	// CountMatching counts the contacts a filter matches, as far as it is
	// worth counting (entities.ContactCountCap).
	CountMatching(ctx context.Context, filter queries.ListContactsFilter) (queries.ContactCount, error)
	// ContactUsage says where a contact is used.
	ContactUsage(ctx context.Context, id string) (*entities.ContactUsage, error)
	BulkCreate(ctx context.Context, cmds []*commands.CreateContactCommand) error
}
