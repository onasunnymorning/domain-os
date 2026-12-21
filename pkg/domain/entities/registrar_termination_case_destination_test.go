package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func terminationCase(t *testing.T, tlds ...string) *RegistrarTerminationCase {
	t.Helper()
	counts := make([]TerminationCaseTLDCount, len(tlds))
	for i, tld := range tlds {
		counts[i] = TerminationCaseTLDCount{TLD: tld, Domains: int64(10 * (i + 1))}
	}
	c, err := NewRegistrarTerminationCase("381-gone", 381, "Gone Registrar Inc.", counts, time.Now())
	require.NoError(t, err)
	return c
}

func TestTerminationCase_SetDestinations(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.FixedZone("CET", 3600))
	gainer := func(gurID int, tlds ...string) TerminationDestination {
		return TerminationDestination{GurID: gurID, ClID: ClIDType("gain-" + string(rune('a'+gurID%26))), RegistrarName: "Gaining", TLDs: tlds}
	}

	t.Run("one registrar that lists no TLD gains them all", func(t *testing.T) {
		c := terminationCase(t, "shop", "example")
		assert.False(t, c.HasDestination())
		require.NoError(t, c.SetDestinations([]TerminationDestination{gainer(1)}, "operator@registry.example", now))
		require.Len(t, c.Destinations, 1)
		assert.Equal(t, []string{"example", "shop"}, c.Destinations[0].TLDs, "sorted")
		assert.True(t, c.HasDestination())
		assert.Equal(t, now.UTC(), *c.DestinationSetAt)
		assert.Equal(t, "operator@registry.example", c.DestinationSetBy)
		assert.Equal(t, 1, c.DestinationFor("SHOP").GurID)
		assert.Nil(t, c.DestinationFor("other"))
		assert.True(t, c.IsOpen(), "recording a destination closes nothing")
	})

	t.Run("split by TLD, and corrected afterwards", func(t *testing.T) {
		c := terminationCase(t, "example", "shop", "blog")
		require.NoError(t, c.SetDestinations([]TerminationDestination{gainer(1, "Example", " blog "), gainer(2, "shop")}, "a", now))
		assert.Equal(t, 1, c.DestinationFor("blog").GurID)
		assert.Equal(t, 2, c.DestinationFor("shop").GurID)
		require.NoError(t, c.SetDestinations([]TerminationDestination{gainer(3)}, "b", now))
		assert.Equal(t, 3, c.DestinationFor("shop").GurID, "the later one replaces the earlier")
		assert.Equal(t, "b", c.DestinationSetBy)
	})

	t.Run("a case with no gTLD domains takes one registrar and no TLDs", func(t *testing.T) {
		c := terminationCase(t)
		require.NoError(t, c.SetDestinations([]TerminationDestination{gainer(1)}, "a", now))
		assert.Empty(t, c.Destinations[0].TLDs)
		require.ErrorIs(t, c.SetDestinations([]TerminationDestination{gainer(1, "example")}, "a", now), ErrInvalidTerminationDestination)
	})

	refused := []struct {
		name string
		dest []TerminationDestination
		says string
	}{
		{"none named", nil, "no gaining registrar"},
		{"no IANA ID", []TerminationDestination{{ClID: "gain-a"}}, "IANA ID"},
		{"not a registrar here", []TerminationDestination{{GurID: 1}}, "IANA ID"},
		{"the terminated registrar by ClID", []TerminationDestination{{GurID: 1, ClID: "381-gone"}}, "terminated registrar"},
		{"the terminated registrar by IANA ID", []TerminationDestination{{GurID: 381, ClID: "renamed"}}, "terminated registrar"},
		{"the same registrar twice", []TerminationDestination{gainer(1, "example"), gainer(1, "shop")}, "named twice"},
		{"two registrars, one listing nothing", []TerminationDestination{gainer(1), gainer(2, "shop")}, "lists no TLD"},
		{"a TLD the case does not have", []TerminationDestination{gainer(1, "example", "shop", "other")}, `"other"`},
		{"a TLD given twice", []TerminationDestination{gainer(1, "example", "shop"), gainer(2, "shop")}, "given twice"},
		{"a TLD left out", []TerminationDestination{gainer(1, "example")}, "no gaining registrar for shop"},
	}
	for _, r := range refused {
		t.Run("refused: "+r.name, func(t *testing.T) {
			c := terminationCase(t, "example", "shop")
			err := c.SetDestinations(r.dest, "a", now)
			require.ErrorIs(t, err, ErrInvalidTerminationDestination)
			assert.Contains(t, err.Error(), r.says)
			assert.False(t, c.HasDestination(), "a refusal records nothing")
			assert.Empty(t, c.Destinations)
		})
	}

	t.Run("a closed case takes no destination", func(t *testing.T) {
		c := terminationCase(t, "example")
		closed := now
		c.ClosedAt = &closed
		require.ErrorIs(t, c.SetDestinations([]TerminationDestination{gainer(1)}, "a", now), ErrTerminationCaseClosed)
	})
}
