package rest

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// defaultAnalyticsWindow is the window a request gets when it names none.
const defaultAnalyticsWindow = 30 * 24 * time.Hour

type analyticsController struct {
	svc interfaces.PortfolioAnalyticsService
	now func() time.Time
}

// NewAnalyticsController registers the analytics routes on the given engine.
func NewAnalyticsController(r *gin.Engine, svc interfaces.PortfolioAnalyticsService, authMW gin.HandlerFunc) {
	ctrl := &analyticsController{svc: svc, now: time.Now}

	g := r.Group("/analytics", authMW)
	{
		g.GET("/portfolio", ctrl.Portfolio)
	}
}

// Portfolio godoc
// @Summary Portfolio movement over a period
// @Description Registrations, deletions, net adds and domains under management over the window [from, to): in total, per TLD, per registrar in each TLD, and as a series with one point per bucket.
// @Description
// @Description With X-Tenant-ID the answer covers that operator's TLDs. Without it the answer covers every TLD and the token needs the registry:platform:admin permission.
// @Description
// @Description A domain counts as deleted when it is purged. A domain is attributed to its sponsor today, or to its sponsor when it was purged, so a transfer inside the window is not shown as a move between registrars.
// @Description
// @Description To compare with the previous period, ask again for the window before this one.
// @Tags Analytics
// @Produce json
// @Param X-Tenant-ID header string false "Operator (RyID) whose TLDs to cover"
// @Param tld query string false "Narrow to one TLD"
// @Param from query string false "Start of the window, included: RFC 3339 or YYYY-MM-DD (UTC). Default: 30 days before to"
// @Param to query string false "End of the window, not included: RFC 3339 or YYYY-MM-DD (UTC). Default: now"
// @Param bucket query string false "Width of one point in the series" Enums(day, month) default(day)
// @Success 200 {object} entities.PortfolioAnalytics
// @Failure 400
// @Failure 500
// @Router /analytics/portfolio [get]
func (ctrl *analyticsController) Portfolio(ctx *gin.Context) {
	scope, ok := RegistryScopeFromRequest(ctx)
	if !ok {
		return
	}

	q, err := ctrl.portfolioQuery(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	result, err := ctrl.svc.PortfolioAnalytics(ctx.Request.Context(), scope, q)
	if err != nil {
		switch {
		case errors.Is(err, entities.ErrInvalidAnalyticsWindow),
			errors.Is(err, entities.ErrAnalyticsWindowTooLong),
			errors.Is(err, entities.ErrInvalidAnalyticsBucket):
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	ctx.JSON(http.StatusOK, result)
}

// portfolioQuery reads the window, the bucket and the TLD from the request.
func (ctrl *analyticsController) portfolioQuery(ctx *gin.Context) (queries.PortfolioAnalyticsQuery, error) {
	to := ctrl.now().UTC()
	if raw := strings.TrimSpace(ctx.Query("to")); raw != "" {
		t, err := parseAnalyticsTime(raw)
		if err != nil {
			return queries.PortfolioAnalyticsQuery{}, fmt.Errorf("%w: to: %s", entities.ErrInvalidAnalyticsWindow, err.Error())
		}
		to = t
	}

	from := to.Add(-defaultAnalyticsWindow)
	if raw := strings.TrimSpace(ctx.Query("from")); raw != "" {
		t, err := parseAnalyticsTime(raw)
		if err != nil {
			return queries.PortfolioAnalyticsQuery{}, fmt.Errorf("%w: from: %s", entities.ErrInvalidAnalyticsWindow, err.Error())
		}
		from = t
	}

	bucket := entities.AnalyticsBucketDay
	if raw := strings.TrimSpace(ctx.Query("bucket")); raw != "" {
		bucket = entities.AnalyticsBucket(strings.ToLower(raw))
	}

	return queries.NewPortfolioAnalyticsQuery(ctx.Query("tld"), from, to, bucket)
}

// parseAnalyticsTime accepts an RFC 3339 instant or a calendar date, which is
// taken as midnight UTC at the start of that day.
func parseAnalyticsTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.DateOnly, raw); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("use RFC 3339 or YYYY-MM-DD")
}
