package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validGTLDApplication() GTLDApplication {
	return GTLDApplication{
		ApplicationID: " IDOL2621T-T27980 ", Name: "XN--KBT444F.", ULabel: "官网",
		Variants:  []GTLDApplicationVariant{{Name: "xn--kbto70f", ULabel: " 官網 "}},
		IDN:       true,
		Applicant: " Internet DotTrademark Organisation Limited ", Type: "New gTLD with Variants",
		Status: "Active", ProcessingStage: "String Evaluation Processing", Location: "cn", Region: "ap",
		Labels: []string{"Variant Included", "Open Comment Period", " Variant Included ", ""},
	}
}

func TestNewGTLDApplication(t *testing.T) {
	a, err := NewGTLDApplication(validGTLDApplication())
	require.NoError(t, err)
	assert.Equal(t, "IDOL2621T-T27980", a.ApplicationID)
	assert.Equal(t, "xn--kbt444f", a.Name, "the string is stored as an A-label")
	assert.Equal(t, "官网", a.ULabel)
	assert.Equal(t, []GTLDApplicationVariant{{Name: "xn--kbto70f", ULabel: "官網"}}, a.Variants)
	assert.Equal(t, "Internet DotTrademark Organisation Limited", a.Applicant)
	assert.Equal(t, "CN", a.Location)
	assert.Equal(t, "AP", a.Region)
	assert.Equal(t, []string{"Open Comment Period", "Variant Included"}, a.Labels, "sorted, each once")
	assert.True(t, a.Active())

	t.Run("an IDN with no U-label gets the one its A-label decodes to", func(t *testing.T) {
		in := validGTLDApplication()
		in.ULabel, in.Variants = "", []GTLDApplicationVariant{{Name: "xn--kbto70f"}}
		a, err := NewGTLDApplication(in)
		require.NoError(t, err)
		assert.Equal(t, "官网", a.ULabel)
		assert.Equal(t, "官網", a.Variants[0].ULabel)
	})

	t.Run("an ASCII string has no U-label, and no variants is an empty list", func(t *testing.T) {
		a, err := NewGTLDApplication(GTLDApplication{ApplicationID: "AA2634T-T39423", Name: "abion", ULabel: "abion", Applicant: "Abion AB", Status: "Active"})
		require.NoError(t, err)
		assert.Empty(t, a.ULabel)
		assert.NotNil(t, a.Variants)
		assert.Empty(t, a.Variants)
		assert.NotNil(t, a.Labels)
	})

	t.Run("a string given in Unicode is converted", func(t *testing.T) {
		in := validGTLDApplication()
		in.Name, in.ULabel = "québec", ""
		a, err := NewGTLDApplication(in)
		require.NoError(t, err)
		assert.Equal(t, "xn--qubec-csa", a.Name)
		assert.Equal(t, "québec", a.ULabel)
	})

	t.Run("a U-label that is another name, or holds a control character, is not kept", func(t *testing.T) {
		for _, given := range []string{"官方", "官\x00网", "zzz"} {
			in := validGTLDApplication()
			in.ULabel = given
			in.Variants = []GTLDApplicationVariant{{Name: "xn--kbto70f", ULabel: given}}
			a, err := NewGTLDApplication(in)
			require.NoError(t, err, given)
			assert.Equal(t, "官网", a.ULabel, "the one the A-label decodes to")
			assert.Equal(t, "官網", a.Variants[0].ULabel)
		}
		a, err := NewGTLDApplication(GTLDApplication{ApplicationID: "X-1", Name: "abc", ULabel: "zzz", Applicant: "A", Status: "Active"})
		require.NoError(t, err)
		assert.Empty(t, a.ULabel)
	})

	t.Run("a name wrapped over two lines is one line", func(t *testing.T) {
		in := validGTLDApplication()
		in.Applicant = "Internet DotTrademark\r\n  Organisation\tLimited"
		a, err := NewGTLDApplication(in)
		require.NoError(t, err)
		assert.Equal(t, "Internet DotTrademark Organisation Limited", a.Applicant)
	})

	t.Run("a status ICANN adds later is kept, and is not active", func(t *testing.T) {
		in := validGTLDApplication()
		in.Status = "Contracted"
		a, err := NewGTLDApplication(in)
		require.NoError(t, err)
		assert.Equal(t, "Contracted", a.Status)
		assert.False(t, a.Active())
	})

	t.Run("a location that is not a two-letter code is dropped, not refused", func(t *testing.T) {
		for _, location := range []string{"", "USA", "1A", "Cayman Islands"} {
			in := validGTLDApplication()
			in.Location = location
			a, err := NewGTLDApplication(in)
			require.NoError(t, err, location)
			assert.Empty(t, a.Location, location)
		}
	})

	t.Run("a variant that repeats the string or another variant is listed once", func(t *testing.T) {
		in := validGTLDApplication()
		in.Variants = []GTLDApplicationVariant{{Name: "xn--kbto70f"}, {Name: "XN--KBTO70F"}, {Name: "xn--kbt444f"}}
		a, err := NewGTLDApplication(in)
		require.NoError(t, err)
		assert.Len(t, a.Variants, 1)
	})

	refused := map[string]func(*GTLDApplication){
		"no ID":                    func(a *GTLDApplication) { a.ApplicationID = " " },
		"an ID with a space":       func(a *GTLDApplication) { a.ApplicationID = "IDOL 2621" },
		"an ID too long":           func(a *GTLDApplication) { a.ApplicationID = strings.Repeat("A", 33) },
		"no string":                func(a *GTLDApplication) { a.Name = "" },
		"a string with a dot":      func(a *GTLDApplication) { a.Name = "co.uk" },
		"a string not a DNS label": func(a *GTLDApplication) { a.Name = "two words" },
		"no applicant":             func(a *GTLDApplication) { a.Applicant = "  " },
		"an applicant too long":    func(a *GTLDApplication) { a.Applicant = strings.Repeat("a", 256) },
		"a control character":      func(a *GTLDApplication) { a.Applicant = "Abion\x00AB" },
		"no status":                func(a *GTLDApplication) { a.Status = "" },
		"a status too long":        func(a *GTLDApplication) { a.Status = strings.Repeat("s", 65) },
		"a variant not a label":    func(a *GTLDApplication) { a.Variants = []GTLDApplicationVariant{{Name: "not a label"}} },
		"a label too long":         func(a *GTLDApplication) { a.Labels = []string{strings.Repeat("l", 65)} },
	}
	for name, breakIt := range refused {
		t.Run(name, func(t *testing.T) {
			in := validGTLDApplication()
			breakIt(&in)
			_, err := NewGTLDApplication(in)
			assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
		})
	}
}

func TestNewGTLDApplicationSet(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.FixedZone("EST", -5*3600))
	apps := []GTLDApplication{
		{ApplicationID: "B-2", Name: "mcp", Applicant: "B", Status: "Active"},
		{ApplicationID: "A-1", Name: "mcp", Applicant: "A", Status: "Withdrawn"},
		{ApplicationID: "C-3", Name: "abion", Applicant: "C", Status: "Active"},
	}

	set, err := NewGTLDApplicationSet(apps, 1, []string{"line 9: no applicant"}, `C:\Users\admin\Downloads\gtld-applications-2026-12-20T22-30-36-991Z.csv`, now)
	require.NoError(t, err)
	assert.Equal(t, []string{"C-3", "A-1", "B-2"}, []string{set.Applications[0].ApplicationID, set.Applications[1].ApplicationID, set.Applications[2].ApplicationID}, "by string, then by ID")
	assert.Equal(t, "B-2", apps[0].ApplicationID, "the caller's slice is left as it was")
	status := set.Status()
	assert.Equal(t, ReferenceSetStatus{
		Source: ReferenceSourceICANNGTLDApplications, GeneratedAt: now.UTC(), FetchedAt: now.UTC(),
		URL: "upload:gtld-applications-2026-12-20T22-30-36-991Z.csv", Entries: 3, Rejected: 1,
	}, status, "the upload time is the set's age, and the file name says where it came from")
	assert.Equal(t, time.UTC, status.FetchedAt.Location())

	_, err = NewGTLDApplicationSet(nil, 0, nil, "empty.csv", now)
	assert.ErrorIs(t, err, ErrReferenceUploadEmpty)

	_, err = NewGTLDApplicationSet(apps[:1], 2, []string{"line 4: no applicant"}, "bad.csv", now)
	require.ErrorIs(t, err, ErrReferenceEntriesRejects, "more rows lost than kept")
	assert.Contains(t, err.Error(), "line 4: no applicant", "and the first reason is said")

	_, err = NewGTLDApplicationSet(nil, 3, nil, "bad.csv", now)
	assert.ErrorIs(t, err, ErrReferenceEntriesRejects, "every row lost is not an empty file")

	_, err = NewGTLDApplicationSet(append(apps, apps[0]), 0, nil, "twice.csv", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed, "an application ID listed twice")

	many := make([]string, 25)
	set, err = NewGTLDApplicationSet(append(apps, make([]GTLDApplication, 0)...), 3, many, "x.csv", now)
	require.NoError(t, err)
	assert.Len(t, set.Problems, 10, "the first few rejected rows are described, the rest counted")
}

func TestReferenceFileName(t *testing.T) {
	assert.Equal(t, "export.csv", ReferenceFileName(" /tmp/../export.csv "))
	assert.Equal(t, "export.csv", ReferenceFileName(`..\..\export.csv`))
	assert.Equal(t, "export.csv", ReferenceFileName("ex\r\nport\x00.csv"))
	assert.Empty(t, ReferenceFileName(""))
	assert.Empty(t, ReferenceFileName("/"))
	long := ReferenceFileName(strings.Repeat("é", 300) + ".csv")
	assert.LessOrEqual(t, len(long), 200)
	assert.True(t, strings.HasSuffix(long, "é"), "cut between characters, not inside one")
}

func TestReferenceSources_IncludeTheUploadedApplications(t *testing.T) {
	assert.Contains(t, ReferenceSources(), ReferenceSourceICANNGTLDApplications)
	assert.True(t, ReferenceSourceUploaded(ReferenceSourceICANNGTLDApplications))
	for _, source := range []string{ReferenceSourceICANNGTLDs, ReferenceSourceIANATLDs, ReferenceSourceIANARDAPBootstrap, ReferenceSourceIANARDAP} {
		assert.False(t, ReferenceSourceUploaded(source), source)
	}
	assert.LessOrEqual(t, len(ReferenceSourceICANNGTLDApplications), 32, "the source keys reference_sets")
}
