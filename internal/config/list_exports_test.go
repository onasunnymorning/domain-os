package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func TestLoadExportDirectRows(t *testing.T) {
	t.Run("unset is the default", func(t *testing.T) {
		t.Setenv("EXPORT_DIRECT_ROWS", "")
		rows, err := LoadExportDirectRows()
		require.NoError(t, err)
		assert.Equal(t, entities.ExportDirectRowsDefault, rows)
	})
	t.Run("a number in range is taken", func(t *testing.T) {
		t.Setenv("EXPORT_DIRECT_ROWS", " 2500 ")
		rows, err := LoadExportDirectRows()
		require.NoError(t, err)
		assert.Equal(t, 2500, rows)
	})
	for _, bad := range []string{"0", "-5", "many", "50001"} {
		t.Run("refuses "+bad+" and uses the default", func(t *testing.T) {
			t.Setenv("EXPORT_DIRECT_ROWS", bad)
			rows, err := LoadExportDirectRows()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "EXPORT_DIRECT_ROWS")
			assert.Equal(t, entities.ExportDirectRowsDefault, rows)
		})
	}
}
