package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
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
