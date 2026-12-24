package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountryCodeForName(t *testing.T) {
	// Every spelling ICANN's list of accredited registrars used on
	// 2026-12-24 that the country library does not know by name, and a few
	// it does.
	for name, want := range map[string]string{
		"Hong Kong, China":                                     "HK",
		"Marshall Islands, Republic of the":                    "MH",
		"Panama, Republic of":                                  "PA",
		"Taipei, Chinese":                                      "TW",
		"United Kingdom of Great Britain and Northern Ireland": "GB",
		"United States of America":                             "US",
		"Korea, Republic of":                                   "KR",
		"Türkiye":                                              "TR",
		"Viet Nam":                                             "VN",
		"Virgin Islands, British":                              "VG",
		"Côte d'Ivoire":                                        "CI",
		"Curaçao":                                              "CW",
		"  netherlands ":                                       "NL",
		"":                                                     "",
		"Atlantis":                                             "",
		// A code is not a name: the library reads "XX" as "none".
		"NL": "",
		"XX": "",
	} {
		assert.Equal(t, want, CountryCodeForName(name), name)
	}
}

func TestParseRegistrarPublicContact(t *testing.T) {
	for _, tc := range []struct{ contact, name, phone, email string }{
		{"Legal Department +1 4805058800 legal@godaddy.com", "Legal Department", "+1 4805058800", "legal@godaddy.com"},
		{"DNSimple Support +1 888 694 7448 support@dnsimpleregistrar.com", "DNSimple Support", "+1 888 694 7448", "support@dnsimpleregistrar.com"},
		{"Support Team +972 +972-7600500 support@dtnt.com", "Support Team", "+972 +972-7600500", "support@dtnt.com"},
		{"Domain Name Manager 0. Link Ltd +351 914249299 info@0.link", "Domain Name Manager 0. Link Ltd", "+351 914249299", "info@0.link"},
		{"Domain Manager null registry@crazydomains.com", "Domain Manager", "", "registry@crazydomains.com"},
		{"Public Contact +1 4165350123 null", "Public Contact", "+1 4165350123", ""},
		{"null null null", "", "", ""},
		{"  ", "", "", ""},
		{"only@an.email", "", "", "only@an.email"},
		{"A Name And Nothing Else", "A Name And Nothing Else", "", ""},
		// A name may hold an @: the email is the last word only.
		{"ICANN@ GOCHINADOMAINS.COM +1 4805058800 icann@gochinadomains.com", "ICANN@ GOCHINADOMAINS.COM", "+1 4805058800", "icann@gochinadomains.com"},
	} {
		name, phone, email := ParseRegistrarPublicContact(tc.contact)
		assert.Equal(t, [3]string{tc.name, tc.phone, tc.email}, [3]string{name, phone, email}, tc.contact)
	}
}

func TestNewAccreditedRegistrar(t *testing.T) {
	a, err := NewAccreditedRegistrar(AccreditedRegistrar{
		GurID: 146, Name: "  GoDaddy.com,  LLC ", Country: "United States of America",
		ContactName: "Legal Department", ContactPhone: "+1 4805058800", ContactEmail: "legal@godaddy.com", URL: "http://www.godaddy.com",
	})
	require.NoError(t, err)
	assert.Equal(t, AccreditedRegistrar{
		GurID: 146, Name: "GoDaddy.com, LLC", Country: "United States of America", CountryCode: "US",
		ContactName: "Legal Department", ContactPhone: "+1 4805058800", ContactEmail: "legal@godaddy.com", URL: "http://www.godaddy.com",
	}, *a)

	t.Run("what ICANN does not have is empty, and the entry stands", func(t *testing.T) {
		a, err := NewAccreditedRegistrar(AccreditedRegistrar{GurID: 9995, Name: "Pre-Delegation Testing Registrar #1", Country: "null", ContactName: "NULL", ContactEmail: "null", URL: ""})
		require.NoError(t, err)
		assert.Equal(t, AccreditedRegistrar{GurID: 9995, Name: "Pre-Delegation Testing Registrar #1"}, *a)
	})

	t.Run("a country this registry does not know keeps its name and has no code", func(t *testing.T) {
		a, err := NewAccreditedRegistrar(AccreditedRegistrar{GurID: 1, Name: "R", Country: "Atlantis"})
		require.NoError(t, err)
		assert.Equal(t, "Atlantis", a.Country)
		assert.Empty(t, a.CountryCode)
	})

	t.Run("a caller's country code is not taken on trust", func(t *testing.T) {
		a, err := NewAccreditedRegistrar(AccreditedRegistrar{GurID: 1, Name: "R", Country: "France", CountryCode: "US"})
		require.NoError(t, err)
		assert.Equal(t, "FR", a.CountryCode)
	})

	t.Run("a website or an email that is not one is dropped", func(t *testing.T) {
		for _, url := range []string{"www.registrar.example", "ftp://registrar.example", "javascript:alert(1)", "http://", "https://user:secret@registrar.example"} {
			a, err := NewAccreditedRegistrar(AccreditedRegistrar{GurID: 1, Name: "R", URL: url})
			require.NoError(t, err, url)
			assert.Empty(t, a.URL, url)
		}
		for _, email := range []string{"not-an-email", "@registrar.example", "someone@", "two words@registrar.example"} {
			a, err := NewAccreditedRegistrar(AccreditedRegistrar{GurID: 1, Name: "R", ContactEmail: email})
			require.NoError(t, err, email)
			assert.Empty(t, a.ContactEmail, email)
		}
	})

	t.Run("refused", func(t *testing.T) {
		long := make([]byte, 300)
		for i := range long {
			long[i] = 'a'
		}
		for name, a := range map[string]AccreditedRegistrar{
			"no ID":          {Name: "R"},
			"negative ID":    {GurID: -1, Name: "R"},
			"no name":        {GurID: 1, Name: " "},
			"a null name":    {GurID: 1, Name: "null"},
			"a long name":    {GurID: 1, Name: string(long)},
			"a long phone":   {GurID: 1, Name: "R", ContactPhone: "+" + string(long)},
			"a long country": {GurID: 1, Name: "R", Country: string(long)},
		} {
			_, err := NewAccreditedRegistrar(a)
			assert.ErrorIs(t, err, ErrReferenceEntryInvalid, name)
		}
	})
}

func TestNewAccreditedRegistrarSet(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.FixedZone("CET", 3600))
	set, err := NewAccreditedRegistrarSet([]AccreditedRegistrar{{GurID: 146, Name: "B"}, {GurID: 2, Name: "A"}, {GurID: 146, Name: "B again"}}, 1, "https://icann.example/csv", now)
	require.NoError(t, err)
	require.Len(t, set.Registrars, 2)
	assert.Equal(t, []int{2, 146}, []int{set.Registrars[0].GurID, set.Registrars[1].GurID}, "sorted by ID")
	assert.Equal(t, "B", set.Registrars[1].Name, "an ID listed twice keeps its first entry")
	assert.Equal(t, 2, set.Rejected, "and the other is counted")
	assert.Equal(t, now.UTC(), set.GeneratedAt, "the list is dated by its fetch: ICANN dates nothing in it")
	assert.Equal(t, time.UTC, set.FetchedAt.Location())
	assert.Equal(t, ReferenceSetStatus{Source: ReferenceSourceICANNRegistrars, GeneratedAt: now.UTC(), FetchedAt: now.UTC(), URL: "https://icann.example/csv", Entries: 2, Rejected: 2}, set.Status())

	_, err = NewAccreditedRegistrarSet(nil, 0, "u", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed, "an empty list would replace everything stored with nothing")
	_, err = NewAccreditedRegistrarSet([]AccreditedRegistrar{{GurID: 1, Name: "A"}}, 2, "u", now)
	assert.ErrorIs(t, err, ErrReferenceEntriesRejects)
}

func TestAccreditedRegistrarsSource(t *testing.T) {
	assert.Contains(t, ReferenceSources(), ReferenceSourceICANNRegistrars)
	assert.True(t, ReferenceSourceDaily(ReferenceSourceICANNRegistrars), "asked no more than once a day")
	assert.False(t, ReferenceSourceFailureUsesDay(ReferenceSourceICANNRegistrars), "a request that failed is asked again")
	assert.True(t, ReferenceSourceFailureUsesDay(ReferenceSourcePublicSuffixList), "its maintainers ask for one request a day, answered or not")
	assert.False(t, ReferenceSourceGuarded(ReferenceSourceICANNRegistrars), "a suggestion, not a list the registry acts on")
	assert.False(t, ReferenceSourceUploaded(ReferenceSourceICANNRegistrars))
	assert.False(t, ReferenceSourceWalked(ReferenceSourceICANNRegistrars))
}
