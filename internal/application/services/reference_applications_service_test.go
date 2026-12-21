package services

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeApplicationsStore keeps the uploaded applications in memory, replaced
// whole as the real table is.
type fakeApplicationsStore struct {
	applications     *entities.GTLDApplicationSet
	failApplications error
	replaced         int
}

func (r *fakeApplicationsStore) applicationsStatus() *entities.ReferenceSetStatus {
	if r.applications == nil {
		return nil
	}
	st := r.applications.Status()
	return &st
}

func (r *fakeApplicationsStore) ReplaceGTLDApplications(_ context.Context, set *entities.GTLDApplicationSet) error {
	if r.failApplications != nil {
		return r.failApplications
	}
	r.applications = set
	r.replaced++
	return nil
}

func (r *fakeApplicationsStore) ListGTLDApplications(_ context.Context, name string) ([]entities.GTLDApplication, error) {
	out := []entities.GTLDApplication{}
	if r.applications == nil {
		return out, nil
	}
	for _, a := range r.applications.Applications {
		if a.Name == name {
			out = append(out, a)
		}
	}
	return out, nil
}

func applicationsExport(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("../../infrastructure/reference/testdata/gtld-applications.csv")
	require.NoError(t, err)
	return body
}

// newUploadService is the service as the admin API builds it: with the
// real parser, so these tests run the export through it.
func newUploadService(repo *fakeReferenceRepo) *ReferenceService {
	svc := NewReferenceService(repo, &fakeReferenceFetcher{}, WithGTLDApplicationsParser(reference.ParseGTLDApplicationsCSV))
	svc.now = func() time.Time { return referenceNow }
	return svc
}

func TestReferenceService_UploadGTLDApplications(t *testing.T) {
	ctx := context.Background()
	const source = entities.ReferenceSourceICANNGTLDApplications

	t.Run("the export is stored and counted", func(t *testing.T) {
		repo := &fakeReferenceRepo{}
		result, err := newUploadService(repo).UploadGTLDApplications(ctx, "gtld-applications-2026-12-20T22-30-36-991Z.csv", applicationsExport(t))
		require.NoError(t, err)
		assert.Equal(t, source, result.Source)
		assert.Equal(t, 29, result.Stored)
		assert.Zero(t, result.Rejected)
		assert.NotNil(t, result.Problems, "no problems is an empty list")
		require.NotNil(t, result.Status)
		assert.Equal(t, referenceNow, result.Status.FetchedAt, "the upload time is the source's age")
		assert.Equal(t, referenceNow, result.Status.GeneratedAt)
		assert.Equal(t, "upload:gtld-applications-2026-12-20T22-30-36-991Z.csv", result.Status.URL)
		require.NotNil(t, repo.applications)
		assert.Len(t, repo.applications.Applications, 29)
	})

	t.Run("rejected rows are counted and described", func(t *testing.T) {
		repo := &fakeReferenceRepo{}
		body := append(applicationsExport(t), []byte("not,an,application\r\n")...)
		result, err := newUploadService(repo).UploadGTLDApplications(ctx, "x.csv", body)
		require.NoError(t, err)
		assert.Equal(t, 29, result.Stored)
		assert.Equal(t, 1, result.Rejected)
		require.Len(t, result.Problems, 1)
		assert.Contains(t, result.Problems[0], "line 33")
		assert.Equal(t, 1, result.Status.Rejected)
	})

	t.Run("a refused file leaves what is stored as it was", func(t *testing.T) {
		repo := &fakeReferenceRepo{}
		svc := newUploadService(repo)
		_, err := svc.UploadGTLDApplications(ctx, "good.csv", applicationsExport(t))
		require.NoError(t, err)
		refused := map[string]struct {
			body []byte
			want error
		}{
			"empty":          {nil, entities.ErrReferenceUploadNoHeader},
			"not the export": {[]byte("name,operator\ncom,VeriSign\n"), entities.ErrReferenceUploadNoHeader},
			"columns gone":   {[]byte("Priority,Primary String\n,abion\n"), entities.ErrReferenceUploadColumnsMissing},
			"no rows":        {applicationsExport(t)[:len(applicationsExport(t))-len(applicationsRows(t))], entities.ErrReferenceUploadEmpty},
			"too large":      {make([]byte, entities.GTLDApplicationsUploadMax+1), entities.ErrReferenceUploadLarge},
		}
		for name, tc := range refused {
			_, err := svc.UploadGTLDApplications(ctx, "bad.csv", tc.body)
			require.ErrorIs(t, err, tc.want, name)
		}
		assert.Equal(t, 1, repo.replaced, "nothing was written by a refused upload")
		assert.Len(t, repo.applications.Applications, 29)
		assert.Equal(t, "upload:good.csv", repo.applications.Status().URL)
	})

	t.Run("the size is checked before the file is read", func(t *testing.T) {
		parsed := false
		svc := NewReferenceService(&fakeReferenceRepo{}, nil, WithGTLDApplicationsParser(func([]byte, string, time.Time) (*entities.GTLDApplicationSet, error) {
			parsed = true
			return nil, errors.New("unreachable")
		}))
		_, err := svc.UploadGTLDApplications(ctx, "big.csv", make([]byte, entities.GTLDApplicationsUploadMax+1))
		require.ErrorIs(t, err, entities.ErrReferenceUploadLarge)
		assert.False(t, parsed)
	})

	t.Run("a failed store is an error", func(t *testing.T) {
		repo := &fakeReferenceRepo{}
		repo.failApplications = errors.New("disk full")
		_, err := newUploadService(repo).UploadGTLDApplications(ctx, "x.csv", applicationsExport(t))
		assert.ErrorContains(t, err, "disk full")
	})

	t.Run("a process with no parser takes no upload", func(t *testing.T) {
		repo := &fakeReferenceRepo{}
		_, err := newReferenceService(repo, &fakeReferenceFetcher{}).UploadGTLDApplications(ctx, "x.csv", applicationsExport(t))
		require.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
		assert.Nil(t, repo.applications)
	})
}

// applicationsRows is the fixture after its header row.
func applicationsRows(t *testing.T) []byte {
	t.Helper()
	body := applicationsExport(t)
	const header = "Location,Region\r\n"
	for i := 0; i+len(header) <= len(body); i++ {
		if string(body[i:i+len(header)]) == header {
			return body[i+len(header):]
		}
	}
	t.Fatal("the fixture has no header")
	return nil
}

func TestReferenceService_UploadedSource_StatusRefreshAndLookup(t *testing.T) {
	ctx := context.Background()
	const source = entities.ReferenceSourceICANNGTLDApplications
	find := func(statuses []entities.ReferenceSourceStatus) entities.ReferenceSourceStatus {
		for _, st := range statuses {
			if st.Source == source {
				return st
			}
		}
		t.Fatal("the uploaded source is not listed")
		return entities.ReferenceSourceStatus{}
	}

	repo := &fakeReferenceRepo{}
	// No fetcher: every fetched source is disabled, and the upload is not.
	svc := NewReferenceService(repo, nil, WithGTLDApplicationsParser(reference.ParseGTLDApplicationsCSV))
	svc.now = func() time.Time { return referenceNow }

	statuses, err := svc.Status(ctx)
	require.NoError(t, err)
	st := find(statuses)
	assert.True(t, st.Uploaded, "the source is marked as uploaded, not fetched")
	assert.True(t, st.Enabled, "there is nothing to turn off: it makes no request")
	assert.Nil(t, st.Stored, "never uploaded")
	for _, other := range statuses {
		if other.Source != source {
			assert.False(t, other.Uploaded, other.Source)
		}
	}

	ref, err := svc.LookupTLD(ctx, "mcp")
	require.NoError(t, err)
	assert.Nil(t, ref.GTLDApplications, "not known yet, as opposed to nobody applied")
	assert.Nil(t, ref.ICANNGTLDApplications)

	_, err = svc.UploadGTLDApplications(ctx, "export.csv", applicationsExport(t))
	require.NoError(t, err)

	statuses, err = svc.Status(ctx)
	require.NoError(t, err)
	st = find(statuses)
	require.NotNil(t, st.Stored)
	assert.Equal(t, 29, st.Stored.Entries)
	assert.Equal(t, referenceNow, st.Stored.FetchedAt)

	t.Run("a refresh never fetches it", func(t *testing.T) {
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		var outcome *queries.ReferenceSourceRefresh
		for i := range result.Sources {
			if result.Sources[i].Source == source {
				outcome = &result.Sources[i]
			}
		}
		require.NotNil(t, outcome)
		assert.Equal(t, queries.ReferenceUploaded, outcome.Outcome)
		require.NotNil(t, outcome.Status, "with what is stored")
		assert.Equal(t, 29, outcome.Status.Entries)
		assert.Equal(t, 1, repo.replaced, "and never replaces it")
		assert.Zero(t, result.Failed())
	})

	t.Run("a string's applications, every status, beside the upload they came from", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, ".MCP")
		require.NoError(t, err)
		require.Len(t, ref.GTLDApplications, 5)
		statuses := map[string]int{}
		for _, a := range ref.GTLDApplications {
			statuses[a.Status]++
		}
		assert.Equal(t, map[string]int{"Active": 4, "Withdrawn": 1}, statuses)
		require.NotNil(t, ref.ICANNGTLDApplications)
		assert.Equal(t, "upload:export.csv", ref.ICANNGTLDApplications.URL)
		assert.Nil(t, ref.GTLDContract, "applied for, not contracted")
		assert.Empty(t, ref.SuggestedType, "an application suggests no TLD type")
	})

	t.Run("an IDN asked for in Unicode", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "官网")
		require.NoError(t, err)
		assert.Equal(t, "xn--kbt444f", ref.Name)
		assert.Len(t, ref.GTLDApplications, 3)
	})

	t.Run("a string nobody applied for", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.NotNil(t, ref.GTLDApplications, "uploaded, and nobody applied: an empty list, not null")
		assert.Empty(t, ref.GTLDApplications)
		assert.NotNil(t, ref.ICANNGTLDApplications)
	})
}
