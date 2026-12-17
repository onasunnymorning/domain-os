package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLaunchSettings(t *testing.T) {
	s := NewLaunchSettings()
	assert.Equal(t, LaunchModeOpen, s.Mode)
	assert.Equal(t, RegistrationModelFirstCome, s.Model)
	assert.True(t, s.AcceptSignedMarks)
	assert.False(t, s.AcceptCodeMarks)
	assert.False(t, s.RetainMarks)
	assert.NoError(t, s.Validate())
	assert.False(t, s.IsZero())
	assert.True(t, LaunchSettings{}.IsZero())
}

func TestLaunchSettings_Validate(t *testing.T) {
	tests := []struct {
		name     string
		settings LaunchSettings
		err      error
	}{
		{"open first-come", LaunchSettings{Mode: LaunchModeOpen, Model: RegistrationModelFirstCome}, nil},
		{"landrush application", LaunchSettings{Mode: LaunchModeLandrush, Model: RegistrationModelApplication}, nil},
		{"custom", LaunchSettings{Mode: LaunchModeCustom, Model: RegistrationModelFirstCome}, nil},
		{"claims is not a phase", LaunchSettings{Mode: LaunchModeClaims, Model: RegistrationModelFirstCome}, ErrClaimsNotAPhase},
		{"sunrise with signed marks", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelApplication, AcceptSignedMarks: true}, nil},
		{"sunrise with code marks", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelApplication, AcceptCodeMarks: true}, nil},
		{"sunrise without marks", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelApplication}, ErrInvalidLaunchSettings},
		{"zero value", LaunchSettings{}, ErrInvalidLaunchMode},
		{"unknown mode", LaunchSettings{Mode: "premium", Model: RegistrationModelFirstCome}, ErrInvalidLaunchMode},
		{"unknown model", LaunchSettings{Mode: LaunchModeOpen, Model: "auction"}, ErrInvalidRegistrationModel},
		{"mode case matters", LaunchSettings{Mode: "Sunrise", Model: RegistrationModelFirstCome}, ErrInvalidLaunchMode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.settings.Validate()
			if tt.err == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

func TestLaunchSettings_RequiresVerification(t *testing.T) {
	for mode, want := range map[LaunchMode]bool{
		LaunchModeOpen: false, LaunchModeLandrush: false, LaunchModeCustom: false,
		LaunchModeSunrise: true,
		// Retired, and still refused if a row with it turns up.
		LaunchModeClaims: true,
	} {
		assert.Equal(t, want, LaunchSettings{Mode: mode}.RequiresVerification(), mode)
	}
}

func TestLaunchSettings_AdmitsRegistration(t *testing.T) {
	tests := []struct {
		name     string
		settings LaunchSettings
		err      error
	}{
		{"GA phase (zero value)", LaunchSettings{}, nil},
		{"open first-come", LaunchSettings{Mode: LaunchModeOpen, Model: RegistrationModelFirstCome}, nil},
		{"landrush first-come", LaunchSettings{Mode: LaunchModeLandrush, Model: RegistrationModelFirstCome}, nil},
		{"landrush by application", LaunchSettings{Mode: LaunchModeLandrush, Model: RegistrationModelApplication}, ErrPhaseCollectsApplications},
		{"sunrise first-come", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelFirstCome, AcceptSignedMarks: true}, ErrLaunchModeUnsupported},
		{"sunrise by application: verification first", LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelApplication, AcceptSignedMarks: true}, ErrLaunchModeUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.settings.AdmitsRegistration()
			if tt.err == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

func TestLaunchMode_IsValid(t *testing.T) {
	assert.True(t, LaunchModeOpen.IsValid())
	assert.False(t, LaunchMode("").IsValid())
	assert.False(t, LaunchMode("GA").IsValid())
	assert.True(t, RegistrationModelApplication.IsValid())
	assert.False(t, RegistrationModel("").IsValid())
}

// A registration on a signed mark is made in a sunrise that registers at
// once and accepts signed marks, and nowhere else.
func TestLaunchSettingsAdmitsRegistrationOnMark(t *testing.T) {
	sunrise := LaunchSettings{Mode: LaunchModeSunrise, Model: RegistrationModelFirstCome, AcceptSignedMarks: true}
	require.NoError(t, sunrise.AdmitsRegistrationOnMark())
	require.ErrorIs(t, sunrise.AdmitsRegistration(), ErrLaunchModeUnsupported, "and not without one")

	byApplication, codesOnly := sunrise, sunrise
	byApplication.Model = RegistrationModelApplication
	codesOnly.AcceptSignedMarks, codesOnly.AcceptCodeMarks = false, true
	for name, tc := range map[string]struct {
		settings LaunchSettings
		want     error
	}{
		"a sunrise that collects applications": {byApplication, ErrLaunchModeUnsupported},
		"a sunrise that takes code marks only": {codesOnly, ErrLaunchModeUnsupported},
		"a phase stored with the retired mode": {LaunchSettings{Mode: LaunchModeClaims, Model: RegistrationModelFirstCome, AcceptSignedMarks: true}, ErrLaunchModeUnsupported},
		"a landrush":                           {LaunchSettings{Mode: LaunchModeLandrush, Model: RegistrationModelFirstCome, AcceptSignedMarks: true}, ErrLaunchEvidenceUnsupported},
		"a GA phase":                           {LaunchSettings{}, ErrLaunchEvidenceUnsupported},
	} {
		require.ErrorIs(t, tc.settings.AdmitsRegistrationOnMark(), tc.want, name)
	}
}
