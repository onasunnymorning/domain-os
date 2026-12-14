package entities

import (
	"errors"
	"fmt"
	"time"
)

// Phase resolution refusals, answered to a registrar naming a phase it
// cannot register in.
var (
	ErrPhaseNotLaunch          = errors.New("the phase named is not a launch phase")
	ErrPhaseNotActive          = errors.New("the phase named is not active")
	ErrLaunchPhaseAmbiguous    = errors.New("more than one launch phase of this mode is active; name the phase")
	ErrLaunchPhaseModeMismatch = errors.New("the phase named is not of the mode given")
)

// PhaseRef is how a registration names the phase it wants: by name (the
// admin API's phase parameter, or the name attribute of <launch:phase>),
// by launch mode (the value of <launch:phase>, RFC 8334 §2.3), or by
// both. The zero value asks for the current GA phase.
type PhaseRef struct {
	Name ClIDType
	Mode LaunchMode
}

// IsGA reports whether the ref names no phase, so the GA phase applies: no
// name, and no mode or the mode claims, which is no phase's mode (ADR 0026)
// and with no name means the phase in force.
func (r PhaseRef) IsGA() bool {
	return r.Name == "" && (r.Mode == "" || r.Mode == LaunchModeClaims)
}

// RegistrationContext is what governs a registration at an instant: the
// phase whose prices, fees and policy apply, and whether the TLD's claims
// window covers a registration in it then (ADR 0026 decision 1). Claims is
// about the TLD and the instant, not the phase, with one exception: a
// registration in a sunrise rests on a signed mark and is never under
// claims. A name released from reservation has a window of its own that
// this does not know; TLD.ClaimsRequiredAt takes both. Nothing reads Claims
// until claims support lands (roadmap 9d).
type RegistrationContext struct {
	Phase  *Phase
	Claims bool
}

// RegistrationContextAt is the one rule for which phase governs a
// registration at now, for the admin API and EPP alike.
//
// With no ref, it is the GA phase in force (ErrNoActivePhase if none): GA
// is never named. A name must be a launch phase of this TLD
// (ErrPhaseNotFound, ErrPhaseNotLaunch), of the mode given if one is
// (ErrLaunchPhaseModeMismatch), and active at now (ErrPhaseNotActive). A
// mode alone picks the active launch phase of that mode: none is
// ErrPhaseNotActive, more than one ErrLaunchPhaseAmbiguous, so a registrar
// need name the phase only when two of one mode are open at once.
//
// The mode claims names no phase of its own, since no phase has it: it is
// what a registrar sends with a claims notice (RFC 8334 §2.3), and resolves
// to the phase in force, GA when no name is given and the launch phase
// named when one is, whatever that phase's mode.
//
// Allocation of an application after its phase has ended does not go
// through here: it registers in the application's phase as recorded.
func (t *TLD) RegistrationContextAt(ref PhaseRef, now time.Time) (RegistrationContext, error) {
	rc := RegistrationContext{}
	if ref.Mode == LaunchModeClaims {
		ref.Mode = ""
	}
	switch {
	case ref.IsGA():
		phase, err := t.GAPhaseAt(now)
		if err != nil {
			return rc, err
		}
		rc.Phase = phase
	case ref.Name != "":
		phase, err := t.FindPhaseByName(ref.Name)
		if err != nil {
			return rc, err
		}
		if phase.Type != PhaseTypeLaunch {
			return rc, fmt.Errorf("%w: %s", ErrPhaseNotLaunch, ref.Name)
		}
		if ref.Mode != "" && phase.Launch.Mode != ref.Mode {
			return rc, fmt.Errorf("%w: %s is %s, not %s", ErrLaunchPhaseModeMismatch, ref.Name, phase.Launch.Mode, ref.Mode)
		}
		if !phase.IsActiveAt(now) {
			return rc, fmt.Errorf("%w: %s", ErrPhaseNotActive, ref.Name)
		}
		p := *phase
		rc.Phase = &p
	default:
		phases := t.ActiveLaunchPhases(ref.Mode, now)
		switch len(phases) {
		case 0:
			return rc, fmt.Errorf("%w: no %s phase is open", ErrPhaseNotActive, ref.Mode)
		case 1:
			rc.Phase = &phases[0]
		default:
			return rc, fmt.Errorf("%w: %s", ErrLaunchPhaseAmbiguous, ref.Mode)
		}
	}
	rc.Claims = t.claimsWindowCovers(rc.Phase, now)
	return rc, nil
}
