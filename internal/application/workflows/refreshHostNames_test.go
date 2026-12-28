package workflows

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

type RefreshHostNamesWorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *RefreshHostNamesWorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
	s.env.RegisterWorkflow(RefreshHostNames)
	// The real activity struct, so the string name the workflow uses is
	// checked against a method that exists; every call is mocked.
	s.env.RegisterActivity(activities.NewHostNameActivitiesWithService(nil))
}

func (s *RefreshHostNamesWorkflowTestSuite) Test_RefreshHostNames_Success() {
	s.env.OnActivity("CountHostNames", mock.Anything, mock.Anything).Return(entities.HostNameCount{Names: 5000, Changed: 12, Removed: 3}, nil)

	s.env.ExecuteWorkflow(RefreshHostNames, RefreshHostNamesParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())

	var result RefreshHostNamesResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal(int64(5000), result.Names)
	s.Equal(int64(12), result.Changed)
	s.Equal(int64(3), result.Removed)
	s.Contains(result.Notes, "5000 host names counted: 12 changed, 3 removed")
}

func (s *RefreshHostNamesWorkflowTestSuite) Test_RefreshHostNames_ActivityFails() {
	s.env.OnActivity("CountHostNames", mock.Anything, mock.Anything).Return(entities.HostNameCount{}, errors.New("the host search took too long"))

	s.env.ExecuteWorkflow(RefreshHostNames, RefreshHostNamesParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err)
	s.Contains(err.Error(), "took too long")
}

func TestRefreshHostNamesWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(RefreshHostNamesWorkflowTestSuite))
}
