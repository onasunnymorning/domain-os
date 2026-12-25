package services

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// The list of postal forms with blank fields stops at
// MaxReportedBlankPostalInfo; the total counts every one.
func TestRunReport_Merge_CapsBlankPostalInfo(t *testing.T) {
	batch := func(from, n int) RunReport {
		var r RunReport
		for i := from; i < from+n; i++ {
			r.ContactPostalInfoBlankFields = append(r.ContactPostalInfoBlankFields, SkippedItem{Name: fmt.Sprintf("c-%04d", i)})
		}
		r.ContactPostalInfoBlankFieldsTotal = int64(n)
		return r
	}

	var report RunReport
	report.Merge(batch(0, 600))
	require.Len(t, report.ContactPostalInfoBlankFields, 600)
	require.Equal(t, int64(600), report.ContactPostalInfoBlankFieldsTotal)

	report.Merge(batch(600, 600))
	require.Len(t, report.ContactPostalInfoBlankFields, MaxReportedBlankPostalInfo)
	require.Equal(t, "c-0999", report.ContactPostalInfoBlankFields[MaxReportedBlankPostalInfo-1].Name, "the first ones are kept")
	require.Equal(t, int64(1200), report.ContactPostalInfoBlankFieldsTotal)

	report.Merge(batch(1200, 5))
	require.Len(t, report.ContactPostalInfoBlankFields, MaxReportedBlankPostalInfo)
	require.Equal(t, int64(1205), report.ContactPostalInfoBlankFieldsTotal)

	// A report saved before the total existed has a list and no total.
	old := RunReport{ContactPostalInfoBlankFields: []SkippedItem{{Name: "a"}, {Name: "b"}}}
	old.Merge(RunReport{ContactPostalInfoBlankFields: []SkippedItem{{Name: "c"}}})
	require.Equal(t, int64(3), old.ContactPostalInfoBlankFieldsTotal)
	require.Len(t, old.ContactPostalInfoBlankFields, 3)
}
