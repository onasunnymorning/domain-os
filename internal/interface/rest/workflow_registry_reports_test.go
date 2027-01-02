package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/workflows"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

func TestRegistryReportsParams(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

	// The demo backfill, as the launch request carries it.
	got, err := registryReportsParams(map[string]interface{}{"tlds": []interface{}{"accountants", " accountant "}, "from": "2026-07", "to": "2026-08"}, now)
	require.NoError(t, err)
	assert.Equal(t, workflows.RefreshRegistryReportsParams{TLDs: []string{"accountants", "accountant"}, From: "2026-07", To: "2026-08"}, got)

	got, err = registryReportsParams(map[string]interface{}{"tlds": "accountants, accountant,", "from": "202608"}, now)
	require.NoError(t, err)
	assert.Equal(t, workflows.RefreshRegistryReportsParams{TLDs: []string{"accountants", "accountant"}, From: "202608"}, got)

	// The kinds of report, as a list or as one string; both when left out.
	got, err = registryReportsParams(map[string]interface{}{"tlds": "gym", "kinds": []interface{}{"activity"}, "from": "2026-07"}, now)
	require.NoError(t, err)
	assert.Equal(t, workflows.RefreshRegistryReportsParams{TLDs: []string{"gym"}, Kinds: []string{"activity"}, From: "2026-07"}, got)
	got, err = registryReportsParams(map[string]interface{}{"tlds": "gym", "kinds": "transactions, activity", "from": "2026-07"}, now)
	require.NoError(t, err)
	assert.Equal(t, []string{"transactions", "activity"}, got.Kinds)

	// From the earliest report: the first month is the worker's to find,
	// so only the rest is checked here.
	got, err = registryReportsParams(map[string]interface{}{"tlds": "xyz", "from": " Earliest "}, now)
	require.NoError(t, err)
	assert.Equal(t, workflows.RefreshRegistryReportsParams{TLDs: []string{"xyz"}, From: "earliest"}, got)
	got, err = registryReportsParams(map[string]interface{}{"tlds": "xyz", "from": "earliest", "to": "2020-06"}, now)
	require.NoError(t, err)
	assert.Equal(t, workflows.RefreshRegistryReportsParams{TLDs: []string{"xyz"}, From: "earliest", To: "2020-06"}, got)

	// No parameters: the scheduled run, started by hand.
	for _, params := range []map[string]interface{}{nil, {}, {"tlds": []interface{}{}}, {"tlds": " "}} {
		got, err = registryReportsParams(params, now)
		require.NoError(t, err)
		assert.Equal(t, workflows.RefreshRegistryReportsParams{}, got)
	}

	for name, tc := range map[string]struct {
		params map[string]interface{}
		want   error
	}{
		"TLDs without a month":       {map[string]interface{}{"tlds": "gym"}, entities.ErrRegistryReportSelectionInvalid},
		"a month without TLDs":       {map[string]interface{}{"from": "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"tlds of the wrong type":     {map[string]interface{}{"tlds": 7, "from": "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"a TLD of the wrong type":    {map[string]interface{}{"tlds": []interface{}{"gym", 7}, "from": "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"not a month":                {map[string]interface{}{"tlds": "gym", "from": "July"}, entities.ErrReportMonthInvalid},
		"not a month at the end":     {map[string]interface{}{"tlds": "gym", "from": "2026-07", "to": "2026-13"}, entities.ErrReportMonthInvalid},
		"a month that has not ended": {map[string]interface{}{"tlds": "gym", "from": "2026-12"}, entities.ErrRegistryReportSelectionInvalid},
		"backwards":                  {map[string]interface{}{"tlds": "gym", "from": "2026-08", "to": "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"not a TLD":                  {map[string]interface{}{"tlds": "example.com", "from": "2026-07"}, entities.ErrReferenceEntryInvalid},
		"too many":                   {map[string]interface{}{"tlds": "gym,fit", "from": "2001-01", "to": "2026-08"}, entities.ErrRegistryReportSelectionInvalid},
		"not a kind":                 {map[string]interface{}{"tlds": "gym", "kinds": "zone", "from": "2026-07"}, entities.ErrRegistryReportKindInvalid},
		"kinds of the wrong type":    {map[string]interface{}{"tlds": "gym", "kinds": 7, "from": "2026-07"}, entities.ErrRegistryReportSelectionInvalid},
		"earliest without TLDs":      {map[string]interface{}{"from": "earliest"}, entities.ErrRegistryReportSelectionInvalid},
		"earliest to no month":       {map[string]interface{}{"tlds": "gym", "from": "earliest", "to": "soon"}, entities.ErrReportMonthInvalid},
		"earliest to a month ahead":  {map[string]interface{}{"tlds": "gym", "from": "earliest", "to": "2026-12"}, entities.ErrRegistryReportSelectionInvalid},
		"earliest of no kind":        {map[string]interface{}{"tlds": "gym", "kinds": "zone", "from": "earliest"}, entities.ErrRegistryReportKindInvalid},
		"kinds and nothing else":     {map[string]interface{}{"kinds": "activity"}, entities.ErrRegistryReportSelectionInvalid},
		"too many with both kinds":   {map[string]interface{}{"tlds": "gym", "from": "2005-01", "to": "2026-08"}, entities.ErrRegistryReportSelectionInvalid},
	} {
		_, err := registryReportsParams(tc.params, now)
		assert.ErrorIs(t, err, tc.want, name)
	}
}

// fakeReportPlanner answers a plan with an error, and records what it was
// asked.
type fakeReportPlanner struct {
	err   error
	asked []queries.RegistryReportSelection
}

func (p *fakeReportPlanner) Plan(_ context.Context, selection queries.RegistryReportSelection) (*queries.RegistryReportPlan, error) {
	p.asked = append(p.asked, selection)
	return &queries.RegistryReportPlan{}, p.err
}

func TestCheckRegistryReportsPlan(t *testing.T) {
	ctx := context.Background()
	earliest := workflows.RefreshRegistryReportsParams{TLDs: []string{"xyz"}, Kinds: []string{"activity"}, From: "earliest", To: "2020-06"}

	// A backfill from the earliest report is planned first, as it was asked.
	planner := &fakeReportPlanner{}
	ctrl := &WorkflowController{reportPlanner: planner}
	status, err := ctrl.checkRegistryReportsPlan(ctx, earliest)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, []queries.RegistryReportSelection{{TLDs: []string{"xyz"}, Kinds: []string{"activity"}, From: "earliest", To: "2020-06"}}, planner.asked)

	// What the plan refuses is a 400 with its reason; anything else is not
	// the caller's doing.
	planner.err = fmt.Errorf("%w: no delegation date is stored for xyz", entities.ErrRegistryReportSelectionInvalid)
	status, err = ctrl.checkRegistryReportsPlan(ctx, earliest)
	require.ErrorIs(t, err, entities.ErrRegistryReportSelectionInvalid)
	assert.Equal(t, http.StatusBadRequest, status)
	planner.err = errors.New("no connection")
	status, err = ctrl.checkRegistryReportsPlan(ctx, earliest)
	require.Error(t, err)
	assert.Equal(t, http.StatusInternalServerError, status)

	// A range of months and the scheduled run were checked already, and a
	// controller built without a planner leaves it to the workflow.
	planner.asked = nil
	for _, params := range []workflows.RefreshRegistryReportsParams{{}, {TLDs: []string{"xyz"}, From: "2020-06"}} {
		status, err = ctrl.checkRegistryReportsPlan(ctx, params)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, status)
	}
	assert.Empty(t, planner.asked)
	status, err = (&WorkflowController{}).checkRegistryReportsPlan(ctx, earliest)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
}
