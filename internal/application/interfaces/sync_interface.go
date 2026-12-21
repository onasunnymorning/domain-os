package interfaces

import "context"

// SyncService refreshes the FX rates. The IANA registrar list and the
// Specification 5 labels it also synced are reference sources now
// (ReferenceService).
//
// TODO(#ISSUE): rename it to an FX service and move PUT /sync/fx/:currency.
type SyncService interface {
	RefreshFXRates(ctx context.Context, baseCurrency string) error
}
