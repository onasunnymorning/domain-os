package workflows

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type RefreshReferenceDataWorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *RefreshReferenceDataWorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
	s.env.RegisterWorkflow(RefreshReferenceData)
	// The real activity struct, so the string name the workflow uses is
	// checked against a method that exists; every call is mocked.
	s.env.RegisterActivity(activities.NewReferenceActivitiesWithService(nil))
}

func files() queries.ReferenceRefreshResult {
	return queries.ReferenceRefreshResult{Sources: []queries.ReferenceSourceRefresh{
		{Source: "icann-gtlds", Outcome: queries.ReferenceRefreshed},
		{Source: "iana-tlds", Outcome: queries.ReferenceUnchanged},
		{Source: "iana-rdap-bootstrap", Outcome: queries.ReferenceDisabled},
		{Source: "iana-rdap", Outcome: queries.ReferenceDeferred},
	}}
}

func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_Success() {
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(files(), nil)
	s.env.OnActivity("RefreshRootRDAP", mock.Anything, mock.Anything).Return(queries.ReferenceSourceRefresh{Source: "iana-rdap", Outcome: queries.ReferenceRefreshed, Fetched: 1434, Missed: 1}, nil)

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())

	var result RefreshReferenceDataResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(2, result.Refreshed)
	s.Equal(0, result.Failed)
	s.Require().Len(result.Sources, 4, "the walk's outcome takes the place of the deferred one")
	s.Equal(queries.ReferenceRefreshed, result.Sources[3].Outcome)
	s.Contains(result.Notes, "iana-rdap: 1434 records fetched, 1 TLDs got none")
	s.Contains(result.Notes, "2 of 4 sources refreshed")
}

func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_NothingDue() {
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(files(), nil)
	s.env.OnActivity("RefreshRootRDAP", mock.Anything, mock.Anything).Return(queries.ReferenceSourceRefresh{Source: "iana-rdap", Outcome: queries.ReferenceUnchanged}, nil)

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().NoError(s.env.GetWorkflowError())
	var result RefreshReferenceDataResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(1, result.Refreshed)
	s.Equal(queries.ReferenceUnchanged, result.Sources[3].Outcome)
	s.Equal([]string{"1 of 4 sources refreshed"}, result.Notes, "a walk with nothing to ask for says nothing")
}

func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_FilesFail_TheWalkStillRuns() {
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(queries.ReferenceRefreshResult{}, errors.New("icann-gtlds: 503 Service Unavailable"))
	s.env.OnActivity("RefreshRootRDAP", mock.Anything, mock.Anything).Return(queries.ReferenceSourceRefresh{Source: "iana-rdap", Outcome: queries.ReferenceRefreshed, Fetched: 3}, nil).Once()

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err, "the run still fails, so the failure is seen")
	s.Contains(err.Error(), "503 Service Unavailable")
	s.env.AssertExpectations(s.T())
}

func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_WalkFails() {
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(files(), nil)
	s.env.OnActivity("RefreshRootRDAP", mock.Anything, mock.Anything).Return(queries.ReferenceSourceRefresh{}, errors.New("5 TLDs in a row got no record"))

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err)
	s.Contains(err.Error(), "in a row")
}

// A run that started before the walk existed replays as it ran: no walk,
// and it ends when the first activity has.
func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_RunFromBeforeTheWalk() {
	s.env.OnGetVersion("walk-iana-rdap", workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(files(), nil)

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError(), "RefreshRootRDAP is not mocked: calling it would fail the run")
	var result RefreshReferenceDataResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(1, result.Refreshed)
	s.Equal([]string{"1 of 4 sources refreshed"}, result.Notes)
}

// The Public Suffix List rides the first activity. On a run that finds it
// already asked today it comes back skipped, which is neither a refresh nor
// a failure.
func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_PublicSuffixListSkipped() {
	sources := files()
	sources.Sources = append(sources.Sources,
		queries.ReferenceSourceRefresh{Source: "icann-gtld-applications", Outcome: queries.ReferenceUploaded},
		queries.ReferenceSourceRefresh{Source: "public-suffix-list", Outcome: queries.ReferenceSkipped})
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(sources, nil).Once()
	s.env.OnActivity("RefreshRootRDAP", mock.Anything, mock.Anything).Return(queries.ReferenceSourceRefresh{Source: "iana-rdap", Outcome: queries.ReferenceUnchanged}, nil).Once()

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())
	var result RefreshReferenceDataResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Require().Len(result.Sources, 6)
	s.Equal("public-suffix-list", result.Sources[5].Source)
	s.Equal(queries.ReferenceSkipped, result.Sources[5].Outcome)
	s.Equal(1, result.Refreshed)
	s.Equal(0, result.Failed)
	s.Equal([]string{"1 of 6 sources refreshed"}, result.Notes)
	s.env.AssertExpectations(s.T())
}

// The list is one more source of the first activity, so the workflow makes
// the same two activity calls it made before the list existed: a run in
// flight when the worker is upgraded replays with no new command.
func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_PublicSuffixListAddsNoActivity() {
	sources := files()
	sources.Sources = append(sources.Sources, queries.ReferenceSourceRefresh{Source: "public-suffix-list", Outcome: queries.ReferenceRefreshed})
	var called []string
	s.env.SetOnActivityStartedListener(func(info *activity.Info, _ context.Context, _ converter.EncodedValues) {
		called = append(called, info.ActivityType.Name)
	})
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(sources, nil)
	s.env.OnActivity("RefreshRootRDAP", mock.Anything, mock.Anything).Return(queries.ReferenceSourceRefresh{Source: "iana-rdap", Outcome: queries.ReferenceUnchanged}, nil)

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().NoError(s.env.GetWorkflowError())
	s.Equal([]string{"RefreshReferenceData", "RefreshRootRDAP"}, called)
	var result RefreshReferenceDataResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(2, result.Refreshed)
}

func TestRefreshReferenceDataWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(RefreshReferenceDataWorkflowTestSuite))
}
