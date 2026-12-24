package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// fakeReportAdminRepository records what the admin service asks it.
type fakeReportAdminRepository struct {
	repositories.RegistryReportRepository
	coverageFor [][]string
	withdrawnAt time.Time
	file        entities.RegistryReportFile
	versionErr  error
	originals   int
}

func (r *fakeReportAdminRepository) Coverage(_ context.Context, tlds []string) ([]entities.RegistryReportCoverage, error) {
	r.coverageFor = append(r.coverageFor, tlds)
	return []entities.RegistryReportCoverage{}, nil
}

func (r *fakeReportAdminRepository) Withdraw(_ context.Context, fileID int64, at time.Time) (*entities.RegistryReportWithdrawn, error) {
	r.withdrawnAt = at
	return &entities.RegistryReportWithdrawn{File: entities.RegistryReportFile{ID: fileID}}, nil
}

func (r *fakeReportAdminRepository) Version(context.Context, int64) (*entities.RegistryReportFile, error) {
	if r.versionErr != nil {
		return nil, r.versionErr
	}
	return &r.file, nil
}

func (r *fakeReportAdminRepository) Original(context.Context, int64) ([]byte, error) {
	r.originals++
	return []byte("bytes"), nil
}

func TestRegistryReportAdminService(t *testing.T) {
	ctx := context.Background()
	repo := &fakeReportAdminRepository{file: entities.RegistryReportFile{ID: 7, TLD: "accountant"}}
	svc := NewRegistryReportAdminService(repo, reportServiceClock)

	// One TLD, normalised. A name that is not a TLD never reaches the
	// repository, which lists every TLD when it is given none.
	_, err := svc.Coverage(ctx, " .Accountant ")
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"accountant"}}, repo.coverageFor)
	for _, name := range []string{"", " ", "a.b", "../x"} {
		_, err := svc.Coverage(ctx, name)
		assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid, name)
	}
	assert.Len(t, repo.coverageFor, 1)

	withdrawn, err := svc.Withdraw(ctx, 7)
	require.NoError(t, err)
	assert.EqualValues(t, 7, withdrawn.File.ID)
	assert.Equal(t, reportServiceNow, repo.withdrawnAt, "the withdrawal is timed by the service's clock")

	file, body, err := svc.Original(ctx, 7)
	require.NoError(t, err)
	assert.Equal(t, "accountant", file.TLD)
	assert.Equal(t, []byte("bytes"), body)

	// A version that is not stored has no bytes to read.
	repo.versionErr = entities.ErrRegistryReportFileNotFound
	_, _, err = svc.Original(ctx, 8)
	assert.ErrorIs(t, err, entities.ErrRegistryReportFileNotFound)
	assert.Equal(t, 1, repo.originals)
}
