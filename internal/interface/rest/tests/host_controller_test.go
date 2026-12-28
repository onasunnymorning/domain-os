package tests

import (
	"context"
	"fmt"
	"net/http"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("HostController", Ordered, func() {
	const registrarClid = "hostTestRar"

	hostCmd := &commands.CreateHostCommand{
		Name:      "ns1.example.com",
		Addresses: []string{"192.0.2.1"},
		ClID:      entities.ClIDType(registrarClid),
		CrRr:      entities.ClIDType(registrarClid),
	}

	var createdHost entities.Host

	BeforeAll(func() {
		registrarPayload := testRegistrar(registrarClid, "Host Test Registrar", 10003)
		resp := api.POST("/registrars", registrarPayload)
		Expect(resp.Code).To(Equal(http.StatusCreated))
	})

	AfterAll(func() {
		api.DELETE(fmt.Sprintf("/registrars/%s", registrarClid))
	})

	It("should create a new host", func() {
		resp := api.POST("/hosts", hostCmd)
		Expect(resp.Code).To(Equal(http.StatusCreated))

		err := DecodeJSON(resp, &createdHost)
		Expect(err).NotTo(HaveOccurred())
		Expect(createdHost.RoID.String()).NotTo(BeEmpty())
		Expect(createdHost.Name.String()).To(Equal(hostCmd.Name))
		Expect(createdHost.ClID).To(Equal(hostCmd.ClID))
	})

	It("should get the host by RoID", func() {
		resp := api.GET(fmt.Sprintf("/hosts/%s", createdHost.RoID))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var host entities.Host
		err := DecodeJSON(resp, &host)
		Expect(err).NotTo(HaveOccurred())
		Expect(host.Name.String()).To(Equal(hostCmd.Name))
		Expect(host.ClID).To(Equal(hostCmd.ClID))
	})

	It("should list hosts", func() {
		resp := api.GET("/hosts")
		Expect(resp.Code).To(Equal(http.StatusOK))

		var res map[string]interface{}
		err := DecodeJSON(resp, &res)
		Expect(err).NotTo(HaveOccurred())

		items, ok := res["Data"].([]interface{})
		Expect(ok).To(BeTrue())
		Expect(items).NotTo(BeEmpty())
	})

	list := func(query string) []entities.HostListItem {
		resp := api.GET("/hosts?clid_equals=" + registrarClid + "&" + query)
		Expect(resp.Code).To(Equal(http.StatusOK), query)
		var res struct{ Data []entities.HostListItem }
		Expect(DecodeJSON(resp, &res)).To(Succeed())
		return res.Data
	}

	It("should search the hosts by name, whatever the case", func() {
		rows := list("q=NS1.exam")
		Expect(rows).To(HaveLen(1))
		Expect(rows[0].Name.String()).To(Equal(hostCmd.Name))
		Expect(rows[0].RoID).To(Equal(createdHost.RoID))
		Expect(rows[0].Addresses).To(HaveLen(1))
		Expect(rows[0].Addresses[0].String()).To(Equal("192.0.2.1"))
		Expect(rows[0].Used).To(BeFalse())
		Expect(rows[0].Domains).To(BeZero())

		Expect(list("q=nowhere.example")).To(BeEmpty())
	})

	It("should narrow the hosts by name, address and usage", func() {
		Expect(list("name_equals=NS1.Example.com.")).To(HaveLen(1))
		Expect(list("address=192.0.2.1")).To(HaveLen(1))
		Expect(list("address=192.0.2.99")).To(BeEmpty())
		Expect(list("usage=unused&sort_order=desc")).To(HaveLen(1))
		Expect(list("usage=used")).To(BeEmpty())
		Expect(list("status=ok")).To(HaveLen(1))
	})

	It("should count the hosts a filter matches", func() {
		resp := api.GET("/hosts/count?clid_equals=" + registrarClid + "&usage=unused")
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
		Expect(count.ObjectType).To(Equal("Host"))
	})

	It("should count hosts", func() {
		resp := api.GET("/hosts/count")
		Expect(resp.Code).To(Equal(http.StatusOK))

		var res response.CountResult
		err := DecodeJSON(resp, &res)
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Count).To(BeNumerically(">", 0))
	})

	It("should refuse a filter the list cannot take", func() {
		for _, query := range []string{"q=ab", "usage=orphaned", "status=linked", "address=example.com", "sort_order=up", "created_after=yesterday", "roid_greater_than=1_DOM-APEX"} {
			Expect(api.GET("/hosts?"+query).Code).To(Equal(http.StatusBadRequest), query)
			Expect(api.GET("/hosts/count?"+query).Code).To(Equal(http.StatusBadRequest), query)
		}
	})

	It("should say where a host is used", func() {
		resp := api.GET(fmt.Sprintf("/hosts/%s/usage", createdHost.RoID))
		Expect(resp.Code).To(Equal(http.StatusOK))
		var usage entities.HostUsage
		Expect(DecodeJSON(resp, &usage)).To(Succeed())
		Expect(usage).To(Equal(entities.HostUsage{RoID: createdHost.RoID, Name: createdHost.Name, ClID: entities.ClIDType(registrarClid), SameName: 1}))

		Expect(api.GET("/hosts/999999999_HOST-APEX/usage").Code).To(Equal(http.StatusNotFound))
		Expect(api.GET("/hosts/not-a-roid/usage").Code).To(Equal(http.StatusBadRequest))
	})

	It("should list host names once they are counted", func() {
		// No figures are kept for a name no host carries.
		Expect(api.GET("/hosts/names/ns1.never-made.example").Code).To(Equal(http.StatusNotFound))

		names := services.NewHostNameService(postgres.NewHostNameUsageRepository(api.DB))
		_, err := names.CountAll(context.Background(), queries.HostNameProgress{}, nil)
		Expect(err).NotTo(HaveOccurred())

		resp := api.GET("/hosts/names/NS1.Example.com")
		Expect(resp.Code).To(Equal(http.StatusOK))
		var name entities.HostNameUsage
		Expect(DecodeJSON(resp, &name)).To(Succeed())
		Expect(name.Name.String()).To(Equal(hostCmd.Name))
		Expect(name.Hosts).To(BeEquivalentTo(1))
		Expect(name.Domains).To(BeZero())

		resp = api.GET("/hosts/names?q=ns1.example&usage=unused&sort_by=hosts")
		Expect(resp.Code).To(Equal(http.StatusOK))
		var page struct {
			Data    []entities.HostNameUsage
			Counted *entities.HostNameCount
		}
		Expect(DecodeJSON(resp, &page)).To(Succeed())
		Expect(page.Data).To(ContainElement(HaveField("Name", Equal(entities.DomainName(hostCmd.Name)))))
		Expect(page.Counted).NotTo(BeNil(), "the page says when its figures were counted")
		Expect(page.Counted.Names).To(BeNumerically(">", 0))

		Expect(api.GET("/hosts/names?usage=used&q=ns1.example").Code).To(Equal(http.StatusOK))
		for _, query := range []string{"q=ab", "usage=orphaned", "sort_by=name", "shared=perhaps", "cursor=bm9uc2Vuc2U="} {
			Expect(api.GET("/hosts/names?"+query).Code).To(Equal(http.StatusBadRequest), query)
		}
	})

	It("should add an IP address to the host", func() {
		resp := api.POSTNoBody(fmt.Sprintf("/hosts/%s/addresses/192.0.2.2", createdHost.RoID))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var host entities.Host
		err := DecodeJSON(resp, &host)
		Expect(err).NotTo(HaveOccurred())
		Expect(host.Addresses).To(HaveLen(2))
	})

	It("should remove an IP address from the host", func() {
		resp := api.DELETE(fmt.Sprintf("/hosts/%s/addresses/192.0.2.2", createdHost.RoID))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var host entities.Host
		err := DecodeJSON(resp, &host)
		Expect(err).NotTo(HaveOccurred())
		Expect(host.Addresses).To(HaveLen(1))
	})

	It("should get the host by name and clid", func() {
		resp := api.GET(fmt.Sprintf("/hostname/%s/%s", hostCmd.Name, registrarClid))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var host entities.Host
		err := DecodeJSON(resp, &host)
		Expect(err).NotTo(HaveOccurred())
		Expect(host.Name.String()).To(Equal(hostCmd.Name))
		Expect(host.ClID).To(Equal(hostCmd.ClID))
	})

	It("should delete the host by RoID", func() {
		resp := api.DELETE(fmt.Sprintf("/hosts/%s", createdHost.RoID))
		Expect(resp.Code).To(Equal(http.StatusNoContent))
	})

	It("should return 404 for the deleted host", func() {
		resp := api.GET(fmt.Sprintf("/hosts/%s", createdHost.RoID))
		Expect(resp.Code).To(Equal(http.StatusNotFound))
	})
})
