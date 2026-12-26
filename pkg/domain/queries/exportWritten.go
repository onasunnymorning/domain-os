package queries

// ExportWritten is what writing a background export (ADR 0031) reports: the
// rows of the file. The rows themselves are in the store.
type ExportWritten struct {
	Rows int64 `json:"rows"`
}
