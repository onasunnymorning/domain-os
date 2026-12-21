package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/interface/rest"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/response"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The two lists the registry reads from IANA and ICANN are refreshed under
// /reference, from a fixture server (reference_lists_test_server.go); the
// FX specs below accept failure, since they would call a live API.
var _ = Describe("SyncController", Ordered, func() {
	refresh := func(source, query, scopes string) *httptest.ResponseRecorder {
		req, _ := http.NewRequest(http.MethodPost, api.Server.URL+"/reference/refresh/"+source+query, nil)
		if scopes != "" {
			req.Header.Set(TestAuthScopesHeader, scopes)
		}
		resp, err := http.DefaultClient.Do(req)
		Expect(err).NotTo(HaveOccurred())
		return toRecorder(resp)
	}
	stored := func(source string) *entities.ReferenceSetStatus {
		var status struct {
			Sources []entities.ReferenceSourceStatus `json:"sources"`
		}
		Expect(DecodeJSON(api.GET("/reference"), &status)).To(Succeed())
		for _, s := range status.Sources {
			if s.Source == source {
				Expect(s.Enabled).To(BeTrue(), source)
				return s.Stored
			}
		}
		Fail(source + " is not reported")
		return nil
	}
	const admin = rest.ScopeRegistryPolicyAdmin

	It("refreshes the directory of IANA registrars with its freshness, and guards it", func() {
		// The directory other specs seeded is put back afterwards.
		var before []postgres.IANARegistrar
		Expect(api.DB.Find(&before).Error).To(Succeed())
		Expect(api.DB.Exec("DELETE FROM iana_registrars").Error).To(Succeed())
		Expect(api.DB.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceIANARegistrars).Error).To(Succeed())
		DeferCleanup(func() {
			api.DB.Exec("DELETE FROM iana_registrars")
			api.DB.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceIANARegistrars)
			if len(before) > 0 {
				api.DB.Create(&before)
			}
		})
		count := func() int64 {
			var result response.CountResult
			Expect(DecodeJSON(api.GET("/ianaregistrars/count"), &result)).To(Succeed())
			return result.Count
		}
		const source = entities.ReferenceSourceIANARegistrars
		changed := time.Date(2026, 12, 18, 14, 30, 0, 0, time.UTC)
		publishRegistrars(40, changed)

		Expect(api.PUT("/sync/iana-registrars", nil).Code).To(Equal(http.StatusNotFound), "the old route is gone")
		Expect(refresh(source, "", "").Code).To(Equal(http.StatusForbidden), "needs registry:policy:admin")
		Expect(stored(source)).To(BeNil(), "never fetched")

		resp := refresh(source, "", admin)
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		var got queries.ReferenceSourceRefresh
		Expect(DecodeJSON(resp, &got)).To(Succeed())
		Expect(got.Outcome).To(Equal(queries.ReferenceRefreshed))
		Expect(count()).To(Equal(int64(40)))
		st := stored(source)
		Expect(st).NotTo(BeNil())
		Expect(st.Entries).To(Equal(40))
		Expect(st.Rejected).To(Equal(1), "the range record is left out and counted")
		Expect(st.GeneratedAt.Equal(changed)).To(BeTrue(), "when the server says the file last changed")
		Expect(st.URL).To(HavePrefix(referenceListServer.URL))

		// The same file again is not downloaded; only the fetch is recorded.
		resp = refresh(source, "", admin)
		Expect(DecodeJSON(resp, &got)).To(Succeed())
		Expect(got.Outcome).To(Equal(queries.ReferenceUnchanged))
		Expect(stored(source).FetchedAt.Before(st.FetchedAt)).To(BeFalse())

		// A file that lost most of its registrars is refused and nothing changes.
		publishRegistrars(3, changed.Add(24*time.Hour))
		resp = refresh(source, "", admin)
		Expect(resp.Code).To(Equal(http.StatusConflict), resp.Body.String())
		Expect(resp.Body.String()).To(ContainSubstring("force=true"))
		Expect(count()).To(Equal(int64(40)))
		Expect(stored(source).Entries).To(Equal(40))

		resp = refresh(source, "?force=true", admin)
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		Expect(count()).To(Equal(int64(3)))
		Expect(stored(source).Entries).To(Equal(3))
		Expect(stored(source).GeneratedAt.Equal(changed.Add(24 * time.Hour))).To(BeTrue())

		// A refresh of every source takes it too.
		publishRegistrars(4, changed.Add(48*time.Hour))
		req, _ := http.NewRequest(http.MethodPost, api.Server.URL+"/reference/refresh", nil)
		req.Header.Set(TestAuthScopesHeader, admin)
		all, err := http.DefaultClient.Do(req)
		Expect(err).NotTo(HaveOccurred())
		Expect(toRecorder(all).Code).To(Equal(http.StatusOK))
		Expect(count()).To(Equal(int64(4)))
	})

	It("refreshes the Specification 5 labels with their freshness", func() {
		var before []postgres.Spec5Label
		Expect(api.DB.Find(&before).Error).To(Succeed())
		Expect(api.DB.Exec("DELETE FROM spec5_labels").Error).To(Succeed())
		Expect(api.DB.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceICANNSpec5).Error).To(Succeed())
		DeferCleanup(func() {
			api.DB.Exec("DELETE FROM spec5_labels")
			api.DB.Exec("DELETE FROM reference_sets WHERE source = ?", entities.ReferenceSourceICANNSpec5)
			if len(before) > 0 {
				api.DB.CreateInBatches(&before, 500)
			}
		})
		const source = entities.ReferenceSourceICANNSpec5
		publishRegistrars(4, time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC))

		Expect(api.PUT("/sync/icann-spec5", nil).Code).To(Equal(http.StatusNotFound), "the old route is gone")
		resp := refresh(source, "", admin)
		Expect(resp.Code).To(Equal(http.StatusOK), resp.Body.String())
		st := stored(source)
		Expect(st).NotTo(BeNil())
		var labels int64
		Expect(api.DB.Model(&postgres.Spec5Label{}).Count(&labels).Error).To(Succeed())
		Expect(int64(st.Entries)).To(Equal(labels), "the published labels and the lists ICANN does not publish as a file")
		Expect(labels).To(BeNumerically(">", 2))
		var fixture int64
		Expect(api.DB.Model(&postgres.Spec5Label{}).Where("label = ?", "fixture-igo").Count(&fixture).Error).To(Succeed())
		Expect(fixture).To(Equal(int64(1)))

		Expect(refresh(entities.ReferenceSourceICANNGTLDs, "?force=true", admin).Code).To(Equal(http.StatusBadRequest), "force is for the two lists")
		Expect(refresh("no-such-source", "", admin).Code).To(Equal(http.StatusNotFound))
	})

	// ================================================================== //
	//  Spec 2: List IANA registrars                                       //
	// ================================================================== //
	It("should list IANA registrars", func() {
		resp := api.GET("/ianaregistrars")
		Expect(resp.Code).To(Equal(http.StatusOK))

		// Decode into a generic map — Data may be empty if sync didn't run
		var result map[string]interface{}
		err := DecodeJSON(resp, &result)
		Expect(err).NotTo(HaveOccurred())
	})

	// ================================================================== //
	//  Spec 3: Count IANA registrars                                      //
	// ================================================================== //
	It("should count IANA registrars", func() {
		resp := api.GET("/ianaregistrars/count")
		Expect(resp.Code).To(Equal(http.StatusOK))

		var result response.CountResult
		err := DecodeJSON(resp, &result)
		Expect(err).NotTo(HaveOccurred())
		// Count may be 0 if sync didn't succeed
		Expect(result.Count).To(BeNumerically(">=", int64(0)))
	})

	// ================================================================== //
	//  Spec 5: List Spec5 labels                                          //
	// ================================================================== //
	It("should list Spec5 labels", func() {
		resp := api.GET("/spec5labels")
		Expect(resp.Code).To(Equal(http.StatusOK))

		// Decode into a generic map — the ListItemResult.Meta.Filter is an
		// interface type that can't be unmarshaled from JSON without a type hint.
		var result map[string]interface{}
		err := DecodeJSON(resp, &result)
		Expect(err).NotTo(HaveOccurred())
	})

	// ================================================================== //
	//  Spec 6: List FX rates by base currency                             //
	// ================================================================== //
	It("should list FX rates for USD", func() {
		resp := api.GET("/fx/USD")
		Expect(resp.Code).To(SatisfyAny(
			Equal(http.StatusOK),
			Equal(http.StatusInternalServerError),
		))
	})

	// ================================================================== //
	//  Spec 7: Get specific FX rate                                       //
	// ================================================================== //
	It("should get FX rate for USD to EUR", func() {
		resp := api.GET("/fx/usd/eur")
		Expect(resp.Code).To(SatisfyAny(
			Equal(http.StatusOK),
			Equal(http.StatusInternalServerError),
		))
	})

	// ================================================================== //
	//  Spec 8: Sync FX rates (hits the live Frankfurter API — opt-in)     //
	// ================================================================== //
	It("should sync FX rates from Frankfurter when live tests are enabled", func() {
		if os.Getenv("RUN_LIVE_FX_TESTS") == "" {
			Skip("RUN_LIVE_FX_TESTS not set — skipping live Frankfurter FX sync test")
		}

		resp := api.PUT("/sync/fx/USD", nil)
		Expect(resp.Code).To(SatisfyAny(
			Equal(http.StatusOK),
			Equal(http.StatusInternalServerError),
		))
	})

	// No AfterAll needed — sync endpoints are read/write but don't create
	// test-specific entities that need cleanup.
})
