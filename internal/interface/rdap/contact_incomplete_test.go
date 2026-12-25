package rdap

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/rdappolicy"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// registrantOf returns the registrant entity's jCard properties by name and
// the names of the response's redactions.
func registrantOf(t *testing.T, resp map[string]any) (props map[string][]any, redacted []string) {
	t.Helper()
	props = map[string][]any{}
	for _, e := range resp["entities"].([]any) {
		ent := e.(map[string]any)
		if ent["roles"].([]any)[0] != "registrant" {
			continue
		}
		for _, p := range ent["vcardArray"].([]any)[1].([]any) {
			props[p.([]any)[0].(string)] = p.([]any)
		}
	}
	require.NotEmpty(t, props, "the registrant is served")
	if list, ok := resp["redacted"].([]any); ok {
		for _, rd := range list {
			redacted = append(redacted, rd.(map[string]any)["name"].(map[string]any)["type"].(string))
		}
	}
	return props, redacted
}

// A contact whose only postal form was stored with a blank required field
// (an escrow import keeps one) is shown from that form: each field it has
// goes through the policy as any other, and a blank one is absent data,
// neither shown nor listed as redacted (ADR 0021).
func TestIncompletePostalFormIsShownFieldByField(t *testing.T) {
	withForm := func(pi *entities.ContactPostalInfo) map[string]any {
		c := registrant()
		c.PostalInfo = [2]*entities.ContactPostalInfo{}
		c.KeepStoredPostalInfo(pi)
		require.Nil(t, c.PostalInfo[0])
		require.NotNil(t, c.IncompletePostalInfo[0])
		rec := fullDomain()
		rec.Contacts = map[rdappolicy.Role]*entities.Contact{rdappolicy.RoleRegistrant: c}
		return decoded(t, goldenServer(t), rec)
	}

	t.Run("without a country code", func(t *testing.T) {
		resp := withForm(&entities.ContactPostalInfo{Type: "int", Name: "Stored Name", Org: "Stored Org",
			Address: &entities.Address{Street1: "1 Stored Street", City: "Stored City", StateProvince: "IL", PostalCode: "1000"}})
		props, redacted := registrantOf(t, resp)

		require.Contains(t, props, "adr")
		assert.NotContains(t, props["adr"][1].(map[string]any), "cc", "no country is shown, and none is made up")
		assert.Equal(t, "IL", props["adr"][3].([]any)[4], "the state or province is published as for any contact")
		assert.Equal(t, "", props["fn"][3], "the name is withheld as for any contact")
		assert.Contains(t, redacted, "Registrant Name")
		assert.Contains(t, redacted, "Registrant City")
		assert.NotContains(t, redacted, "Registrant Country", "a blank field is absent, not redacted")

		raw, err := json.Marshal(resp)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "Stored", "nothing the policy withholds leaks")
	})

	t.Run("without a name or a city", func(t *testing.T) {
		resp := withForm(&entities.ContactPostalInfo{Type: "int", Org: "Stored Org",
			Address: &entities.Address{Street1: "1 Stored Street", StateProvince: "IL", CountryCode: "US"}})
		props, redacted := registrantOf(t, resp)

		assert.Equal(t, "", props["fn"][3], "a jCard always has an fn")
		require.Contains(t, props, "adr")
		assert.Equal(t, "US", props["adr"][1].(map[string]any)["cc"])
		assert.NotContains(t, redacted, "Registrant Name")
		assert.NotContains(t, redacted, "Registrant City")
		assert.Contains(t, redacted, "Registrant Street")
	})

	t.Run("a complete form is preferred to an incomplete one", func(t *testing.T) {
		c := registrant()
		c.PostalInfo = [2]*entities.ContactPostalInfo{}
		c.KeepStoredPostalInfo(&entities.ContactPostalInfo{Type: "int", Name: "Stored Name", Address: &entities.Address{City: "Stored City", StateProvince: "IL"}})
		c.KeepStoredPostalInfo(&entities.ContactPostalInfo{Type: "loc", Name: "Loc Name", Address: &entities.Address{City: "Loc City", StateProvince: "QC", CountryCode: "CA"}})
		assert.Same(t, c.PostalInfo[1], postalInfo(c))
	})
}
