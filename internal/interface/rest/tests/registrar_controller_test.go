package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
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

	It("provisions a registrar from the directory, once", func() {
		entries := []postgres.IANARegistrar{
			{GurID: 880001, Name: "Directory Registrar Ltd", Status: "Accredited", RdapURL: "https://rdap.directory-registrar.com/"},
			{GurID: 880002, Name: "Reserved for something", Status: "Reserved"},
		}
		Expect(api.DB.Create(&entries).Error).To(Succeed())
		DeferCleanup(func() {
			api.DB.Where("gur_id IN ?", []int{880001, 880002}).Delete(&postgres.IANARegistrar{})
			api.DB.Where("gur_id = ?", 880001).Delete(&postgres.Registrar{})
		})
		body := func(gurID int, connection string) map[string]any {
			return map[string]any{
				"GurID": gurID, "Email": "abuse@directory-registrar.com", "Connection": connection,
				"PostalInfo": []any{map[string]any{"Type": "int", "Address": map[string]any{"City": "Amsterdam", "CC": "NL"}}, nil},
			}
		}

		resp := api.POST("/registrars/provision", body(880001, "onboarding"))
		Expect(resp.Code).To(Equal(http.StatusCreated), resp.Body.String())
		var rar entities.Registrar
		Expect(DecodeJSON(resp, &rar)).To(Succeed())
		Expect(rar.ClID.String()).To(Equal("880001-directory"))
		Expect(rar.Name).To(Equal("Directory Registrar Ltd"))
		Expect(rar.GurID).To(Equal(880001))
		Expect(rar.Status).To(Equal(entities.RegistrarStatusOK))
		Expect(rar.IANAStatus).To(Equal(entities.IANARegistrarStatusAccredited))
		Expect(rar.Connection).To(Equal(entities.RegistrarConnectionOnboarding))
		Expect(rar.RdapBaseURL.String()).To(Equal("https://rdap.directory-registrar.com/"))

		// Again: the registrar that exists comes back untouched.
		resp = api.POST("/registrars/provision", body(880001, "provisioned"))
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		rar = entities.Registrar{}
		Expect(DecodeJSON(resp, &rar)).To(Succeed())
		Expect(rar.Connection).To(Equal(entities.RegistrarConnectionOnboarding))

		Expect(api.POST("/registrars/provision", body(880003, "")).Code).To(Equal(http.StatusNotFound), "not in the directory")
		Expect(api.POST("/registrars/provision", body(880002, "")).Code).To(Equal(http.StatusConflict), "a reserved ID")
		Expect(api.POST("/registrars/provision", body(880001, "connected")).Code).To(Equal(http.StatusBadRequest), "never provisioned as connected")
		Expect(api.POST("/registrars/provision", map[string]any{"GurID": 880001}).Code).To(Equal(http.StatusBadRequest), "the details are required")
		Expect(api.GET("/ianaregistrars/880003").Code).To(Equal(http.StatusNotFound))
	})

	It("lists the open termination cases", func() {
		closed := time.Now().Add(-time.Hour)
		cases := []postgres.RegistrarTerminationCaseRecord{
			{ClID: "tc-open", GurID: 880011, RegistrarName: "Open Case Ltd", OpenedAt: time.Now(), Domains: []entities.TerminationCaseTLDCount{{TLD: "example", Domains: 7}}},
			{ClID: "tc-closed", GurID: 880012, RegistrarName: "Closed Case Ltd", OpenedAt: time.Now().Add(-2 * time.Hour), ClosedAt: &closed, Domains: []entities.TerminationCaseTLDCount{}},
		}
		Expect(api.DB.Create(&cases).Error).To(Succeed())
		DeferCleanup(func() {
			api.DB.Where("cl_id IN ?", []string{"tc-open", "tc-closed"}).Delete(&postgres.RegistrarTerminationCaseRecord{})
		})
		clids := func(path string) []string {
			resp := api.GET(path)
			Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
			var got []entities.RegistrarTerminationCase
			Expect(DecodeJSON(resp, &got)).To(Succeed())
			out := []string{}
			for _, c := range got {
				out = append(out, c.ClID.String())
			}
			return out
		}
		Expect(clids("/registrar-termination-cases")).To(ContainElement("tc-open"))
		Expect(clids("/registrar-termination-cases")).NotTo(ContainElement("tc-closed"))
		Expect(clids("/registrar-termination-cases?all=true")).To(ContainElements("tc-open", "tc-closed"))
	})

	It("records where a terminated registrar's domains are to land", func() {
		closed := time.Now().Add(-time.Hour)
		cases := []postgres.RegistrarTerminationCaseRecord{
			{ClID: "td-open", GurID: 880021, RegistrarName: "Terminated Ltd", OpenedAt: time.Now(), Domains: []entities.TerminationCaseTLDCount{{TLD: "example", Domains: 7}, {TLD: "shop", Domains: 2}}},
			{ClID: "td-closed", GurID: 880022, RegistrarName: "Long Gone Ltd", OpenedAt: time.Now().Add(-2 * time.Hour), ClosedAt: &closed, Domains: []entities.TerminationCaseTLDCount{}},
		}
		Expect(api.DB.Create(&cases).Error).To(Succeed())
		Expect(api.DB.Create(&postgres.IANARegistrar{GurID: 880023, Name: "Gaining Directory Ltd", Status: "Accredited"}).Error).To(Succeed())
		DeferCleanup(func() {
			api.DB.Where("cl_id IN ?", []string{"td-open", "td-closed"}).Delete(&postgres.RegistrarTerminationCaseRecord{})
			api.DB.Where("gur_id = ?", 880023).Delete(&postgres.Registrar{})
			api.DB.Where("gur_id = ?", 880023).Delete(&postgres.IANARegistrar{})
			api.DB.Where("type = ?", entities.RegistrarEventTerminationDestinationSet).Delete(&postgres.DomainEventRecord{})
		})
		put := func(id int64, body any, scopes string) *httptest.ResponseRecorder {
			raw, _ := json.Marshal(body)
			req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/registrar-termination-cases/%d/destination", api.Server.URL, id), bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			if scopes != "" {
				req.Header.Set(TestAuthScopesHeader, scopes)
			}
			resp, err := http.DefaultClient.Do(req)
			Expect(err).NotTo(HaveOccurred())
			return toRecorder(resp)
		}
		dest := func(d ...map[string]any) map[string]any { return map[string]any{"Destinations": d} }
		const admin = rest.ScopeRegistryPlatformAdmin
		open, done := cases[0].ID, cases[1].ID

		Expect(put(open, dest(map[string]any{"GurID": 880023}), "").Code).To(Equal(http.StatusForbidden), "needs registry:platform:admin")
		Expect(put(open, dest(map[string]any{"GurID": 880023}), rest.ScopeRegistryPolicyAdmin).Code).To(Equal(http.StatusForbidden))
		Expect(put(open, map[string]any{}, admin).Code).To(Equal(http.StatusBadRequest), "no destination")

		// Not on the platform: refused until its details come along.
		resp := put(open, dest(map[string]any{"GurID": 880023}), admin)
		Expect(resp.Code).To(Equal(http.StatusConflict), resp.Body.String())
		Expect(resp.Body.String()).To(ContainSubstring("not on the platform"))
		provision := map[string]any{
			"Email":      "abuse@gaining-directory.com",
			"PostalInfo": []any{map[string]any{"Type": "int", "Address": map[string]any{"City": "Amsterdam", "CC": "NL"}}, nil},
		}
		Expect(put(open, dest(map[string]any{"GurID": 880099, "Provision": provision}), admin).Code).To(Equal(http.StatusNotFound), "not in the directory")

		// A destination that leaves a TLD out is refused, and the registrar
		// it would have provisioned is not left behind.
		resp = put(open, dest(map[string]any{"GurID": 880023, "TLDs": []string{"example"}, "Provision": provision}), admin)
		Expect(resp.Code).To(Equal(http.StatusBadRequest), resp.Body.String())
		Expect(resp.Body.String()).To(ContainSubstring("shop"))
		var left int64
		Expect(api.DB.Model(&postgres.Registrar{}).Where("gur_id = ?", 880023).Count(&left).Error).To(Succeed())
		Expect(left).To(BeZero(), "provisioning is rolled back with the refusal")

		resp = put(open, dest(map[string]any{"GurID": 880023, "Provision": provision}), admin)
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		var got entities.RegistrarTerminationCase
		Expect(DecodeJSON(resp, &got)).To(Succeed())
		Expect(got.Destinations).To(HaveLen(1))
		Expect(got.Destinations[0].GurID).To(Equal(880023))
		Expect(got.Destinations[0].ClID.String()).NotTo(BeEmpty())
		Expect(got.Destinations[0].RegistrarName).To(Equal("Gaining Directory Ltd"))
		Expect(got.Destinations[0].TLDs).To(Equal([]string{"example", "shop"}))
		Expect(got.DestinationSetAt).NotTo(BeNil())
		Expect(got.ClosedAt).To(BeNil(), "recording a destination closes nothing")

		// The gaining registrar now exists as a sponsor of record, the
		// event is in the outbox, and the list shows the destination.
		var gaining postgres.Registrar
		Expect(api.DB.Where("gur_id = ?", 880023).First(&gaining).Error).To(Succeed())
		Expect(gaining.Connection).To(Equal("provisioned"))
		var events int64
		Expect(api.DB.Model(&postgres.DomainEventRecord{}).Where("type = ? AND subject = ?", entities.RegistrarEventTerminationDestinationSet, "td-open").Count(&events).Error).To(Succeed())
		Expect(events).To(Equal(int64(1)))
		listed := api.GET("/registrar-termination-cases")
		Expect(listed.Body.String()).To(ContainSubstring("Gaining Directory Ltd"))

		// Recorded again, now that the registrar is here, it needs no details.
		Expect(put(open, dest(map[string]any{"GurID": 880023, "TLDs": []string{"shop", "example"}}), admin).Code).To(Equal(http.StatusOK))

		Expect(put(done, dest(map[string]any{"GurID": 880023}), admin).Code).To(Equal(http.StatusConflict), "a closed case")
		Expect(put(1<<40, dest(map[string]any{"GurID": 880023}), admin).Code).To(Equal(http.StatusNotFound))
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
