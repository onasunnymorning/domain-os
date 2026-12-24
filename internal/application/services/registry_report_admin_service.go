package services

import (
	"context"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// RegistryReportAdminService implements
// interfaces.RegistryReportAdminService over the report repository. It
// decides nothing: which version may be withdrawn, and what is published
// in its place, is the domain's and the repository's (ADR 0029 decision 4).
type RegistryReportAdminService struct {
	repo repositories.RegistryReportRepository
	now  func() time.Time
}

var _ interfaces.RegistryReportAdminService = (*RegistryReportAdminService)(nil)

// NewRegistryReportAdminService builds the service; now may be nil for the
// machine's clock.
func NewRegistryReportAdminService(repo repositories.RegistryReportRepository, now func() time.Time) *RegistryReportAdminService {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &RegistryReportAdminService{repo: repo, now: now}
}

// Series implements interfaces.RegistryReportAdminService.
func (s *RegistryReportAdminService) Series(ctx context.Context) ([]entities.RegistryReportSeries, error) {
	return s.repo.Series(ctx)
}

// Coverage implements interfaces.RegistryReportAdminService. The name is
// checked here: the repository lists every TLD when it is given none.
func (s *RegistryReportAdminService) Coverage(ctx context.Context, tld string) ([]entities.RegistryReportCoverage, error) {
	name, err := entities.NormalizeReferenceTLDName(strings.TrimSpace(tld))
	if err != nil {
		return nil, err
	}
	return s.repo.Coverage(ctx, []string{name})
}

// File implements interfaces.RegistryReportAdminService.
func (s *RegistryReportAdminService) File(ctx context.Context, fileID int64) (*entities.RegistryReportFileDetail, error) {
	return s.repo.Detail(ctx, fileID)
}

// Original implements interfaces.RegistryReportAdminService.
func (s *RegistryReportAdminService) Original(ctx context.Context, fileID int64) (*entities.RegistryReportFile, []byte, error) {
	file, err := s.repo.Version(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	body, err := s.repo.Original(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	return file, body, nil
}

// Withdraw implements interfaces.RegistryReportAdminService.
func (s *RegistryReportAdminService) Withdraw(ctx context.Context, fileID int64) (*entities.RegistryReportWithdrawn, error) {
	return s.repo.Withdraw(ctx, fileID, s.now())
}
