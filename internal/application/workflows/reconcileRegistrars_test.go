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

type ReconcileRegistrarsWorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
}

func (s *ReconcileRegistrarsWorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
	s.env.RegisterWorkflow(ReconcileRegistrars)
	// The real activity struct, so the string name the workflow uses is
	// checked against a method that exists; every call is mocked.
	s.env.RegisterActivity(activities.NewDirectoryActivitiesWithServices(nil, nil))
}

func (s *ReconcileRegistrarsWorkflowTestSuite) Test_Success() {
	s.env.OnActivity("ReconcileRegistrars", mock.Anything, mock.Anything).Return(queries.RegistrarReconcileResult{
		DirectoryRefreshed: true, DirectoryEntries: 4500, Registrars: 12, Unchanged: 10,
		StatusChanges: []queries.RegistrarIANAStatusChange{{ClID: "381-gone", From: "Accredited", To: "Terminated"}},
		NameProposals: []queries.RegistrarNameProposal{{ClID: "292-markmonitor", GurID: 292, Current: "Mark Monitor", Proposed: "MarkMonitor Inc."}},
		Terminations:  []queries.RegistrarTermination{{ClID: "381-gone", GurID: 381, CaseID: 7, Domains: 123, Opened: true}},
	}, nil)

	s.env.ExecuteWorkflow(ReconcileRegistrars, ReconcileRegistrarsParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())

	var result ReconcileRegistrarsResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Len(result.Reconcile.Terminations, 1)
	s.Contains(result.Notes, "12 registrars compared with 4500 directory entries: 1 IANA status changes, 1 name proposals, 1 terminations, 0 not in the directory")
	s.Len(result.Notes, 2, "a termination adds the line that says nothing was locked")
}

func (s *ReconcileRegistrarsWorkflowTestSuite) Test_SourceOff() {
	s.env.OnActivity("ReconcileRegistrars", mock.Anything, mock.Anything).Return(queries.RegistrarReconcileResult{
		DirectoryNote: "the IANA registrar source is turned off; compared against the stored directory", Registrars: 2, Unchanged: 2,
	}, nil)

	s.env.ExecuteWorkflow(ReconcileRegistrars, ReconcileRegistrarsParams{})
	s.Require().NoError(s.env.GetWorkflowError())
	var result ReconcileRegistrarsResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	s.Contains(result.Notes[0], "turned off")
}

func (s *ReconcileRegistrarsWorkflowTestSuite) Test_ActivityFails() {
	s.env.OnActivity("ReconcileRegistrars", mock.Anything, mock.Anything).Return(queries.RegistrarReconcileResult{}, errors.New("registrar-ids.xml: 503"))

	s.env.ExecuteWorkflow(ReconcileRegistrars, ReconcileRegistrarsParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err)
	s.Contains(err.Error(), "503")
}

func TestReconcileRegistrarsWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(ReconcileRegistrarsWorkflowTestSuite))
}
