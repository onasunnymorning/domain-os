package rest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

func domainFilterFrom(t *testing.T, query string) (*queries.ListDomainsFilter, error) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodGet, "/domains?"+query, nil)
	return getDomainListFilterFromContext(ctx)
}

func TestDomainListFilterFromTheQueryString(t *testing.T) {
	f, err := domainFilterFrom(t, "status=clientHold,serverHold&status=pendingDelete&lifecycle=redemption&contact_id=c-1&nameserver=ns1.example"+
		"&dnssec=signed&registration_phase=GA1&transferred_after=2026-12-01T00:00:00Z&family_equals=fam&idn=true&sort_by=expiry&sort_order=desc&roid_greater_than=42")
	require.NoError(t, err)
	assert.Equal(t, []string{"clientHold", "serverHold", "pendingDelete"}, f.Statuses)
	assert.Equal(t, entities.DomainLifecycleRedemption, f.Lifecycle)
	assert.Equal(t, "c-1", f.ContactID)
	assert.Equal(t, "ns1.example", f.Nameserver)
	assert.Equal(t, entities.DomainDNSSECSigned, f.DNSSEC)
	assert.Equal(t, "GA1", f.RegistrationPhase)
	assert.Equal(t, 2026, f.TransferredAfter.Year())
	assert.Equal(t, "fam", f.FamilyEquals)
	assert.True(t, f.IDN)
	assert.False(t, f.NoNameservers)
	assert.Equal(t, entities.DomainSortExpiry, f.SortBy)
	assert.Equal(t, "desc", f.SortOrder)
	assert.Equal(t, "42", f.RoidGreaterThan)

	f, err = domainFilterFrom(t, "no_nameservers=true")
	require.NoError(t, err)
	assert.True(t, f.NoNameservers)

	for _, bad := range []string{"status=held", "lifecycle=retired", "dnssec=yes", "idn=perhaps", "no_nameservers=1x", "sort_by=price", "sort_order=up", "nameserver=ns1.example&no_nameservers=true"} {
		_, err := domainFilterFrom(t, bad)
		require.ErrorIs(t, err, entities.ErrInvalidDomainFilter, bad)
	}
	_, err = domainFilterFrom(t, "transferred_after=yesterday")
	require.Error(t, err)
}

func TestDomainSearchErrorAnswers(t *testing.T) {
	for want, err := range map[int]error{
		http.StatusBadRequest:          entities.ErrInvalidDomainFilter,
		http.StatusServiceUnavailable:  entities.ErrDomainSearchTimeout,
		http.StatusInternalServerError: errors.New("connection reset"),
	} {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		domainSearchError(ctx, err)
		assert.Equal(t, want, w.Code)
	}
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	domainSearchError(ctx, entities.ErrInvalidRoid)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
