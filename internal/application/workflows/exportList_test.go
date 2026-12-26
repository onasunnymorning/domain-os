package workflows

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type ExportListWorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *ExportListWorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
	s.env.RegisterWorkflow(ExportList)
	// The real activity struct, so the names the workflow calls are checked
	// against methods that exist; every call is mocked.
	s.env.RegisterActivity(activities.NewExportActivitiesWithService(nil))
}

func TestExportListWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(ExportListWorkflowTestSuite))
}

func (s *ExportListWorkflowTestSuite) Test_TypeNameIsTheFunctionName() {
	s.Equal("ExportList", ExportListTypeName, "the API starts the workflow by this name")
	s.Equal("export-e-1", ExportListWorkflowID("e-1"))
}

func (s *ExportListWorkflowTestSuite) Test_Completed() {
	s.env.OnActivity("RunExport", mock.Anything, mock.Anything, "e-1").Return(queries.ExportWritten{Rows: 123456}, nil).Once()

	s.env.ExecuteWorkflow(ExportList, ExportListParams{ExportID: "e-1"})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())

	var result ExportListResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Equal("e-1", result.ExportID)
	s.Equal("completed", result.Outcome)
	s.Equal(int64(123456), result.Rows)
	s.False(result.CompletedAt.IsZero())
	s.env.AssertNotCalled(s.T(), "FailExport", mock.Anything, mock.Anything, mock.Anything)
}

func (s *ExportListWorkflowTestSuite) Test_AFailedExportIsMarkedFailed() {
	s.env.OnActivity("RunExport", mock.Anything, mock.Anything, "e-1").
		Return(queries.ExportWritten{}, temporal.NewNonRetryableApplicationError("export e-1: too many rows", "ExportRefused", errors.New("too many rows"))).Once()
	s.env.OnActivity("FailExport", mock.Anything, "e-1", mock.MatchedBy(func(reason string) bool {
		return reason != ""
	})).Return(nil).Once()

	s.env.ExecuteWorkflow(ExportList, ExportListParams{ExportID: "e-1"})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().Error(s.env.GetWorkflowError(), "the run shows as failed in Temporal too")
	s.env.AssertExpectations(s.T())
}
