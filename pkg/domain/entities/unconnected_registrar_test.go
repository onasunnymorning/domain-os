package entities

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnconnectedRegistrarRules_Validate(t *testing.T) {
	require.NoError(t, DefaultUnconnectedRegistrarRules().Validate())
	require.NoError(t, UnconnectedRegistrarRules{PollQueueWarning: 1}.Validate(), "0 days and 0 renewals hold at once")

	for name, r := range map[string]UnconnectedRegistrarRules{
		"negative days":     {AutoRenewDays: -1, AutoRenewLimit: 1, PollQueueWarning: 1},
		"too many days":     {AutoRenewDays: MaxUnconnectedAutoRenewDays + 1, AutoRenewLimit: 1, PollQueueWarning: 1},
		"negative limit":    {AutoRenewDays: 1, AutoRenewLimit: -1, PollQueueWarning: 1},
		"too high a limit":  {AutoRenewDays: 1, AutoRenewLimit: MaxUnconnectedAutoRenewLimit + 1, PollQueueWarning: 1},
		"no poll threshold": {AutoRenewDays: 1, AutoRenewLimit: 1},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, r.Validate(), ErrInvalidUnconnectedRegistrarRules)
		})
	}
}

func TestUnconnectedRegistrarRules_AutoRenewDecision(t *testing.T) {
	rules := UnconnectedRegistrarRules{AutoRenewDays: 90, AutoRenewLimit: 500, PollQueueWarning: 1000}
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rar := func(c RegistrarConnection) *Registrar {
		return &Registrar{ClID: "1234-example", Connection: c, CreatedAt: created}
	}
	within := created.AddDate(0, 0, 89)
	past := created.AddDate(0, 0, 90)

	t.Run("a connected registrar is never held", func(t *testing.T) {
		assert.False(t, rules.AutoRenewDecision(rar(RegistrarConnectionConnected), 10_000, past.AddDate(5, 0, 0)).Held)
	})
	for _, c := range []RegistrarConnection{RegistrarConnectionProvisioned, RegistrarConnectionOnboarding, ""} {
		t.Run("within both bounds, "+string(c.OrProvisioned()), func(t *testing.T) {
			assert.False(t, rules.AutoRenewDecision(rar(c), 499, within).Held)
		})
		t.Run("past the time bound, "+string(c.OrProvisioned()), func(t *testing.T) {
			hold := rules.AutoRenewDecision(rar(c), 0, past)
			assert.True(t, hold.Held)
			assert.Contains(t, hold.Reason, "more than 90 days")
		})
		t.Run("at the limit, "+string(c.OrProvisioned()), func(t *testing.T) {
			hold := rules.AutoRenewDecision(rar(c), 500, within)
			assert.True(t, hold.Held)
			assert.Contains(t, hold.Reason, "500 auto-renewals")
		})
	}
	t.Run("zero bounds hold at once", func(t *testing.T) {
		zero := UnconnectedRegistrarRules{PollQueueWarning: 1}
		assert.True(t, zero.AutoRenewDecision(rar(RegistrarConnectionProvisioned), 0, created).Held)
	})
}

// A registrar with no creation date on record is not held on time.
func TestAutoRenewDecision_NoCreationDate(t *testing.T) {
	rules := DefaultUnconnectedRegistrarRules()
	rar := &Registrar{ClID: "1234-rar", Connection: RegistrarConnectionProvisioned}
	if hold := rules.AutoRenewDecision(rar, 0, time.Now().UTC()); hold.Held {
		t.Fatalf("held on a zero creation date: %s", hold.Reason)
	}
	if hold := rules.AutoRenewDecision(rar, rules.AutoRenewLimit, time.Now().UTC()); !hold.Held {
		t.Fatal("the renewal limit still applies")
	}
}

func TestParseHeldFilter(t *testing.T) {
	cases := []struct {
		in   string
		want HeldFilter
		ok   bool
	}{
		{"", HeldInclude, true},
		{"include", HeldInclude, true},
		{"exclude", HeldExclude, true},
		{"only", HeldOnly, true},
		{"none", HeldInclude, false},
		{"Exclude", HeldInclude, false},
	}
	for _, c := range cases {
		got, err := ParseHeldFilter(c.in)
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("ParseHeldFilter(%q) = %q, %v", c.in, got, err)
		}
		if err != nil && !errors.Is(err, ErrInvalidHeldFilter) {
			t.Errorf("ParseHeldFilter(%q): %v is not ErrInvalidHeldFilter", c.in, err)
		}
	}
}
