package workflows

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"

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

func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_Success() {
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(queries.ReferenceRefreshResult{Sources: []queries.ReferenceSourceRefresh{
		{Source: "icann-gtlds", Outcome: queries.ReferenceRefreshed},
		{Source: "iana-root", Outcome: queries.ReferenceUnchanged},
		{Source: "public-suffix", Outcome: queries.ReferenceDisabled},
	}}, nil)

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())

	var result RefreshReferenceDataResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(1, result.Refreshed)
	s.Equal(0, result.Failed)
	s.Len(result.Sources, 3)
	s.Contains(result.Notes, "1 of 3 sources refreshed")
}

func (s *RefreshReferenceDataWorkflowTestSuite) Test_RefreshReferenceData_ActivityFails() {
	s.env.OnActivity("RefreshReferenceData", mock.Anything, mock.Anything).Return(queries.ReferenceRefreshResult{}, errors.New("icann-gtlds: 503 Service Unavailable"))

	s.env.ExecuteWorkflow(RefreshReferenceData, RefreshReferenceDataParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err)
	s.Contains(err.Error(), "503 Service Unavailable")
}

func TestRefreshReferenceDataWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(RefreshReferenceDataWorkflowTestSuite))
}
