package entities

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// planDay is day n of a launch, counted from 1, at 00:00 UTC.
func planDay(n int) time.Time {
	return time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n-1)
}

func planDayPtr(n int) *time.Time { d := planDay(n); return &d }

func planLaunch(name string, mode LaunchMode, model RegistrationModel, starts time.Time, ends *time.Time) Phase {
	return Phase{Name: ClIDType(name), Type: PhaseTypeLaunch, Starts: starts, Ends: ends,
		Launch: LaunchSettings{Mode: mode, Model: model, AcceptSignedMarks: true}}
}

func planGA(name string, starts time.Time, ends *time.Time) Phase {
	return Phase{Name: ClIDType(name), Type: PhaseTypeGA, Starts: starts, Ends: ends}
}

// guideExample is the launch the research guide works through: a Start-Date
// sunrise on days 1 to 30, a Limited Registration Period on days 31 to 44,
// General Registration from day 45 (a week of early access, then standard
// pricing), and claims from the LRP through day 134.
func guideExample() *TLD {
	return &TLD{
		Name: "example",
		LaunchPlan: &LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, SunriseType: SunriseTypeStartDate,
			Claims: &ClaimsWindow{Starts: planDay(31), Ends: planDayPtr(135)}},
		Phases: []Phase{
			planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, planDay(1), planDayPtr(31)),
			planLaunch("lrp", LaunchModeCustom, RegistrationModelFirstCome, planDay(31), planDayPtr(45)),
			planGA("early-access", planDay(45), planDayPtr(52)),
			planGA("ga", planDay(52), nil),
		},
	}
}

func TestLaunchPlan_Validate(t *testing.T) {
	local := time.Date(2027, 3, 1, 0, 0, 0, 0, time.FixedZone("x", 3600))
	ok := LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026}
	tests := []struct {
		name string
		plan LaunchPlan
		err  error
	}{
		{"the least a plan says", ok, nil},
		{"with a type and an open-ended window", LaunchPlan{Basis: RPMBasisExemptBrand, Ruleset: RPMRuleset2012, SunriseType: SunriseTypeEndDate, Claims: &ClaimsWindow{Starts: planDay(1)}}, nil},
		{"no basis", LaunchPlan{Ruleset: RPMRuleset2026}, ErrInvalidLaunchPlan},
		{"unknown ruleset", LaunchPlan{Basis: RPMBasisStandard, Ruleset: "2030"}, ErrInvalidLaunchPlan},
		{"unknown sunrise type", LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, SunriseType: "rolling"}, ErrInvalidLaunchPlan},
		{"a window with no start", LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, Claims: &ClaimsWindow{}}, ErrInvalidLaunchPlan},
		{"a window not in UTC", LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, Claims: &ClaimsWindow{Starts: local}}, ErrTimeStampNotUTC},
		{"a window that ends when it starts", LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, Claims: &ClaimsWindow{Starts: planDay(1), Ends: planDayPtr(1)}}, ErrEndDateBeforeStart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.plan.Validate()
			if tt.err == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

func TestRPMRuleset(t *testing.T) {
	// Twelve calendar months, also across a leap day: 366 days here.
	march := time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, march.Add(-48*time.Hour), RPMRuleset2012.AcceptanceCutoff(march))
	assert.Equal(t, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), RPMRuleset2026.AcceptanceCutoff(march))
	assert.NotEqual(t, RPMRuleset2012.ClaimsNoticeVersion(), RPMRuleset2026.ClaimsNoticeVersion())
	assert.Equal(t, 30, SunriseTypeStartDate.MinimumDays())
	assert.Equal(t, 60, SunriseTypeEndDate.MinimumDays())
}

func TestTLD_GeneralRegistrationStart(t *testing.T) {
	gr, ok := guideExample().GeneralRegistrationStart()
	require.True(t, ok)
	assert.Equal(t, planDay(45), gr, "the first GA phase, whatever the order the phases are held in")

	_, ok = (&TLD{Phases: []Phase{planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, planDay(1), nil)}}).GeneralRegistrationStart()
	assert.False(t, ok, "no GA phase, no General Registration")
}

func TestLaunchPlan_Check(t *testing.T) {
	before := planDay(-60) // well before anything starts, so no notice warning

	t.Run("the guide's example has nothing to report", func(t *testing.T) {
		tld := guideExample()
		assert.Empty(t, tld.PlanFindings(before))
	})

	t.Run("a TLD with no plan has no findings", func(t *testing.T) {
		tld := guideExample()
		tld.LaunchPlan = nil
		assert.Nil(t, tld.PlanFindings(before))
	})

	t.Run("a quiet period between sunrise and General Registration is no finding", func(t *testing.T) {
		tld := &TLD{Name: "example",
			LaunchPlan: &LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, SunriseType: SunriseTypeEndDate, Claims: &ClaimsWindow{Starts: planDay(75), Ends: planDayPtr(165)}},
			Phases: []Phase{
				planLaunch("sunrise", LaunchModeSunrise, RegistrationModelApplication, planDay(1), planDayPtr(61)),
				// Days 61 to 74: nothing is in force.
				planGA("ga", planDay(75), nil),
			}}
		assert.Empty(t, tld.PlanFindings(before))
	})

	t.Run("a claims window may overlap the sunrise to cover an overlapping LRP", func(t *testing.T) {
		tld := guideExample()
		tld.Phases[1].Starts = planDay(20) // LRP intake opens while the sunrise runs
		tld.LaunchPlan.Claims.Starts = planDay(20)
		assert.Empty(t, tld.PlanFindings(before))
	})

	tests := []struct {
		name   string
		change func(*TLD)
		code   string
		err    error
		phase  string
	}{
		{"a sunrise and no type", func(t *TLD) { t.LaunchPlan.SunriseType = "" }, PlanFindingSunriseTypeUnset, ErrSunriseTypeUnset, "sunrise"},
		{"a start-date sunrise of 29 days", func(t *TLD) { t.Phases[0].Ends = planDayPtr(30) }, PlanFindingSunriseTooShort, ErrSunriseTooShort, "sunrise"},
		{"an end-date sunrise of 30 days", func(t *TLD) {
			t.LaunchPlan.SunriseType = SunriseTypeEndDate
			t.Phases[0].Launch.Model = RegistrationModelApplication
		}, PlanFindingSunriseTooShort, ErrSunriseTooShort, "sunrise"},
		{"an end-date sunrise that registers first come", func(t *TLD) {
			t.LaunchPlan.SunriseType = SunriseTypeEndDate
			t.Phases[0].Starts = planDay(-40)
		}, PlanFindingSunriseNotByApplication, ErrSunriseNotByApplication, "sunrise"},
		{"a sunrise still open when General Registration begins", func(t *TLD) { t.Phases[0].Ends = planDayPtr(46) }, PlanFindingSunrisePastGR, ErrSunrisePastGeneralRegistration, "sunrise"},
		{"an open-ended sunrise and a GA phase", func(t *TLD) { t.Phases[0].Ends = nil }, PlanFindingSunrisePastGR, ErrSunrisePastGeneralRegistration, "sunrise"},
		{"claims that end on day 89 of General Registration", func(t *TLD) { t.LaunchPlan.Claims.Ends = planDayPtr(134) }, PlanFindingClaimsTooShort, ErrClaimsWindowTooShort, ""},
		{"claims that begin after General Registration", func(t *TLD) {
			t.LaunchPlan.Claims.Starts = planDay(46)
			t.Phases[1].Launch.Mode = LaunchModeSunrise // no LRP left to complain
			t.Phases[1].Ends = planDayPtr(45)
			t.Phases[1].Starts = planDay(1)
		}, PlanFindingClaimsStartsLate, ErrClaimsWindowStartsLate, ""},
		{"an LRP that opens before the claims window", func(t *TLD) { t.Phases[1].Starts = planDay(25) }, PlanFindingLRPUncovered, ErrLimitedRegistrationUncovered, "lrp"},
		{"an LRP and no claims window", func(t *TLD) { t.LaunchPlan.Claims = nil }, PlanFindingLRPUncovered, ErrLimitedRegistrationUncovered, "lrp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tld := guideExample()
			tt.change(tld)
			refusals := tld.PlanFindings(before).Refusals()
			var found *PlanFinding
			for i := range refusals {
				if refusals[i].Code == tt.code {
					found = &refusals[i]
				}
			}
			require.NotNil(t, found, "want a %s refusal, got %+v", tt.code, refusals)
			assert.ErrorIs(t, found.Err, tt.err)
			assert.Equal(t, tt.phase, found.Phase.String())
			assert.NotEmpty(t, found.Source, "every finding cites its source")
			assert.NotEmpty(t, found.Message)
		})
	}

	t.Run("what is not a rule is not refused", func(t *testing.T) {
		// A launch phase before the sunrise (a launch program) and one after
		// General Registration has begun are not Limited Registration
		// Periods, so neither owes claims.
		tld := guideExample()
		tld.Phases = append(tld.Phases,
			planLaunch("pioneers", LaunchModeCustom, RegistrationModelFirstCome, planDay(-20), planDayPtr(1)),
			planLaunch("promo", LaunchModeOpen, RegistrationModelFirstCome, planDay(400), planDayPtr(430)),
		)
		assert.Empty(t, tld.PlanFindings(before).Refusals())
		assert.False(t, tld.IsLimitedRegistrationPeriod(&tld.Phases[4]))
		assert.False(t, tld.IsLimitedRegistrationPeriod(&tld.Phases[5]))
		assert.True(t, tld.IsLimitedRegistrationPeriod(&tld.Phases[1]))
	})

	t.Run("a phase that opens before the sunrise and outlasts its start is an LRP from then", func(t *testing.T) {
		// What counts is the time the phase spends between the start of the
		// sunrise and General Registration, not when it opened.
		tld := guideExample()
		tld.Phases = append(tld.Phases, planLaunch("early-bird", LaunchModeCustom, RegistrationModelApplication, planDay(-20), planDayPtr(40)))
		early := &tld.Phases[4]
		from, to, ok := tld.LimitedRegistrationSpan(early)
		require.True(t, ok)
		assert.Equal(t, planDay(1), from)
		assert.Equal(t, planDay(40), *to)
		fs := tld.PlanFindings(before).Refusals()
		require.Len(t, fs, 1)
		assert.Equal(t, PlanFindingLRPUncovered, fs[0].Code)
		assert.Equal(t, "early-bird", fs[0].Phase.String())

		tld.LaunchPlan.Claims.Starts = planDay(1)
		assert.Empty(t, tld.PlanFindings(before).Refusals(), "covered from the start of the sunrise, it is fine")

		noSunrise := &TLD{Name: "example", Phases: []Phase{*early}}
		_, _, ok = noSunrise.LimitedRegistrationSpan(&noSunrise.Phases[0])
		assert.False(t, ok, "with no sunrise there is no Limited Registration Period")
	})

	t.Run("an LRP that runs into General Registration owes claims only before it", func(t *testing.T) {
		tld := guideExample()
		tld.Phases[1].Ends = planDayPtr(200) // past the end of the claims window
		assert.Empty(t, tld.PlanFindings(before).Refusals())
	})

	t.Run("warnings", func(t *testing.T) {
		tld := guideExample()
		fs := tld.PlanFindings(planDay(-10)) // 11 days before the sunrise
		assert.True(t, fs.Has(PlanFindingSunriseNotice))
		assert.Empty(t, fs.Refusals(), "a notice period is never a refusal")

		fs = tld.PlanFindings(planDay(29)) // 2 days before the LRP and the window
		assert.True(t, fs.Has(PlanFindingClaimsNotice))
		assert.False(t, fs.Has(PlanFindingSunriseNotice), "the sunrise has started")

		owes := &TLD{Name: "example", LaunchPlan: &LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026}}
		fs = owes.PlanFindings(before)
		assert.True(t, fs.Has(PlanFindingSunriseMissing))
		assert.True(t, fs.Has(PlanFindingClaimsMissing))
		assert.Empty(t, fs.Refusals(), "a plan still being built is not refused")

		for _, basis := range []RPMBasis{RPMBasisExemptBrand, RPMBasisExemptCodeOfConduct} {
			brand := guideExample()
			brand.LaunchPlan.Basis = basis
			assert.True(t, brand.PlanFindings(before).Has(PlanFindingExemptionElected), basis)
		}
		cc := guideExample()
		cc.LaunchPlan.Basis = RPMBasisNotApplicable
		assert.Empty(t, cc.PlanFindings(before))
	})
}

func TestTLD_SetLaunchPlan(t *testing.T) {
	before := planDay(-60)

	t.Run("a plan that fits is set, and a copy is kept", func(t *testing.T) {
		tld := guideExample()
		plan := *tld.LaunchPlan
		tld.LaunchPlan = nil
		require.NoError(t, tld.SetLaunchPlan(&plan, before))
		plan.Claims.Starts = planDay(99)
		assert.Equal(t, planDay(31), tld.LaunchPlan.Claims.Starts)
	})

	t.Run("an invalid plan", func(t *testing.T) {
		tld := guideExample()
		assert.ErrorIs(t, tld.SetLaunchPlan(&LaunchPlan{}, before), ErrInvalidLaunchPlan)
	})

	t.Run("a plan that breaks a rule is refused and the TLD is left alone", func(t *testing.T) {
		tld := guideExample()
		short := *tld.LaunchPlan
		short.Claims = &ClaimsWindow{Starts: planDay(31), Ends: planDayPtr(100)}
		err := tld.SetLaunchPlan(&short, before)
		assert.ErrorIs(t, err, ErrLaunchPlanRefused)
		assert.ErrorIs(t, err, ErrClaimsWindowTooShort)
		assert.Equal(t, planDay(135), *tld.LaunchPlan.Claims.Ends)
	})

	t.Run("a violation the TLD already has does not block another change", func(t *testing.T) {
		tld := guideExample()
		tld.Phases[0].Ends = planDayPtr(20) // already too short
		longer := *tld.LaunchPlan
		longer.Claims = &ClaimsWindow{Starts: planDay(31), Ends: planDayPtr(200)}
		assert.NoError(t, tld.SetLaunchPlan(&longer, before))
	})

	t.Run("the plan can be removed before anything starts", func(t *testing.T) {
		tld := guideExample()
		require.NoError(t, tld.SetLaunchPlan(nil, before))
		assert.Nil(t, tld.LaunchPlan)
	})

	t.Run("the sunrise type is fixed once a sunrise has started", func(t *testing.T) {
		tld := guideExample()
		changed := *tld.LaunchPlan
		changed.SunriseType = SunriseTypeEndDate
		assert.ErrorIs(t, tld.SetLaunchPlan(&changed, planDay(2)), ErrSunriseTypeFrozen)
		assert.ErrorIs(t, tld.SetLaunchPlan(nil, planDay(2)), ErrSunriseTypeFrozen)
	})

	t.Run("a started claims window", func(t *testing.T) {
		during := planDay(60)
		window := func(starts int, ends *time.Time) *LaunchPlan {
			p := *guideExample().LaunchPlan
			p.Claims = &ClaimsWindow{Starts: planDay(starts), Ends: ends}
			return &p
		}
		noWindow := *guideExample().LaunchPlan
		noWindow.Claims = nil

		assert.NoError(t, guideExample().SetLaunchPlan(window(31, planDayPtr(200)), during), "extended")
		// Made open-ended, it could be given an earlier end in a second
		// write; a window that has an end keeps having one.
		assert.ErrorIs(t, guideExample().SetLaunchPlan(window(31, nil), during), ErrClaimsWindowShortened)
		twoSteps := guideExample()
		require.NoError(t, twoSteps.SetLaunchPlan(window(31, planDayPtr(200)), during))
		assert.ErrorIs(t, twoSteps.SetLaunchPlan(window(31, nil), during), ErrClaimsWindowShortened)
		assert.ErrorIs(t, twoSteps.SetLaunchPlan(window(31, planDayPtr(150)), during), ErrClaimsWindowShortened)
		assert.ErrorIs(t, guideExample().SetLaunchPlan(window(31, planDayPtr(134)), during), ErrClaimsWindowShortened)
		assert.ErrorIs(t, guideExample().SetLaunchPlan(window(40, planDayPtr(135)), during), ErrClaimsWindowShortened)
		assert.ErrorIs(t, guideExample().SetLaunchPlan(&noWindow, during), ErrClaimsWindowShortened)

		open := guideExample()
		open.LaunchPlan.Claims.Ends = nil
		assert.NoError(t, open.SetLaunchPlan(window(31, planDayPtr(300)), during), "an open-ended window can be given an end ahead")
		assert.ErrorIs(t, open.SetLaunchPlan(window(31, planDayPtr(50)), planDay(310)), ErrClaimsWindowShortened)
	})
}

func TestTLD_PhaseWritesRespectThePlan(t *testing.T) {
	// The phase mutations read the clock, so this launch is laid out around
	// today: the sunrise starts in 40 days.
	today := time.Now().UTC().Truncate(24 * time.Hour)
	at := func(n int) time.Time { return today.AddDate(0, 0, 40+n-1) }
	atPtr := func(n int) *time.Time { d := at(n); return &d }
	build := func() *TLD {
		return &TLD{
			Name: "example",
			LaunchPlan: &LaunchPlan{Basis: RPMBasisStandard, Ruleset: RPMRuleset2026, SunriseType: SunriseTypeStartDate,
				Claims: &ClaimsWindow{Starts: at(31), Ends: atPtr(135)}},
			Phases: []Phase{
				planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, at(1), atPtr(31)),
				planGA("ga", at(45), nil),
			},
		}
	}

	t.Run("adding an LRP outside the claims window", func(t *testing.T) {
		tld := build()
		lrp := planLaunch("lrp", LaunchModeCustom, RegistrationModelFirstCome, at(25), atPtr(45))
		err := tld.AddPhase(&lrp)
		assert.ErrorIs(t, err, ErrLaunchPlanRefused)
		assert.ErrorIs(t, err, ErrLimitedRegistrationUncovered)
		assert.Len(t, tld.Phases, 2, "the phase was not added")

		lrp.Starts = at(31)
		assert.NoError(t, tld.AddPhase(&lrp))
	})

	t.Run("adding a GA phase that starts before the sunrise ends", func(t *testing.T) {
		tld := build()
		tld.Phases = tld.Phases[:1]
		tld.LaunchPlan.Claims = nil
		early := planGA("early", at(20), nil)
		assert.ErrorIs(t, tld.AddPhase(&early), ErrSunrisePastGeneralRegistration)
		assert.Len(t, tld.Phases, 1)
	})

	t.Run("ending a sunrise before its minimum", func(t *testing.T) {
		tld := build()
		_, err := tld.EndPhase("sunrise", at(20))
		assert.ErrorIs(t, err, ErrSunriseTooShort)
		assert.Equal(t, at(31), *tld.Phases[0].Ends, "the end is as it was")

		phase, err := tld.EndPhase("sunrise", at(40))
		require.NoError(t, err)
		assert.Equal(t, at(40), *phase.Ends)
	})

	t.Run("a started sunrise is never shortened", func(t *testing.T) {
		tld := build()
		tld.LaunchPlan = nil // the rule holds with no plan at all
		tld.Phases[0].Starts = today.AddDate(0, 0, -10)
		tld.Phases[0].Ends = atPtr(31)
		_, err := tld.EndPhase("sunrise", at(20))
		assert.ErrorIs(t, err, ErrSunriseShortened)
		_, err = tld.EndPhase("sunrise", at(40))
		assert.NoError(t, err, "it may be extended")

		// Nor in two steps: its end cannot be unset and then set earlier.
		_, err = tld.UnSetPhaseEnd("sunrise")
		assert.ErrorIs(t, err, ErrSunriseShortened)
		assert.Equal(t, at(40), *tld.Phases[0].Ends)
	})

	t.Run("a sunrise that has not started may lose its end", func(t *testing.T) {
		tld := build()
		tld.LaunchPlan = nil
		tld.Phases = tld.Phases[:1]
		phase, err := tld.UnSetPhaseEnd("sunrise")
		require.NoError(t, err)
		assert.Nil(t, phase.Ends)
	})

	t.Run("deleting the phase General Registration starts with", func(t *testing.T) {
		tld := build()
		later := planGA("later", at(200), nil)
		tld.Phases[1].Ends = atPtr(200)
		require.NoError(t, tld.AddPhase(&later))
		// Without "ga", General Registration begins on day 200 and the
		// claims window ends long before 90 days into it.
		err := tld.DeletePhase("ga")
		assert.ErrorIs(t, err, ErrClaimsWindowTooShort)
		assert.Len(t, tld.Phases, 3)
	})

	t.Run("turning a phase into an end-date sunrise that registers first come", func(t *testing.T) {
		tld := build()
		tld.LaunchPlan.SunriseType = SunriseTypeEndDate
		tld.Phases[0] = planLaunch("sunrise", LaunchModeOpen, RegistrationModelFirstCome, at(-30), atPtr(31))
		tld.Phases[0].Starts = at(-30)
		now := time.Now().UTC()
		_, err := tld.SetPhaseLaunchSettings("sunrise", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelFirstCome, AcceptSignedMarks: true}, now, false)
		assert.ErrorIs(t, err, ErrSunriseNotByApplication)
		assert.Equal(t, LaunchModeOpen, tld.Phases[0].Launch.Mode)

		phase, err := tld.SetPhaseLaunchSettings("sunrise", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelApplication, AcceptSignedMarks: true}, now, false)
		require.NoError(t, err)
		assert.True(t, phase.IsSunrise())

		_, err = tld.SetPhaseLaunchSettings("nope", NewLaunchSettings(), now, false)
		assert.ErrorIs(t, err, ErrPhaseNotFound)
	})
}

func TestPhase_SunriseMarksFreezeAtStart(t *testing.T) {
	now := planDay(10)
	sunrise := planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, planDay(1), planDayPtr(31))
	changed := sunrise.Launch
	changed.RetainMarks = true
	assert.ErrorIs(t, sunrise.SetLaunchSettings(changed, now, false), ErrSunriseMarksFrozen)
	assert.NoError(t, sunrise.SetLaunchSettings(sunrise.Launch, now, false), "the same settings are no change")

	notStarted := planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, planDay(20), planDayPtr(51))
	assert.NoError(t, notStarted.SetLaunchSettings(changed, now, false))

	open := planLaunch("open", LaunchModeOpen, RegistrationModelFirstCome, planDay(1), planDayPtr(31))
	changed.Mode = LaunchModeOpen
	assert.NoError(t, open.SetLaunchSettings(changed, now, false), "only a sunrise reads the mark settings")
}

func TestPhase_UpdatePolicy(t *testing.T) {
	shorter := &PhasePolicy{MinLabelLength: 3}

	notStarted := planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, planDay(20), planDayPtr(51))
	notStarted.Policy = NewPhasePolicy()
	require.NoError(t, notStarted.UpdatePolicy(shorter, planDay(10)))
	assert.Equal(t, 3, notStarted.Policy.MinLabelLength)

	started := planLaunch("sunrise", LaunchModeSunrise, RegistrationModelFirstCome, planDay(1), planDayPtr(31))
	started.Policy = NewPhasePolicy()
	assert.ErrorIs(t, started.UpdatePolicy(shorter, planDay(10)), ErrSunrisePolicyFrozen)
	assert.Equal(t, NewPhasePolicy(), started.Policy, "a refused update leaves the policy alone")
	assert.NoError(t, started.UpdatePolicy(&PhasePolicy{}, planDay(10)), "an update that changes nothing is no change")
	assert.NoError(t, started.UpdatePolicy(nil, planDay(10)))
	assert.ErrorIs(t, started.UpdatePolicy(shorter, planDay(40)), ErrUpdateHistoricPhase)

	open := planLaunch("open", LaunchModeOpen, RegistrationModelFirstCome, planDay(1), planDayPtr(31))
	open.Policy = NewPhasePolicy()
	assert.NoError(t, open.UpdatePolicy(shorter, planDay(10)), "only a sunrise is fixed at its start")
	assert.Error(t, open.UpdatePolicy(&PhasePolicy{MinLabelLength: 40, MaxLabelLength: 10}, planDay(10)), "the result is validated")
	assert.Equal(t, 3, open.Policy.MinLabelLength)
}

func TestClaimsCoverage(t *testing.T) {
	tld := guideExample()
	sunrise, lrp, early, ga := &tld.Phases[0], &tld.Phases[1], &tld.Phases[2], &tld.Phases[3]

	t.Run("each phase shows its coverage", func(t *testing.T) {
		assert.Equal(t, ClaimsCoverage{State: ClaimsCoverageNotApplicable}, tld.ClaimsCoverageOf(sunrise))
		assert.Equal(t, ClaimsCoverage{State: ClaimsCoverageThroughout}, tld.ClaimsCoverageOf(lrp))
		assert.Equal(t, ClaimsCoverage{State: ClaimsCoverageThroughout}, tld.ClaimsCoverageOf(early))
		got := tld.ClaimsCoverageOf(ga)
		assert.Equal(t, ClaimsCoveragePartly, got.State)
		assert.Nil(t, got.From)
		require.NotNil(t, got.Until)
		assert.Equal(t, planDay(135), *got.Until)

		promo := planLaunch("promo", LaunchModeOpen, RegistrationModelFirstCome, planDay(400), planDayPtr(430))
		assert.Equal(t, ClaimsCoverageNone, tld.ClaimsCoverageOf(&promo).State)
		touching := planLaunch("touching", LaunchModeOpen, RegistrationModelFirstCome, planDay(135), planDayPtr(140))
		assert.Equal(t, ClaimsCoverageNone, tld.ClaimsCoverageOf(&touching).State, "the window's end is exclusive")
		straddles := planLaunch("straddles", LaunchModeOpen, RegistrationModelFirstCome, planDay(25), planDayPtr(40))
		got = tld.ClaimsCoverageOf(&straddles)
		assert.Equal(t, ClaimsCoveragePartly, got.State)
		require.NotNil(t, got.From)
		assert.Equal(t, planDay(31), *got.From)
		assert.Nil(t, got.Until)

		noPlan := &TLD{Name: "example"}
		assert.Equal(t, ClaimsCoverageNone, noPlan.ClaimsCoverageOf(ga).State)
	})

	t.Run("the one rule for a claims notice", func(t *testing.T) {
		// A name released on day 150, after the window closed on day 134, is
		// under claims through day 239 on its own clock.
		released, err := NewNameClaimsCoverage("released.example", planDay(150))
		require.NoError(t, err)
		assert.Equal(t, planDay(240), released.CoveredUntil)
		assert.True(t, tld.ReleaseNeedsClaimsCoverage(planDay(150)))
		assert.False(t, tld.ReleaseNeedsClaimsCoverage(planDay(10)), "released before the window opens: the window covers it")

		listed := &DNLEntry{Label: "released", LookupKey: "key", InsertedAt: planDay(-100)}
		tests := []struct {
			name   string
			phase  *Phase
			listed *DNLEntry
			cover  *NameClaimsCoverage
			at     time.Time
			want   bool
		}{
			{"a listed label in the LRP", lrp, listed, nil, planDay(35), true},
			{"a listed label on the last day of the window", ga, listed, nil, planDay(134), true},
			{"a listed label the day after", ga, listed, nil, planDay(135), false},
			{"a label not on the list", ga, nil, nil, planDay(60), false},
			{"a sunrise registration rests on its signed mark", sunrise, listed, nil, planDay(35), false},
			{"a released name on its last covered day", ga, listed, released, planDay(239), true},
			{"a released name the day after", ga, listed, released, planDay(240), false},
			{"a released name not on the list", ga, nil, released, planDay(200), false},
			{"another name after the window", ga, listed, nil, planDay(200), false},
			{"a label listed 23 hours ago needs no notice yet", ga, &DNLEntry{Label: "new", InsertedAt: planDay(60).Add(-23 * time.Hour)}, nil, planDay(60), false},
			{"a label listed 24 hours ago does", ga, &DNLEntry{Label: "new", InsertedAt: planDay(60).Add(-24 * time.Hour)}, nil, planDay(60), true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				assert.Equal(t, tt.want, tld.ClaimsRequiredAt(tt.phase, tt.listed, tt.cover, tt.at))
			})
		}
	})

	t.Run("an invalid released name", func(t *testing.T) {
		_, err := NewNameClaimsCoverage("example", planDay(1))
		assert.ErrorIs(t, err, ErrInvalidNameClaimsCoverage)
		_, err = NewNameClaimsCoverage("a.example", time.Time{})
		assert.ErrorIs(t, err, ErrInvalidNameClaimsCoverage)
		assert.True(t, errors.Is(err, ErrInvalidNameClaimsCoverage))
	})

	t.Run("a released name's coverage runs at least the 90 days", func(t *testing.T) {
		c, err := NewNameClaimsCoverage("a.example", planDay(150))
		require.NoError(t, err)
		assert.NoError(t, c.Validate(), "what the constructor returns holds")
		longer := *c
		longer.CoveredUntil = c.CoveredUntil.AddDate(0, 0, 30)
		assert.NoError(t, longer.Validate(), "more than the minimum is the operator's to give")
		short := *c
		short.CoveredUntil = c.CoveredUntil.Add(-time.Second)
		assert.ErrorIs(t, short.Validate(), ErrInvalidNameClaimsCoverage)
		short.CoveredUntil = c.ReleasedAt.Add(time.Hour)
		assert.ErrorIs(t, short.Validate(), ErrInvalidNameClaimsCoverage)
		var none *NameClaimsCoverage
		assert.ErrorIs(t, none.Validate(), ErrInvalidNameClaimsCoverage)
		assert.ErrorIs(t, (&NameClaimsCoverage{Name: "example", ReleasedAt: c.ReleasedAt, CoveredUntil: c.CoveredUntil}).Validate(), ErrInvalidNameClaimsCoverage)
		assert.ErrorIs(t, (&NameClaimsCoverage{Name: "a.example", CoveredUntil: c.CoveredUntil}).Validate(), ErrInvalidNameClaimsCoverage)
	})
}
