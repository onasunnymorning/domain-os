package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/interface/rest"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("RegistrarController", Ordered, func() {
	var createdID string
	registrarPayload := testRegistrar("testRegistrarID", "Test Registrar Name", 10001)

	It("should create a new registrar and return its ID", func() {
		resp := api.POST("/registrars", registrarPayload)
		Expect(resp.Code).To(Equal(http.StatusCreated))

		var res entities.Registrar
		err := DecodeJSON(resp, &res)
		Expect(err).NotTo(HaveOccurred())

		createdID = res.ClID.String()
		Expect(createdID).NotTo(BeEmpty())
	})

	It("should get the created registrar by its ID and assert its properties", func() {
		Expect(createdID).NotTo(BeEmpty(), "The registrar ID should not be empty")

		resp := api.GET(fmt.Sprintf("/registrars/%s", createdID))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var retrievedRegistrar entities.Registrar
		err := DecodeJSON(resp, &retrievedRegistrar)
		Expect(err).NotTo(HaveOccurred())
		Expect(retrievedRegistrar.ClID.String()).To(Equal(registrarPayload.ClID))
		Expect(retrievedRegistrar.Name).To(Equal(registrarPayload.Name))
		Expect(retrievedRegistrar.Email).To(Equal(registrarPayload.Email))
		Expect(retrievedRegistrar.PostalInfo).To(HaveLen(2))
	})

	It("should list all registrars", func() {
		resp := api.GET("/registrars")
		Expect(resp.Code).To(Equal(http.StatusOK))

		res := response.ListItemResult{}
		filter := queries.ListRegistrarsFilter{}
		res.Meta.Filter = &filter
		err := DecodeJSON(resp, &res)
		Expect(err).NotTo(HaveOccurred())

		itemSlice, ok := res.Data.([]interface{})
		Expect(ok).To(BeTrue())
		Expect(len(itemSlice)).To(BeNumerically(">", 0))
	})

	It("records and clears the registrar's TMCH test date, under registry:policy:admin", func() {
		path := fmt.Sprintf("/registrars/%s/tmch-tested", createdID)
		Expect(api.PUT(path, nil).Code).To(Equal(http.StatusForbidden), "without the permission")
		Expect(api.DELETE(path).Code).To(Equal(http.StatusForbidden), "without the permission")

		tested := time.Now().Add(-72 * time.Hour).UTC().Truncate(time.Second)
		resp := policyReq(http.MethodPut, path, map[string]any{"testedAt": tested})
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		var rar entities.Registrar
		Expect(DecodeJSON(resp, &rar)).To(Succeed())
		Expect(rar.TMCHTestedAt).NotTo(BeNil())
		Expect(rar.TMCHTestedAt.Equal(tested)).To(BeTrue())

		// A profile read shows it, and a date still to come is refused.
		Expect(DecodeJSON(api.GET("/registrars/"+createdID), &rar)).To(Succeed())
		Expect(rar.TMCHTested()).To(BeTrue())
		resp = policyReq(http.MethodPut, path, map[string]any{"testedAt": time.Now().Add(24 * time.Hour)})
		Expect(resp.Code).To(Equal(http.StatusBadRequest), resp.Body.String())

		// Without a body the date is now.
		resp = policyReq(http.MethodPut, path, nil)
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		rar = entities.Registrar{}
		Expect(DecodeJSON(resp, &rar)).To(Succeed())
		Expect(rar.TMCHTestedAt.After(tested)).To(BeTrue())

		resp = policyReq(http.MethodDelete, path, nil)
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		rar = entities.Registrar{}
		Expect(DecodeJSON(resp, &rar)).To(Succeed())
		Expect(rar.TMCHTested()).To(BeFalse())

		Expect(policyReq(http.MethodPut, "/registrars/no-such-registrar/tmch-tested", nil).Code).To(Equal(http.StatusNotFound))
	})

	It("moves the registrar through its connection states and filters the list on them", func() {
		var rar entities.Registrar
		Expect(DecodeJSON(api.GET("/registrars/"+createdID), &rar)).To(Succeed())
		Expect(rar.Connection).To(Equal(entities.RegistrarConnectionProvisioned), "a new registrar is a sponsor of record")

		listed := func(connection string) bool {
			resp := api.GET("/registrars?clid_like=" + createdID + "&connection_equals=" + connection)
			Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
			return strings.Contains(resp.Body.String(), `"ClID":"`+createdID+`"`)
		}
		Expect(listed("provisioned")).To(BeTrue())
		Expect(listed("connected")).To(BeFalse())

		path := fmt.Sprintf("/registrars/%s/connection/", createdID)
		Expect(api.PUT(path+"connected", nil).Code).To(Equal(http.StatusForbidden), "without the permission")
		set := func(p string) *httptest.ResponseRecorder {
			return keyReq(http.MethodPut, p, "", rest.ScopeEPPCredentialsAdmin, nil)
		}
		for _, state := range []string{"onboarding", "Connected"} {
			resp := set(path + state)
			Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
			rar = entities.Registrar{}
			Expect(DecodeJSON(resp, &rar)).To(Succeed())
			Expect(rar.Connection.String()).To(Equal(strings.ToLower(state)))
		}
		Expect(listed("connected")).To(BeTrue())
		Expect(listed("provisioned")).To(BeFalse())

		Expect(set(path + "live").Code).To(Equal(http.StatusBadRequest))
		Expect(api.GET("/registrars?connection_equals=live").Code).To(Equal(http.StatusBadRequest))
		Expect(set("/registrars/no-such-registrar/connection/connected").Code).To(Equal(http.StatusNotFound))
		rar = entities.Registrar{}
		Expect(DecodeJSON(api.GET("/registrars/"+createdID), &rar)).To(Succeed())
		Expect(rar.IsConnected()).To(BeTrue(), "a refused state changes nothing")
	})

	It("should delete the created registrar", func() {
		Expect(createdID).NotTo(BeEmpty(), "The registrar ID should not be empty")

		resp := api.DELETE(fmt.Sprintf("/registrars/%s", createdID))
		Expect(resp.Code).To(Equal(http.StatusNoContent))
	})
})

// testRegistrar is a shared helper that creates a valid CreateRegistrarCommand.
func testRegistrar(clid string, name string, gurID int) *commands.CreateRegistrarCommand {
	return &commands.CreateRegistrarCommand{
		ClID:  clid,
		Name:  name,
		Email: "contact@example.com",
		PostalInfo: [2]*entities.RegistrarPostalInfo{
			{
				Type: "loc",
				Address: &entities.Address{
					Street1:       "Boulnes 2545",
					Street2:       "Piso 8",
					Street3:       "Portero",
					City:          "Buenos Aires",
					StateProvince: "Palermo SOHO",
					PostalCode:    "EN234Z",
					CountryCode:   "AR",
				},
			},
			{
				Type: "int",
				Address: &entities.Address{
					Street1:       "Boulnes 2545",
					Street2:       "Piso 8",
					Street3:       "Portero",
					City:          "Buenos Aires",
					StateProvince: "Palermo SOHO",
					PostalCode:    "EN234Z",
					CountryCode:   "AR",
				},
			},
		},
		GurID:       gurID,
		Voice:       "+1.5555555555",
		Fax:         "+1.5555555556",
		URL:         "https://example.com",
		RdapBaseURL: "https://rdap.example.com",
		WhoisInfo: &entities.WhoisInfo{
			Name: "whois.apex.domains",
			URL:  "https://apex.domains/whois",
		},
	}
}
