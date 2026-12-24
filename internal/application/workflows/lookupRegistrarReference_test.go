package workflows

import (
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type LookupRegistrarReferenceWorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *LookupRegistrarReferenceWorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
	s.env.RegisterWorkflow(LookupRegistrarReference)
	// The real activity struct, so the string name the workflow uses is
	// checked against a method that exists; every call is mocked.
	s.env.RegisterActivity(activities.NewReferenceActivitiesWithService(nil))
}

func TestLookupRegistrarReferenceWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(LookupRegistrarReferenceWorkflowTestSuite))
}

func (s *LookupRegistrarReferenceWorkflowTestSuite) Test_Refreshed() {
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	lookup := &entities.RegistrarLookup{GurID: 81, Domain: "gandi.net", LookedUpAt: at, Answers: []entities.RegistrarLookupAnswer{
		{Source: entities.RegistrarLookupRegistryRDAP, Outcome: entities.RegistrarLookupAnswered, Verified: true, FetchedAt: at, Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net"}},
		{Source: entities.RegistrarLookupRegistrarRDAP, Outcome: entities.RegistrarLookupFailed, Detail: "timeout"},
		{Source: entities.RegistrarLookupRegistryWHOIS, Outcome: entities.RegistrarLookupAnswered, FetchedAt: at, Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", City: "Paris"}},
	}}
	s.env.OnActivity("LookupRegistrar", mock.Anything, mock.Anything, 81, true).
		Return(queries.RegistrarLookupRefresh{GurID: 81, Outcome: queries.ReferenceRefreshed, Lookup: lookup}, nil).Once()

	s.env.ExecuteWorkflow(LookupRegistrarReference, LookupRegistrarReferenceParams{GurID: 81, Force: true})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())

	var result LookupRegistrarReferenceResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(81, result.GurID)
	s.Equal(queries.ReferenceRefreshed, result.Outcome)
	s.Equal([]LookupRegistrarReferenceAnswer{
		{Source: entities.RegistrarLookupRegistryRDAP, Outcome: entities.RegistrarLookupAnswered, Verified: true},
		{Source: entities.RegistrarLookupRegistrarRDAP, Outcome: entities.RegistrarLookupFailed, Detail: "timeout"},
		{Source: entities.RegistrarLookupRegistryWHOIS, Outcome: entities.RegistrarLookupAnswered},
	}, result.Answers, "what each service did, and none of what it said")
	s.Contains(result.Notes, "2 of 3 services answered about the registrar")
	s.False(result.CompletedAt.IsZero())
}

func (s *LookupRegistrarReferenceWorkflowTestSuite) Test_SkippedAndDisabled() {
	due := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	s.env.OnActivity("LookupRegistrar", mock.Anything, mock.Anything, 81, false).
		Return(queries.RegistrarLookupRefresh{GurID: 81, Outcome: queries.ReferenceSkipped, DueAt: &due}, nil).Once()
	s.env.ExecuteWorkflow(LookupRegistrarReference, LookupRegistrarReferenceParams{GurID: 81})
	s.Require().NoError(s.env.GetWorkflowError())
	var result LookupRegistrarReferenceResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(queries.ReferenceSkipped, result.Outcome)
	s.Require().NotNil(result.DueAt)
	s.True(due.Equal(*result.DueAt))
	s.Empty(result.Answers)
	s.Contains(result.Notes, "The stored lookup is not due yet; nothing was asked")
}

func (s *LookupRegistrarReferenceWorkflowTestSuite) Test_UnknownRegistrarIsNotRetried() {
	calls := 0
	s.env.OnActivity("LookupRegistrar", mock.Anything, mock.Anything, 4242, false).
		Return(queries.RegistrarLookupRefresh{GurID: 4242, Outcome: queries.ReferenceFailed},
			temporal.NewNonRetryableApplicationError("look up registrar 4242", "RegistrarLookupRefused", entities.ErrReferenceRegistrarUnknown)).
		Run(func(mock.Arguments) { calls++ })
	s.env.ExecuteWorkflow(LookupRegistrarReference, LookupRegistrarReferenceParams{GurID: 4242})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().Error(s.env.GetWorkflowError())
	s.Equal(1, calls)
}

func (s *LookupRegistrarReferenceWorkflowTestSuite) Test_StoreFailureIsRetried() {
	calls := 0
	s.env.OnActivity("LookupRegistrar", mock.Anything, mock.Anything, 81, false).
		Return(queries.RegistrarLookupRefresh{GurID: 81, Outcome: queries.ReferenceFailed}, errors.New("the database is away")).
		Run(func(mock.Arguments) { calls++ })
	s.env.ExecuteWorkflow(LookupRegistrarReference, LookupRegistrarReferenceParams{GurID: 81})
	s.Require().Error(s.env.GetWorkflowError())
	s.Equal(3, calls)
}

func TestLookupRegistrarReferenceWorkflowID(t *testing.T) {
	if got := LookupRegistrarReferenceWorkflowID(81); got != "lookup-registrar-81" {
		t.Fatalf("got %q", got)
	}
}

// The API registers no workflows and starts this one by name, so the name
// must be the one the worker registers the function under: its own.
func TestLookupRegistrarReferenceTypeName(t *testing.T) {
	name := runtime.FuncForPC(reflect.ValueOf(LookupRegistrarReference).Pointer()).Name()
	assert.Equal(t, LookupRegistrarReferenceTypeName, name[strings.LastIndex(name, ".")+1:])
}
