package services

import (
	"context"
	"fmt"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/api/frankfurter"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

var (
	ErrRetrievingFXRates = fmt.Errorf("error retrieving FX rates")
)

// FXRatesSource fetches the latest exchange rates for a base currency.
// Implemented by frankfurter.Client; abstracted for testability.
type FXRatesSource interface {
	GetLatestRates(ctx context.Context, base string, quotes []string) ([]frankfurter.Rate, error)
}

// SyncService refreshes the FX rates. It is what is left of the service
// that also synced the IANA registrar list and the Specification 5 labels:
// those are reference sources now (interfaces.ReferenceService).
//
// TODO(#ISSUE): rename it to an FX service and move PUT /sync/fx/:currency.
type SyncService struct {
	FXRepository repositories.FXRepository
	fxRates      FXRatesSource
}

// NewSyncService returns a new SyncService backed by the Frankfurter API for FX rates.
func NewSyncService(fxRepository repositories.FXRepository) *SyncService {
	return &SyncService{FXRepository: fxRepository, fxRates: frankfurter.NewClient()}
}

// SetFXRatesSource overrides the FX rates source (used in tests).
func (s *SyncService) SetFXRatesSource(src FXRatesSource) {
	s.fxRates = src
}

// RefreshFXRates atomically replaces all FX rates for the given base currency
// using the Frankfurter API (https://frankfurter.dev/) as the source.
func (s *SyncService) RefreshFXRates(ctx context.Context, baseCurrency string) error {
	rates, err := s.fxRates.GetLatestRates(ctx, baseCurrency, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRetrievingFXRates, err)
	}

	fxs, err := frankfurterRatesToFX(rates)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRetrievingFXRates, err)
	}

	// Replace the existing rates for this base currency with the new list
	return s.FXRepository.UpdateAll(ctx, fxs)
}

// frankfurterRatesToFX converts Frankfurter API rates to FX database records.
func frankfurterRatesToFX(rates []frankfurter.Rate) ([]*postgres.FX, error) {
	fxs := make([]*postgres.FX, 0, len(rates))
	for _, r := range rates {
		date, err := r.ParsedDate()
		if err != nil {
			return nil, fmt.Errorf("invalid rate date %q for %s/%s: %w", r.Date, r.Base, r.Quote, err)
		}
		fxs = append(fxs, &postgres.FX{
			Date:   date,
			Base:   r.Base,
			Target: r.Quote,
			Rate:   r.Rate,
		})
	}
	return fxs, nil
}
