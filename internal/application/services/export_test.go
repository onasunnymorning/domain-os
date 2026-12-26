package services

// SetBatchSize makes the cursor-paged phases commit every n rows, so a test can
// cross batch boundaries with a handful of staged rows.
func (s *DirectDBImporter) SetBatchSize(n int) { s.batchSize = n }

// SetAnalyzeLockWait sets how long RefreshStatistics waits for a held table,
// as a Postgres interval, and returns the function that puts it back.
func SetAnalyzeLockWait(wait string) (restore func()) {
	old := analyzeLockWait
	analyzeLockWait = wait
	return func() { analyzeLockWait = old }
}
