package reference

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

var applicationsNow = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

func applicationsFixture(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/gtld-applications.csv")
	require.NoError(t, err)
	return body
}

// applicationsHeader is the export's header row, taken from the fixture.
func applicationsHeader(t *testing.T) string {
	t.Helper()
	for _, line := range strings.Split(string(applicationsFixture(t)), "\r\n") {
		if strings.HasPrefix(line, "Priority,") {
			return line
		}
	}
	t.Fatal("the fixture has no header")
	return ""
}

func TestParseGTLDApplicationsCSV_Fixture(t *testing.T) {
	body := applicationsFixture(t)
	require.True(t, bytes.HasPrefix(body, utf8BOM), "the fixture keeps the export's byte order mark")
	require.Contains(t, string(body), "\r\n", "and its CRLF line ends")

	set, err := ParseGTLDApplicationsCSV(body, "gtld-applications-2026-12-20T22-30-36-991Z.csv", applicationsNow)
	require.NoError(t, err)
	assert.Len(t, set.Applications, 29)
	assert.Zero(t, set.Rejected)
	assert.Empty(t, set.Problems)
	assert.Equal(t, applicationsNow, set.UploadedAt)
	assert.Equal(t, "upload:gtld-applications-2026-12-20T22-30-36-991Z.csv", set.Status().URL)

	byID := map[string]entities.GTLDApplication{}
	types, statuses := map[string]int{}, map[string]int{}
	for _, a := range set.Applications {
		byID[a.ApplicationID] = a
		types[a.Type]++
		statuses[a.Status]++
	}
	assert.Equal(t, map[string]int{"New gTLD": 19, "Replacement String": 6, "Existing gTLD with Variants": 1, "New gTLD with Variants": 3}, types, "every application type of the export")
	assert.Equal(t, map[string]int{"Active": 18, "Deactivated": 8, "Withdrawn": 3}, statuses, "every status of the export")

	t.Run("a brand", func(t *testing.T) {
		a := byID["AA2634T-T39423"]
		assert.Equal(t, entities.GTLDApplication{
			ApplicationID: "AA2634T-T39423", Name: "abion", Variants: []entities.GTLDApplicationVariant{}, Brand: true,
			Applicant: "Abion AB", Type: "New gTLD", Status: "Active", ProcessingStage: "String Evaluation Processing",
			Location: "SE", Region: "EUR", Labels: []string{"Open Comment Period"},
		}, a)
	})

	t.Run("an existing IDN gTLD applying for a variant", func(t *testing.T) {
		a := byID["BTRT2633T-T83538"]
		assert.Equal(t, "xn--3ds443g", a.Name)
		assert.Equal(t, "在线", a.ULabel)
		assert.True(t, a.IDN)
		assert.Equal(t, "Existing gTLD with Variants", a.Type)
		assert.Equal(t, []entities.GTLDApplicationVariant{{Name: "xn--3ds831g", ULabel: "在線"}}, a.Variants)
		assert.Equal(t, []string{"Change Request", "Open Comment Period", "Variant Only (Existing TLD)"}, a.Labels, "the true Label: columns, by name")
	})

	t.Run("a Latin-script IDN that says it is geographic", func(t *testing.T) {
		a := byID["NA2646T-T24210"]
		assert.Equal(t, "xn--qubec-csa", a.Name)
		assert.Equal(t, "québec", a.ULabel)
		assert.True(t, a.GeoSelfDesignated)
		assert.False(t, a.GeoConfirmed)
		assert.True(t, a.IDN)
	})

	t.Run("a community application, and a withdrawn one for the same string", func(t *testing.T) {
		a := byID["CRRI2564-T28613"]
		assert.Equal(t, "mcp", a.Name)
		assert.Equal(t, "Charleston Road Registry Inc.", a.Applicant)
		assert.True(t, a.Community)
		assert.True(t, a.Active())
		var withdrawn, active int
		for _, other := range set.Applications {
			if other.Name != "mcp" {
				continue
			}
			if other.Active() {
				active++
			} else {
				withdrawn++
				assert.Equal(t, "Withdrawn", other.Status)
			}
		}
		assert.Equal(t, 4, active, "several applicants are active for one string")
		assert.Equal(t, 1, withdrawn)
	})

	t.Run("a replacement string that was not chosen", func(t *testing.T) {
		a := byID["CS2678T-T83663-R"]
		assert.Equal(t, "cardano", a.Name)
		assert.Equal(t, "Replacement String", a.Type)
		assert.Equal(t, "Deactivated", a.Status)
		assert.False(t, a.Active())
		assert.Empty(t, a.Labels)
	})

	t.Run("text is trimmed and kept as written", func(t *testing.T) {
		assert.Equal(t, "European Central Bank", byID["ECB2684T-T54124"].Applicant, "the export has a trailing space")
		assert.Equal(t, "L'Air Liquide, société anonyme pour l'Étude et l'Exploitation des procédés Georges Claude", byID["AI2686T-T93348"].Applicant, "a quoted field with a comma and accents")
		assert.Equal(t, []string{"Change Request", "Open Comment Period", "Reserved Name"}, byID["IOC2654T-T84925"].Labels)
	})
}

func TestParseGTLDApplicationsCSV_Format(t *testing.T) {
	header := applicationsHeader(t)
	row := `"",abion,,,TRUE,FALSE,FALSE,FALSE,FALSE,AA2634T-T39423,Abion AB,New gTLD,Active,String Evaluation Processing,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,TRUE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,SE,EUR`
	parse := func(body string) (*entities.GTLDApplicationSet, error) {
		return ParseGTLDApplicationsCSV([]byte(body), "x.csv", applicationsNow)
	}

	t.Run("the header is found wherever it is, with LF line ends and no byte order mark", func(t *testing.T) {
		set, err := parse("A disclaimer\nand, a second, line of it\n\n\n" + header + "\n" + row + "\n")
		require.NoError(t, err)
		require.Len(t, set.Applications, 1)
		assert.Equal(t, "abion", set.Applications[0].Name)
	})

	t.Run("with no disclaimer at all", func(t *testing.T) {
		set, err := parse(header + "\r\n" + row)
		require.NoError(t, err)
		assert.Len(t, set.Applications, 1)
	})

	t.Run("columns are read by name, in any order, and an unknown one is ignored", func(t *testing.T) {
		set, err := parse("Priority,Something New,Region,Location,Application Processing Stage,Application Status,Application Type,Applicant Name,Application ID,TLD Type: IDN,TLD Type: Geo (String Review Confirmed),TLD Type: Geo (Self-Designated),TLD Type: Community,TLD Type: Brand,TLD Variants,Primary String Unicode Label,Primary String\n" +
			"1,whatever,NA,US,Contracting,Active,New gTLD,Example Registry LLC,ER1-T1,false,true,FALSE,FALSE,FALSE,,,example\n")
		require.NoError(t, err)
		a := set.Applications[0]
		assert.Equal(t, "example", a.Name)
		assert.Equal(t, "Example Registry LLC", a.Applicant)
		assert.True(t, a.GeoConfirmed, "a flag in lower case")
		assert.Empty(t, a.Labels, "a file with no Label: column has no labels")
	})

	t.Run("unnamed columns a spreadsheet left behind are ignored", func(t *testing.T) {
		set, err := parse(header + ",,\n" + row + ",,\n")
		require.NoError(t, err)
		assert.Len(t, set.Applications, 1)
	})

	t.Run("a control character in a cell costs that row, not the upload", func(t *testing.T) {
		set, err := parse(header + "\n" + row + "\n" + strings.Replace(row, "AA2634T-T39423", "OK-2", 1) + "\n" +
			strings.Replace(strings.Replace(row, "AA2634T-T39423", "BAD-1", 1), "Abion AB", "Abion\x00AB", 1) + "\n")
		require.NoError(t, err)
		assert.Len(t, set.Applications, 2)
		assert.Equal(t, 1, set.Rejected)
	})

	t.Run("a label ICANN adds is stored with no change here", func(t *testing.T) {
		set, err := parse(strings.Replace(header, ",Location,", ",Label: Auction,Location,", 1) + "\n" + strings.Replace(row, ",SE,EUR", ",TRUE,SE,EUR", 1))
		require.NoError(t, err)
		assert.Equal(t, []string{"Auction", "Open Comment Period"}, set.Applications[0].Labels)
	})

	t.Run("several variants in one cell", func(t *testing.T) {
		set, err := parse(header + "\n" + strings.Replace(row, "abion,,,", `xn--kbt444f,官网,"xn--kbto70f (官網); xn--3ds831g",`, 1))
		require.NoError(t, err)
		assert.Equal(t, []entities.GTLDApplicationVariant{{Name: "xn--3ds831g", ULabel: "在線"}, {Name: "xn--kbto70f", ULabel: "官網"}}, set.Applications[0].Variants)
	})

	t.Run("a row that is not valid is left out, counted and described", func(t *testing.T) {
		rows := []string{
			row,
			strings.Replace(row, "AA2634T-T39423", "OK-2", 1),
			strings.Replace(strings.Replace(row, "AA2634T-T39423", "BAD-1", 1), "Abion AB", "", 1),                // no applicant
			strings.Replace(strings.Replace(row, "AA2634T-T39423", "BAD-2", 1), "abion,,,TRUE", "abion,,,YES", 1), // not a flag
			"too,few,fields",
			strings.Replace(strings.Replace(row, "AA2634T-T39423", "OK-3", 1), "abion,,,", "abion,,xn--kbto70f (官網,", 1), // variant not closed
		}
		set, err := parse("disclaimer\n\n" + header + "\n" + strings.Join(rows[:5], "\n") + "\n" +
			strings.Replace(row, "AA2634T-T39423", "OK-4", 1) + "\n" + strings.Replace(row, "AA2634T-T39423", "OK-5", 1) + "\n")
		require.NoError(t, err)
		assert.Len(t, set.Applications, 4)
		assert.Equal(t, 3, set.Rejected)
		require.Len(t, set.Problems, 3)
		assert.Contains(t, set.Problems[0], "line 6: ", "the line in the file, the disclaimer and the blank line counted")
		assert.Contains(t, set.Problems[0], "no applicant")
		assert.Contains(t, set.Problems[1], "neither TRUE nor FALSE")
		assert.Contains(t, set.Problems[2], "3 fields, the header has 34")

		_, err = parse(header + "\n" + row + "\n" + rows[5])
		require.NoError(t, err, "one of two rows lost is not more lost than kept")
	})
}

func TestParseGTLDApplicationsCSV_Refusals(t *testing.T) {
	header := applicationsHeader(t)
	row := `"",abion,,,TRUE,FALSE,FALSE,FALSE,FALSE,AA2634T-T39423,Abion AB,New gTLD,Active,String Evaluation Processing,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,TRUE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,FALSE,SE,EUR`
	cases := map[string]struct {
		body string
		want error
	}{
		"an empty file":                        {"", entities.ErrReferenceUploadNoHeader},
		"only the disclaimer":                  {"\"Please note\"\r\n\r\n", entities.ErrReferenceUploadNoHeader},
		"another CSV":                          {"name,operator\ncom,VeriSign\n", entities.ErrReferenceUploadNoHeader},
		"an HTML page saved as the export":     {"<!DOCTYPE html>\n<html><body>Sign in</body></html>\n", entities.ErrReferenceUploadNoHeader},
		"a header and no rows":                 {header + "\r\n", entities.ErrReferenceUploadEmpty},
		"a header and blank lines":             {header + "\r\n\r\n\r\n", entities.ErrReferenceUploadEmpty},
		"a column the registry stores is gone": {strings.Replace(header, "Applicant Name", "Applicant", 1) + "\n" + row, entities.ErrReferenceUploadColumnsMissing},
		"the status column is gone":            {strings.Replace(header, ",Application Status", "", 1) + "\n" + row, entities.ErrReferenceUploadColumnsMissing},
		"a column twice":                       {strings.Replace(header, "Region", "Location", 1) + "\n" + row, entities.ErrReferenceMalformed},
		"a quote that never closes":            {header + "\n" + strings.Replace(row, "Abion AB", `"Abion AB`, 1) + "\n", entities.ErrReferenceMalformed},
		"not UTF-8":                            {header + "\n" + strings.Replace(row, "Abion AB", "Abion \xff\xfe", 1), entities.ErrReferenceMalformed},
		"every row invalid":                    {header + "\n" + strings.Replace(row, "Abion AB", "", 1), entities.ErrReferenceEntriesRejects},
		"more rows lost than kept":             {header + "\n" + row + "\nx\ny\n", entities.ErrReferenceEntriesRejects},
		"an application listed twice":          {header + "\n" + row + "\n" + row, entities.ErrReferenceMalformed},
		"larger than the limit":                {header + "\n" + strings.Repeat(" ", entities.GTLDApplicationsUploadMax), entities.ErrReferenceUploadLarge},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			set, err := ParseGTLDApplicationsCSV([]byte(tc.body), "x.csv", applicationsNow)
			require.ErrorIs(t, err, tc.want)
			assert.Nil(t, set, "a refused file yields no set to store")
		})
	}

	t.Run("a missing column is named", func(t *testing.T) {
		_, err := ParseGTLDApplicationsCSV([]byte("Priority,Primary String\n,abion\n"), "x.csv", applicationsNow)
		require.ErrorIs(t, err, entities.ErrReferenceUploadColumnsMissing)
		assert.Contains(t, err.Error(), "Application ID")
		assert.Contains(t, err.Error(), "Applicant Name")
	})
}
