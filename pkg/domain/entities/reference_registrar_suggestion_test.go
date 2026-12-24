package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeReferencePhone(t *testing.T) {
	for in, want := range map[string]string{
		"+33.170377661":                "+33.170377661",
		"tel:+33.170377661":            "+33.170377661",
		"+3.3170377880":                "+33.170377880", // Verisign's WHOIS puts the dot after one digit
		"+1 4259744689":                "+1.4259744689",
		"+1 (425) 974-4689":            "+1.4259744689",
		"+44 (0)20 7946 0958":          "+44.2079460958",
		"0044 20 7946 0958":            "+44.2079460958",
		"+353 1 234 5678":              "+353.12345678",
		"+852.23456789":                "+852.23456789",
		"+7 495 123-45-67":             "+7.4951234567",
		"+1.4252982646 ext 12":         "+1.4252982646",
		"+1.4252982646x12":             "+1.4252982646",
		"+86.1012345678;ext=5":         "+86.1012345678",
		"  +31 20 123 4567  ":          "+31.201234567",
		"":                             "",
		"null":                         "",
		"020 7946 0958":                "", // no international prefix: the country is a guess
		"+28 123456":                   "", // 28 is not assigned
		"+0 123456":                    "",
		"+33 call us":                  "",
		"+33.12":                       "",              // too few digits
		"+33.1234567890123456":         "",              // more than E.164 holds
		"+1 (425) 974-4689 / 4690":     "+1.4259744689", // the first of two numbers, never both run together
		"+33 170377661, +33 170377880": "+33.170377661",
	} {
		assert.Equal(t, want, NormalizeReferencePhone(in), in)
	}
	// Whatever comes out is a phone number the registrar entity accepts.
	for _, in := range []string{"+33.170377661", "+1 (425) 974-4689 / 4690", "+353 1 234 5678"} {
		out := NormalizeReferencePhone(in)
		require.NotEmpty(t, out)
		require.NoError(t, E164Type(out).Validate(), in)
	}
}

func TestNormalizeReferenceURL(t *testing.T) {
	for in, want := range map[string]string{
		"www.gandi.net":                 "https://www.gandi.net",
		"https://WWW.Gandi.NET/":        "https://www.gandi.net",
		"http://www.gandi.net":          "http://www.gandi.net",
		"https://www.gandi.net/en#top":  "https://www.gandi.net/en",
		"https://registrar.example/a b": "",
		"":                              "",
		"ftp://gandi.net":               "",
		"mailto:abuse@gandi.net":        "",
		"https://user@gandi.net":        "",
		"https://10.0.0.1":              "",
		"https://":                      "",
	} {
		assert.Equal(t, want, NormalizeReferenceURL(in), in)
	}
}

func TestNormalizeReferenceEmail(t *testing.T) {
	for in, want := range map[string]string{
		"Abuse@Support.Gandi.net":      "abuse@support.gandi.net",
		"mailto:abuse@gandi.net":       "abuse@gandi.net",
		"Abuse Desk <abuse@gandi.net>": "",
		"abuse@":                       "",
		"abuse":                        "",
		"":                             "",
	} {
		assert.Equal(t, want, NormalizeReferenceEmail(in), in)
	}
}

func suggestionLookup(t *testing.T, answers ...RegistrarLookupAnswer) *RegistrarLookup {
	t.Helper()
	have := map[string]bool{}
	for _, a := range answers {
		have[a.Source] = true
	}
	for _, source := range RegistrarLookupSources() {
		if !have[source] {
			answers = append(answers, RegistrarLookupAnswer{Source: source, Outcome: RegistrarLookupNotAsked})
		}
	}
	l, err := NewRegistrarLookup(81, "gandi.net", lookupTime, answers)
	require.NoError(t, err)
	return l
}

var gandiWHOIS = RegistrarLookupFacts{
	Name: "Gandi SAS", Street: []string{"63-65 boulevard Massena"}, City: "Paris", StateProvince: "France", PostalCode: "75013", CountryCode: "FR",
	Phone: "+3.3170377880", Fax: "+3.3143730576", Email: "support@gandi.net", WhoisServer: "whois.gandi.net", URL: "www.gandi.net",
}

func gandiAccredited() *AccreditedRegistrar {
	return &AccreditedRegistrar{GurID: 81, Name: "Gandi SAS", Country: "France", CountryCode: "FR", ContactName: "Someone", ContactPhone: "+33 170377661", ContactEmail: "icann@gandi.net", URL: "https://www.gandi.net"}
}

func TestNewRegistrarOnboardingSuggestion(t *testing.T) {
	listFetched := time.Date(2026, 12, 23, 4, 0, 0, 0, time.UTC)
	status := &ReferenceSetStatus{Source: ReferenceSourceICANNRegistrars, FetchedAt: listFetched}

	t.Run("everything known: verified abuse contact, WHOIS address, ICANN's website", func(t *testing.T) {
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, AccreditedRegistrar: gandiAccredited(), ICANNRegistrars: status, Lookup: suggestionLookup(t,
			answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@support.gandi.net", AbusePhone: "tel:+33.170377661"}),
			answered(RegistrarLookupRegistrarRDAP, 81, RegistrarLookupFacts{Name: "GANDI SAS", AbuseEmail: "abuse@gandi.net", AbusePhone: "+33.170377661"}),
			answered(RegistrarLookupRegistryWHOIS, 0, gandiWHOIS),
		)})
		assert.Equal(t, 81, s.GurID)
		assert.Equal(t, PostalInfoEnumTypeINT, s.PostalInfoType)
		require.Len(t, s.Fields, len(RegistrarSuggestionFields()))
		for i, name := range RegistrarSuggestionFields() {
			assert.Equal(t, name, s.Fields[i].Field)
			assert.NotNil(t, s.Fields[i].Others, "others is a list, never null")
		}

		email := s.Field(RegistrarFieldEmail)
		require.NotNil(t, email.Proposed)
		assert.Equal(t, RegistrarSuggestedValue{Value: "abuse@gandi.net", Source: RegistrarLookupRegistrarRDAP, Verified: true, AsOf: lookupTime}, *email.Proposed, "the registrar's own service goes first")
		require.Len(t, email.Others, 3)
		assert.Equal(t, "abuse@support.gandi.net", email.Others[0].Value)
		assert.Equal(t, RegistrarLookupRegistryRDAP, email.Others[0].Source)
		assert.Empty(t, email.Others[0].Caveat)
		assert.Equal(t, RegistrarSuggestedValue{Value: "icann@gandi.net", Source: ReferenceSourceICANNRegistrars, Verified: true, AsOf: listFetched, Caveat: RegistrarSuggestionNotAbuseContact}, email.Others[1])
		assert.Equal(t, "support@gandi.net", email.Others[2].Value)
		assert.Equal(t, RegistrarSuggestionNotAbuseContact, email.Others[2].Caveat)
		assert.False(t, email.Others[2].Verified)

		voice := s.Field(RegistrarFieldVoice)
		require.NotNil(t, voice.Proposed)
		assert.Equal(t, "+33.170377661", voice.Proposed.Value)
		// ICANN's contact phone is the same number, so it is not offered again.
		require.Len(t, voice.Others, 1)
		assert.Equal(t, "+33.170377880", voice.Others[0].Value)
		assert.Equal(t, RegistrarSuggestionNotAbuseContact, voice.Others[0].Caveat)

		for field, want := range map[string]string{
			RegistrarFieldStreet1: "63-65 boulevard Massena", RegistrarFieldCity: "Paris", RegistrarFieldPostalCode: "75013", RegistrarFieldCountryCode: "FR",
			RegistrarFieldFax: "+33.143730576", RegistrarFieldWhoisServer: "whois.gandi.net",
		} {
			p := s.Field(field).Proposed
			require.NotNil(t, p, field)
			assert.Equal(t, want, p.Value, field)
			assert.Equal(t, RegistrarLookupRegistryWHOIS, p.Source, field)
			assert.False(t, p.Verified, field)
		}
		assert.Nil(t, s.Field(RegistrarFieldStreet2).Proposed)
		assert.Nil(t, s.Field(RegistrarFieldStateProvince).Proposed, "a country written where a state goes is not a state")
		assert.Empty(t, s.Field(RegistrarFieldCountryCode).Others, "ICANN's country is the same one")

		site := s.Field(RegistrarFieldURL)
		require.NotNil(t, site.Proposed)
		assert.Equal(t, "https://www.gandi.net", site.Proposed.Value)
		assert.Equal(t, ReferenceSourceICANNRegistrars, site.Proposed.Source)
		assert.Empty(t, site.Others, "WHOIS writes the same site without its scheme")
	})

	t.Run("no lookup: ICANN's list fills the website and the country, and offers its contact", func(t *testing.T) {
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, AccreditedRegistrar: gandiAccredited(), ICANNRegistrars: status})
		assert.Nil(t, s.Field(RegistrarFieldEmail).Proposed, "ICANN's public contact is not an abuse contact")
		require.Len(t, s.Field(RegistrarFieldEmail).Others, 1)
		assert.Equal(t, "icann@gandi.net", s.Field(RegistrarFieldEmail).Others[0].Value)
		assert.Nil(t, s.Field(RegistrarFieldVoice).Proposed)
		assert.Equal(t, "+33.170377661", s.Field(RegistrarFieldVoice).Others[0].Value)
		assert.Equal(t, "FR", s.Field(RegistrarFieldCountryCode).Proposed.Value)
		assert.Equal(t, "https://www.gandi.net", s.Field(RegistrarFieldURL).Proposed.Value)
		assert.Nil(t, s.Field(RegistrarFieldCity).Proposed)
	})

	t.Run("nothing known: every field is there and empty", func(t *testing.T) {
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 4242})
		require.Len(t, s.Fields, len(RegistrarSuggestionFields()))
		for _, f := range s.Fields {
			assert.Nil(t, f.Proposed, f.Field)
			assert.Empty(t, f.Others, f.Field)
		}
		assert.Nil(t, s.Field("password"))
	})

	t.Run("an abuse contact from an answer that gave no ID is offered and not proposed", func(t *testing.T) {
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, Lookup: suggestionLookup(t,
			answered(RegistrarLookupRegistryRDAP, 0, RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: "abuse@gandi.net", AbusePhone: "+33.170377661"}),
		)})
		email := s.Field(RegistrarFieldEmail)
		assert.Nil(t, email.Proposed)
		require.Len(t, email.Others, 1)
		assert.Equal(t, RegistrarSuggestedValue{Value: "abuse@gandi.net", Source: RegistrarLookupRegistryRDAP, AsOf: lookupTime}, email.Others[0])
		assert.Nil(t, s.Field(RegistrarFieldVoice).Proposed)
	})

	t.Run("a verified answer goes before an unverified one, whichever service gave it", func(t *testing.T) {
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, Lookup: suggestionLookup(t,
			answered(RegistrarLookupRegistrarRDAP, 0, RegistrarLookupFacts{AbuseEmail: "unverified@gandi.net"}),
			answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{AbuseEmail: "abuse@support.gandi.net"}),
		)})
		email := s.Field(RegistrarFieldEmail)
		require.NotNil(t, email.Proposed)
		assert.Equal(t, "abuse@support.gandi.net", email.Proposed.Value)
		require.Len(t, email.Others, 1)
		assert.Equal(t, "unverified@gandi.net", email.Others[0].Value)
	})

	t.Run("a kept answer says so", func(t *testing.T) {
		earlier := suggestionLookup(t, answered(RegistrarLookupRegistryRDAP, 81, RegistrarLookupFacts{AbuseEmail: "abuse@support.gandi.net"}))
		now, err := NewRegistrarLookup(81, "gandi.net", lookupTime.Add(48*time.Hour), []RegistrarLookupAnswer{
			{Source: RegistrarLookupRegistryRDAP, Outcome: RegistrarLookupFailed}, {Source: RegistrarLookupRegistrarRDAP, Outcome: RegistrarLookupNotAsked}, {Source: RegistrarLookupRegistryWHOIS, Outcome: RegistrarLookupNotAsked},
		})
		require.NoError(t, err)
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, Lookup: now.Keeping(earlier)})
		p := s.Field(RegistrarFieldEmail).Proposed
		require.NotNil(t, p)
		assert.True(t, p.Kept)
		assert.True(t, p.Verified)
		assert.Equal(t, lookupTime, p.AsOf)
	})

	t.Run("an address that is not ASCII is a localized one; a country the address lacks is ICANN's", func(t *testing.T) {
		acc := gandiAccredited()
		acc.CountryCode = "DE"
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, AccreditedRegistrar: acc, ICANNRegistrars: status, Lookup: suggestionLookup(t,
			answered(RegistrarLookupRegistryWHOIS, 0, RegistrarLookupFacts{Name: "Beispiel GmbH", Street: []string{"Hauptstraße 1", "Hinterhaus"}, City: "München", StateProvince: "Bayern", PostalCode: "this is no postal code at all"}),
		)})
		assert.Equal(t, PostalInfoEnumTypeLOC, s.PostalInfoType)
		assert.Equal(t, "Hauptstraße 1", s.Field(RegistrarFieldStreet1).Proposed.Value)
		assert.Equal(t, "Hinterhaus", s.Field(RegistrarFieldStreet2).Proposed.Value)
		assert.Equal(t, "Bayern", s.Field(RegistrarFieldStateProvince).Proposed.Value)
		assert.Nil(t, s.Field(RegistrarFieldPostalCode).Proposed, "a postal code longer than the registry stores is left out")
		cc := s.Field(RegistrarFieldCountryCode).Proposed
		require.NotNil(t, cc)
		assert.Equal(t, "DE", cc.Value)
		assert.Equal(t, ReferenceSourceICANNRegistrars, cc.Source)
	})

	t.Run("where the address and ICANN disagree on the country, the address's is proposed and ICANN's offered", func(t *testing.T) {
		acc := gandiAccredited()
		acc.CountryCode = "LU"
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, AccreditedRegistrar: acc, ICANNRegistrars: status, Lookup: suggestionLookup(t, answered(RegistrarLookupRegistryWHOIS, 0, gandiWHOIS))})
		cc := s.Field(RegistrarFieldCountryCode)
		assert.Equal(t, "FR", cc.Proposed.Value)
		require.Len(t, cc.Others, 1)
		assert.Equal(t, "LU", cc.Others[0].Value)
	})

	t.Run("what is proposed makes a registrar the entity accepts", func(t *testing.T) {
		s := NewRegistrarOnboardingSuggestion(RegistrarReference{GurID: 81, AccreditedRegistrar: gandiAccredited(), ICANNRegistrars: status, Lookup: suggestionLookup(t,
			answered(RegistrarLookupRegistrarRDAP, 81, RegistrarLookupFacts{AbuseEmail: "abuse@gandi.net", AbusePhone: "+33.170377661"}),
			answered(RegistrarLookupRegistryWHOIS, 0, gandiWHOIS),
		)})
		value := func(field string) string {
			if p := s.Field(field).Proposed; p != nil {
				return p.Value
			}
			return ""
		}
		address, err := NewAddress(value(RegistrarFieldCity), value(RegistrarFieldCountryCode))
		require.NoError(t, err)
		address.Street1 = OptPostalLineType(value(RegistrarFieldStreet1))
		address.PostalCode = PCType(value(RegistrarFieldPostalCode))
		postal, err := NewRegistrarPostalInfo(s.PostalInfoType, address)
		require.NoError(t, err)
		r, err := NewRegistrar("81-gandi", "Gandi SAS", value(RegistrarFieldEmail), 81, [2]*RegistrarPostalInfo{postal, nil})
		require.NoError(t, err)
		r.Voice, r.Fax = E164Type(value(RegistrarFieldVoice)), E164Type(value(RegistrarFieldFax))
		site, err := NewURL(value(RegistrarFieldURL))
		require.NoError(t, err)
		r.URL = *site
		whois, err := NewWhoisInfo(value(RegistrarFieldWhoisServer), "")
		require.NoError(t, err)
		r.WhoisInfo = *whois
		require.NoError(t, r.Validate())
		require.NoError(t, r.Voice.Validate())
		require.NoError(t, r.Fax.Validate())
	})
}
