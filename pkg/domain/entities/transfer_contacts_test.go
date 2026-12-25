package entities

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// transferContactMint mints identities with ROID numbers from 1.
func transferContactMint(t *testing.T) func() (TransferContactIdentity, error) {
	t.Helper()
	var n int64
	return func() (TransferContactIdentity, error) {
		n++
		roid, err := NewRoidType(n, RoidTypeContact, "TEST")
		require.NoError(t, err)
		return TransferContactIdentity{RoID: roid, AuthInfo: "Copy-Auth-1!"}, nil
	}
}

func TestPlanTransferContacts(t *testing.T) {
	mandatory, optional, prohibited := ContactDataPolicyTypeMandatory, ContactDataPolicyTypeOptional, ContactDataPolicyTypeProhibited
	defaults := NewContactDataPolicy()
	// Every contact the cases name is stored and the losing registrar's,
	// but "mine", the gaining registrar's own, and "gone", which is not
	// stored.
	losingHolds := map[ClIDType]ClIDType{"mine": "gaining"}
	for _, id := range []ClIDType{"reg", "adm", "tec", "bil", "same", "c1", "c2", "c3"} {
		losingHolds[id] = "losing"
	}

	t.Run("mandatory roles are copied, every other role is cleared", func(t *testing.T) {
		d := &Domain{RegistrantID: "reg", AdminID: "adm", TechID: "tec", BillingID: "bil"}
		plan, err := d.PlanTransferContacts(defaults, "gaining", losingHolds, transferContactMint(t))
		require.NoError(t, err)
		require.Len(t, plan.Copies, 2)
		assert.Equal(t, ClIDType("reg"), plan.Copies[0].From)
		assert.Equal(t, []string{TransferContactRoleRegistrant}, plan.Copies[0].Roles)
		assert.Equal(t, ClIDType("tec"), plan.Copies[1].From)
		assert.Equal(t, []string{TransferContactRoleAdmin, TransferContactRoleBilling}, plan.Cleared)
		assert.Equal(t, plan.Copies[0].ID, d.RegistrantID)
		assert.Equal(t, plan.Copies[1].ID, d.TechID)
		assert.Empty(t, d.AdminID)
		assert.Empty(t, d.BillingID)
		assert.NotEqual(t, plan.Copies[0].ID, plan.Copies[1].ID)
	})
	t.Run("a contact in two mandatory roles is copied once", func(t *testing.T) {
		d := &Domain{RegistrantID: "same", TechID: "same", AdminID: "same"}
		plan, err := d.PlanTransferContacts(defaults, "gaining", losingHolds, transferContactMint(t))
		require.NoError(t, err)
		require.Len(t, plan.Copies, 1)
		assert.Equal(t, []string{TransferContactRoleRegistrant, TransferContactRoleTech}, plan.Copies[0].Roles)
		assert.Equal(t, d.RegistrantID, d.TechID)
		assert.Empty(t, d.AdminID, "the same contact in an optional role is still cleared")
		assert.Equal(t, []string{TransferContactRoleAdmin}, plan.Cleared)
	})
	t.Run("a contact the gaining registrar already holds stays, in any role the policy allows", func(t *testing.T) {
		d := &Domain{RegistrantID: "mine", AdminID: "mine", TechID: "tec", BillingID: "mine"}
		policy := ContactDataPolicy{RegistrantContactDataPolicy: mandatory, AdminContactDataPolicy: optional, TechContactDataPolicy: mandatory, BillingContactDataPolicy: prohibited}
		plan, err := d.PlanTransferContacts(policy, "gaining", losingHolds, transferContactMint(t))
		require.NoError(t, err)
		require.Len(t, plan.Copies, 1, "only the losing registrar's is copied")
		assert.Equal(t, ClIDType("tec"), plan.Copies[0].From)
		assert.Equal(t, ClIDType("mine"), d.RegistrantID)
		assert.Equal(t, ClIDType("mine"), d.AdminID, "kept in an optional role too")
		assert.Empty(t, d.BillingID, "but not in a prohibited one")
		assert.Equal(t, []string{TransferContactRoleBilling}, plan.Cleared)
	})
	t.Run("a contact that is not stored is cleared, even from a mandatory role", func(t *testing.T) {
		d := &Domain{RegistrantID: "gone", TechID: "tec"}
		plan, err := d.PlanTransferContacts(defaults, "gaining", losingHolds, transferContactMint(t))
		require.NoError(t, err)
		require.Len(t, plan.Copies, 1)
		assert.Equal(t, ClIDType("tec"), plan.Copies[0].From)
		assert.Empty(t, d.RegistrantID)
		assert.Equal(t, []string{TransferContactRoleRegistrant}, plan.Cleared)
	})
	t.Run("no role mandatory: nothing is copied and nothing is minted", func(t *testing.T) {
		d := &Domain{RegistrantID: "reg", TechID: "tec"}
		policy := ContactDataPolicy{RegistrantContactDataPolicy: optional, TechContactDataPolicy: prohibited, AdminContactDataPolicy: optional, BillingContactDataPolicy: optional}
		plan, err := d.PlanTransferContacts(policy, "gaining", losingHolds, func() (TransferContactIdentity, error) {
			t.Fatal("minted")
			return TransferContactIdentity{}, nil
		})
		require.NoError(t, err)
		assert.Empty(t, plan.Copies)
		assert.Equal(t, []string{TransferContactRoleRegistrant, TransferContactRoleTech}, plan.Cleared)
		assert.Empty(t, d.RegistrantID)
		assert.Empty(t, d.TechID)
	})
	t.Run("a mandatory role with no contact stays empty: the transfer is not held up", func(t *testing.T) {
		d := &Domain{}
		policy := ContactDataPolicy{RegistrantContactDataPolicy: mandatory, TechContactDataPolicy: mandatory, AdminContactDataPolicy: mandatory, BillingContactDataPolicy: mandatory}
		plan, err := d.PlanTransferContacts(policy, "gaining", losingHolds, transferContactMint(t))
		require.NoError(t, err)
		assert.Empty(t, plan.Copies)
		assert.Empty(t, plan.Cleared)
		assert.Empty(t, plan.PollNote())
	})
	t.Run("afterwards the domain refers to no contact it had", func(t *testing.T) {
		kinds := []ContactDataPolicyType{mandatory, optional, prohibited}
		for _, r := range kinds {
			for _, a := range kinds {
				for _, te := range kinds {
					for _, b := range kinds {
						d := &Domain{RegistrantID: "c1", AdminID: "c2", TechID: "c1", BillingID: "c3"}
						policy := ContactDataPolicy{RegistrantContactDataPolicy: r, AdminContactDataPolicy: a, TechContactDataPolicy: te, BillingContactDataPolicy: b}
						plan, err := d.PlanTransferContacts(policy, "gaining", losingHolds, transferContactMint(t))
						require.NoError(t, err)
						made := map[ClIDType]bool{}
						for _, c := range plan.Copies {
							made[c.ID] = true
						}
						for _, id := range []ClIDType{d.RegistrantID, d.AdminID, d.TechID, d.BillingID} {
							assert.True(t, id == "" || made[id], "%v leaves %s", policy, id)
						}
						assert.NoError(t, d.ApplyContactDataPolicy(policy), "and still satisfies the policy: %v", policy)
						assert.ElementsMatch(t, d.ContactIDs(), slices.Collect(maps.Keys(made)), "every copy is used")
					}
				}
			}
		}
	})
	t.Run("a mint that fails fails the plan", func(t *testing.T) {
		failed := errors.New("no ROID")
		_, err := (&Domain{RegistrantID: "reg"}).PlanTransferContacts(defaults, "gaining", losingHolds, func() (TransferContactIdentity, error) {
			return TransferContactIdentity{}, failed
		})
		require.ErrorIs(t, err, failed)
	})
}

func TestNewTransferContactID(t *testing.T) {
	for _, n := range []int64{1, 1729468286778740736, 9223372036854775807} {
		roid, err := NewRoidType(n, RoidTypeContact, "TEST")
		require.NoError(t, err)
		id, err := NewTransferContactID(roid)
		require.NoError(t, err)
		assert.NoError(t, id.Validate(), "%s fits a contact ID", id)
		assert.LessOrEqual(t, len(id.String()), CLID_MAX_LENGTH)
		assert.Contains(t, id.String(), TransferContactIDPrefix)
	}
}

func TestContactTransferCopy(t *testing.T) {
	now := time.Now().UTC()
	source, err := NewContact("old-id", "5_CONT-TEST", "owner@example.com", "Source-Auth-1!", "losing")
	require.NoError(t, err)
	address, err := NewAddress("Lisbon", "PT")
	require.NoError(t, err)
	info, err := NewContactPostalInfo("int", "A Registrant", address)
	require.NoError(t, err)
	require.NoError(t, source.AddPostalInfo(info))
	source.Voice, source.Disclose.Email = "+351.210000000", true
	source.UpRr, source.CreatedAt = "losing", now.AddDate(-2, 0, 0)
	source.Status = ContactStatus{ClientDeleteProhibited: true, ServerUpdateProhibited: true, Linked: true}

	tc := TransferContact{From: "old-id", ID: "RY-7", RoID: "7_CONT-TEST", AuthInfo: "Copy-Auth-1!"}
	made := source.TransferCopy(tc, "gaining", now)

	assert.Equal(t, ClIDType("RY-7"), made.ID)
	assert.Equal(t, RoidType("7_CONT-TEST"), made.RoID)
	assert.Equal(t, ClIDType("gaining"), made.ClID)
	assert.Equal(t, ClIDType("gaining"), made.CrRr)
	assert.Empty(t, made.UpRr, "none of the source's history")
	assert.Equal(t, now, made.CreatedAt)
	assert.Equal(t, AuthInfoType("Copy-Auth-1!"), made.AuthInfo, "never the source's authorization code")
	assert.Equal(t, source.Email, made.Email)
	assert.Equal(t, source.Voice, made.Voice)
	assert.Equal(t, source.Disclose, made.Disclose)
	assert.Equal(t, ContactStatus{ServerUpdateProhibited: true}, made.Status, "the registry's statuses only: no client status, not linked")
	require.NotNil(t, made.PostalInfo[0])
	assert.Equal(t, *source.PostalInfo[0].Address, *made.PostalInfo[0].Address)
	made.PostalInfo[0].Address.City = "Porto"
	assert.Equal(t, PostalLineType("Lisbon"), source.PostalInfo[0].Address.City, "the copy shares nothing with the source")
	ok, err := made.IsValid()
	assert.True(t, ok, "%v", err)

	plain := (&Contact{Email: "a@example.com"}).TransferCopy(tc, "gaining", now)
	assert.True(t, plain.Status.OK, "a contact with no prohibition is ok")
}
