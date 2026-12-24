package activities

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/snowflakeidgenerator"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// These tests run the real activity wrappers over a real DomainService on
// in-memory repositories. The workflow tests mock the activities, so a field
// the wrapper forgets to copy from the service's result is only seen here.

// The registrars of the page: each sends its domains to a different outcome.
const (
	pageRarConnected = "conn-rar"   // connected, auto-renews
	pageRarHeld      = "held-rar"   // not connected and held (ADR 0028)
	pageRarNoAuto    = "noauto-rar" // has auto-renew off
	pageRarBroken    = "broken-rar" // cannot be read
)

// pageDomainRepo answers GetDomainsByNames from memory. A name it does not
// have is a domain deleted since the listing.
type pageDomainRepo struct {
	repositories.DomainRepository
	domains map[string]*entities.Domain
}

func (r *pageDomainRepo) GetDomainsByNames(_ context.Context, names []string, _ bool) ([]*entities.Domain, error) {
	var out []*entities.Domain
	for _, n := range names {
		if d, ok := r.domains[n]; ok {
			out = append(out, d)
		}
	}
	return out, nil
}

type pageRegistrarRepo struct {
	repositories.RegistrarRepository
}

func (pageRegistrarRepo) GetByClID(_ context.Context, clid string, _ bool) (*entities.Registrar, error) {
	rar := &entities.Registrar{ClID: entities.ClIDType(clid), Autorenew: true, Connection: entities.RegistrarConnectionConnected, CreatedAt: time.Now().UTC()}
	switch clid {
	case pageRarHeld:
		rar.Connection = entities.RegistrarConnectionProvisioned
	case pageRarNoAuto:
		rar.Autorenew = false
	case pageRarBroken:
		return nil, errors.New("registrar table unreadable")
	}
	return rar, nil
}

type pageTLDRepo struct {
	repositories.TLDRepository
}

func (pageTLDRepo) GetByName(_ context.Context, name string, _ bool) (*entities.TLD, error) {
	phase, err := entities.NewPhase("GA-phase", string(entities.PhaseTypeGA), time.Now().UTC().AddDate(-1, 0, 0))
	if err != nil {
		return nil, err
	}
	phase.TLDName = entities.DomainName(name)
	return &entities.TLD{Name: entities.DomainName(name), Type: entities.TLDTypeGTLD, Phases: []entities.Phase{*phase}}, nil
}

// pageUnconnectedRepo has every registrar that is not connected held
// already, so the service holds its domains and has nothing to write.
type pageUnconnectedRepo struct {
	repositories.UnconnectedRegistrarRepository
}

func (pageUnconnectedRepo) GetRules(context.Context) (entities.UnconnectedRegistrarRules, error) {
	return entities.UnconnectedRegistrarRules{AutoRenewDays: 90, AutoRenewLimit: 500}, nil
}

func (pageUnconnectedRepo) State(_ context.Context, clid string) (entities.UnconnectedRegistrarState, error) {
	at := time.Now().UTC().Add(-time.Hour)
	return entities.UnconnectedRegistrarState{ClID: clid, HeldAt: &at, HeldReason: "past a bound"}, nil
}

// expiredPage is one page of the expiry listing, three chunks long, with
// every outcome in every chunk.
type expiredPage struct {
	acts *LifecycleActivities
	// The listed names, and the ones each outcome is expected to hold.
	listed, renewable, held, noAuto, broken, gone []string
}

func newExpiredPage(t *testing.T) *expiredPage {
	t.Helper()
	p := &expiredPage{}
	repo := &pageDomainRepo{domains: map[string]*entities.Domain{}}
	expired := time.Now().UTC().AddDate(0, 0, -1)
	add := func(i int, clid string) string {
		name := fmt.Sprintf("d%03d.com", i)
		if clid != "" {
			dom, err := entities.NewDomain(fmt.Sprintf("%d_DOM-APEX", 7000+i), name, clid, "Tr4nsf3r-C0de-Xq9#Lm2!")
			require.NoError(t, err)
			dom.ExpiryDate = expired
			dom.Status.OK = true
			repo.domains[name] = dom
		}
		p.listed = append(p.listed, name)
		return name
	}
	for i := 0; i < 2*defaultBatchChunkSize+50; i++ {
		switch i % 5 {
		case 0:
			p.renewable = append(p.renewable, add(i, pageRarConnected))
		case 1:
			p.held = append(p.held, add(i, pageRarHeld))
		case 2:
			p.noAuto = append(p.noAuto, add(i, pageRarNoAuto))
		case 3:
			p.broken = append(p.broken, add(i, pageRarBroken))
		default:
			p.gone = append(p.gone, add(i, ""))
		}
	}

	idgen, err := snowflakeidgenerator.NewIDGenerator()
	require.NoError(t, err)
	// The repositories left nil are not reached: no test here lets a
	// renewal or an expiry through to its write.
	svc := services.NewDomainService(repo, nil, *services.NewRoidService(idgen, "TEST"), nil,
		pageTLDRepo{}, nil, nil, nil, pageRegistrarRepo{}, nil, nil)
	svc.SetUnconnectedRegistrarRepo(pageUnconnectedRepo{})
	p.acts = &LifecycleActivities{DomainService: svc}
	return p
}

// run executes one of the page's activities by name and decodes its result.
func (p *expiredPage) run(t *testing.T, out any, name string, args ...any) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(p.acts)
	val, err := env.ExecuteActivity(name, append([]any{"wf-1"}, args...)...)
	require.NoError(t, err)
	require.NoError(t, val.Get(out))
}

func failedNames(failures []services.BatchFailure) []string {
	names := make([]string, 0, len(failures))
	for _, f := range failures {
		names = append(names, f.DomainName)
	}
	return names
}

func TestBatchCheckAutoRenewEligibility_ReportsEveryListedDomain(t *testing.T) {
	p := newExpiredPage(t)
	require.Greater(t, len(p.listed), 2*defaultBatchChunkSize, "the page must span chunks")

	var part services.EligibilityPartition
	p.run(t, &part, "BatchCheckAutoRenewEligibility", p.listed)

	assert.Equal(t, p.held, part.Held, "held domains are reported, from every chunk")
	assert.Equal(t, p.renewable, part.EligibleForAutoRenew)
	assert.Equal(t, p.noAuto, part.EligibleForExpiry)
	assert.Equal(t, p.gone, part.Skipped)
	assert.Equal(t, p.broken, failedNames(part.Failures))

	// Every listed domain is in exactly one list.
	all := append(append(append(append(append([]string{}, part.EligibleForAutoRenew...), part.EligibleForExpiry...), part.Skipped...), part.Held...), failedNames(part.Failures)...)
	assert.ElementsMatch(t, p.listed, all)
}

func TestBatchAutoRenewDomains_ReportsHeldAndSkipped(t *testing.T) {
	p := newExpiredPage(t)
	// What the loop hands the batch, less the renewable ones: a renewal
	// would need the repositories this page does not have.
	names := append(append(append([]string{}, p.held...), p.gone...), p.noAuto...)
	require.Greater(t, len(names), defaultBatchChunkSize, "the batch must span chunks")

	var result services.BatchResult
	p.run(t, &result, "BatchAutoRenewDomains", names, 1)

	assert.ElementsMatch(t, p.held, result.Held, "held domains are reported, from every chunk")
	assert.ElementsMatch(t, p.gone, result.Skipped)
	assert.ElementsMatch(t, p.noAuto, failedNames(result.Failed))
	assert.Empty(t, result.Succeeded)
	assert.Len(t, names, len(result.Succeeded)+len(result.Skipped)+len(result.Held)+len(result.Failed), "every domain handed in is counted once")
}

func TestBatchExpireDomains_ReportsSkipped(t *testing.T) {
	p := newExpiredPage(t)
	// Domains deleted since the listing: an expiry itself would need the
	// repositories this page does not have.
	var result services.BatchResult
	p.run(t, &result, "BatchExpireDomains", p.gone)

	assert.Equal(t, p.gone, result.Skipped)
	assert.Empty(t, result.Succeeded)
	assert.Empty(t, result.Failed)
}
