package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// TestReferenceRepository_GTLDApplications runs the uploaded applications
// against the migrated test database, inside a transaction that is rolled
// back.
func TestReferenceRepository_GTLDApplications(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	const source = entities.ReferenceSourceICANNGTLDApplications

	app := func(a entities.GTLDApplication) entities.GTLDApplication {
		valid, err := entities.NewGTLDApplication(a)
		require.NoError(t, err)
		return *valid
	}
	applications := []entities.GTLDApplication{
		app(entities.GTLDApplication{ApplicationID: "CRRI2564-T28613", Name: "mcp", Community: true, Applicant: "Charleston Road Registry Inc.", Type: "New gTLD", Status: "Active", ProcessingStage: "String Evaluation Processing", Location: "US", Region: "NA", Labels: []string{"Open Comment Period"}}),
		app(entities.GTLDApplication{ApplicationID: "OOL2600T-T1", Name: "mcp", Applicant: "OPENAI OPCO, LLC", Type: "New gTLD", Status: "Active"}),
		app(entities.GTLDApplication{ApplicationID: "NA2626T-T80159", Name: "mcp", Applicant: "ShortDot (Ireland) Limited", Type: "New gTLD", Status: "Withdrawn"}),
		app(entities.GTLDApplication{ApplicationID: "NA2626T-T2", Name: "zen", Applicant: "ShortDot (Ireland) Limited", Type: "New gTLD", Status: "Withdrawn"}),
		app(entities.GTLDApplication{ApplicationID: "AA2634T-T39423", Name: "abion", Brand: true, Applicant: "Abion AB", Type: "New gTLD", Status: "Active"}),
		app(entities.GTLDApplication{ApplicationID: "AA2634T-T39423-R", Name: "abionplus", Brand: true, Applicant: "Abion AB", Type: "Replacement String", Status: "Deactivated"}),
		app(entities.GTLDApplication{ApplicationID: "IDOL2621T-T27980", Name: "xn--kbt444f", ULabel: "官网", IDN: true, Variants: []entities.GTLDApplicationVariant{{Name: "xn--kbto70f", ULabel: "官網"}}, Applicant: "Internet DotTrademark Organisation Limited", Type: "New gTLD with Variants", Status: "Active", Labels: []string{"Open Comment Period", "Variant Included"}}),
	}
	set := func(at time.Time, file string, apps []entities.GTLDApplication, rejected int) *entities.GTLDApplicationSet {
		s, err := entities.NewGTLDApplicationSet(apps, rejected, nil, file, at)
		require.NoError(t, err)
		return s
	}

	t.Run("nothing uploaded yet", func(t *testing.T) {
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Nil(t, status)
		apps, err := repo.ListGTLDApplications(ctx, "mcp")
		require.NoError(t, err)
		assert.Empty(t, apps)
		assert.NotNil(t, apps)
	})

	t.Run("an upload is stored whole, and its age is the upload time", func(t *testing.T) {
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, set(now, "first.csv", applications, 2)))
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		require.NotNil(t, status)
		assert.Equal(t, entities.ReferenceSetStatus{Source: source, GeneratedAt: now, FetchedAt: now, URL: "upload:first.csv", Entries: len(applications), Rejected: 2}, *status)
	})

	t.Run("a string's applications, every status, the active ones first", func(t *testing.T) {
		apps, err := repo.ListGTLDApplications(ctx, " MCP ")
		require.NoError(t, err)
		require.Len(t, apps, 3)
		assert.Equal(t, []string{"Charleston Road Registry Inc.", "OPENAI OPCO, LLC", "ShortDot (Ireland) Limited"}, []string{apps[0].Applicant, apps[1].Applicant, apps[2].Applicant})
		assert.Equal(t, "Withdrawn", apps[2].Status, "a withdrawn application is returned, with its status")
		assert.Equal(t, applications[0], apps[0], "an application reads back as it was stored")
		assert.NotNil(t, apps[1].Labels)
		assert.NotNil(t, apps[1].Variants)

		idn, err := repo.ListGTLDApplications(ctx, "xn--kbt444f")
		require.NoError(t, err)
		require.Len(t, idn, 1)
		assert.Equal(t, "官网", idn[0].ULabel)
		assert.Equal(t, []entities.GTLDApplicationVariant{{Name: "xn--kbto70f", ULabel: "官網"}}, idn[0].Variants)
		assert.Equal(t, []string{"Open Comment Period", "Variant Included"}, idn[0].Labels)
		assert.True(t, idn[0].IDN)

		none, err := repo.ListGTLDApplications(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Empty(t, none)
	})

	t.Run("the operator search finds applicants, marked as not contracted, by their active applications", func(t *testing.T) {
		day := time.Date(2014, 9, 15, 0, 0, 0, 0, time.UTC)
		contracts, err := entities.NewGTLDContractSet([]entities.GTLDContract{
			{Name: "google", RegistryOperator: "Charleston Road Registry Inc.", DelegatedOn: &day},
			{Name: "com", RegistryOperator: "VeriSign, Inc.", DelegatedOn: &day},
		}, 0, now.Add(-time.Hour), "https://www.icann.org/gtlds.json", now)
		require.NoError(t, err)
		require.NoError(t, repo.ReplaceGTLDContracts(ctx, contracts))

		all, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{})
		require.NoError(t, err)
		byName := map[string]entities.ReferenceOperator{}
		names := make([]string, 0, len(all))
		for _, o := range all {
			byName[o.Name] = o
			names = append(names, o.Name)
		}
		assert.Equal(t, []string{"Abion AB", "Charleston Road Registry Inc.", "Internet DotTrademark Organisation Limited", "OPENAI OPCO, LLC", "VeriSign, Inc."}, names,
			"by name, each once; an applicant with no active application is not listed")

		abion := byName["Abion AB"]
		assert.False(t, abion.Contracted, "an applicant is not a contracted operator")
		assert.Empty(t, abion.TLDs)
		assert.Equal(t, []entities.ReferenceOperatorApplication{{ApplicationID: "AA2634T-T39423", Name: "abion"}}, abion.Applications, "only the active application counts, not the deactivated replacement string")

		google := byName["Charleston Road Registry Inc."]
		assert.True(t, google.Contracted, "an operator that also applied stays a contracted operator")
		require.Len(t, google.TLDs, 1)
		assert.Equal(t, "google", google.TLDs[0].Name)
		require.Len(t, google.Applications, 1)
		assert.Equal(t, "mcp", google.Applications[0].Name)

		verisign := byName["VeriSign, Inc."]
		assert.True(t, verisign.Contracted)
		assert.NotNil(t, verisign.Applications)
		assert.Empty(t, verisign.Applications)

		assert.Equal(t, "官网", byName["Internet DotTrademark Organisation Limited"].Applications[0].ULabel)

		found, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{Search: "opco", PageSize: 10})
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Equal(t, "OPENAI OPCO, LLC", found[0].Name)

		withdrawn, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{Search: "shortdot", PageSize: 10})
		require.NoError(t, err)
		assert.Empty(t, withdrawn, "an applicant whose applications are all withdrawn is not suggested")

		first, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{PageSize: 2})
		require.NoError(t, err)
		require.Len(t, first, 3, "one past the page size says there is a next page")
		next, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{PageSize: 2, PageCursor: first[1].Name})
		require.NoError(t, err)
		require.Len(t, next, 3)
		assert.Equal(t, "Internet DotTrademark Organisation Limited", next[0].Name, "pages run across both sources")
	})

	t.Run("the next upload replaces the whole set, even at the same instant", func(t *testing.T) {
		require.NoError(t, repo.ReplaceGTLDApplications(ctx, set(now, "second.csv", applications[4:5], 0)))
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Equal(t, "upload:second.csv", status.URL)
		assert.Equal(t, 1, status.Entries)
		assert.Zero(t, status.Rejected)
		gone, err := repo.ListGTLDApplications(ctx, "mcp")
		require.NoError(t, err)
		assert.Empty(t, gone, "an application the new export does not list is gone")
		kept, err := repo.ListGTLDApplications(ctx, "abion")
		require.NoError(t, err)
		assert.Len(t, kept, 1)
	})

	t.Run("the other sources are untouched", func(t *testing.T) {
		google, err := repo.GetGTLDContract(ctx, "google")
		require.NoError(t, err)
		assert.NotNil(t, google)
		statuses, err := repo.Status(ctx)
		require.NoError(t, err)
		assert.Len(t, statuses, 2)
	})
}
