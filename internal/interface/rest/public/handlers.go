package public

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// errBadRequest is a request this adapter refuses before it reaches the
// service: a parameter that is missing, repeated or not one the route has.
var errBadRequest = errors.New("invalid request")

// params reads a route's query: only the parameters the route has, each at
// most once. Anything else is refused, so that no route takes a parameter
// nobody decided it should have. The refusal names the parameter and
// never a value.
func params(r *http.Request, allowed ...string) (url.Values, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("%w: the query string is malformed", errBadRequest)
	}
	for name, values := range query {
		known := false
		for _, a := range allowed {
			known = known || a == name
		}
		if !known {
			return nil, fmt.Errorf("%w: this route takes %s", errBadRequest, takes(allowed))
		}
		if len(values) > 1 {
			return nil, fmt.Errorf("%w: %s is given once", errBadRequest, name)
		}
	}
	return query, nil
}

func takes(allowed []string) string {
	if len(allowed) == 0 {
		return "no parameters"
	}
	return "only " + strings.Join(allowed, " and ")
}

// search: GET /search?q=
func (s *Server) search(r *http.Request) (any, error) {
	query, err := params(r, "q")
	if err != nil {
		return nil, err
	}
	results, err := s.explore.Search(r.Context(), query.Get("q"))
	if err != nil {
		return nil, err
	}
	return newSearchResponse(results), nil
}

// application: GET /applications/{id}
func (s *Server) application(r *http.Request) (any, error) {
	if _, err := params(r); err != nil {
		return nil, err
	}
	profile, err := s.explore.Application(r.Context(), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return newApplicationResponse(profile), nil
}

// tld: GET /tlds/{name}
func (s *Server) tld(r *http.Request) (any, error) {
	if _, err := params(r); err != nil {
		return nil, err
	}
	profile, err := s.explore.TLD(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return newTLDResponse(profile), nil
}

// organisation: GET /organisations/{slug}
func (s *Server) organisation(r *http.Request) (any, error) {
	if _, err := params(r); err != nil {
		return nil, err
	}
	profile, err := s.explore.Organisation(r.Context(), r.PathValue("slug"))
	if err != nil {
		return nil, err
	}
	return newOrganisationResponse(profile), nil
}

// registrar: GET /registrars/{ianaId}
func (s *Server) registrar(r *http.Request) (any, error) {
	if _, err := params(r); err != nil {
		return nil, err
	}
	raw := r.PathValue("ianaId")
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 || len(raw) > 9 {
		return nil, fmt.Errorf("%w: registrar", entities.ErrExploreNotFound)
	}
	profile, err := s.explore.Registrar(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return newRegistrarResponse(profile), nil
}

// comparison: GET /comparison?tlds=a,b&month=YYYY-MM
func (s *Server) comparison(r *http.Request) (any, error) {
	query, err := params(r, "tlds", "month")
	if err != nil {
		return nil, err
	}
	// One more than the limit is kept, so that a longer list is refused by
	// the rule that owns the limit and not cut short here.
	tlds := strings.SplitN(query.Get("tlds"), ",", entities.ExploreSelectionMax+2)
	if query.Get("tlds") == "" {
		tlds = nil
	}
	answer, err := s.explore.Comparison(r.Context(), tlds, query.Get("month"))
	if err != nil {
		return nil, err
	}
	return newComparisonResponse(answer, 0), nil
}
