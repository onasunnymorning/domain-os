package interfaces

import "context"

// SyncService is a service for synchronizing data from external sources and storing it in the database
// SyncService defines the SyncService interface
type SyncService interface {
	// RefreshSpec5Labels fetches the Spec 5 labels and replaces the stored
	// ones. A fetched list that is empty or much shorter than the stored
	// one is refused with entities.ErrReferenceShrunk and nothing changes;
	// allowShrink lets a shorter, non-empty list through.
	RefreshSpec5Labels(ctx context.Context, allowShrink bool) error
	// RefreshIANARegistrars does the same for the IANA registrar list.
	RefreshIANARegistrars(ctx context.Context, allowShrink bool) error
	RefreshFXRates(ctx context.Context, baseCurrency string) error
}
