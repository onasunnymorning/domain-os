package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var lookupTime = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func answered(source string, named int, facts RegistrarLookupFacts) RegistrarLookupAnswer {
	return RegistrarLookupAnswer{Source: source, Asked: "https://rdap.example.net/domain/gandi.net", FetchedAt: lookupTime, Outcome: RegistrarLookupAnswered, NamedGurID: named, Facts: &facts}
}

func TestNewRegistrarLookupAnswer(t *testing.T) {
	t.Run("an answer that names the registrar by its ID is verified", func(t *testing.T) {
		in := answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: " Gandi  SAS ", AbuseEmail: "abuse@support.gandi.net", AbusePhone: "tel:+33.170377661"})
		in.Kept = true
		a, err := NewRegistrarLookupAnswer(81, in)
		require.NoError(t, err)
		assert.False(t, a.Kept, "a new answer is never a kept one")
		assert.Equal(t, RegistrarLookupAnswered, a.Outcome)
		assert.True(t, a.Verified)
		assert.Equal(t, RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net", AbusePhone: "+33.170377661"}, *a.Facts)
	})
	t.Run("an answer about another registrar keeps nothing", func(t *testing.T) {
		a, err := NewRegistrarLookupAnswer(81, answered(RegistrarLookupRegistrarRDAP, 146, RegistrarLookupFacts{Name: "GoDaddy.com, LLC", AbuseEmail: "abuse@godaddy.com"}))
		require.NoError(t, err)
		assert.Equal(t, RegistrarLookupOtherRegistrar, a.Outcome)
		assert.False(t, a.Verified)
		assert.Nil(t, a.Facts)
		assert.Equal(t, 146, a.NamedGurID)
		assert.Contains(t, a.Detail, "146")
	})
	t.Run("an answer with no ID stands unverified", func(t *testing.T) {
		a, err := NewRegistrarLookupAnswer(81, answered(RegistrarLookupRegistryRDAP, 0, RegistrarLookupFacts{Name: "Gandi SAS"}))
		require.NoError(t, err)
		assert.Equal(t, RegistrarLookupAnswered, a.Outcome)
		assert.False(t, a.Verified)
	})
	t.Run("WHOIS is never verified, whatever ID it is given", func(t *testing.T) {
		a, err := NewRegistrarLookupAnswer(81, answered(RegistrarLookupRegistryWHOIS, 81, RegistrarLookupFacts{
			Name: "Gandi SAS", Street: []string{"63-65 boulevard Massena", " ", "b", "c", "d"}, City: "Paris", CountryCode: "fr",
			Phone: "+3.3170377880", Email: "not an email", URL: "www.gandi.net", WhoisServer: "WHOIS.gandi.net",
		}))
		require.NoError(t, err)
		assert.False(t, a.Verified)
		assert.Zero(t, a.NamedGurID)
		assert.Equal(t, []string{"63-65 boulevard Massena", "b", "c"}, a.Facts.Street)
		assert.Equal(t, "FR", a.Facts.CountryCode)
		assert.Empty(t, a.Facts.Email)
		assert.Equal(t, "whois.gandi.net", a.Facts.WhoisServer)
		assert.Equal(t, "+3.3170377880", a.Facts.Phone, "kept as published")
	})
	t.Run("a country code that is not one is dropped", func(t *testing.T) {
		a, err := NewRegistrarLookupAnswer(81, answered(RegistrarLookupRegistryWHOIS, 0, RegistrarLookupFacts{Name: "Gandi SAS", CountryCode: "France"}))
		require.NoError(t, err)
		assert.Empty(t, a.Facts.CountryCode)
	})
	t.Run("an answer that says nothing is not found", func(t *testing.T) {
		a, err := NewRegistrarLookupAnswer(81, answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{AbuseEmail: "nobody"}))
		require.NoError(t, err)
		assert.Equal(t, RegistrarLookupNotFound, a.Outcome)
		assert.False(t, a.Verified)
	})
	t.Run("an outcome that is not an answer keeps no facts", func(t *testing.T) {
		for _, outcome := range []string{RegistrarLookupNotFound, RegistrarLookupFailed, RegistrarLookupNotAsked} {
			in := answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: "Gandi SAS"})
			in.Outcome, in.Detail = outcome, strings.Repeat("x", 600)
			a, err := NewRegistrarLookupAnswer(81, in)
			require.NoError(t, err)
			assert.Nil(t, a.Facts)
			assert.Zero(t, a.NamedGurID)
			assert.Len(t, a.Detail, registrarLookupDetailMax)
		}
	})
	t.Run("refusals", func(t *testing.T) {
		long := answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: strings.Repeat("n", 256)})
		unknown := answered("website", 81, RegistrarLookupFacts{Name: "x"})
		outcome := answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: "x"})
		outcome.Outcome = "maybe"
		undated := answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: "x"})
		undated.FetchedAt = time.Time{}
		silent := answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{})
		silent.Facts = nil
		for name, in := range map[string]RegistrarLookupAnswer{"long": long, "unknown source": unknown, "unknown outcome": outcome, "undated": undated, "no facts": silent} {
			_, err := NewRegistrarLookupAnswer(81, in)
			assert.ErrorIs(t, err, ErrReferenceEntryInvalid, name)
		}
	})
}

func threeAnswers() []RegistrarLookupAnswer {
	return []RegistrarLookupAnswer{
		{Source: RegistrarLookupRegistryWHOIS, Outcome: RegistrarLookupNotAsked, Detail: "off"},
		answered(RegistrarLookupRegistrarRDAP, 81, RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@gandi.net"}),
		answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net"}),
	}
}

func TestNewRegistrarLookup(t *testing.T) {
	l, err := NewRegistrarLookup(81, " Gandi.NET ", lookupTime.In(time.FixedZone("x", 3600)), threeAnswers())
	require.NoError(t, err)
	assert.Equal(t, "gandi.net", l.Domain)
	assert.Equal(t, time.UTC, l.LookedUpAt.Location())
	require.Len(t, l.Answers, 3)
	for i, source := range RegistrarLookupSources() {
		assert.Equal(t, source, l.Answers[i].Source, "in the order the services are asked")
	}
	assert.True(t, l.Complete())
	assert.Equal(t, "abuse@gandi.net", l.Answer(RegistrarLookupRegistrarRDAP).Facts.AbuseEmail)
	assert.Nil(t, l.Answer("website"))
	assert.Nil(t, (*RegistrarLookup)(nil).Answer(RegistrarLookupRegistryRDAP))

	for name, build := range map[string]func() (*RegistrarLookup, error){
		"no ID":       func() (*RegistrarLookup, error) { return NewRegistrarLookup(0, "", lookupTime, threeAnswers()) },
		"no time":     func() (*RegistrarLookup, error) { return NewRegistrarLookup(81, "", time.Time{}, threeAnswers()) },
		"bad domain":  func() (*RegistrarLookup, error) { return NewRegistrarLookup(81, "a..b", lookupTime, threeAnswers()) },
		"one missing": func() (*RegistrarLookup, error) { return NewRegistrarLookup(81, "", lookupTime, threeAnswers()[:2]) },
		"one twice": func() (*RegistrarLookup, error) {
			return NewRegistrarLookup(81, "", lookupTime, append(threeAnswers(), threeAnswers()[0]))
		},
		"one unknown": func() (*RegistrarLookup, error) {
			return NewRegistrarLookup(81, "", lookupTime, append(threeAnswers(), RegistrarLookupAnswer{Source: "website", Outcome: RegistrarLookupNotAsked}))
		},
	} {
		_, err := build()
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid, name)
	}
}

func TestRegistrarLookup_DueAt(t *testing.T) {
	l, err := NewRegistrarLookup(81, "gandi.net", lookupTime, threeAnswers())
	require.NoError(t, err)
	assert.Equal(t, lookupTime.Add(7*24*time.Hour), l.DueAt(DefaultRegistrarLookupInterval, false))
	assert.Equal(t, lookupTime.Add(48*time.Hour), l.DueAt(48*time.Hour, false))
	assert.Equal(t, lookupTime.Add(7*24*time.Hour), l.DueAt(time.Minute, false), "an interval under the least is the default")
	assert.Equal(t, lookupTime.Add(time.Hour), l.DueAt(DefaultRegistrarLookupInterval, true), "forced still waits out the spacing")

	answers := threeAnswers()
	answers[1] = RegistrarLookupAnswer{Source: RegistrarLookupRegistrarRDAP, Outcome: RegistrarLookupFailed, Detail: "timeout"}
	failed, err := NewRegistrarLookup(81, "gandi.net", lookupTime, answers)
	require.NoError(t, err)
	assert.False(t, failed.Complete())
	assert.Equal(t, lookupTime.Add(time.Hour), failed.DueAt(DefaultRegistrarLookupInterval, false), "a lookup a service failed is asked again sooner")
}

func TestRegistrarLookup_Keeping(t *testing.T) {
	before, err := NewRegistrarLookup(81, "gandi.net", lookupTime, threeAnswers())
	require.NoError(t, err)

	later := lookupTime.Add(8 * 24 * time.Hour)
	answers := []RegistrarLookupAnswer{
		{Source: RegistrarLookupRegistryRDAP, Outcome: RegistrarLookupFailed, Detail: "timeout"},
		{Source: RegistrarLookupRegistrarRDAP, Outcome: RegistrarLookupNotFound, FetchedAt: later},
		{Source: RegistrarLookupRegistryWHOIS, Outcome: RegistrarLookupFailed, Detail: "refused"},
	}
	now, err := NewRegistrarLookup(81, "gandi.net", later, answers)
	require.NoError(t, err)
	now = now.Keeping(before)

	kept := now.Answer(RegistrarLookupRegistryRDAP)
	assert.Equal(t, RegistrarLookupAnswered, kept.Outcome)
	assert.Equal(t, lookupTime, kept.FetchedAt, "with the time it was given")
	assert.True(t, kept.Verified)
	assert.True(t, kept.Kept)
	assert.Contains(t, kept.Detail, "timeout")
	assert.False(t, now.Complete(), "a kept answer does not make the lookup complete")
	assert.Equal(t, later.Add(time.Hour), now.DueAt(DefaultRegistrarLookupInterval, false))
	assert.Equal(t, RegistrarLookupNotFound, now.Answer(RegistrarLookupRegistrarRDAP).Outcome, "an answer that says there is nothing replaces what was stored")
	assert.Equal(t, RegistrarLookupFailed, now.Answer(RegistrarLookupRegistryWHOIS).Outcome, "nothing was known before")
	assert.Equal(t, later, now.LookedUpAt)

	other, err := NewRegistrarLookup(146, "", lookupTime, threeAnswersFor(146))
	require.NoError(t, err)
	again, err := NewRegistrarLookup(81, "gandi.net", later, answers)
	require.NoError(t, err)
	assert.Equal(t, RegistrarLookupFailed, again.Keeping(other).Answer(RegistrarLookupRegistryRDAP).Outcome, "another registrar's lookup lends nothing")
	assert.Equal(t, RegistrarLookupFailed, again.Keeping(nil).Answer(RegistrarLookupRegistryRDAP).Outcome)
}

func threeAnswersFor(gurID int) []RegistrarLookupAnswer {
	answers := threeAnswers()
	for i := range answers {
		if answers[i].NamedGurID != 0 {
			answers[i].NamedGurID = gurID
		}
	}
	return answers
}

func TestRegistrarLookupDomains(t *testing.T) {
	for website, want := range map[string][]string{
		"https://www.gandi.net/en":       {"gandi.net"},
		"http://WWW.Example.CO.UK":       {"example.co.uk", "co.uk"},
		"www.gandi.net":                  {"gandi.net"},
		"https://shop.registrar.example": {"shop.registrar.example", "registrar.example"},
		"https://a.b.c.d.example/":       {"a.b.c.d.example", "b.c.d.example"},
		"https://localhost/":             nil,
		"https://192.0.2.1/":             nil,
		"ftp://gandi.net":                nil,
		"mailto:abuse@gandi.net":         nil,
		"":                               nil,
		"https://":                       nil,
	} {
		assert.Equal(t, want, RegistrarLookupDomains(website), website)
	}
}

func TestRegistrarLookupRDAPURL(t *testing.T) {
	for base, want := range map[string]string{
		"https://rdap.verisign.com/net/v1/":      "https://rdap.verisign.com/net/v1/domain/gandi.net",
		"https://rdap.gandi.net":                 "https://rdap.gandi.net/domain/gandi.net",
		"https://rdap.example.net:443/x?key=1#f": "https://rdap.example.net:443/x/domain/gandi.net",
	} {
		got, err := RegistrarLookupRDAPURL(base, "Gandi.net")
		require.NoError(t, err, base)
		assert.Equal(t, want, got)
	}
	for _, base := range []string{
		"http://rdap.example.net/", "https://user:pw@rdap.example.net/", "https://rdap.example.net:8443/", "https://127.0.0.1/",
		"https://[::1]/", "https://localhost/", "https://rdap.internal/", "https://metadata.google.internal/", "https://db.local/",
		"https://169.254.169.254/latest", "", "rdap.example.net", "https://",
	} {
		_, err := RegistrarLookupRDAPURL(base, "gandi.net")
		assert.ErrorIs(t, err, ErrRegistrarLookupAddress, base)
	}
	_, err := RegistrarLookupRDAPURL("https://rdap.example.net/", "not a name..")
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
}

func TestRegistrarWHOISQuery(t *testing.T) {
	q, err := RegistrarWHOISQuery("  Gandi   SAS ")
	require.NoError(t, err)
	assert.Equal(t, "registrar Gandi SAS", q)
	for _, name := range []string{"", "   ", "Gandi\x00SAS", "Gandi\x1bSAS", strings.Repeat("n", 201)} {
		_, err := RegistrarWHOISQuery(name)
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid, name)
	}
	q, err = RegistrarWHOISQuery("Gandi SAS\r\ndomain example.com")
	require.NoError(t, err)
	assert.Equal(t, "registrar Gandi SAS domain example.com", q, "a line break is spacing, so the query stays one line")
}

func TestSameRegistrarName(t *testing.T) {
	assert.True(t, SameRegistrarName("Gandi SAS", "GANDI  S.A.S."))
	assert.True(t, SameRegistrarName("Example, Inc.", "example inc"))
	assert.False(t, SameRegistrarName("Gandi SAS", "Gandi"))
	assert.False(t, SameRegistrarName("", ""))
	assert.False(t, SameRegistrarName(".", ","))
}
