package registrarcatalogue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shipped catalogue is valid: a date, valid and distinct family names,
// and no IANA ID in two families (Validate), and it is not empty.
func TestShippedCatalogue(t *testing.T) {
	c, err := Load()
	require.NoError(t, err)
	assert.NotEmpty(t, c.Families)
	for _, g := range c.Families {
		assert.NotEmpty(t, g.Description, "%s: say who the group is", g.Name)
		assert.IsIncreasing(t, g.IANAIDs, "%s: keep the IANA IDs sorted, so a change reads as one", g.Name)
	}
}
