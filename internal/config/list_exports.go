package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// LoadExportDirectRows reads EXPORT_DIRECT_ROWS: the most rows of a list
// the admin API exports in the request itself (ADR 0031). An export over it
// is handed to the worker. Unset, it is entities.ExportDirectRowsDefault.
// A value that is not a number from 1 to entities.ExportDirectRowsMax gives
// the default and an error to log; it does not stop the API.
func LoadExportDirectRows() (int, error) {
	raw := strings.TrimSpace(os.Getenv("EXPORT_DIRECT_ROWS"))
	if raw == "" {
		return entities.ExportDirectRowsDefault, nil
	}
	rows, err := strconv.Atoi(raw)
	if err != nil || rows < 1 || rows > entities.ExportDirectRowsMax {
		return entities.ExportDirectRowsDefault, fmt.Errorf("EXPORT_DIRECT_ROWS=%q is not a number from 1 to %d; using %d",
			raw, entities.ExportDirectRowsMax, entities.ExportDirectRowsDefault)
	}
	return rows, nil
}
