package entities

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func incompleteForm(typ PostalInfoEnumType) *ContactPostalInfo {
	return &ContactPostalInfo{
		Type: typ, Name: "Example Person", Org: "Example Org",
		Address: &Address{Street1: "1 Example Street", City: "Example City", PostalCode: "1000"},
	}
}

func TestContactPostalInfo_MissingFields(t *testing.T) {
	assert.Empty(t, (&ContactPostalInfo{Type: "int", Name: "n", Address: &Address{City: "c", CountryCode: "BE"}}).MissingFields())
	assert.Equal(t, []string{PostalInfoFieldCountryCode}, incompleteForm("int").MissingFields())
	assert.Equal(t, []string{PostalInfoFieldName, PostalInfoFieldCity, PostalInfoFieldCountryCode}, (&ContactPostalInfo{Type: "loc", Org: "o"}).MissingFields())
}

func TestContact_KeepStoredPostalInfo(t *testing.T) {
	c := &Contact{}
	valid := &ContactPostalInfo{Type: "int", Name: "Example Person", Address: &Address{City: "Example City", CountryCode: "BE"}}
	c.KeepStoredPostalInfo(valid)
	c.KeepStoredPostalInfo(incompleteForm("loc"))

	assert.Same(t, valid, c.PostalInfo[0], "valid postal info is the contact's")
	assert.Nil(t, c.IncompletePostalInfo[0])
	assert.Nil(t, c.PostalInfo[1], "a form with a blank required field is not postal info")
	require.NotNil(t, c.IncompletePostalInfo[1])
	assert.Equal(t, "Example Person", c.IncompletePostalInfo[1].Name.String())
	assert.Equal(t, []string{PostalInfoFieldCountryCode}, c.IncompletePostalInfo[1].Missing)

	t.Run("a form with no value is nothing", func(t *testing.T) {
		c := &Contact{}
		c.KeepStoredPostalInfo(&ContactPostalInfo{Type: "int", Address: &Address{}})
		c.KeepStoredPostalInfo(&ContactPostalInfo{Type: "loc", Address: &Address{}})
		assert.Equal(t, Contact{}, *c)
	})
	t.Run("a form that is not valid for another reason is kept too", func(t *testing.T) {
		c := &Contact{}
		c.KeepStoredPostalInfo(&ContactPostalInfo{Type: "int", Name: "Example Person", Address: &Address{City: "Example City", CountryCode: "ZZ"}})
		require.NotNil(t, c.IncompletePostalInfo[0])
		assert.Empty(t, c.IncompletePostalInfo[0].Missing)
	})
}

func TestContact_IncompletePostalInfoIsNoPartOfTheContact(t *testing.T) {
	c, err := NewContact("incomplete-1", "7711_CONT-APEX", "person@example.test", "Tr4nsf3r-C0de-Xq9#Lm2!", "example-rar")
	require.NoError(t, err)
	c.KeepStoredPostalInfo(incompleteForm("int"))

	_, err = c.IsValid()
	require.NoError(t, err, "the contact is valid without it, so an update of anything else goes through")
	assert.Equal(t, "Example Person", c.PostalInfoToStore(0).Name.String(), "and it is stored again as read")
	assert.Nil(t, c.PostalInfoToStore(1))

	t.Run("postal info of its type replaces it", func(t *testing.T) {
		whole := &ContactPostalInfo{Type: "int", Name: "Other Person", Address: &Address{City: "Other City", CountryCode: "BE"}}
		c.PostalInfo[0] = whole
		assert.Same(t, whole, c.PostalInfoToStore(0))
	})
	t.Run("the admin API shows it, with what is missing", func(t *testing.T) {
		c, _ := NewContact("incomplete-1", "7711_CONT-APEX", "person@example.test", "Tr4nsf3r-C0de-Xq9#Lm2!", "example-rar")
		c.KeepStoredPostalInfo(incompleteForm("int"))
		raw, err := json.Marshal(c)
		require.NoError(t, err)
		var got struct {
			PostalInfo           [2]*ContactPostalInfo
			IncompletePostalInfo [2]*struct {
				Type, Name string
				Address    *Address
				Missing    []string
			}
		}
		require.NoError(t, json.Unmarshal(raw, &got))
		assert.Nil(t, got.PostalInfo[0])
		require.NotNil(t, got.IncompletePostalInfo[0])
		assert.Equal(t, "int", got.IncompletePostalInfo[0].Type)
		assert.Equal(t, "Example Person", got.IncompletePostalInfo[0].Name)
		assert.Equal(t, "Example City", got.IncompletePostalInfo[0].Address.City.String())
		assert.Equal(t, []string{"country code"}, got.IncompletePostalInfo[0].Missing)
	})
	t.Run("a transfer copy keeps it, as its own copy", func(t *testing.T) {
		c, _ := NewContact("incomplete-1", "7711_CONT-APEX", "person@example.test", "Tr4nsf3r-C0de-Xq9#Lm2!", "example-rar")
		c.KeepStoredPostalInfo(incompleteForm("loc"))
		cp := c.TransferCopy(TransferContact{ID: "copy-1", RoID: "7712_CONT-APEX", AuthInfo: "Tr4nsf3r-C0de-Xq9#Lm2!"}, "gaining-rar", time.Now())
		require.NotNil(t, cp.IncompletePostalInfo[1])
		assert.NotSame(t, c.IncompletePostalInfo[1], cp.IncompletePostalInfo[1])
		assert.NotSame(t, c.IncompletePostalInfo[1].Address, cp.IncompletePostalInfo[1].Address)
		assert.Equal(t, *c.IncompletePostalInfo[1].Address, *cp.IncompletePostalInfo[1].Address)
		assert.Equal(t, c.IncompletePostalInfo[1].Missing, cp.IncompletePostalInfo[1].Missing)
	})
}
