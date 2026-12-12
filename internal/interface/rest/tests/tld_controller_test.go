package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"

	"github.com/gin-gonic/gin"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/request"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("TLDController", Ordered, func() {
	const (
		tldName  = "testzone"
		ryID     = "tldTestRyOp"
		statusOp = "AllowEscrowImport"
	)

	tldReq := &request.CreateTLDRequest{
		Name: tldName,
		RyID: ryID,
	}

	BeforeAll(func() {
		ryCmd := &commands.CreateRegistryOperatorCommand{
			RyID:  ryID,
			Name:  "TLD Test Registry Operator",
			Email: "admin@tldtest.com",
		}
		resp := api.POST("/registry-operators", ryCmd)
		Expect(resp.Code).To(Equal(http.StatusCreated))
	})

	AfterAll(func() {
		api.DELETE(fmt.Sprintf("/registry-operators/%s", ryID))
	})

	It("should create a new TLD", func() {
		resp := api.POST("/tlds", tldReq)
		Expect(resp.Code).To(Equal(http.StatusCreated))

		var result entities.TLD
		err := DecodeJSON(resp, &result)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Name.String()).To(Equal(tldName))
	})

	It("should fail to create a duplicate TLD", func() {
		resp := api.POST("/tlds", tldReq)
		Expect(resp.Code).To(SatisfyAny(
			Equal(http.StatusBadRequest),
			Equal(http.StatusConflict),
			Equal(http.StatusInternalServerError),
		))
	})

	It("should get the TLD by name", func() {
		resp := api.GET(fmt.Sprintf("/tlds/%s", tldName))
		Expect(resp.Code).To(Equal(http.StatusOK))

		var tld map[string]interface{}
		err := DecodeJSON(resp, &tld)
		Expect(err).NotTo(HaveOccurred())
		Expect(tld["Name"]).To(Equal(tldName))
		Expect(tld["RyID"]).To(Equal(ryID))
	})

	It("should list TLDs", func() {
		resp := api.GET("/tlds")
		Expect(resp.Code).To(Equal(http.StatusOK))

		res := response.ListItemResult{}
		filter := queries.ListTldsFilter{}
		res.Meta.Filter = &filter
		err := DecodeJSON(resp, &res)
		Expect(err).NotTo(HaveOccurred())

		itemSlice, ok := res.Data.([]interface{})
		Expect(ok).To(BeTrue())
		Expect(len(itemSlice)).To(BeNumerically(">", 0))
	})

	It("should list TLDs without their counts when asked to", func() {
		resp := api.GET("/tlds?counts=false&pagesize=1")
		Expect(resp.Code).To(Equal(http.StatusOK))

		var res struct {
			Data []map[string]interface{}
			Meta struct{ NextLink string }
		}
		Expect(DecodeJSON(resp, &res)).To(Succeed())
		Expect(res.Data).To(HaveLen(1))
		Expect(res.Data[0]["Name"]).NotTo(BeEmpty())
		Expect(res.Data[0]["DomainCount"]).To(BeNumerically("==", 0))

		// The next page's link carries the option, apart from the cursor,
		// and can be followed.
		if res.Meta.NextLink != "" {
			next, err := url.Parse(res.Meta.NextLink)
			Expect(err).NotTo(HaveOccurred())
			Expect(next.Query().Get("counts")).To(Equal("false"))
			Expect(api.GET(next.RequestURI()).Code).To(Equal(http.StatusOK))
		}
	})

	It("should link to the next page of TLDs with the filter kept apart from the cursor", func() {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodGet, "/tlds", nil)
		res := response.ListItemResult{}
		res.SetMeta(ctx, "com", 1, 1, queries.ListTldsFilter{WithoutCounts: true})
		next, err := url.Parse(res.Meta.NextLink)
		Expect(err).NotTo(HaveOccurred())
		Expect(next.Query().Get("cursor")).To(Equal("Y29t"))
		Expect(next.Query().Get("counts")).To(Equal("false"))
	})

	It("should count TLDs", func() {
		resp := api.GET("/tlds/count")
		Expect(resp.Code).To(Equal(http.StatusOK))

		var result response.CountResult
		err := DecodeJSON(resp, &result)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Count).To(BeNumerically(">", 0))
	})

	It("should set a status on the TLD", func() {
		resp := api.POSTNoBody(fmt.Sprintf("/tlds/%s/status/%s", tldName, statusOp))
		Expect(resp.Code).To(Equal(http.StatusNoContent))
	})

	It("should remove the status from the TLD", func() {
		resp := api.DELETE(fmt.Sprintf("/tlds/%s/status/%s", tldName, statusOp))
		Expect(resp.Code).To(Equal(http.StatusNoContent))
	})

	It("should delete the TLD", func() {
		resp := api.DELETEAs(fmt.Sprintf("/tlds/%s", tldName), ryID)
		Expect(resp.Code).To(Equal(http.StatusNoContent))
	})

	It("should return 404 for the deleted TLD", func() {
		resp := api.GET(fmt.Sprintf("/tlds/%s", tldName))
		Expect(resp.Code).To(Equal(http.StatusNotFound))
	})
})
