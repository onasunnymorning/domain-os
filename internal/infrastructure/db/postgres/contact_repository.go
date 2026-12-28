package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"gorm.io/gorm"
)

// ContactRepository implements the ContactRepository interface
type ContactRepository struct {
	db         *gorm.DB
	repository entities.RepositoryID
}

// NewContactRepository creates a new ContactRepository.
// The repository stores a ROID's number only; it reads it back with
// repository, the installation's repository ID (ADR 0017).
func NewContactRepository(db *gorm.DB, repository entities.RepositoryID) *ContactRepository {
	return &ContactRepository{db: db, repository: repository}
}

// CreateContact creates a new contact
func (r *ContactRepository) CreateContact(ctx context.Context, c *entities.Contact) (*entities.Contact, error) {
	dbContact := ToDBContact(c)

	err := r.db.WithContext(ctx).Create(dbContact).Error
	if err != nil {
		var perr *pgconn.PgError
		if errors.As(err, &perr) && perr.Code == "23505" {
			return nil, errors.Join(entities.ErrContactAlreadyExists, err)
		}
		return nil, err
	}

	return FromDBContact(dbContact, r.repository), nil
}

// BulkCreate creates multiple contacts at once
func (r *ContactRepository) BulkCreate(ctx context.Context, contacts []*entities.Contact) error {
	// convert entities to db entities
	dbContacts := make([]*Contact, len(contacts))
	for i, c := range contacts {
		dbContacts[i] = ToDBContact(c)
	}

	return r.db.WithContext(ctx).Create(dbContacts).Error
}

// GetContactByID retrieves a contact from the database by its ID
func (r *ContactRepository) GetContactByID(ctx context.Context, id string) (*entities.Contact, error) {
	dbContact := &Contact{}
	err := r.db.WithContext(ctx).Where("id = ?", id).First(dbContact).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrContactNotFound
		}
		return nil, err
	}

	return FromDBContact(dbContact, r.repository), nil
}

// UpdateContact updates a contact in the database
func (r *ContactRepository) UpdateContact(ctx context.Context, c *entities.Contact) (*entities.Contact, error) {
	dbContact := ToDBContact(c)

	err := r.db.WithContext(ctx).Save(dbContact).Error
	if err != nil {
		return nil, err
	}

	return FromDBContact(dbContact, r.repository), nil
}

// UpdateContactIfUnchanged saves the contact and returns it as stored.
//
// c.UpdatedAt is the version the caller read: the contact is written only if
// the stored contact still has it, so two commands that read the same
// contact cannot each overwrite the other's change; the second is
// ErrContactChanged, to be read and checked again. A contact deleted since
// it was read is ErrContactNotFound, never written back.
func (r *ContactRepository) UpdateContactIfUnchanged(ctx context.Context, c *entities.Contact) (*entities.Contact, error) {
	read := c.UpdatedAt
	dbContact := ToDBContact(c)
	dbContact.UpdatedAt = time.Now().UTC()
	stored := &Contact{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := written(updateIfAt(tx.Model(&Contact{}).Where("id = ?", dbContact.ID), read).
			Select("*").Omit("id", "ro_id", "created_at", "DomsWhereRegistrant", "DomsWhereAdmin", "DomsWhereTech", "DomsWhereBilling").
			Updates(dbContact)); err != nil {
			return err
		}
		// Read back in the transaction, which holds the row: the result is
		// this update, not a later one.
		return tx.Where("id = ?", dbContact.ID).First(stored).Error
	})
	switch {
	case errors.Is(err, errNotWritten):
		return nil, r.notWritten(ctx, dbContact.ID, entities.ErrContactChanged)
	case err != nil:
		return nil, err
	}
	return FromDBContact(stored, r.repository), nil
}

// DeleteContactIfUnchanged deletes the contact if it is still the one read:
// the same ROID, sponsor and version. The ID alone could name a contact
// deleted and created again by another registrar since it was read.
func (r *ContactRepository) DeleteContactIfUnchanged(ctx context.Context, c *entities.Contact) error {
	roid, err := c.RoID.Int64()
	if err != nil {
		return err
	}
	q := r.db.WithContext(ctx).Where("id = ? AND ro_id = ? AND cl_id = ?", c.ID.String(), roid, c.ClID.String())
	if err := written(updateIfAt(q, c.UpdatedAt).Delete(&Contact{})); err != nil {
		if errors.Is(err, errNotWritten) {
			return r.notWritten(ctx, c.ID.String(), entities.ErrContactChanged)
		}
		return err
	}
	return nil
}

// notWritten says why a conditional write matched no row: the contact is
// gone (ErrContactNotFound), or else changed (changed).
func (r *ContactRepository) notWritten(ctx context.Context, id string, changed error) error {
	var n int64
	if err := r.db.WithContext(ctx).Model(&Contact{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return entities.ErrContactNotFound
	}
	return changed
}

// CountContactLinks counts the domains that use the contact, in any role.
func (r *ContactRepository) CountContactLinks(ctx context.Context, id string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&Domain{}).
		Where("registrant_id = ? OR admin_id = ? OR tech_id = ? OR billing_id = ?", id, id, id, id).Count(&n).Error
	if err != nil {
		return 0, err
	}
	// An open launch application names contacts too (ADR 0024 §3): the
	// domain it may become needs them, so they count as links until the
	// application is final.
	var apps int64
	err = r.db.WithContext(ctx).Model(&LaunchApplicationRecord{}).
		Where("status IN ?", []string{string(entities.ApplicationStatusPendingValidation), string(entities.ApplicationStatusPendingAllocation)}).
		Where("registrant_id = ? OR admin_id = ? OR tech_id = ? OR billing_id = ?", id, id, id, id).Count(&apps).Error
	return n + apps, err
}

// DeleteContactByID deletes a contact from the database
func (r *ContactRepository) DeleteContactByID(ctx context.Context, id string) error {
	err := r.db.WithContext(ctx).Where("id = ?", id).Delete(&Contact{}).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.Join(entities.ErrContactNotFound, err)
		}
		return err
	}
	return nil
}

func getInt64RoidFromContactRoidString(roidString string) (int64, error) {
	// If the cursor is empty, we don't need to paginate, this is not an error
	if roidString == "" {
		return 0, nil
	}
	roid := entities.RoidType(roidString)
	if validationErr := roid.Validate(); validationErr != nil {
		return 0, validationErr
	}
	if roid.ObjectIdentifier() != entities.CONTACT_ROID_ID {
		return 0, entities.ErrInvalidRoid
	}
	return roid.Int64()
}
