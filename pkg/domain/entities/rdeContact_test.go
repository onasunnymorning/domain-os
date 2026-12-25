package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRDEContactPostalInfo_ToEntity(t *testing.T) {
	// Test cases
	tests := []struct {
		name     string
		postal   *RDEContactPostalInfo
		expected *ContactPostalInfo
		err      error
	}{
		{
			name: "Valid postal info",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Name: "myName",
				Org:  "myOrganization",
				Address: RDEAddress{
					City:        "New York",
					CountryCode: "US",
				},
			},
			expected: &ContactPostalInfo{
				Type: "int",
				Name: "myName",
				Org:  "myOrganization",
				Address: &Address{
					City:        "New York",
					CountryCode: "US",
				},
			},
			err: nil,
		},
		{
			name: "Invalid Org",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Name: "myName",
				Org:  "thissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooong",
				Address: RDEAddress{
					City:        "New York",
					CountryCode: "US",
				},
			},
			expected: nil,
			err:      ErrInvalidOptPostalLineType,
		},
		{
			name: "Missing Name",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Org:  "myOrganization",
				Address: RDEAddress{
					City:        "New York",
					CountryCode: "US",
				},
			},
			expected: nil,
			err:      ErrInvalidContactPostalInfo,
		},
		{
			name: "Missing City",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Name: "myName",
				Org:  "myOrganization",
				Address: RDEAddress{
					CountryCode: "US",
				},
			},
			expected: nil,
			err:      ErrInvalidPostalLineType,
		},
		{
			name: "Missing CountryCode",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Name: "myName",
				Org:  "myOrganization",
				Address: RDEAddress{
					City: "New York",
				},
			},
			expected: nil,
			err:      ErrInvalidCountryCode,
		},
		{
			name: "Valid type",
			postal: &RDEContactPostalInfo{
				Type: "invalid",
				Address: RDEAddress{
					City:        "New York",
					CountryCode: "US",
				},
			},
			expected: nil,
			err:      ErrInvalidPostalInfoEnumType,
		},
		{
			name: "Invalid address",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Address: RDEAddress{
					City:          "Los Angeles",
					CountryCode:   "US",
					StateProvince: "thissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooongthissssisssstooooooooolooooooong",
				},
			},
			expected: nil,
			err:      ErrInvalidOptPostalLineType,
		},
		{
			name: "Invalid postal info",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Address: RDEAddress{
					City:        "London",
					CountryCode: "GB",
					PostalCode:  "thissssisssstooooooooolooooooongthissssisssstooooooooo",
				},
			},
			expected: nil,
			err:      ErrInvalidPCType,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.postal.ToEntity()
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expected, actual)
			}
		})
	}
}

// A deposit that leaves a required field blank keeps it blank: nothing is
// made up, and the fields that are there are still checked.
func TestRDEContactPostalInfo_ToDepositEntity(t *testing.T) {
	whole := func() *RDEContactPostalInfo {
		return &RDEContactPostalInfo{Type: "int", Name: "A Registrant", Org: "An Organisation",
			Address: RDEAddress{Street: []string{"1 Example Street"}, City: "Exampleville", PostalCode: "0000", CountryCode: "US"}}
	}

	t.Run("nothing missing is the same as ToEntity", func(t *testing.T) {
		want, err := whole().ToEntity()
		require.NoError(t, err)
		got, missing, err := whole().ToDepositEntity()
		require.NoError(t, err)
		require.Empty(t, missing)
		require.Equal(t, want, got)
		require.True(t, got.IsValid())
	})

	t.Run("blank fields stay blank and are named", func(t *testing.T) {
		p := whole()
		p.Name, p.Address.City, p.Address.CountryCode = " ", "", ""
		got, missing, err := p.ToDepositEntity()
		require.NoError(t, err)
		require.Equal(t, []string{PostalInfoFieldName, PostalInfoFieldCity, PostalInfoFieldCountryCode}, missing)
		require.Empty(t, got.Name.String())
		require.Empty(t, got.Address.City.String())
		require.Empty(t, got.Address.CountryCode.String())
		require.Equal(t, "An Organisation", got.Org.String())
		require.Equal(t, "1 Example Street", got.Address.Street1.String())
		require.Equal(t, "0000", got.Address.PostalCode.String())
		require.False(t, got.IsValid(), "it is for storing: no contact rule accepts it")
		require.Equal(t, " ", p.Name, "the deposit's row is not changed")
	})

	t.Run("only the country code missing", func(t *testing.T) {
		p := whole()
		p.Address.CountryCode = ""
		got, missing, err := p.ToDepositEntity()
		require.NoError(t, err)
		require.Equal(t, []string{PostalInfoFieldCountryCode}, missing)
		require.Equal(t, "Exampleville", got.Address.City.String())
		require.Empty(t, got.Address.CountryCode.String())
	})

	t.Run("a field that is there is still checked", func(t *testing.T) {
		p := whole()
		p.Address.City = ""
		p.Address.PostalCode = "this postal code is far too long"
		_, missing, err := p.ToDepositEntity()
		require.ErrorIs(t, err, ErrInvalidPCType)
		require.Equal(t, []string{PostalInfoFieldCity}, missing)
	})

	t.Run("an int form that is not ASCII becomes loc", func(t *testing.T) {
		p := whole()
		p.Org = "Organisatiön"
		p.Address.CountryCode = ""
		got, _, err := p.ToDepositEntity()
		require.NoError(t, err)
		require.Equal(t, PostalInfoEnumType("loc"), got.Type)
	})
}

func TestRDEContact_ToEntity(t *testing.T) {
	// Test cases
	tests := []struct {
		name     string
		contact  *RDEContact
		expected *Contact
		err      error
	}{
		{
			name: "Valid contact with postal info",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "OK",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: &Contact{
				ID:        "123456",
				Email:     "myemail@me.com",
				RoID:      RoidType("123456_CONT-APEX"),
				ClID:      "123456",
				Voice:     E164Type("+51.123456"),
				Fax:       E164Type("+51.123456"),
				CrRr:      ClIDType("123456"),
				UpRr:      ClIDType("123456"),
				CreatedAt: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC),
				UpdatedAt: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC),
				Status: ContactStatus{
					OK: true,
				},
				PostalInfo: [2]*ContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: &Address{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: &Address{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
		},
		{
			name: "Invalid postal info",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "invalid",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidPostalInfoEnumType,
		},
		{
			name: "Invalid RoID",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_DOM-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidContactRoID,
		},
		{
			name: "Invalid Voice",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidE164Type,
		},
		{
			name: "Invalid Fax",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidE164Type,
		},
		{
			name: "Invalid CrDate",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021--01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidTimeFormat,
		},
		{
			name: "Invalid UpDate",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021--01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidTimeFormat,
		},
		{
			name: "Invalid CrRr",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456789123456789",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidClIDType,
		},
		{
			name: "Invalid UpRr",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456789123456789",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidClIDType,
		},
		{
			name: "Invalid Status",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
				Status: []RDEContactStatus{
					{
						S: "invalid",
					},
				},
				PostalInfo: []RDEContactPostalInfo{
					{
						Type: "int",
						Name: "myName",
						Org:  "myOrganization",
						Address: RDEAddress{
							City:        "New York",
							CountryCode: "US",
						},
					},
					{
						Type: "loc",
						Name: "myNûme",
						Org:  "myOrganïzation",
						Address: RDEAddress{
							City:        "Cûzco",
							CountryCode: "PE",
						},
					},
				},
			},
			expected: nil,
			err:      ErrInvalidContactStatus,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.contact.ToEntity()
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.contact.ID, actual.ID.String())
				require.Equal(t, tc.contact.RoID, actual.RoID.String())
				require.Equal(t, tc.contact.ClID, actual.ClID.String())
				require.Equal(t, tc.contact.CrRr, actual.CrRr.String())
				require.Equal(t, tc.contact.UpRr, actual.UpRr.String())
				require.Equal(t, tc.contact.Email, actual.Email)
				require.Equal(t, len(tc.contact.PostalInfo), len(actual.PostalInfo))
				require.Equal(t, tc.contact.Voice, actual.Voice.String())
				require.Equal(t, tc.contact.Fax, actual.Fax.String())
				// Test status
				require.Equal(t, tc.expected.CreatedAt, actual.CreatedAt)
				require.Equal(t, tc.expected.UpdatedAt, actual.UpdatedAt)
			}
		})
	}
}
func TestRDEContact_ToCSV(t *testing.T) {
	// Test cases
	tests := []struct {
		name     string
		contact  *RDEContact
		expected []string
	}{
		{
			name: "Valid contact",
			contact: &RDEContact{
				ID:     "123456",
				RoID:   "123456_CONT-APEX",
				Email:  "myemail@me.com",
				ClID:   "123456",
				Voice:  "+51.123456",
				Fax:    "+51.123456",
				CrRr:   "123456",
				UpRr:   "123456",
				CrDate: "2021-01-01T00:00:00Z",
				UpDate: "2021-01-01T00:00:00Z",
			},
			expected: []string{"123456", "123456_CONT-APEX", "+51.123456", "+51.123456", "myemail@me.com", "123456", "123456", "2021-01-01T00:00:00Z", "123456", "2021-01-01T00:00:00Z"},
		},
		// Add more test cases here...
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := tc.contact.ToCSV()
			require.Equal(t, tc.expected, actual)
			require.Equal(t, len(RdeContactCSVHeader), len(actual))
		})
	}
}

func TestRDEContactPostalInfo_ToCSV(t *testing.T) {
	// Test cases
	tests := []struct {
		name     string
		postal   *RDEContactPostalInfo
		expected []string
	}{
		{
			name: "Valid postal info",
			postal: &RDEContactPostalInfo{
				Type: "int",
				Name: "myName",
				Org:  "myOrganization",
				Address: RDEAddress{
					City:        "New York",
					CountryCode: "US",
				},
			},
			expected: []string{"int", "myName", "myOrganization", "", "", "", "New York", "", "", "US"},
		},
		{
			name: "Empty postal info",
			postal: &RDEContactPostalInfo{
				Type:    "",
				Name:    "",
				Org:     "",
				Address: RDEAddress{},
			},
			expected: []string{"", "", "", "", "", "", "", "", "", ""},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := tc.postal.ToCSV()
			require.Equal(t, tc.expected, actual)
			require.Equal(t, len(RdeContactPostalInfoCSVHeader), len(actual))
		})
	}
}
func TestRDEContact_IsLinked(t *testing.T) {
	// Test cases
	tests := []struct {
		name     string
		contact  *RDEContact
		expected bool
	}{
		{
			name: "Linked status",
			contact: &RDEContact{
				Status: []RDEContactStatus{
					{
						S: "linked",
					},
				},
			},
			expected: true,
		},
		{
			name: "Not linked status",
			contact: &RDEContact{
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
				},
			},
			expected: false,
		},
		{
			name: "Multiple statuses with linked status",
			contact: &RDEContact{
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
					{
						S: "linked",
					},
					{
						S: "inactive",
					},
				},
			},
			expected: true,
		},
		{
			name: "Multiple statuses without linked status",
			contact: &RDEContact{
				Status: []RDEContactStatus{
					{
						S: "ok",
					},
					{
						S: "inactive",
					},
				},
			},
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := tc.contact.IsLinked()
			require.Equal(t, tc.expected, actual)
		})
	}
}

// <status s=""/> is well-formed XML that names no status, and capitalising its
// first byte to match the struct field indexed a byte that is not there. Found
// by auditing for the same shape of defect as the URL.Validate panic: a value
// a deposit is free to write, read positionally without checking.
func TestGetContactStatusFromRDEContactStatus_EmptyStatus(t *testing.T) {
	var err error
	require.NotPanics(t, func() {
		_, err = GetContactStatusFromRDEContactStatus([]RDEContactStatus{{S: "ok"}, {S: ""}})
	})
	require.ErrorIs(t, err, ErrInvalidContactStatus)
}

// An escrow deposit has no authInfo (RFC 9022), so ToEntity has to make one. It must be compliant and
// must differ between objects: a value shared by every imported contact is a credential for all of them.
func TestRDEContact_ToEntity_GeneratesAuthInfo(t *testing.T) {
	newRDEContact := func() *RDEContact {
		return &RDEContact{
			ID:     "validClID",
			RoID:   "12345_CONT-APEX",
			Email:  "email@me.com",
			ClID:   "myRegstrarID",
			Status: []RDEContactStatus{{S: "ok"}},
			PostalInfo: []RDEContactPostalInfo{{
				Type:    "int",
				Name:    "name",
				Address: RDEAddress{Street: []string{"street"}, City: "Ollantaytambo", PostalCode: "pc", CountryCode: "PE"},
			}},
		}
	}

	seen := map[AuthInfoType]struct{}{}
	for i := 0; i < 200; i++ {
		contact, err := newRDEContact().ToEntity()
		require.NoError(t, err)
		require.NoError(t, contact.AuthInfo.Validate())
		require.NotEqual(t, "escr0W1mP*rt", contact.AuthInfo.String())
		seen[contact.AuthInfo] = struct{}{}
	}
	require.Len(t, seen, 200)
}
