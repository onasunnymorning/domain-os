package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// fakeSync is the sync service as the controller sees it.
type fakeSync struct {
	err    error
	forced []bool
}

func (f *fakeSync) RefreshSpec5Labels(_ context.Context, allowShrink bool) error {
	f.forced = append(f.forced, allowShrink)
	return f.err
}
func (f *fakeSync) RefreshIANARegistrars(_ context.Context, allowShrink bool) error {
	f.forced = append(f.forced, allowShrink)
	return f.err
}
func (f *fakeSync) RefreshFXRates(context.Context, string) error { return f.err }

func syncDo(svc *fakeSync, path string, scopes ...string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewSyncController(r, svc, func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), scopes))
		c.Next()
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
	return w
}

func TestSyncController_ReplaceGuard(t *testing.T) {
	for _, path := range []string{"/sync/iana-registrars", "/sync/icann-spec5"} {
		t.Run(path, func(t *testing.T) {
			svc := &fakeSync{}
			assert.Equal(t, http.StatusOK, syncDo(svc, path).Code)
			assert.Equal(t, []bool{false}, svc.forced, "a sync is not forced unless asked")

			svc = &fakeSync{err: fmt.Errorf("IANA registrars: %w: 10 entries fetched, 4500 stored", entities.ErrReferenceShrunk)}
			w := syncDo(svc, path)
			assert.Equal(t, http.StatusConflict, w.Code, "a refused list is a conflict, not a server error")
			assert.Contains(t, w.Body.String(), "force=true")

			svc = &fakeSync{}
			w = syncDo(svc, path+"?force=true")
			assert.Equal(t, http.StatusForbidden, w.Code, "forcing needs the platform permission")
			assert.Empty(t, svc.forced, "a refused request fetches nothing")

			assert.Equal(t, http.StatusOK, syncDo(svc, path+"?force=true", ScopeRegistryPolicyAdmin).Code)
			assert.Equal(t, []bool{true}, svc.forced)

			svc = &fakeSync{}
			assert.Equal(t, http.StatusOK, syncDo(svc, path+"?force=yes").Code)
			assert.Equal(t, []bool{false}, svc.forced, "only force=true forces")

			svc = &fakeSync{err: errors.New("database unavailable")}
			assert.Equal(t, http.StatusInternalServerError, syncDo(svc, path).Code)
		})
	}
}
