package rest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeUnconnected is the service as the controller and the collector see it.
type fakeUnconnected struct {
	rules    entities.UnconnectedRegistrarRules
	standing *queries.UnconnectedRegistrarStanding
	err      error
	sets     int
}

func (f *fakeUnconnected) Rules(context.Context) (entities.UnconnectedRegistrarRules, error) {
	return f.rules, f.err
}
func (f *fakeUnconnected) SetRules(_ context.Context, rules entities.UnconnectedRegistrarRules) (entities.UnconnectedRegistrarRules, error) {
	if err := rules.Validate(); err != nil {
		return entities.UnconnectedRegistrarRules{}, err
	}
	if f.err != nil {
		return entities.UnconnectedRegistrarRules{}, f.err
	}
	f.sets++
	f.rules = rules
	return rules, nil
}
func (f *fakeUnconnected) Standing(context.Context) (*queries.UnconnectedRegistrarStanding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.standing, nil
}
func (f *fakeUnconnected) WarnPollQueues(context.Context) ([]queries.RegistrarPollQueueDepth, error) {
	return nil, nil
}

func unconnectedDo(svc *fakeUnconnected, method, path, body string, scopes ...string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewUnconnectedRegistrarController(r, svc, func(c *gin.Context) {
		c.Request = c.Request.WithContext(appcontext.WithAuthScopes(c.Request.Context(), scopes))
		c.Next()
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestUnconnectedRegistrarController(t *testing.T) {
	svc := &fakeUnconnected{
		rules:    entities.DefaultUnconnectedRegistrarRules(),
		standing: &queries.UnconnectedRegistrarStanding{PollQueueWarning: 1000, Held: []queries.HeldRegistrar{{ClID: "1234-rar", Reason: "past a bound"}}, PollQueues: []queries.RegistrarPollQueueDepth{}},
	}
	const path = "/unconnected-registrar-rules"
	const body = `{"autoRenewDays":30,"autoRenewLimit":0,"pollQueueWarning":50}`

	w := unconnectedDo(svc, http.MethodGet, path, "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"autoRenewDays":90`)
	assert.Contains(t, w.Body.String(), `"autoRenewLimit":500`)
	assert.Contains(t, w.Body.String(), `"pollQueueWarning":1000`)

	w = unconnectedDo(svc, http.MethodGet, path+"/standing", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"clid":"1234-rar"`)

	w = unconnectedDo(svc, http.MethodPut, path, body)
	assert.Equal(t, http.StatusForbidden, w.Code, "setting the rules needs registry:policy:admin")
	assert.Zero(t, svc.sets)

	w = unconnectedDo(svc, http.MethodPut, path, body, ScopeRegistryPolicyAdmin)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 30, svc.rules.AutoRenewDays)
	assert.Zero(t, svc.rules.AutoRenewLimit, "an explicit zero is a value")

	w = unconnectedDo(svc, http.MethodPut, path, `{"autoRenewDays":30,"pollQueueWarning":50}`, ScopeRegistryPolicyAdmin)
	assert.Equal(t, http.StatusBadRequest, w.Code, "a missing bound is not read as zero")
	assert.Equal(t, 1, svc.sets)

	w = unconnectedDo(svc, http.MethodPut, path, `{"autoRenewDays":9999,"autoRenewLimit":1,"pollQueueWarning":50}`, ScopeRegistryPolicyAdmin)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	svc.err = errors.New("db down")
	assert.Equal(t, http.StatusInternalServerError, unconnectedDo(svc, http.MethodGet, path, "").Code)
	assert.Equal(t, http.StatusInternalServerError, unconnectedDo(svc, http.MethodGet, path+"/standing", "").Code)
	assert.Equal(t, http.StatusInternalServerError, unconnectedDo(svc, http.MethodPut, path, body, ScopeRegistryPolicyAdmin).Code)
}

func TestUnconnectedRegistrarCollector(t *testing.T) {
	svc := &fakeUnconnected{standing: &queries.UnconnectedRegistrarStanding{
		PollQueueWarning: 1000,
		Held:             []queries.HeldRegistrar{{ClID: "1234-rar", ExpiredDomains: 42}},
		PollQueues:       []queries.RegistrarPollQueueDepth{{ClID: "1234-rar", Depth: 1500}, {ClID: "5678-rar", Depth: 2}},
	}}
	reg := prometheus.NewPedanticRegistry()
	require.NoError(t, reg.Register(NewUnconnectedRegistrarCollector(svc)))

	assert.Equal(t, 1.0, gaugeValue(t, reg, "registrar_auto_renew_held", map[string]string{"clid": "1234-rar"}))
	assert.Equal(t, 42.0, gaugeValue(t, reg, "registrar_auto_renew_held_domains", map[string]string{"clid": "1234-rar"}))
	assert.Equal(t, 1500.0, gaugeValue(t, reg, "registrar_unconnected_poll_queue_depth", map[string]string{"clid": "1234-rar"}))
	assert.Equal(t, 2.0, gaugeValue(t, reg, "registrar_unconnected_poll_queue_depth", map[string]string{"clid": "5678-rar"}))
	assert.Equal(t, 1000.0, gaugeValue(t, reg, "registrar_unconnected_poll_queue_warning_threshold", nil))
	assert.Equal(t, 0.0, gaugeValue(t, reg, "registrar_unconnected_read_errors_total", nil))

	svc.err = errors.New("db down")
	assert.False(t, hasMetric(t, reg, "registrar_auto_renew_held"), "an unreadable state leaves the series out rather than reading as nothing held")
	assert.False(t, hasMetric(t, reg, "registrar_unconnected_poll_queue_depth"))
	assert.Greater(t, gaugeValue(t, reg, "registrar_unconnected_read_errors_total", nil), 0.0, "each failed scrape counts")
}

// The alert rules name metrics the collector serves, carry a known
// severity, and link to a runbook section that exists.
func TestRegistrarAlertRulesNameServedMetrics(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "prometheus", "rules", "registrar.rules.yml"))
	require.NoError(t, err)
	var rules struct {
		Groups []struct {
			Rules []struct {
				Alert       string            `yaml:"alert"`
				Expr        string            `yaml:"expr"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &rules))
	runbook, err := os.ReadFile(filepath.Join(root, "docs", "epp", "RUNBOOK.md"))
	require.NoError(t, err)

	served := map[string]bool{}
	descs := make(chan *prometheus.Desc, 16)
	NewUnconnectedRegistrarCollector(&fakeUnconnected{}).Describe(descs)
	close(descs)
	for d := range descs {
		served[regexp.MustCompile(`fqName: "([a-z_]+)"`).FindStringSubmatch(d.String())[1]] = true
	}

	metricRe := regexp.MustCompile(`registrar_[a-z_]+`)
	count := 0
	for _, g := range rules.Groups {
		for _, r := range g.Rules {
			count++
			assert.Contains(t, []string{"critical", "warning", "info"}, r.Labels["severity"], r.Alert)
			link := r.Annotations["runbook"]
			require.True(t, strings.HasPrefix(link, "docs/epp/RUNBOOK.md#"), "%s runbook link %q", r.Alert, link)
			assert.True(t, hasRunbookAnchor(string(runbook), strings.TrimPrefix(link, "docs/epp/RUNBOOK.md#")), "%s links to a missing runbook section %q", r.Alert, link)
			for _, m := range metricRe.FindAllString(r.Expr, -1) {
				assert.True(t, served[m], "%s names %s, which the collector does not serve", r.Alert, m)
			}
		}
	}
	assert.Greater(t, count, 0)
}
