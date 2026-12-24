package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// walkingReference is a reference service whose walk deals with the names
// it is given, after the cursor, and can fail part-way.
type walkingReference struct {
	interfaces.ReferenceService
	names  []string
	failAt string
	afters []string
}

func (w *walkingReference) RefreshRootRDAP(_ context.Context, after string, progress func(string)) (*queries.ReferenceSourceRefresh, error) {
	w.afters = append(w.afters, after)
	r := &queries.ReferenceSourceRefresh{Source: entities.ReferenceSourceIANARDAP}
	for _, name := range w.names {
		if name <= after {
			continue
		}
		if name == w.failAt {
			w.failAt = ""
			r.Outcome = queries.ReferenceFailed
			return r, errors.New("the service stopped answering")
		}
		r.Fetched++
		progress(name)
	}
	r.Outcome = queries.ReferenceRefreshed
	return r, nil
}

func TestReferenceActivities_RefreshRootRDAP(t *testing.T) {
	t.Run("the walk's outcome is the activity's result", func(t *testing.T) {
		svc := &walkingReference{names: []string{"be", "com", "nl"}}
		var suite testsuite.WorkflowTestSuite
		env := suite.NewTestActivityEnvironment()
		env.RegisterActivity(NewReferenceActivitiesWithService(svc))
		var beats []string
		env.SetOnActivityHeartbeatListener(func(_ *activity.Info, details converter.EncodedValues) {
			var name string
			if details.Get(&name) == nil {
				beats = append(beats, name)
			}
		})
		val, err := env.ExecuteActivity("RefreshRootRDAP", "wf-1")
		require.NoError(t, err)
		var result queries.ReferenceSourceRefresh
		require.NoError(t, val.Get(&result))
		assert.Equal(t, queries.ReferenceRefreshed, result.Outcome)
		assert.Equal(t, 3, result.Fetched)
		assert.Equal(t, []string{""}, svc.afters, "a first attempt starts at the beginning")
		// The SDK throttles heartbeats, so only the first is sure to be seen.
		require.NotEmpty(t, beats, "it heartbeats with the TLD it has dealt with")
		assert.Equal(t, "be", beats[0])
	})

	t.Run("a retry resumes after the TLD the heartbeat named", func(t *testing.T) {
		svc := &walkingReference{names: []string{"be", "com", "nl"}}
		var suite testsuite.WorkflowTestSuite
		env := suite.NewTestActivityEnvironment()
		env.RegisterActivity(NewReferenceActivitiesWithService(svc))
		env.SetHeartbeatDetails("com")
		val, err := env.ExecuteActivity("RefreshRootRDAP", "wf-1")
		require.NoError(t, err)
		var result queries.ReferenceSourceRefresh
		require.NoError(t, val.Get(&result))
		assert.Equal(t, []string{"com"}, svc.afters)
		assert.Equal(t, 1, result.Fetched, "only what came after it")
	})

	t.Run("a walk that could not go on is an error, so Temporal retries", func(t *testing.T) {
		svc := &walkingReference{names: []string{"be", "com", "nl"}, failAt: "com"}
		var suite testsuite.WorkflowTestSuite
		env := suite.NewTestActivityEnvironment()
		env.RegisterActivity(NewReferenceActivitiesWithService(svc))
		_, err := env.ExecuteActivity("RefreshRootRDAP", "wf-1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "stopped answering")
	})

	t.Run("outside Temporal it walks from the start, without heartbeats", func(t *testing.T) {
		svc := &walkingReference{}
		result, err := NewReferenceActivitiesWithService(svc).RefreshRootRDAP(context.Background(), "manual")
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, result.Outcome)
	})
}

// lookingReference is a reference service whose registrar lookup returns
// what it is told to.
type lookingReference struct {
	interfaces.ReferenceService
	result *queries.RegistrarLookupRefresh
	err    error
	gurID  int
	force  bool
}

func (l *lookingReference) RefreshRegistrarLookup(_ context.Context, gurID int, force bool) (*queries.RegistrarLookupRefresh, error) {
	l.gurID, l.force = gurID, force
	return l.result, l.err
}

func TestReferenceActivities_LookupRegistrar(t *testing.T) {
	ctx := context.Background()
	svc := &lookingReference{result: &queries.RegistrarLookupRefresh{GurID: 81, Outcome: queries.ReferenceRefreshed}}
	acts := NewReferenceActivitiesWithService(svc)

	result, err := acts.LookupRegistrar(ctx, "wf", 81, true)
	require.NoError(t, err)
	assert.Equal(t, queries.ReferenceRefreshed, result.Outcome)
	assert.Equal(t, 81, svc.gurID)
	assert.True(t, svc.force)

	for _, refusal := range []error{entities.ErrReferenceRegistrarUnknown, entities.ErrReferenceEntryInvalid} {
		svc.result, svc.err = nil, refusal
		result, err = acts.LookupRegistrar(ctx, "wf", 4242, false)
		var appErr *temporal.ApplicationError
		require.ErrorAs(t, err, &appErr)
		assert.True(t, appErr.NonRetryable(), "asking again cannot make it succeed")
		assert.ErrorIs(t, err, refusal)
		assert.Equal(t, queries.ReferenceFailed, result.Outcome)
		assert.Equal(t, 4242, result.GurID)
	}

	svc.err = errors.New("the database is away")
	_, err = acts.LookupRegistrar(ctx, "wf", 81, false)
	var appErr *temporal.ApplicationError
	assert.False(t, errors.As(err, &appErr), "a store failure is retried")
	assert.ErrorContains(t, err, "look up registrar 81")
}
