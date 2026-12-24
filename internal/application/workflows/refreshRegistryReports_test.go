package workflows

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/onasunnymorning/domain-os/internal/application/activities"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type RefreshRegistryReportsWorkflowTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
	env *testsuite.TestWorkflowEnvironment
	// asked lists the reports the fetch activity was called for, in order.
	asked []string
}

func (s *RefreshRegistryReportsWorkflowTestSuite) SetupTest() {
	s.env = s.NewTestWorkflowEnvironment()
	s.env.RegisterWorkflow(RefreshRegistryReports)
	// The real activity struct, so the string names the workflow uses are
	// checked against methods that exist; every call is mocked.
	s.env.RegisterActivity(activities.NewRegistryReportActivitiesWithService(nil))
	s.asked = nil
}

var (
	reportsJuly = entities.ReportMonth{Year: 2026, Month: time.July}
	reportsAug  = entities.ReportMonth{Year: 2026, Month: time.August}
	reportsSept = entities.ReportMonth{Year: 2026, Month: time.September}
)

func demoPlan() queries.RegistryReportPlan {
	return queries.RegistryReportPlan{Enabled: true, Reports: []entities.RegistryReportRef{
		{TLD: "accountant", Month: reportsJuly}, {TLD: "accountant", Month: reportsAug},
		{TLD: "accountants", Month: reportsJuly}, {TLD: "accountants", Month: reportsAug},
	}}
}

// fetches answers the fetch activity from a table of outcomes by report;
// a report not in it is published as version 1.
func (s *RefreshRegistryReportsWorkflowTestSuite) fetches(outcomes map[string]queries.RegistryReportRefresh, failures map[string]error) {
	s.env.OnActivity("FetchRegistryReport", mock.Anything, mock.Anything, mock.Anything).Return(
		func(_ context.Context, _ string, ref entities.RegistryReportRef) (queries.RegistryReportRefresh, error) {
			// A transactions report is named as before there were kinds;
			// an activity report with its kind.
			key := ref.TLD + " " + ref.Month.String()
			if ref.ReportKind() != entities.RegistryReportKindTransactions {
				key = ref.String()
			}
			s.asked = append(s.asked, key)
			if err := failures[key]; err != nil {
				return queries.RegistryReportRefresh{}, err
			}
			out, ok := outcomes[key]
			if !ok {
				out = queries.RegistryReportRefresh{Outcome: queries.RegistryReportPublished, Version: 1, State: entities.RegistryReportFilePublished}
			}
			out.TLD, out.Month, out.Kind = ref.TLD, ref.Month, ref.ReportKind()
			return out, nil
		})
}

func (s *RefreshRegistryReportsWorkflowTestSuite) result() RefreshRegistryReportsResult {
	var result RefreshRegistryReportsResult
	s.Require().NoError(s.env.GetWorkflowResult(&result))
	return result
}

func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Backfill_PassesTheSelectionAndStoresEach() {
	want := queries.RegistryReportSelection{TLDs: []string{"accountants", "accountant"}, From: "2026-07", To: "2026-08"}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, want).Return(demoPlan(), nil).Once()
	s.fetches(nil, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{TLDs: []string{"accountants", "accountant"}, From: "2026-07", To: "2026-08"})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().NoError(s.env.GetWorkflowError())
	result := s.result()
	s.Equal(4, result.Published)
	s.Equal([]string{"accountant 2026-07", "accountant 2026-08", "accountants 2026-07", "accountants 2026-08"}, s.asked, "one at a time, in the plan's order")
	s.Require().Len(result.Reports, 4)
	s.Equal([]string{"4 reports asked for of 4: 4 published, 0 quarantined, 0 unchanged, 0 not published yet, 0 refused, 0 failed; 0 left out behind a month that was not stored"}, result.Notes)
	s.env.AssertExpectations(s.T())
}

// Running the backfill again: ICANN still has the stored bytes.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Rerun_IsUnchanged() {
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(demoPlan(), nil)
	same := queries.RegistryReportRefresh{Outcome: queries.RegistryReportUnchanged, Version: 1, State: entities.RegistryReportFilePublished}
	withdrawn := queries.RegistryReportRefresh{Outcome: queries.RegistryReportUnchanged, Version: 2, State: entities.RegistryReportFileWithdrawn}
	s.fetches(map[string]queries.RegistryReportRefresh{
		"accountant 2026-07": same, "accountant 2026-08": withdrawn, "accountants 2026-07": same, "accountants 2026-08": same,
	}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{TLDs: []string{"accountants", "accountant"}, From: "2026-07", To: "2026-08"})
	s.Require().NoError(s.env.GetWorkflowError())
	result := s.result()
	s.Equal(0, result.Published)
	s.Equal(4, result.Unchanged)
	s.Contains(result.Notes, "accountant transactions 2026-08: ICANN still has the bytes of version 2, which is withdrawn", "bytes of a version that is not the published one are worth a line")
}

// One bad file does not stop the others, and what each did is told apart.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Backfill_OneBadFileDoesNotStopTheOthers() {
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(demoPlan(), nil)
	s.fetches(map[string]queries.RegistryReportRefresh{
		"accountant 2026-07":  {Outcome: queries.RegistryReportRefused, Error: "the registry report does not have the expected header"},
		"accountant 2026-08":  {Outcome: queries.RegistryReportFailed, Error: "reference data fetch failed: 503 Service Unavailable"},
		"accountants 2026-07": {Outcome: queries.RegistryReportQuarantined, Version: 2, State: entities.RegistryReportFileQuarantined, Problems: []string{"the rows add up to 1795 domains, the Totals row reports 1796"}},
	}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{TLDs: []string{"accountants", "accountant"}, From: "2026-07", To: "2026-08"})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Len(s.asked, 4, "every report was asked for")

	err := s.env.GetWorkflowError()
	s.Require().Error(err, "the run fails at the end, so that someone looks")
	var app *temporal.ApplicationError
	s.Require().ErrorAs(err, &app)
	s.Equal(RegistryReportsIncompleteErrorType, app.Type())
	s.Contains(err.Error(), "2 registry reports failed or were refused, of 4 asked for")
	s.Contains(err.Error(), "accountant transactions 2026-07 refused")
	s.Contains(err.Error(), "503 Service Unavailable")

	// The result of a failed run is read from its progress query.
	value, qerr := s.env.QueryWorkflow("progress")
	s.Require().NoError(qerr)
	var result RefreshRegistryReportsResult
	s.Require().NoError(value.Get(&result))
	s.Equal(1, result.Published)
	s.Equal(1, result.Quarantined)
	s.Equal(1, result.Refused)
	s.Equal(1, result.Failed)
	s.Contains(result.Notes, "accountants transactions 2026-07: version 2 is quarantined: the rows add up to 1795 domains, the Totals row reports 1796")
}

// A backfill asks for every month of its range: a month ICANN does not
// have is recorded and the months after it are still asked for.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Backfill_NotPublishedIsRecorded() {
	plan := queries.RegistryReportPlan{Enabled: true, Reports: []entities.RegistryReportRef{
		{TLD: "accountant", Month: reportsJuly}, {TLD: "accountant", Month: reportsAug}, {TLD: "accountant", Month: reportsSept},
	}}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(plan, nil)
	s.fetches(map[string]queries.RegistryReportRefresh{"accountant 2026-07": {Outcome: queries.RegistryReportNotPublished}}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{TLDs: []string{"accountant"}, From: "2026-07", To: "2026-09"})
	s.Require().NoError(s.env.GetWorkflowError(), "a month that is not published yet is not a failure")
	result := s.result()
	s.Equal(1, result.NotPublished)
	s.Equal(2, result.Published)
	s.Equal(0, result.Skipped)
	s.Equal(queries.RegistryReportNotPublished, result.Reports[0].Outcome)
	s.Zero(result.Reports[0].FileID, "nothing is stored for it")
}

// The scheduled run names nothing. Once a TLD's next month is not
// published, its later months are not asked for; other TLDs are.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Scheduled_StopsATLDAtItsFirstUnpublishedMonth() {
	plan := queries.RegistryReportPlan{Enabled: true, StopAtUnpublished: true, Reports: []entities.RegistryReportRef{
		{TLD: "accountant", Month: reportsSept}, {TLD: "accountant", Month: entities.ReportMonth{Year: 2026, Month: time.October}}, {TLD: "accountant", Month: entities.ReportMonth{Year: 2026, Month: time.November}},
		{TLD: "accountants", Month: reportsSept}, {TLD: "accountants", Month: entities.ReportMonth{Year: 2026, Month: time.October}},
	}}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, queries.RegistryReportSelection{}).Return(plan, nil).Once()
	s.fetches(map[string]queries.RegistryReportRefresh{
		"accountant 2026-09":  {Outcome: queries.RegistryReportNotPublished},
		"accountants 2026-10": {Outcome: queries.RegistryReportNotPublished},
	}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{})
	s.Require().NoError(s.env.GetWorkflowError())
	result := s.result()
	s.Equal([]string{"accountant 2026-09", "accountants 2026-09", "accountants 2026-10"}, s.asked)
	s.Equal(2, result.NotPublished)
	s.Equal(2, result.Skipped)
	s.Equal(1, result.Published)
	s.Require().Len(result.Reports, 3, "the months left out are counted, not listed")
	s.env.AssertExpectations(s.T())
}

// A month of a scheduled run that failed or was refused stops its TLD too.
// The next run asks only for the months after the latest one stored, so
// storing October past a September that failed would leave September
// behind for good.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Scheduled_DoesNotGoPastAMonthThatFailed() {
	october := entities.ReportMonth{Year: 2026, Month: time.October}
	plan := queries.RegistryReportPlan{Enabled: true, StopAtUnpublished: true, Reports: []entities.RegistryReportRef{
		{TLD: "accountant", Month: reportsSept}, {TLD: "accountant", Month: october},
		{TLD: "accountants", Month: reportsSept}, {TLD: "accountants", Month: october},
		{TLD: "gym", Month: reportsSept}, {TLD: "gym", Month: october},
	}}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(plan, nil)
	s.fetches(map[string]queries.RegistryReportRefresh{
		"accountant 2026-09":  {Outcome: queries.RegistryReportFailed, Error: "reference data fetch failed: 503 Service Unavailable"},
		"accountants 2026-09": {Outcome: queries.RegistryReportRefused, Error: "the registry report does not have the expected header"},
		// A quarantined month was received and stored: the next is due.
		"gym 2026-09": {Outcome: queries.RegistryReportQuarantined, Version: 1, State: entities.RegistryReportFileQuarantined, Problems: []string{"does not add up"}},
	}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().Error(s.env.GetWorkflowError())
	s.Equal([]string{"accountant 2026-09", "accountants 2026-09", "gym 2026-09", "gym 2026-10"}, s.asked)
}

// A kind of which a TLD has nothing stored is asked for from the TLD's
// earliest month, and the next run would start there again. So a month
// ICANN does not have, or whose file is refused, does not stop it until a
// month of the kind is found; after that a gap stops it as usual. A request
// that failed stops it at once: that month may be there next time.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Scheduled_GoesPastAGapBeforeTheFirstStoredMonth() {
	act := entities.RegistryReportKindActivity
	month := func(m time.Month) entities.ReportMonth { return entities.ReportMonth{Year: 2026, Month: m} }
	leading := func(tld string, m time.Month) entities.RegistryReportRef {
		return entities.RegistryReportRef{TLD: tld, Month: month(m), Kind: act, Leading: true}
	}
	plan := queries.RegistryReportPlan{Enabled: true, StopAtUnpublished: true, Reports: []entities.RegistryReportRef{
		leading("accountant", time.June), leading("accountant", time.July), leading("accountant", time.August),
		leading("accountant", time.September), leading("accountant", time.October),
		leading("gym", time.June), leading("gym", time.July),
	}}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(plan, nil)
	s.fetches(map[string]queries.RegistryReportRefresh{
		"accountant activity 2026-06": {Outcome: queries.RegistryReportNotPublished},
		"accountant activity 2026-07": {Outcome: queries.RegistryReportRefused, Error: "the registry report does not have the expected header"},
		// August is stored (the default): from here on a gap stops the kind.
		"accountant activity 2026-09": {Outcome: queries.RegistryReportNotPublished},
		"gym activity 2026-06":        {Outcome: queries.RegistryReportFailed, Error: "reference data fetch failed: 503 Service Unavailable"},
	}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{})
	s.Require().True(s.env.IsWorkflowCompleted())
	s.Require().Error(s.env.GetWorkflowError(), "a refused file and a failed request still fail the run at its end")
	s.Equal([]string{
		"accountant activity 2026-06", "accountant activity 2026-07", "accountant activity 2026-08", "accountant activity 2026-09",
		"gym activity 2026-06",
	}, s.asked)
}

// Each kind of a TLD's report is stopped on its own: an activity report
// that is not published yet leaves the TLD's transactions reports asked
// for, and the other way round.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Scheduled_StopsEachKindOnItsOwn() {
	october := entities.ReportMonth{Year: 2026, Month: time.October}
	tx, act := entities.RegistryReportKindTransactions, entities.RegistryReportKindActivity
	plan := queries.RegistryReportPlan{Enabled: true, StopAtUnpublished: true, Reports: []entities.RegistryReportRef{
		{TLD: "accountant", Month: reportsSept, Kind: tx}, {TLD: "accountant", Month: october, Kind: tx},
		{TLD: "accountant", Month: reportsSept, Kind: act}, {TLD: "accountant", Month: october, Kind: act},
		{TLD: "gym", Month: reportsSept, Kind: tx}, {TLD: "gym", Month: october, Kind: tx},
		{TLD: "gym", Month: reportsSept, Kind: act}, {TLD: "gym", Month: october, Kind: act},
	}}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, queries.RegistryReportSelection{}).Return(plan, nil).Once()
	s.fetches(map[string]queries.RegistryReportRefresh{
		"accountant activity 2026-09": {Outcome: queries.RegistryReportNotPublished},
		"gym 2026-09":                 {Outcome: queries.RegistryReportNotPublished},
	}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{})
	s.Require().NoError(s.env.GetWorkflowError())
	result := s.result()
	s.Equal([]string{
		"accountant 2026-09", "accountant 2026-10", "accountant activity 2026-09",
		"gym 2026-09", "gym activity 2026-09", "gym activity 2026-10",
	}, s.asked)
	s.Equal(2, result.NotPublished)
	s.Equal(2, result.Skipped)
	s.Equal(4, result.Published)
	s.Equal(act, result.Reports[2].Kind, "a report says which kind it is")
	s.Equal(tx, result.Reports[0].Kind)
}

// A backfill may name the kinds of report it asks for.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_Backfill_PassesTheKinds() {
	want := queries.RegistryReportSelection{TLDs: []string{"accountant"}, Kinds: []string{"activity"}, From: "2026-07"}
	plan := queries.RegistryReportPlan{Enabled: true, Reports: []entities.RegistryReportRef{{TLD: "accountant", Month: reportsJuly, Kind: entities.RegistryReportKindActivity}}}
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, want).Return(plan, nil).Once()
	s.fetches(nil, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{TLDs: []string{"accountant"}, Kinds: []string{"activity"}, From: "2026-07"})
	s.Require().NoError(s.env.GetWorkflowError())
	s.Equal([]string{"accountant activity 2026-07"}, s.asked)
	s.env.AssertExpectations(s.T())
}

func (s *RefreshRegistryReportsWorkflowTestSuite) Test_SourceOff_AsksForNothing() {
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(queries.RegistryReportPlan{Enabled: false}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{})
	s.Require().NoError(s.env.GetWorkflowError(), "FetchRegistryReport is not mocked: calling it would fail the run")
	result := s.result()
	s.Empty(result.Reports)
	s.Require().Len(result.Notes, 1)
	s.Contains(result.Notes[0], "turned off")
}

func (s *RefreshRegistryReportsWorkflowTestSuite) Test_NothingDue() {
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(queries.RegistryReportPlan{Enabled: true, StopAtUnpublished: true}, nil)

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{})
	s.Require().NoError(s.env.GetWorkflowError())
	s.Require().Len(s.result().Notes, 1)
	s.Contains(s.result().Notes[0], "No report is due")
}

// A selection that cannot be asked for fails the run at once: the plan
// activity marks it as something no retry cures.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_PlanRefused_IsNotRetried() {
	refusal := temporal.NewNonRetryableApplicationError("invalid selection of registry reports: no TLD", activities.RegistryReportSelectionErrorType, nil)
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(queries.RegistryReportPlan{}, refusal).Once()

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{From: "2026-07"})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err)
	s.Contains(err.Error(), "no TLD")
	s.env.AssertExpectations(s.T())
}

// The fetch activity errors only when the database is out of reach. One
// report that cannot be dealt with is a failure among the others; three in
// a row end the run, since every report after would wait as long to fail.
func (s *RefreshRegistryReportsWorkflowTestSuite) Test_DatabaseOutOfReach_StopsTheRun() {
	plan := demoPlan()
	plan.Reports = append(plan.Reports, entities.RegistryReportRef{TLD: "gym", Month: reportsJuly}, entities.RegistryReportRef{TLD: "gym", Month: reportsAug})
	s.env.OnActivity("PlanRegistryReports", mock.Anything, mock.Anything, mock.Anything).Return(plan, nil)
	down := errors.New("store registry report: connection refused")
	s.fetches(nil, map[string]error{
		"accountant 2026-08": down, "accountants 2026-07": down, "accountants 2026-08": down, "gym 2026-07": down, "gym 2026-08": down,
	})

	s.env.ExecuteWorkflow(RefreshRegistryReports, RefreshRegistryReportsParams{TLDs: []string{"accountants", "accountant", "gym"}, From: "2026-07", To: "2026-08"})
	s.Require().True(s.env.IsWorkflowCompleted())
	err := s.env.GetWorkflowError()
	s.Require().Error(err)
	s.Contains(err.Error(), "connection refused")

	value, qerr := s.env.QueryWorkflow("progress")
	s.Require().NoError(qerr)
	var result RefreshRegistryReportsResult
	s.Require().NoError(value.Get(&result))
	s.Equal(1, result.Published)
	s.Equal(3, result.Failed)
	s.Len(result.Reports, 4, "the two gym reports were never asked for")
	s.Contains(result.Notes, "stopped before gym transactions 2026-07: 3 reports in a row could not be dealt with")
	// Each of the three was tried as often as the retry policy allows.
	s.Len(s.asked, 1+3*3)
}

func TestRefreshRegistryReportsWorkflowTestSuite(t *testing.T) {
	suite.Run(t, new(RefreshRegistryReportsWorkflowTestSuite))
}
