package entities

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// The launch plan (ADR 0026): what a TLD owes in rights protection at
// launch, under which round's rules, and the claims window that covers it.
// One value per TLD; a TLD with none owes nothing and behaves as it did
// before the plan existed.
//
// The plan checks itself (LaunchPlan.Check): every finding names the section
// of ICANN's requirements it comes from. A refusal is a MUST in that source
// and nothing else is refused; a warning is shown and never enforced.
// Phases need not touch: a stretch with no phase in force is a quiet period
// and the plan has nothing to say about it.

// Launch plan refusals. The Err* named in a PlanFinding is one of these.
var (
	ErrInvalidLaunchPlan = errors.New("invalid launch plan")
	// ErrLaunchPlanRefused wraps the findings a write would have caused.
	ErrLaunchPlanRefused = errors.New("the change breaks the TLD's launch plan")
	// ErrSunriseTypeUnset: the TLD has a sunrise phase and its plan does not
	// say whether the sunrise is Start-Date or End-Date.
	ErrSunriseTypeUnset = errors.New("the launch plan names no sunrise type")
	// ErrSunriseTooShort: a sunrise shorter than its type's minimum.
	ErrSunriseTooShort = errors.New("the sunrise is shorter than its type's minimum")
	// ErrSunriseNotByApplication: an End-Date sunrise allocates nothing
	// before it closes, so it collects applications.
	ErrSunriseNotByApplication = errors.New("an End-Date sunrise collects applications; it cannot register first come")
	// ErrSunrisePastGeneralRegistration: a sunrise that has not ended when
	// General Registration begins.
	ErrSunrisePastGeneralRegistration = errors.New("the sunrise runs past the start of General Registration")
	// ErrClaimsWindowTooShort: the claims window ends less than the
	// required days after General Registration begins.
	ErrClaimsWindowTooShort = errors.New("the claims window does not cover the first days of General Registration")
	// ErrClaimsWindowStartsLate: the claims window begins after General
	// Registration does.
	ErrClaimsWindowStartsLate = errors.New("the claims window begins after General Registration")
	// ErrLimitedRegistrationUncovered: a Limited Registration Period with a
	// part outside the claims window.
	ErrLimitedRegistrationUncovered = errors.New("a Limited Registration Period is not under claims throughout")
	// ErrSunriseUnsettled: a registration or allocation in another phase
	// while a sunrise of the TLD is open or has an application not final.
	ErrSunriseUnsettled = errors.New("the sunrise is not settled; nothing else is registered or allocated until it is")
	// ErrSunriseStillOpen: an allocation in an End-Date sunrise before it
	// has closed.
	ErrSunriseStillOpen = errors.New("an End-Date sunrise allocates nothing before it closes")
	// ErrSunriseShortened: a sunrise that has started ends no earlier than
	// it was going to.
	ErrSunriseShortened = errors.New("a sunrise that has started cannot be shortened")
	// ErrSunriseMarksFrozen: the mark settings of a sunrise that has
	// started.
	ErrSunriseMarksFrozen = errors.New("the mark settings cannot change once the sunrise has started")
	// ErrSunrisePolicyFrozen: the phase policy (who may register what) of a
	// sunrise that has started.
	ErrSunrisePolicyFrozen = errors.New("the phase policy cannot change once the sunrise has started")
	// ErrSunriseTypeFrozen: the sunrise type once a sunrise has started.
	ErrSunriseTypeFrozen = errors.New("the sunrise type cannot change once a sunrise has started")
	// ErrClaimsWindowShortened: a claims window that has started keeps its
	// start and ends no earlier than it was going to.
	ErrClaimsWindowShortened = errors.New("a claims window that has started cannot be shortened, moved or removed")
)

// RPMBasis is why a TLD owes rights protection mechanisms, or does not.
type RPMBasis string

const (
	// RPMBasisStandard: the Base Registry Agreement applies in full.
	RPMBasisStandard RPMBasis = "standard"
	// RPMBasisExemptBrand: a .Brand TLD (RA Specification 13 §4), exempt
	// until it implements sunrise or claims.
	RPMBasisExemptBrand RPMBasis = "exempt-brand"
	// RPMBasisExemptCodeOfConduct: exempt from the Code of Conduct (RA
	// Specification 9 §§6-7), on the same terms.
	RPMBasisExemptCodeOfConduct RPMBasis = "exempt-code-of-conduct"
	// RPMBasisNotApplicable: no ICANN agreement governs the TLD (a ccTLD, a
	// second-level registry).
	RPMBasisNotApplicable RPMBasis = "not-applicable"
)

// IsValid reports whether b is one of the four bases.
func (b RPMBasis) IsValid() bool {
	switch b {
	case RPMBasisStandard, RPMBasisExemptBrand, RPMBasisExemptCodeOfConduct, RPMBasisNotApplicable:
		return true
	}
	return false
}

// IsExempt reports whether the TLD is exempt until it elects rights
// protection.
func (b RPMBasis) IsExempt() bool {
	return b == RPMBasisExemptBrand || b == RPMBasisExemptCodeOfConduct
}

// SunriseType is the sunrise a TLD files (TMCH Requirements §2.2.1).
type SunriseType string

const (
	// SunriseTypeStartDate may allocate while it runs; at least 30 days.
	SunriseTypeStartDate SunriseType = "start-date"
	// SunriseTypeEndDate allocates nothing before it closes; at least 60
	// days.
	SunriseTypeEndDate SunriseType = "end-date"
)

// IsValid reports whether t is one of the two types.
func (t SunriseType) IsValid() bool {
	return t == SunriseTypeStartDate || t == SunriseTypeEndDate
}

// MinimumDays is the shortest sunrise of this type, in days.
func (t SunriseType) MinimumDays() int {
	if t == SunriseTypeEndDate {
		return 60
	}
	return 30
}

// RPMRuleset is the round whose requirements apply to a TLD. Everything
// that differs by round is answered here and nowhere else.
type RPMRuleset string

const (
	RPMRuleset2012 RPMRuleset = "2012"
	RPMRuleset2026 RPMRuleset = "2026"
)

// IsValid reports whether r is a round this registry knows.
func (r RPMRuleset) IsValid() bool { return r == RPMRuleset2012 || r == RPMRuleset2026 }

// AcceptanceCutoff is the earliest a claims notice's acceptance may have
// been for a registration at now: 48 hours before under the 2012 rules (RFC
// 9361 §5.3.2), twelve calendar months before under the 2026 rules (TMCH
// Requirements §3.4.4), so a year with a leap day is a whole year.
func (r RPMRuleset) AcceptanceCutoff(now time.Time) time.Time {
	if r == RPMRuleset2026 {
		return now.AddDate(0, -12, 0)
	}
	return now.Add(-48 * time.Hour)
}

// ClaimsNoticeVersion is the version of the claims notice the round uses.
func (r RPMRuleset) ClaimsNoticeVersion() string {
	if r == RPMRuleset2026 {
		return "01"
	}
	return "1.0"
}

// ClaimsPeriodDays is how long General Registration is under claims at
// least (TMCH Requirements §3.2.1), and how long a released name is
// (§2.4.3).
const ClaimsPeriodDays = 90

// ClaimsWindow is the time a TLD's registrations are under Claims Services:
// [Starts, Ends), as a phase's window is, open-ended when Ends is nil.
type ClaimsWindow struct {
	Starts time.Time  `json:"starts"`
	Ends   *time.Time `json:"ends"`
}

// Covers reports whether the window covers the instant.
func (w ClaimsWindow) Covers(at time.Time) bool {
	return !at.Before(w.Starts) && (w.Ends == nil || at.Before(*w.Ends))
}

// coversSpan reports whether the window covers [from, to), open-ended when
// to is nil.
func (w ClaimsWindow) coversSpan(from time.Time, to *time.Time) bool {
	if from.Before(w.Starts) {
		return false
	}
	if w.Ends == nil {
		return true
	}
	return to != nil && !to.After(*w.Ends)
}

// LaunchPlan is a TLD's launch plan.
type LaunchPlan struct {
	Basis   RPMBasis   `json:"basis" example:"standard"`
	Ruleset RPMRuleset `json:"ruleset" example:"2026"`
	// SunriseType governs every sunrise phase of the TLD; empty while the
	// TLD plans none.
	SunriseType SunriseType `json:"sunriseType,omitempty" example:"start-date"`
	// Claims is the claims window; nil when the TLD has none.
	Claims *ClaimsWindow `json:"claims,omitempty"`
}

// Validate checks the plan holds together on its own: known values, UTC
// times, a window that ends after it starts. What it means for the TLD's
// phases is Check's to say.
func (p LaunchPlan) Validate() error {
	if !p.Basis.IsValid() {
		return fmt.Errorf("%w: basis %q", ErrInvalidLaunchPlan, p.Basis)
	}
	if !p.Ruleset.IsValid() {
		return fmt.Errorf("%w: ruleset %q", ErrInvalidLaunchPlan, p.Ruleset)
	}
	if p.SunriseType != "" && !p.SunriseType.IsValid() {
		return fmt.Errorf("%w: sunrise type %q", ErrInvalidLaunchPlan, p.SunriseType)
	}
	if w := p.Claims; w != nil {
		if w.Starts.IsZero() {
			return fmt.Errorf("%w: the claims window has no start", ErrInvalidLaunchPlan)
		}
		if !IsUTC(w.Starts) || (w.Ends != nil && !IsUTC(*w.Ends)) {
			return fmt.Errorf("%w: claims window: %w", ErrInvalidLaunchPlan, ErrTimeStampNotUTC)
		}
		if w.Ends != nil && !w.Ends.After(w.Starts) {
			return fmt.Errorf("%w: claims window: %w", ErrInvalidLaunchPlan, ErrEndDateBeforeStart)
		}
	}
	return nil
}

// clone returns a copy that shares nothing with p.
func (p *LaunchPlan) clone() *LaunchPlan {
	if p == nil {
		return nil
	}
	c := *p
	if p.Claims != nil {
		w := *p.Claims
		if w.Ends != nil {
			e := *w.Ends
			w.Ends = &e
		}
		c.Claims = &w
	}
	return &c
}

// PlanSeverity is how much a finding weighs.
type PlanSeverity string

const (
	// PlanRefusal: a MUST of the source. A write that would cause it is
	// refused.
	PlanRefusal PlanSeverity = "refusal"
	// PlanWarning: shown and never enforced. Notice periods are warnings:
	// ICANN may consent to less, and the registry cannot see what was filed.
	PlanWarning PlanSeverity = "warning"
)

// Finding codes, stable for the API, the UI and the documentation.
const (
	PlanFindingSunriseTypeUnset        = "sunrise-type-unset"
	PlanFindingSunriseTooShort         = "sunrise-too-short"
	PlanFindingSunriseNotByApplication = "sunrise-not-by-application"
	PlanFindingSunrisePastGR           = "sunrise-past-general-registration"
	PlanFindingClaimsTooShort          = "claims-window-too-short"
	PlanFindingClaimsStartsLate        = "claims-window-starts-late"
	PlanFindingLRPUncovered            = "limited-registration-uncovered"
	PlanFindingSunriseMissing          = "sunrise-missing"
	PlanFindingClaimsMissing           = "claims-window-missing"
	PlanFindingExemptionElected        = "exemption-elected"
	PlanFindingSunriseNotice           = "sunrise-notice"
	PlanFindingClaimsNotice            = "claims-notice"
)

// PlanFinding is one thing the plan has to say about the TLD.
type PlanFinding struct {
	Code     string       `json:"code"`
	Severity PlanSeverity `json:"severity"`
	// Source is where the rule is written, e.g. "TMCH §2.2.1".
	Source  string `json:"source"`
	Message string `json:"message"`
	// Phase is the phase the finding is about; empty when it is about the
	// plan itself.
	Phase ClIDType `json:"phase,omitempty"`
	// Err is the refusal's sentinel; nil on a warning.
	Err error `json:"-"`
}

// key identifies a finding across two checks of one TLD.
func (f PlanFinding) key() string { return f.Code + "/" + f.Phase.String() }

// PlanFindings is what a check returned.
type PlanFindings []PlanFinding

// Refusals returns the findings that are refusals.
func (fs PlanFindings) Refusals() PlanFindings {
	var out PlanFindings
	for _, f := range fs {
		if f.Severity == PlanRefusal {
			out = append(out, f)
		}
	}
	return out
}

// Has reports whether a finding of the code is among them.
func (fs PlanFindings) Has(code string) bool {
	return slices.ContainsFunc(fs, func(f PlanFinding) bool { return f.Code == code })
}

// refusedBy returns the error for the refusals of after that before did not
// already have: what a write caused. Nil when it caused none, so a TLD with
// an old violation can still be changed, and mended one step at a time.
func refusedBy(before, after PlanFindings) error {
	had := map[string]struct{}{}
	for _, f := range before.Refusals() {
		had[f.key()] = struct{}{}
	}
	var errs []error
	for _, f := range after.Refusals() {
		if _, ok := had[f.key()]; !ok {
			errs = append(errs, fmt.Errorf("%w (%s): %s", f.Err, f.Source, f.Message))
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrLaunchPlanRefused, errors.Join(errs...))
}

// GeneralRegistrationStart is when General Registration begins: the start
// of the TLD's first GA phase (TMCH Requirements §2). It is derived, never
// stored; false when the TLD has no GA phase.
func (t *TLD) GeneralRegistrationStart() (time.Time, bool) {
	var first time.Time
	found := false
	for i := range t.Phases {
		if t.Phases[i].Type != PhaseTypeGA {
			continue
		}
		if !found || t.Phases[i].Starts.Before(first) {
			first, found = t.Phases[i].Starts, true
		}
	}
	return first, found
}

// sunrisePhases returns the TLD's sunrise phases, in its order.
func (t *TLD) sunrisePhases() []*Phase {
	var out []*Phase
	for i := range t.Phases {
		if t.Phases[i].IsSunrise() {
			out = append(out, &t.Phases[i])
		}
	}
	return out
}

// LimitedRegistrationSpan is the part of phase that is a Limited
// Registration Period of the TLD (TMCH Requirements §3.2.4): what a launch
// phase that is not a sunrise spends between the start of the TLD's first
// sunrise and General Registration, [from, to), open-ended when to is nil.
// It is the time that counts, not when the phase opened: a phase that opens
// before the sunrise and is still open after it starts is one from then. A
// phase that ends before the sunrise starts (a launch program), one that
// starts once General Registration has begun, and any phase of a TLD with
// no sunrise have none.
func (t *TLD) LimitedRegistrationSpan(phase *Phase) (from time.Time, to *time.Time, ok bool) {
	if phase.Type != PhaseTypeLaunch || phase.IsSunrise() {
		return from, nil, false
	}
	sunrises := t.sunrisePhases()
	if len(sunrises) == 0 {
		return from, nil, false
	}
	from = sunrises[0].Starts
	for _, s := range sunrises {
		if s.Starts.Before(from) {
			from = s.Starts
		}
	}
	if phase.Starts.After(from) {
		from = phase.Starts
	}
	to = phase.Ends
	if gr, hasGR := t.GeneralRegistrationStart(); hasGR && (to == nil || to.After(gr)) {
		to = &gr
	}
	if to != nil && !to.After(from) {
		return from, nil, false
	}
	return from, to, true
}

// IsLimitedRegistrationPeriod reports whether any part of phase is a
// Limited Registration Period of the TLD (LimitedRegistrationSpan).
func (t *TLD) IsLimitedRegistrationPeriod(phase *Phase) bool {
	_, _, ok := t.LimitedRegistrationSpan(phase)
	return ok
}

// Check says what the plan finds in the TLD's phases as of now.
func (p LaunchPlan) Check(t *TLD, now time.Time) PlanFindings {
	var fs PlanFindings
	refuse := func(code, source string, err error, phase ClIDType, format string, args ...any) {
		fs = append(fs, PlanFinding{Code: code, Severity: PlanRefusal, Source: source, Message: fmt.Sprintf(format, args...), Phase: phase, Err: err})
	}
	warn := func(code, source string, phase ClIDType, format string, args ...any) {
		fs = append(fs, PlanFinding{Code: code, Severity: PlanWarning, Source: source, Message: fmt.Sprintf(format, args...), Phase: phase})
	}
	day := 24 * time.Hour
	gr, hasGR := t.GeneralRegistrationStart()
	sunrises := t.sunrisePhases()

	for _, s := range sunrises {
		if p.SunriseType == "" {
			refuse(PlanFindingSunriseTypeUnset, "TMCH §2.2.1", ErrSunriseTypeUnset, s.Name,
				"%s is a sunrise and the plan does not say whether the sunrise is start-date or end-date", s.Name)
		} else {
			minimum := time.Duration(p.SunriseType.MinimumDays()) * day
			if s.Ends != nil && s.Ends.Sub(s.Starts) < minimum {
				refuse(PlanFindingSunriseTooShort, "TMCH §2.2.1", ErrSunriseTooShort, s.Name,
					"%s lasts %s; a %s sunrise lasts at least %d days", s.Name, s.Ends.Sub(s.Starts).Round(time.Hour), p.SunriseType, p.SunriseType.MinimumDays())
			}
			if p.SunriseType == SunriseTypeEndDate && s.Launch.Model != RegistrationModelApplication {
				refuse(PlanFindingSunriseNotByApplication, "TMCH §2.2.1", ErrSunriseNotByApplication, s.Name,
					"%s registers first come; an end-date sunrise allocates nothing before it closes", s.Name)
			}
			if p.SunriseType == SunriseTypeStartDate && !s.HasStartedAt(now) && s.Starts.Sub(now) < 30*day {
				warn(PlanFindingSunriseNotice, "TMCH §2.1.1", s.Name,
					"%s starts in less than 30 days; a start-date sunrise needs 30 days' notice to ICANN, or 10 for a rescheduled one", s.Name)
			}
		}
		if hasGR && (s.Ends == nil || s.Ends.After(gr)) {
			refuse(PlanFindingSunrisePastGR, "TMCH §2, §3.2.1", ErrSunrisePastGeneralRegistration, s.Name,
				"%s has not ended when General Registration begins on %s", s.Name, gr.Format(time.RFC3339))
		}
	}

	if w := p.Claims; w != nil && hasGR {
		if w.Starts.After(gr) {
			refuse(PlanFindingClaimsStartsLate, "TMCH §3.2.1", ErrClaimsWindowStartsLate, "",
				"the claims window starts on %s, after General Registration begins on %s", w.Starts.Format(time.RFC3339), gr.Format(time.RFC3339))
		}
		if required := gr.Add(ClaimsPeriodDays * day); w.Ends != nil && w.Ends.Before(required) {
			refuse(PlanFindingClaimsTooShort, "TMCH §3.2.1", ErrClaimsWindowTooShort, "",
				"the claims window ends on %s; it must run to %s, %d days into General Registration", w.Ends.Format(time.RFC3339), required.Format(time.RFC3339), ClaimsPeriodDays)
		}
	}

	for i := range t.Phases {
		lrp := &t.Phases[i]
		from, to, ok := t.LimitedRegistrationSpan(lrp)
		if !ok {
			continue
		}
		if p.Claims == nil || !p.Claims.coversSpan(from, to) {
			refuse(PlanFindingLRPUncovered, "TMCH §3.2.5", ErrLimitedRegistrationUncovered, lrp.Name,
				"%s is a Limited Registration Period and the claims window does not cover all of it", lrp.Name)
		}
		if !lrp.HasStartedAt(now) && lrp.Starts.Sub(now) < 4*day {
			warn(PlanFindingClaimsNotice, "TMCH §3.1.2", lrp.Name,
				"%s starts in less than 4 days; a Limited Registration Period needs 4 days' notice to ICANN", lrp.Name)
		}
	}
	if w := p.Claims; w != nil && w.Starts.After(now) && w.Starts.Sub(now) < 4*day {
		warn(PlanFindingClaimsNotice, "TMCH §3.1.2", "",
			"the claims window starts in less than 4 days; a Claims Period needs 4 days' notice to ICANN")
	}

	switch {
	case p.Basis == RPMBasisStandard:
		if len(sunrises) == 0 {
			warn(PlanFindingSunriseMissing, "TMCH §2", "", "the TLD owes a sunrise and has no sunrise phase")
		}
		if p.Claims == nil {
			warn(PlanFindingClaimsMissing, "TMCH §3.2.1", "", "the TLD owes a claims period and has no claims window")
		}
	case p.Basis.IsExempt() && (len(sunrises) > 0 || p.Claims != nil):
		warn(PlanFindingExemptionElected, "RA Specification 13 §4, Specification 9 §§6-7", "",
			"the TLD is exempt and plans a sunrise or claims; implementing either makes every rights protection requirement apply, on 30 days' notice to ICANN")
	}
	return fs
}

// PlanFindings is what the TLD's plan finds as of now; none when the TLD
// has no plan.
func (t *TLD) PlanFindings(now time.Time) PlanFindings {
	if t.LaunchPlan == nil {
		return nil
	}
	return t.LaunchPlan.Check(t, now)
}

// planned applies change to the TLD and refuses it (ErrLaunchPlanRefused)
// if it caused a refusal the plan did not already have, leaving the TLD as
// it was. A TLD with no plan, before and after, is changed freely.
func (t *TLD) planned(now time.Time, change func() error) error {
	before := t.PlanFindings(now)
	phases := slices.Clone(t.Phases)
	plan := t.LaunchPlan.clone()
	restore := func() { t.Phases, t.LaunchPlan = phases, plan }
	if err := change(); err != nil {
		restore()
		return err
	}
	if err := refusedBy(before, t.PlanFindings(now)); err != nil {
		restore()
		return err
	}
	return nil
}

// SetLaunchPlan replaces the TLD's launch plan as of now; nil removes it.
// The plan must hold together (Validate) and must not cause a refusal the
// TLD did not already have (ErrLaunchPlanRefused). What has started is
// fixed: the sunrise type once a sunrise has started (ErrSunriseTypeFrozen),
// and a claims window that has started keeps its start, ends no earlier and
// is not removed (ErrClaimsWindowShortened). One that has an end keeps
// having one: made open-ended, it could be given an earlier end in a second
// write. One that started open-ended may be given an end that is still
// ahead, or it could never end.
func (t *TLD) SetLaunchPlan(plan *LaunchPlan, now time.Time) error {
	if plan != nil {
		if err := plan.Validate(); err != nil {
			return err
		}
	}
	if old := t.LaunchPlan; old != nil {
		newType := SunriseType("")
		var newWindow *ClaimsWindow
		if plan != nil {
			newType, newWindow = plan.SunriseType, plan.Claims
		}
		if old.SunriseType != newType && slices.ContainsFunc(t.sunrisePhases(), func(s *Phase) bool { return s.HasStartedAt(now) }) {
			return ErrSunriseTypeFrozen
		}
		if w := old.Claims; w != nil && !now.Before(w.Starts) {
			switch {
			case newWindow == nil, !newWindow.Starts.Equal(w.Starts):
				return ErrClaimsWindowShortened
			case w.Ends != nil && (newWindow.Ends == nil || newWindow.Ends.Before(*w.Ends)):
				return ErrClaimsWindowShortened
			case newWindow.Ends != nil && w.Ends == nil && newWindow.Ends.Before(now):
				return ErrClaimsWindowShortened
			}
		}
	}
	return t.planned(now, func() error {
		t.LaunchPlan = plan.clone()
		return nil
	})
}

// SunriseSettledFor is the rule that sunrise settles first (ADR 0026
// decision 4, TMCH Requirements §2.2.4): while a sunrise of the TLD has
// started and has not closed, or has an application that is not final, no
// name is registered or allocated in any other phase (ErrSunriseUnsettled).
// It holds for both sunrise types. A registration or allocation in a
// sunrise itself passes, and so does one by the operator acting as
// registrar. Intake is not asked here: another phase may collect
// applications while the sunrise runs.
//
// openSunriseApplications says whether any sunrise of the TLD has an
// application that is not final. A TLD with no plan is not gated.
func (t *TLD) SunriseSettledFor(phase *Phase, registrar *Registrar, openSunriseApplications bool, now time.Time) error {
	if t.LaunchPlan == nil || (phase != nil && phase.IsSunrise()) {
		return nil
	}
	if registrar != nil && registrar.IsOperatorActingAsRegistrar() {
		return nil
	}
	for _, s := range t.sunrisePhases() {
		if s.IsActiveAt(now) {
			return fmt.Errorf("%w: %s is open", ErrSunriseUnsettled, s.Name)
		}
	}
	if openSunriseApplications {
		return fmt.Errorf("%w: a sunrise application is not final", ErrSunriseUnsettled)
	}
	return nil
}

// SunriseApplicationPhases names the sunrise phases of the TLD that have
// started and collect applications: the phases whose applications, while
// any is not final, keep the sunrise unsettled (SunriseSettledFor). A TLD
// with no plan is not gated and names none.
func (t *TLD) SunriseApplicationPhases(now time.Time) []ClIDType {
	if t.LaunchPlan == nil {
		return nil
	}
	var names []ClIDType
	for _, s := range t.sunrisePhases() {
		if s.HasStartedAt(now) && s.Launch.Model == RegistrationModelApplication {
			names = append(names, s.Name)
		}
	}
	return names
}

// SunriseAllocatesAt reports whether a name may be allocated in phase at
// now: an End-Date sunrise allocates nothing before it closes
// (ErrSunriseStillOpen, TMCH Requirements §2.2.1). Every other phase, and a
// TLD with no plan, allocates as before.
func (t *TLD) SunriseAllocatesAt(phase *Phase, now time.Time) error {
	if t.LaunchPlan == nil || phase == nil || !phase.IsSunrise() || t.LaunchPlan.SunriseType != SunriseTypeEndDate {
		return nil
	}
	if !phase.HasEndedAt(now) {
		return fmt.Errorf("%w: %s", ErrSunriseStillOpen, phase.Name)
	}
	return nil
}
