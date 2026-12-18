package entities

import (
	"errors"
	"fmt"
)

// Launch phase refusals. The resolution errors (a phase named but not a
// launch phase, not active, ambiguous) are in registration_context.go.
var (
	ErrInvalidLaunchMode        = errors.New("invalid launch mode")
	ErrInvalidRegistrationModel = errors.New("invalid registration model")
	ErrInvalidLaunchSettings    = errors.New("invalid launch settings")
	ErrLaunchSettingsOnGA       = errors.New("launch settings apply to launch phases only")
	ErrLaunchModeFrozen         = errors.New("the launch mode cannot change once the phase has started")
	ErrLaunchModelFrozen        = errors.New("the registration model cannot change once the phase has started or has applications")
	// ErrLaunchModeUnsupported: the phase is a sunrise, and what was asked
	// of it is not served yet: a registration without a signed mark (the
	// admin API's), an application, or a sunrise that takes code marks
	// only (roadmap 9c).
	ErrLaunchModeUnsupported = errors.New("this is not yet supported in a sunrise phase")
	// ErrSunriseNotConfigured: this process lacks what a sunrise
	// registration needs (the signed mark reader, the Clearinghouse data or
	// the trademark record store). It is the registry's fault, never the
	// registrar's, so no interface maps it to a policy refusal.
	ErrSunriseNotConfigured = errors.New("this registry process is not set up to take sunrise registrations")
	// ErrSignedMarkRequired: a registration in a sunrise carries exactly
	// one signed mark, as an <smd:encodedSignedMark> (RFC 8334 §2.6.3).
	ErrSignedMarkRequired = errors.New("a registration in a sunrise phase carries one signed mark, as an <smd:encodedSignedMark>")
	// ErrClaimsNotAPhase: claims is coverage on the TLD (its launch plan's
	// claims window), not a mode a phase can be stored with (ADR 0026).
	ErrClaimsNotAPhase = errors.New("claims is not a launch phase; set the claims window in the TLD's launch plan")
	// ErrPhaseCollectsApplications: the phase collects applications, so a
	// name in it is claimed by filing one and won by allocation, never by a
	// registration made at once.
	ErrPhaseCollectsApplications = errors.New("this phase collects applications; it accepts no registrations")
	// ErrPhaseRegistersAtOnce: the phase registers at once (first come), so
	// no application can be filed in it.
	ErrPhaseRegistersAtOnce = errors.New("this phase registers at once; it collects no applications")
	// ErrLaunchCreateTypeMismatch: a <launch:create type="application">
	// in a first-come phase, or type="registration" in an application
	// phase (RFC 8334 §3.3).
	ErrLaunchCreateTypeMismatch = errors.New("the launch create type does not match the phase's registration model")
	// ErrLaunchEvidenceUnsupported: a create carried trademark evidence
	// the registry does not take there: a mark outside a sunrise, or a
	// code mark or claims notice, which nothing verifies yet (roadmap
	// 9c-9d).
	ErrLaunchEvidenceUnsupported = errors.New("this trademark evidence is not taken here: a signed mark is taken in a sunrise phase only, as an <smd:encodedSignedMark>, and code marks and claims notices are not yet verified")
	// ErrLaunchCheckFormUnsupported: a <launch:check> of the claims or
	// trademark form; only the availability form is served.
	ErrLaunchCheckFormUnsupported = errors.New("only the availability check form (type=\"avail\") is served")
)

// LaunchMode is what kind of launch phase a phase is, in the terms of RFC
// 8334 §2.3: the value a registrar sends in <launch:phase>. A sunrise needs
// signed marks verified, which nothing does yet; until then registrations
// in one are refused. Four modes can be stored on a phase; the fifth value
// of RFC 8334, claims, is only ever sent (LaunchModeClaims).
type LaunchMode string

const (
	// LaunchModeOpen is an open registration phase under launch terms
	// (RFC 8334: "open").
	LaunchModeOpen LaunchMode = "open"
	// LaunchModeLandrush is a landrush phase, usually by application.
	LaunchModeLandrush LaunchMode = "landrush"
	// LaunchModeCustom is a registry-defined phase, named by the registrar
	// with the name attribute of <launch:phase>.
	LaunchModeCustom LaunchMode = "custom"
	// LaunchModeSunrise is a trademark sunrise: a registration needs a
	// signed mark. Not yet supported over EPP.
	LaunchModeSunrise LaunchMode = "sunrise"
)

// LaunchModeClaims is the fifth value of <launch:phase>: what a registrar
// sends with a claims notice. No phase has this mode (ADR 0026 decision 1):
// claims is coverage on the TLD, and the value resolves to the phase in
// force (TLD.RegistrationContextAt). It is untyped so that it is not listed
// among the modes a phase can be given.
const LaunchModeClaims = "claims"

// String returns the mode as RFC 8334 spells it.
func (m LaunchMode) String() string { return string(m) }

// IsValid reports whether m is one of the four modes a phase can have.
func (m LaunchMode) IsValid() bool {
	switch m {
	case LaunchModeOpen, LaunchModeLandrush, LaunchModeCustom, LaunchModeSunrise:
		return true
	}
	return false
}

// RegistrationModel is how a create in a launch phase is answered: a
// registration at once, or an application the registry allocates later.
type RegistrationModel string

const (
	// RegistrationModelFirstCome registers the domain at once, as in GA,
	// under the launch phase's prices, fees and policy.
	RegistrationModelFirstCome RegistrationModel = "first-come"
	// RegistrationModelApplication creates a pending application (RFC 8334
	// §2.1); the registry allocates at most one per name, usually once the
	// phase has ended.
	RegistrationModelApplication RegistrationModel = "application"
)

// String returns the model's name.
func (m RegistrationModel) String() string { return string(m) }

// IsValid reports whether m is one of the two models.
func (m RegistrationModel) IsValid() bool {
	return m == RegistrationModelFirstCome || m == RegistrationModelApplication
}

// LaunchSettings is what a launch phase is and how it registers: the
// value object a Phase of type Launch carries beside its PhasePolicy
// (which it shares with GA phases). A GA phase carries the zero value.
//
// The mark settings say which forms of trademark evidence a sunrise
// accepts (RFC 8334 §2.6: a signed mark, encoded or not, or a mark with a
// validator code) and whether the marks are kept with the applications
// (§3.1.2, includeMark). They are stored and validated now, and read when
// sunrise support lands.
type LaunchSettings struct {
	Mode  LaunchMode        `json:"mode,omitempty" example:"landrush"`
	Model RegistrationModel `json:"model,omitempty" example:"application"`
	// AcceptSignedMarks accepts <smd:signedMark> and <smd:encodedSignedMark>.
	AcceptSignedMarks bool `json:"acceptSignedMarks"`
	// AcceptCodeMarks accepts <launch:codeMark> (a mark with a validator code).
	AcceptCodeMarks bool `json:"acceptCodeMarks"`
	// RetainMarks keeps the marks given with applications.
	RetainMarks bool `json:"retainMarks"`
}

// NewLaunchSettings returns the defaults of a launch phase: open, first
// come, signed marks accepted should the mode become sunrise.
func NewLaunchSettings() LaunchSettings {
	return LaunchSettings{Mode: LaunchModeOpen, Model: RegistrationModelFirstCome, AcceptSignedMarks: true}
}

// IsZero reports whether s is the zero value, as a GA phase carries.
func (s LaunchSettings) IsZero() bool { return s == LaunchSettings{} }

// Validate checks the mode and model are known and that a sunrise accepts
// at least one form of mark.
func (s LaunchSettings) Validate() error {
	if s.Mode == LaunchModeClaims {
		return ErrClaimsNotAPhase
	}
	if !s.Mode.IsValid() {
		return fmt.Errorf("%w: %q", ErrInvalidLaunchMode, s.Mode)
	}
	if !s.Model.IsValid() {
		return fmt.Errorf("%w: %q", ErrInvalidRegistrationModel, s.Model)
	}
	if s.Mode == LaunchModeSunrise && !s.AcceptSignedMarks && !s.AcceptCodeMarks {
		return fmt.Errorf("%w: a sunrise must accept signed marks or code marks", ErrInvalidLaunchSettings)
	}
	return nil
}

// AdmitsRegistration reports whether a registration (a domain created at
// once) may be made under these settings: not in a phase needing
// verification, where a registration rests on a signed mark
// (ErrLaunchModeUnsupported; AdmitsRegistrationOnMark), and not in
// an application phase (ErrPhaseCollectsApplications: its names are won by
// allocation, LaunchApplication). The zero value, a GA phase's, admits.
func (s LaunchSettings) AdmitsRegistration() error {
	switch {
	case s.RequiresVerification():
		return ErrLaunchModeUnsupported
	case s.Model == RegistrationModelApplication:
		return ErrPhaseCollectsApplications
	}
	return nil
}

// AdmitsRegistrationOnMark reports whether a registration resting on a
// verified signed mark may be made under these settings: in a sunrise that
// registers at once and accepts signed marks. A sunrise that collects
// applications, or takes code marks only, is ErrLaunchModeUnsupported
// until those are served; any other phase takes no mark
// (ErrLaunchEvidenceUnsupported).
func (s LaunchSettings) AdmitsRegistrationOnMark() error {
	switch {
	case !s.RequiresVerification():
		return ErrLaunchEvidenceUnsupported
	case s.Mode != LaunchModeSunrise, s.Model == RegistrationModelApplication, !s.AcceptSignedMarks:
		return ErrLaunchModeUnsupported
	}
	return nil
}

// AdmitsApplication reports whether an application may be filed under
// these settings: in an application phase that needs no verification.
// A first-come phase is ErrPhaseRegistersAtOnce.
func (s LaunchSettings) AdmitsApplication() error {
	switch {
	case s.RequiresVerification():
		return ErrLaunchModeUnsupported
	case s.Model != RegistrationModelApplication:
		return ErrPhaseRegistersAtOnce
	}
	return nil
}

// RequiresVerification reports whether registrations in this phase need a
// signed mark verified: a sunrise. Whether a registration needs a claims
// notice is not the phase's to say (TLD.ClaimsRequiredAt).
//
// A phase still stored with the retired mode claims answers true as well.
// The migration deletes those, but an instance of the release before it,
// still running while nodes are replaced, can write one after the
// migration ran; it keeps refusing registrations, as it did, until the
// next start deletes it.
func (s LaunchSettings) RequiresVerification() bool {
	return s.Mode == LaunchModeSunrise || s.Mode == LaunchModeClaims
}

// sameMarks reports whether s and o accept and keep the same marks.
func (s LaunchSettings) sameMarks(o LaunchSettings) bool {
	return s.AcceptSignedMarks == o.AcceptSignedMarks && s.AcceptCodeMarks == o.AcceptCodeMarks && s.RetainMarks == o.RetainMarks
}
