package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.temporal.io/api/serviceerror"
)

func TestStartRegistrarReconcile_Returns500WhenTemporalConfigInvalid(t *testing.T) {
	// Point Temporal at an unreachable address to guarantee connection failure.
	// Note: simply unsetting env vars doesn't work — the SDK defaults empty
	// HostPort to localhost:7233 which succeeds if a local server is running.
	t.Setenv("TEMPORAL_HOST_PORT", "localhost:1") // port 1 is unreachable
	t.Setenv("TEMPORAL_NAMESPACE", "")
	t.Setenv("TEMPORAL_CLIENT_KEY", "")
	t.Setenv("TEMPORAL_CLIENT_CERT", "")
	t.Setenv("TEMPORAL_API_KEY", "")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	// No-op auth handler
	noop := func(c *gin.Context) { c.Next() }
	NewWorkflowController(r, noop)

	// Prepare request body
	body, _ := json.Marshal(map[string]any{"batchSize": 50})
	req := httptest.NewRequest(http.MethodPost, "/workflows/registrars/reconcile", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// Attach an Authorization header since real router uses auth; our noop ignores it, but include anyway
	req.Header.Set("Authorization", "Bearer test")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d, body: %s", w.Code, w.Body.String())
	}
	// Body should be JSON with an error field
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected JSON body, got error: %v", err)
	}
	if _, ok := resp["error"]; !ok {
		t.Fatalf("expected 'error' key in response, got: %#v", resp)
	}
}

func TestWorkflowLookupFailure(t *testing.T) {
	const secret = "temporal.internal:7233"
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{"missing workflow", serviceerror.NewNotFound("workflow execution not found for " + secret), http.StatusNotFound, "workflow not found"},
		{"wrapped missing workflow", fmt.Errorf("describe: %w", serviceerror.NewNotFound(secret)), http.StatusNotFound, "workflow not found"},
		{"missing namespace is configuration", serviceerror.NewNamespaceNotFound(secret), http.StatusInternalServerError, "failed to look up workflow"},
		{"service unavailable", serviceerror.NewUnavailable("dial " + secret), http.StatusServiceUnavailable, "workflow service unavailable"},
		{"service deadline", serviceerror.NewDeadlineExceeded(secret), http.StatusServiceUnavailable, "workflow service unavailable"},
		{"context deadline", fmt.Errorf("%s: %w", secret, context.DeadlineExceeded), http.StatusServiceUnavailable, "workflow service unavailable"},
		{"anything else", errors.New("boom at " + secret), http.StatusInternalServerError, "failed to look up workflow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			w := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(w)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/workflows/wf-1/result", nil)

			respondWorkflowLookupFailure(ctx, "wf-1", tc.err)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}
			var body map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not JSON: %v", err)
			}
			if body["error"] != tc.wantBody {
				t.Fatalf("error = %q, want %q", body["error"], tc.wantBody)
			}
			if bytes.Contains(w.Body.Bytes(), []byte(secret)) {
				t.Fatalf("the cause leaked into the response: %s", w.Body.String())
			}
		})
	}
}

// A workflow service that cannot be reached is a 503 on the read endpoints,
// with nothing of the dial error in the body.
func TestWorkflowReadEndpoints_Return503WhenTemporalUnreachable(t *testing.T) {
	t.Setenv("TEMPORAL_HOST_PORT", "localhost:1") // port 1 is unreachable
	t.Setenv("TEMPORAL_NAMESPACE", "")
	t.Setenv("TEMPORAL_CLIENT_KEY", "")
	t.Setenv("TEMPORAL_CLIENT_CERT", "")
	t.Setenv("TEMPORAL_API_KEY", "")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewWorkflowController(r, func(c *gin.Context) { c.Next() })

	for _, path := range []string{"/workflows/wf-1/result", "/workflows/wf-1/status"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))

			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected 503, got %d, body: %s", w.Code, w.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not JSON: %v", err)
			}
			if body["error"] != "workflow service unavailable" {
				t.Fatalf("error = %q", body["error"])
			}
		})
	}
}
