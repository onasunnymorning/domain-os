package tests

import (
	"fmt"
	"net/http"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ContactController", Ordered, func() {
	registrarClid := "contTestRar"

	testAddress, _ := entities.NewAddress("El Cuyo", "MX")
	testPostalInfo, _ := entities.NewContactPostalInfo("int", "my pinfo", testAddress)

	testContact := &commands.CreateContactCommand{
		ID:       "contactID101",
		Email:    "jon@doe.com",
		AuthInfo: "Tr4nsf3r-C0de-Xq9#Lm2!",
		ClID:     registrarClid,
		PostalInfo: [2]*entities.ContactPostalInfo{
			testPostalInfo,
		},
	}

	var createdContact entities.Contact

	// Create prerequisite registrar
	BeforeAll(func() {
		registrarPayload := testRegistrar(registrarClid, "Registrar for Contact Tests", 10002)
		resp := api.POST("/registrars", registrarPayload)
		Expect(resp.Code).To(Equal(http.StatusCreated))
	})

	It("should successfully create a contact", func() {
		resp := api.POST("/contacts", testContact)
		Expect(resp.Code).To(Equal(http.StatusCreated))

		err := DecodeJSON(resp, &createdContact)
		Expect(err).NotTo(HaveOccurred())
		Expect(createdContact.ID.String()).To(Equal(testContact.ID))
		Expect(createdContact.RoID.String()).To(MatchRegexp(`^\d+_CONT-APEX$`), "always generated, with the installation's repository ID")
		Expect(createdContact.Email).To(Equal(testContact.Email))
		Expect(createdContact.AuthInfo.String()).To(Equal(testContact.AuthInfo))
	})

	It("should not create a contact with an existing ID", func() {
		resp := api.POST("/contacts", testContact)
		Expect(resp.Code).To(Equal(http.StatusBadRequest))
	})

	It("should not create a contact with an invalid email", func() {
		invalidContact := &commands.CreateContactCommand{
			ID:       "contactID102",
			Email:    "invalid-email",
			AuthInfo: "Tr4nsf3r-C0de-Xq9#Lm2!",
		}
		resp := api.POST("/contacts", invalidContact)
		Expect(resp.Code).To(Equal(http.StatusBadRequest))
	})

	It("should retrieve a contact by ID", func() {
		resp := api.GET(fmt.Sprintf("/contacts/%s", testContact.ID))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var retrievedContact entities.Contact
		err := DecodeJSON(resp, &retrievedContact)
		Expect(err).NotTo(HaveOccurred())
		Expect(retrievedContact.ID.String()).To(Equal(testContact.ID))
	})

	It("should not find a non-existent contact", func() {
		resp := api.GET("/contacts/nonexistent")
		Expect(resp.Code).To(Equal(http.StatusNotFound))
	})

	It("should update a contact", func() {
		updatedContactPayload := createdContact
		updatedContactPayload.Email = "mike@doe.com"

		resp := api.PUT(fmt.Sprintf("/contacts/%s", createdContact.ID.String()), updatedContactPayload)
		Expect(resp.Code).To(Equal(http.StatusOK))

		var updatedContact entities.Contact
		err := DecodeJSON(resp, &updatedContact)
		Expect(err).NotTo(HaveOccurred())
		Expect(updatedContact.Email).To(Equal(updatedContactPayload.Email))
	})

	It("should list a registrar's contacts without their authorisation code", func() {
		resp := api.GET("/contacts?clid_equals=" + registrarClid + "&q=MIKE@doe")
		Expect(resp.Code).To(Equal(http.StatusOK))
		Expect(resp.Body.String()).NotTo(ContainSubstring(testContact.AuthInfo))

		var list struct {
			Data []entities.ContactListItem
		}
		Expect(DecodeJSON(resp, &list)).To(Succeed())
		Expect(list.Data).To(HaveLen(1))
		Expect(list.Data[0].ID.String()).To(Equal(testContact.ID))
		Expect(list.Data[0].Name).To(Equal("my pinfo"))
		Expect(list.Data[0].CC).To(Equal("MX"))
		Expect(list.Data[0].ClID.String()).To(Equal(registrarClid))
		Expect(list.Data[0].Used).To(BeFalse())
	})

	It("should find the contact among the unused ones and not among the used", func() {
		resp := api.GET("/contacts?clid_equals=" + registrarClid + "&usage=unused&sort_order=desc")
		Expect(resp.Code).To(Equal(http.StatusOK))
		Expect(resp.Body.String()).To(ContainSubstring(testContact.ID))

		resp = api.GET("/contacts?clid_equals=" + registrarClid + "&usage=used")
		Expect(resp.Code).To(Equal(http.StatusOK))
		Expect(resp.Body.String()).NotTo(ContainSubstring(testContact.ID))
	})

	It("should count the contacts a filter matches", func() {
		resp := api.GET("/contacts/count?clid_equals=" + registrarClid + "&country_equals=mx&status=ok")
		Expect(resp.Code).To(Equal(http.StatusOK))
		var count struct {
			Count      int64
			Capped     bool
			Estimated  bool
			ObjectType string
		}
		Expect(DecodeJSON(resp, &count)).To(Succeed())
		Expect(count.Count).To(BeEquivalentTo(1))
		Expect(count.Capped).To(BeFalse())
		Expect(count.Estimated).To(BeFalse())
		Expect(count.ObjectType).To(Equal("Contact"))
	})

	It("should refuse a filter the list cannot take", func() {
		for _, query := range []string{"q=ab", "usage=orphaned", "status=linked", "country_equals=XX", "sort_order=up", "created_after=yesterday", "roid_greater_than=1_DOM-APEX"} {
			Expect(api.GET("/contacts?" + query).Code).To(Equal(http.StatusBadRequest), query)
			Expect(api.GET("/contacts/count?" + query).Code).To(Equal(http.StatusBadRequest), query)
		}
	})

	It("should say where a contact is used", func() {
		resp := api.GET(fmt.Sprintf("/contacts/%s/usage", testContact.ID))
		Expect(resp.Code).To(Equal(http.StatusOK))
		var usage entities.ContactUsage
		Expect(DecodeJSON(resp, &usage)).To(Succeed())
		Expect(usage).To(Equal(entities.ContactUsage{ContactID: entities.ClIDType(testContact.ID), ClID: entities.ClIDType(registrarClid)}))

		Expect(api.GET("/contacts/nonexistent/usage").Code).To(Equal(http.StatusNotFound))
	})

	It("should delete a contact by ID", func() {
		resp := api.DELETE(fmt.Sprintf("/contacts/%s", testContact.ID))
		Expect(resp.Code).To(Equal(http.StatusNoContent))
	})

	It("should not find the deleted contact", func() {
		resp := api.GET(fmt.Sprintf("/contacts/%s", testContact.ID))
		Expect(resp.Code).To(Equal(http.StatusNotFound))
	})
})
