package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

type fakePortfolioAnalytics struct {
	calls    int
	gotScope entities.RegistryScope
	gotQuery queries.PortfolioAnalyticsQuery
	err      error
}

func (f *fakePortfolioAnalytics) PortfolioAnalytics(_ context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) (*entities.PortfolioAnalytics, error) {
	f.calls++
	f.gotScope, f.gotQuery = scope, q
	if f.err != nil {
		return nil, f.err
	}
	return &entities.PortfolioAnalytics{
		From: q.From, To: q.To, Bucket: q.Bucket, TLD: q.TLD,
		Totals:     entities.Movement{Registrations: 3, Deletions: 1, NetAdds: 2, DomainsUnderManagement: 9},
		TLDs:       []entities.TLDMovement{},
		Registrars: []entities.RegistrarMovement{},
		Series:     []entities.MovementBucket{},
	}, nil
}

var analyticsNow = time.Date(2026, 3, 31, 9, 30, 0, 0, time.UTC)

func analyticsRouter(t *testing.T, svc *fakePortfolioAnalytics, scopes ...string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	grant := func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), scopes))
		c.Next()
	}
	ctrl := &analyticsController{svc: svc, now: func() time.Time { return analyticsNow }}
	r.GET("/analytics/portfolio", grant, ctrl.Portfolio)
	return r
}

func getAnalytics(r *gin.Engine, target, tenant string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if tenant != "" {
		req.Header.Set(TenantIDHeader, tenant)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAnalyticsPortfolioScope(t *testing.T) {
	t.Run("an operator header scopes the answer to that operator", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc), "/analytics/portfolio", "myOperator")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.False(t, svc.gotScope.IsPlatform())
		require.Equal(t, entities.OperatorID("myOperator"), svc.gotScope.Operator())
	})

	t.Run("without one, the platform permission covers every TLD", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc, ScopeRegistryPlatformAdmin), "/analytics/portfolio", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.True(t, svc.gotScope.IsPlatform())
	})

	t.Run("with neither, the request is refused before any count is taken", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc), "/analytics/portfolio", "")
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Zero(t, svc.calls)
	})

	t.Run("a malformed operator is refused even with the platform permission", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc, ScopeRegistryPlatformAdmin), "/analytics/portfolio", "x")
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Zero(t, svc.calls)
	})
}

func TestAnalyticsPortfolioQuery(t *testing.T) {
	t.Run("no window means the last thirty days, by day", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc), "/analytics/portfolio", "myOperator")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, analyticsNow, svc.gotQuery.To)
		require.Equal(t, analyticsNow.Add(-30*24*time.Hour), svc.gotQuery.From)
		require.Equal(t, entities.AnalyticsBucketDay, svc.gotQuery.Bucket)
		require.Empty(t, svc.gotQuery.TLD)
	})

	t.Run("dates are midnight UTC and the TLD is normalised", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc), "/analytics/portfolio?tld=.Example&from=2026-01-01&to=2026-03-01&bucket=MONTH", "myOperator")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), svc.gotQuery.From)
		require.Equal(t, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), svc.gotQuery.To)
		require.Equal(t, entities.AnalyticsBucketMonth, svc.gotQuery.Bucket)
		require.Equal(t, "example", svc.gotQuery.TLD)
	})

	t.Run("an instant with an offset is converted to UTC", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc), "/analytics/portfolio?from=2026-03-01T01:00:00%2B02:00&to=2026-03-02T00:00:00Z", "myOperator")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, time.Date(2026, 2, 28, 23, 0, 0, 0, time.UTC), svc.gotQuery.From)
	})

	t.Run("only a start: the window runs to now", func(t *testing.T) {
		svc := &fakePortfolioAnalytics{}
		w := getAnalytics(analyticsRouter(t, svc), "/analytics/portfolio?from=2026-03-01", "myOperator")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, analyticsNow, svc.gotQuery.To)
	})

	for name, target := range map[string]string{
		"a date that is not one":         "/analytics/portfolio?from=yesterday",
		"an end that is not a date":      "/analytics/portfolio?to=31-03-2026",
		"an end before the start":        "/analytics/portfolio?from=2026-03-02&to=2026-03-01",
		"a window longer than the bound": "/analytics/portfolio?from=2024-01-01&to=2026-01-01",
		"a bucket that does not exist":   "/analytics/portfolio?bucket=week",
	} {
		t.Run(name+" is a bad request", func(t *testing.T) {
			svc := &fakePortfolioAnalytics{}
			w := getAnalytics(analyticsRouter(t, svc), target, "myOperator")
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Zero(t, svc.calls)
		})
	}
}

func TestAnalyticsPortfolioResponse(t *testing.T) {
	t.Run("the shape the frontend reads", func(t *testing.T) {
		w := getAnalytics(analyticsRouter(t, &fakePortfolioAnalytics{}), "/analytics/portfolio?from=2026-03-01&to=2026-03-08", "myOperator")
		require.Equal(t, http.StatusOK, w.Code)

		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, "2026-03-01T00:00:00Z", body["from"])
		require.Equal(t, "day", body["bucket"])
		require.Equal(t, map[string]any{
			"registrations": float64(3), "deletions": float64(1), "net_adds": float64(2), "domains_under_management": float64(9),
		}, body["totals"])
		for _, list := range []string{"tlds", "registrars", "series"} {
			require.Equal(t, []any{}, body[list], list)
		}
	})

	t.Run("a refusal from the service is a bad request, anything else a server error", func(t *testing.T) {
		w := getAnalytics(analyticsRouter(t, &fakePortfolioAnalytics{err: entities.ErrAnalyticsWindowTooLong}), "/analytics/portfolio", "myOperator")
		require.Equal(t, http.StatusBadRequest, w.Code)

		w = getAnalytics(analyticsRouter(t, &fakePortfolioAnalytics{err: context.DeadlineExceeded}), "/analytics/portfolio", "myOperator")
		require.Equal(t, http.StatusInternalServerError, w.Code)
	})
}
