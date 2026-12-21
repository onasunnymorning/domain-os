package rest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// fakeSync is the sync service as the controller sees it.
type fakeSync struct {
	err   error
	bases []string
}

func (f *fakeSync) RefreshFXRates(_ context.Context, base string) error {
	f.bases = append(f.bases, base)
	return f.err
}

func syncDo(svc *fakeSync, path string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewSyncController(r, svc, func(c *gin.Context) { c.Next() })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
	return w
}

// What is left under /sync is the FX refresh; the two lists moved to
// /reference/refresh/{source}.
func TestSyncController_OnlyFXIsLeft(t *testing.T) {
	svc := &fakeSync{}
	assert.Equal(t, http.StatusOK, syncDo(svc, "/sync/fx/USD").Code)
	assert.Equal(t, []string{"USD"}, svc.bases)
	assert.Equal(t, http.StatusInternalServerError, syncDo(&fakeSync{err: errors.New("frankfurter unavailable")}, "/sync/fx/USD").Code)

	for _, gone := range []string{"/sync/iana-registrars", "/sync/icann-spec5"} {
		assert.Equal(t, http.StatusNotFound, syncDo(svc, gone).Code, gone)
	}
}
