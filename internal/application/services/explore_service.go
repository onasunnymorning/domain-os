package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// ExploreReferenceReader is what Explore reads of the reference sources
// that are replaced whole. postgres.ReferenceRepository satisfies it.
type ExploreReferenceReader interface {
	GetGTLDContract(ctx context.Context, name string) (*entities.GTLDContract, error)
	GetRootTLD(ctx context.Context, name string) (*entities.RootTLD, error)
	ListGTLDApplications(ctx context.Context, name string) ([]entities.GTLDApplication, error)
	SourceStatus(ctx context.Context, source string) (*entities.ReferenceSetStatus, error)
	ListGTLDApplicationObservations(ctx context.Context, applicationID string) ([]entities.GTLDApplicationObservation, error)
}

// ExploreRegistrarReader is what Explore reads of the registrar directory
// and its history. postgres.IANARegistrarRepository satisfies it.
type ExploreRegistrarReader interface {
	GetByGurID(ctx context.Context, gurID int) (*entities.IANARegistrar, error)
	ListNames(ctx context.Context, gurIDs []int) ([]entities.IANARegistrarName, error)
}

// ExploreReportReader is what Explore reads of the registry reports: only
// published versions and what is stored per month, never an original.
// postgres.RegistryReportRepository satisfies it.
type ExploreReportReader interface {
	PublishedTransactionsReports(ctx context.Context, tlds []string, month entities.ReportMonth) ([]entities.PublishedRegistryReport, error)
	Coverage(ctx context.Context, tlds []string) ([]entities.RegistryReportCoverage, error)
}

// ExplorePeerReader is what Explore reads of the peer links.
// postgres.PeerLinkRepository satisfies it.
type ExplorePeerReader interface {
	ListBySubject(ctx context.Context, subject entities.PeerLinkSubject) ([]entities.PeerLink, error)
}

// ExploreServiceDeps are the stores Explore reads. All are required.
type ExploreServiceDeps struct {
	Explore    repositories.ExploreRepository
	Reference  ExploreReferenceReader
	Registrars ExploreRegistrarReader
	Reports    ExploreReportReader
	Peers      ExplorePeerReader
}

// ExploreService is Explore's public read service (ADR 0029, "The public
// read service"). It reads and writes nothing; it reads no publisher and
// nothing but reference data. It adds, divides and ranks nothing: every
// number it returns is either read from a report or the result of
// entities.NewExploreComparison.
type ExploreService struct {
	deps ExploreServiceDeps
}

var _ interfaces.ExploreService = (*ExploreService)(nil)

// NewExploreService returns the service on its stores.
func NewExploreService(deps ExploreServiceDeps) (*ExploreService, error) {
	if deps.Explore == nil || deps.Reference == nil || deps.Registrars == nil || deps.Reports == nil || deps.Peers == nil {
		return nil, errors.New("explore service: every store is required")
	}
	return &ExploreService{deps: deps}, nil
}

// Search finds what a visitor typed, in the order the port describes.
func (s *ExploreService) Search(ctx context.Context, text string) (*interfaces.ExploreSearchResults, error) {
	q, err := entities.NewExploreSearch(text)
	if err != nil {
		return nil, err
	}
	res := &interfaces.ExploreSearchResults{
		Applications: []interfaces.ExploreApplicationHit{}, TLDs: []interfaces.ExploreTLDHit{},
		Applicants: []interfaces.ExploreOrganisationHit{}, Operators: []interfaces.ExploreOrganisationHit{},
		Registrars: []interfaces.ExploreRegistrarHit{}, More: []string{},
	}
	limit := entities.ExploreSearchGroupMax
	applications, tlds, registrars := map[string]bool{}, map[string]bool{}, map[int]bool{}
	addApplication := func(a entities.GTLDApplication, match interfaces.ExploreMatch) {
		if !applications[a.ApplicationID] {
			applications[a.ApplicationID] = true
			res.Applications = append(res.Applications, interfaces.ExploreApplicationHit{Application: a, Match: match})
		}
	}
	addTLD := func(c entities.GTLDContract, match interfaces.ExploreMatch) {
		if !tlds[c.Name] {
			tlds[c.Name] = true
			res.TLDs = append(res.TLDs, interfaces.ExploreTLDHit{Contract: c, Match: match})
		}
	}
	addRegistrar := func(r entities.IANARegistrar, match interfaces.ExploreMatch) {
		if !registrars[r.GurID] {
			registrars[r.GurID] = true
			res.Registrars = append(res.Registrars, interfaces.ExploreRegistrarHit{Registrar: r, Match: match})
		}
	}

	// An exact application ID: the one way a search reaches a deactivated
	// application or one for a replacement string (D8).
	if q.ApplicationID != "" {
		a, err := s.deps.Explore.GetApplication(ctx, q.ApplicationID)
		if err != nil {
			return nil, err
		}
		if a != nil {
			addApplication(*a, interfaces.ExploreMatchApplicationID)
		}
	}
	// An exact IANA ID.
	if q.IANAID > 0 {
		r, err := s.deps.Registrars.GetByGurID(ctx, q.IANAID)
		switch {
		case err == nil && r != nil:
			addRegistrar(*r, interfaces.ExploreMatchIANAID)
		case err != nil && !errors.Is(err, entities.ErrDirectoryRegistrarNotFound):
			return nil, err
		}
	}
	// An exact A-label or U-label: every application for the string, one
	// result each, and the gTLD of that name.
	if q.Label != "" {
		same, err := s.deps.Reference.ListGTLDApplications(ctx, q.Label)
		if err != nil {
			return nil, err
		}
		for _, a := range same {
			if a.ExploreSearchable() {
				addApplication(a, interfaces.ExploreMatchLabel)
			}
		}
		c, err := s.deps.Reference.GetGTLDContract(ctx, q.Label)
		if err != nil {
			return nil, err
		}
		if c != nil {
			addTLD(*c, interfaces.ExploreMatchLabel)
		}
	}

	// Names: those that start with the text, then those that hold it. One
	// more than the limit is asked for, to know whether there are more.
	byName := func(name string, more ...string) interfaces.ExploreMatch {
		for _, n := range append([]string{name}, more...) {
			if n != "" && strings.HasPrefix(strings.ToLower(n), q.Text) {
				return interfaces.ExploreMatchPrefix
			}
		}
		return interfaces.ExploreMatchSubstring
	}
	foundApplications, err := s.deps.Explore.SearchApplications(ctx, q.Text, limit+1)
	if err != nil {
		return nil, err
	}
	for _, a := range foundApplications {
		addApplication(a, byName(a.Name, a.ULabel))
	}
	foundTLDs, err := s.deps.Explore.SearchContracts(ctx, q.Text, limit+1)
	if err != nil {
		return nil, err
	}
	for _, c := range foundTLDs {
		addTLD(c, byName(c.Name, c.ULabel))
	}
	foundRegistrars, err := s.deps.Explore.SearchRegistrars(ctx, q.Text, limit+1)
	if err != nil {
		return nil, err
	}
	for _, r := range foundRegistrars {
		if r != nil {
			addRegistrar(*r, byName(r.Name))
		}
	}
	applicants, err := s.deps.Explore.SearchApplicants(ctx, q.Text, limit+1)
	if err != nil {
		return nil, err
	}
	for _, name := range applicants {
		res.Applicants = append(res.Applicants, interfaces.ExploreOrganisationHit{Name: name, Slug: entities.ExploreOrganisationSlug(name), Match: byName(name)})
	}
	operators, err := s.deps.Explore.SearchOperators(ctx, q.Text, limit+1)
	if err != nil {
		return nil, err
	}
	for _, name := range operators {
		res.Operators = append(res.Operators, interfaces.ExploreOrganisationHit{Name: name, Slug: entities.ExploreOrganisationSlug(name), Match: byName(name)})
	}

	if len(res.Applications) > limit {
		res.Applications, res.More = res.Applications[:limit], append(res.More, interfaces.ExploreGroupApplications)
	}
	if len(res.TLDs) > limit {
		res.TLDs, res.More = res.TLDs[:limit], append(res.More, interfaces.ExploreGroupTLDs)
	}
	if len(res.Applicants) > limit {
		res.Applicants, res.More = res.Applicants[:limit], append(res.More, interfaces.ExploreGroupApplicants)
	}
	if len(res.Operators) > limit {
		res.Operators, res.More = res.Operators[:limit], append(res.More, interfaces.ExploreGroupOperators)
	}
	if len(res.Registrars) > limit {
		res.Registrars, res.More = res.Registrars[:limit], append(res.More, interfaces.ExploreGroupRegistrars)
	}
	return res, nil
}

// Application returns one application by its ID, whatever its status.
func (s *ExploreService) Application(ctx context.Context, applicationID string) (*interfaces.ExploreApplicationProfile, error) {
	subject, err := entities.NewPeerLinkSubject(string(entities.PeerLinkSubjectApplication), applicationID)
	if err != nil {
		return nil, fmt.Errorf("%w: application", entities.ErrExploreNotFound)
	}
	stored, err := s.deps.Explore.GetApplication(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	observations, err := s.deps.Reference.ListGTLDApplicationObservations(ctx, subject.ID)
	if err != nil {
		return nil, err
	}
	p := &interfaces.ExploreApplicationProfile{Observations: observations, SameString: []entities.GTLDApplication{}, Peers: []interfaces.ExplorePeer{}}
	if p.Observations == nil {
		p.Observations = []entities.GTLDApplicationObservation{}
	}
	switch {
	case stored != nil:
		p.Application, p.Listed = *stored, true
	case len(observations) > 0:
		// A later upload no longer lists it: what was last seen of it.
		last := observations[len(observations)-1]
		p.Application = entities.GTLDApplication{
			ApplicationID: last.ApplicationID, Name: last.Name, ULabel: last.ULabel, Applicant: last.Applicant,
			Type: last.Type, Status: last.Status, ProcessingStage: last.ProcessingStage,
		}
	default:
		return nil, fmt.Errorf("%w: application", entities.ErrExploreNotFound)
	}
	status, err := s.deps.Reference.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDApplications)
	if err != nil {
		return nil, err
	}
	if status != nil {
		at := status.GeneratedAt
		p.ListAsOf = &at
	}

	same, err := s.deps.Reference.ListGTLDApplications(ctx, p.Application.Name)
	if err != nil {
		return nil, err
	}
	for _, a := range same {
		if a.ApplicationID != p.Application.ApplicationID && a.ExploreSearchable() && len(p.SameString) < entities.ExploreListMax {
			p.SameString = append(p.SameString, a)
		}
	}

	// The application's own links, then its string's: a peer named by both
	// is shown as the application's.
	subjects := []entities.PeerLinkSubject{subject}
	if byString, err := entities.NewPeerLinkSubject(string(entities.PeerLinkSubjectString), p.Application.Name); err == nil {
		subjects = append(subjects, byString)
	}
	seen := map[string]bool{}
	var peers []string
	for _, subject := range subjects {
		links, err := s.deps.Peers.ListBySubject(ctx, subject)
		if err != nil {
			return nil, err
		}
		for _, link := range links {
			// Only what a person or a rule's reviewer approved is shown.
			if link.ReviewState != entities.PeerLinkApproved || seen[link.PeerTLD] {
				continue
			}
			contract, err := s.deps.Reference.GetGTLDContract(ctx, link.PeerTLD)
			if err != nil {
				return nil, err
			}
			if contract == nil {
				// The link is ahead of ICANN's list: nothing to show yet.
				continue
			}
			seen[link.PeerTLD] = true
			peers = append(peers, link.PeerTLD)
			p.Peers = append(p.Peers, interfaces.ExplorePeer{
				Link: link, Contract: *contract,
				Reviewed: link.Origin == entities.PeerLinkReviewed || link.ReviewedBy != "",
			})
		}
	}
	if len(peers) == 0 {
		return p, nil
	}
	coverage, err := s.deps.Reports.Coverage(ctx, peers)
	if err != nil {
		return nil, err
	}
	known := func(string) bool { return true }
	for i, peer := range peers {
		one, err := entities.NewExploreAvailability([]string{peer}, nil, known, coverage)
		if err != nil {
			return nil, err
		}
		p.Peers[i].LatestMonth = one.Common
	}
	selection := peers[:min(len(peers), entities.ExploreSelectionMax)]
	all, err := entities.NewExploreAvailability(selection, nil, known, coverage)
	if err != nil {
		return nil, err
	}
	if all.Common != nil {
		p.Comparison = &interfaces.ExploreSuggestedComparison{TLDs: all.Selection, Month: *all.Common}
	}
	return p, nil
}

// TLD returns one gTLD of ICANN's list.
func (s *ExploreService) TLD(ctx context.Context, name string) (*interfaces.ExploreTLDProfile, error) {
	label, err := entities.NormalizeReferenceTLDName(strings.TrimPrefix(strings.TrimSpace(name), "."))
	if err != nil {
		return nil, fmt.Errorf("%w: TLD", entities.ErrExploreNotFound)
	}
	contract, err := s.deps.Reference.GetGTLDContract(ctx, label)
	if err != nil {
		return nil, err
	}
	if contract == nil {
		return nil, fmt.Errorf("%w: TLD", entities.ErrExploreNotFound)
	}
	p := &interfaces.ExploreTLDProfile{Contract: *contract, Months: []entities.ReportMonth{}, Applications: []entities.GTLDApplication{}}
	root, err := s.deps.Reference.GetRootTLD(ctx, label)
	if err != nil {
		return nil, err
	}
	if root != nil && root.Record != nil {
		p.IANAManager = root.Record.Manager
	}
	applications, err := s.deps.Reference.ListGTLDApplications(ctx, label)
	if err != nil {
		return nil, err
	}
	for _, a := range applications {
		if a.ExploreSearchable() && len(p.Applications) < entities.ExploreListMax {
			p.Applications = append(p.Applications, a)
		}
	}
	answer, err := s.compare(ctx, []string{label}, nil)
	if err != nil {
		return nil, err
	}
	p.Months = answer.Availability.TLDs[0].Months
	if answer.Status == interfaces.ExploreAnswerComplete {
		p.Leading = answer
	}
	return p, nil
}

// exploreSlugMax bounds a slug that is looked up: the readable part, the
// hyphen and the ten hex digits, with room to spare.
const exploreSlugMax = 80

// Organisation returns what is held under the exact name the slug is of.
func (s *ExploreService) Organisation(ctx context.Context, slug string) (*interfaces.ExploreOrganisationProfile, error) {
	notFound := fmt.Errorf("%w: organisation", entities.ErrExploreNotFound)
	if slug == "" || len(slug) > exploreSlugMax || strings.Trim(slug, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return nil, notFound
	}
	applicants, operators, err := s.deps.Explore.OrganisationNames(ctx)
	if err != nil {
		return nil, err
	}
	// The slug is of one exact name. A name both an applicant and an
	// operator have, written identically, is one page with two lists.
	name, found := "", false
	for _, n := range append(applicants, operators...) {
		if entities.ExploreOrganisationSlug(n) == slug {
			name, found = n, true
			break
		}
	}
	if !found {
		return nil, notFound
	}
	limit := entities.ExploreListMax
	p := &interfaces.ExploreOrganisationProfile{Name: name, Slug: slug}
	if p.Applications, err = s.deps.Explore.ListApplicationsByApplicant(ctx, name, limit+1); err != nil {
		return nil, err
	}
	if len(p.Applications) > limit {
		p.Applications, p.MoreApplications = p.Applications[:limit], true
	}
	if p.TLDs, err = s.deps.Explore.ListContractsByOperator(ctx, name, limit+1); err != nil {
		return nil, err
	}
	if len(p.TLDs) > limit {
		p.TLDs, p.MoreTLDs = p.TLDs[:limit], true
	}
	return p, nil
}

// Registrar returns one entry of the registrar directory.
func (s *ExploreService) Registrar(ctx context.Context, ianaID int) (*interfaces.ExploreRegistrarProfile, error) {
	notFound := fmt.Errorf("%w: registrar", entities.ErrExploreNotFound)
	if ianaID <= 0 {
		return nil, notFound
	}
	registrar, err := s.deps.Registrars.GetByGurID(ctx, ianaID)
	if errors.Is(err, entities.ErrDirectoryRegistrarNotFound) || (err == nil && registrar == nil) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	p := &interfaces.ExploreRegistrarProfile{Registrar: *registrar, Related: []interfaces.ExploreRelatedApplication{}}
	if p.Names, err = s.deps.Registrars.ListNames(ctx, []int{ianaID}); err != nil {
		return nil, err
	}
	if p.Names == nil {
		p.Names = []entities.IANARegistrarName{}
	}
	limit := entities.ExploreListMax
	if p.TLDs, err = s.deps.Explore.ListRegistrarTLDs(ctx, ianaID, limit+1); err != nil {
		return nil, err
	}
	if len(p.TLDs) > limit {
		p.TLDs, p.MoreTLDs = p.TLDs[:limit], true
	}
	// Only a sponsor's TLDs lead to applications: the registry's own block
	// under a reserved ID says nothing about who sells the TLD.
	var peers []string
	for _, t := range p.TLDs {
		if t.Class == entities.RegistryReportRowSponsor {
			peers = append(peers, t.TLD)
		}
	}
	if len(peers) == 0 {
		return p, nil
	}
	links, err := s.deps.Explore.ListApprovedPeerLinksByPeers(ctx, peers, entities.ExploreListMax)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	relate := func(a entities.GTLDApplication, peer string) {
		if !a.ExploreSearchable() {
			return
		}
		i, ok := at[a.ApplicationID]
		if !ok {
			if len(p.Related) >= entities.ExploreRelatedMax {
				return
			}
			i = len(p.Related)
			at[a.ApplicationID] = i
			p.Related = append(p.Related, interfaces.ExploreRelatedApplication{Application: a})
		}
		for _, have := range p.Related[i].Peers {
			if have == peer {
				return
			}
		}
		p.Related[i].Peers = append(p.Related[i].Peers, peer)
	}
	var ids []string
	for _, link := range links {
		if link.Subject.Kind == entities.PeerLinkSubjectApplication {
			ids = append(ids, link.Subject.ID)
		}
	}
	byID := map[string]entities.GTLDApplication{}
	if len(ids) > 0 {
		applications, err := s.deps.Explore.ListApplicationsByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, a := range applications {
			byID[a.ApplicationID] = a
		}
	}
	byString := map[string][]entities.GTLDApplication{}
	for _, link := range links {
		switch link.Subject.Kind {
		case entities.PeerLinkSubjectApplication:
			if a, ok := byID[link.Subject.ID]; ok {
				relate(a, link.PeerTLD)
			}
		case entities.PeerLinkSubjectString:
			applications, ok := byString[link.Subject.ID]
			if !ok {
				if applications, err = s.deps.Reference.ListGTLDApplications(ctx, link.Subject.ID); err != nil {
					return nil, err
				}
				byString[link.Subject.ID] = applications
			}
			for _, a := range applications {
				relate(a, link.PeerTLD)
			}
		}
	}
	return p, nil
}

// Comparison compares the registrars of a selection of gTLDs for a month.
func (s *ExploreService) Comparison(ctx context.Context, tlds []string, month string) (*interfaces.ExploreComparisonAnswer, error) {
	var requested *entities.ReportMonth
	if strings.TrimSpace(month) != "" {
		m, err := entities.ParseReportMonth(strings.TrimSpace(month))
		if err != nil {
			return nil, err
		}
		requested = &m
	}
	return s.compare(ctx, tlds, requested)
}

// compare answers a comparison. It decides which month the selection has,
// reads the published reports of that month and hands them to
// entities.NewExploreComparison; it calculates nothing itself.
func (s *ExploreService) compare(ctx context.Context, tlds []string, requested *entities.ReportMonth) (*interfaces.ExploreComparisonAnswer, error) {
	selection, err := entities.ExploreSelection(tlds)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	var listed []string
	for _, tld := range selection {
		contract, err := s.deps.Reference.GetGTLDContract(ctx, tld)
		if err != nil {
			return nil, err
		}
		if contract != nil {
			known[tld] = true
			listed = append(listed, tld)
		}
	}
	// Coverage with no TLD lists every TLD, which is never wanted here.
	coverage := []entities.RegistryReportCoverage{}
	if len(listed) > 0 {
		if coverage, err = s.deps.Reports.Coverage(ctx, listed); err != nil {
			return nil, err
		}
	}
	availability, err := entities.NewExploreAvailability(selection, requested, func(tld string) bool { return known[tld] }, coverage)
	if err != nil {
		return nil, err
	}
	answer := &interfaces.ExploreComparisonAnswer{Availability: availability}
	var month entities.ReportMonth
	switch {
	case availability.RequestedPublished:
		month = *requested
	case requested == nil && availability.Common != nil:
		month = *availability.Common
	case availability.Common != nil:
		// Numbers exist for another month. They are not calculated until
		// that month is asked for: a visitor is told before a month changes.
		answer.Status = interfaces.ExploreAnswerMonthChange
		return answer, nil
	default:
		answer.Status, answer.Reason = interfaces.ExploreAnswerUnavailable, availability.Reason
		return answer, nil
	}

	published, err := s.deps.Reports.PublishedTransactionsReports(ctx, selection, month)
	if err != nil {
		return nil, err
	}
	comparison, err := entities.NewExploreComparison(selection, month, entities.RegistryReportsOf(published))
	if err != nil {
		return nil, err
	}
	if comparison.Status != entities.ExploreComparisonComplete {
		// What was published a moment ago no longer is, or a stored report
		// does not add up: no numbers, and the reason the function gives.
		answer.Status, answer.Reason = interfaces.ExploreAnswerUnavailable, entities.ExploreReasonNotYetPublished
		if comparison.Reason == entities.ExploreReasonReportQuarantined {
			answer.Reason = entities.ExploreReasonQuarantined
		}
		return answer, nil
	}
	answer.Status, answer.Comparison = interfaces.ExploreAnswerComplete, comparison
	answer.Files = make(map[string]entities.RegistryReportFile, len(published))
	for _, p := range published {
		answer.Files[p.File.TLD] = p.File
	}
	if answer.Names, err = s.registrarNames(ctx, comparison); err != nil {
		return nil, err
	}
	return answer, nil
}

// registrarNames names the registrars of a comparison that have at least
// one domain: the directory's name for the month of the report when its
// history has one, the directory's present name otherwise, and the name
// the report writes for an ID the directory does not have.
func (s *ExploreService) registrarNames(ctx context.Context, c *entities.ExploreComparison) (map[int]interfaces.ExploreRegistrarName, error) {
	var ids []int
	for _, row := range c.Rows {
		if row.SponsoredDomains > 0 {
			ids = append(ids, row.IANAID)
		}
	}
	names := make(map[int]interfaces.ExploreRegistrarName, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	periods, err := s.deps.Registrars.ListNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	history := map[int][]entities.IANARegistrarName{}
	for _, p := range periods {
		history[p.GurID] = append(history[p.GurID], p)
	}
	directory, err := s.deps.Explore.ListRegistrarsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	present := map[int]string{}
	for _, r := range directory {
		if r != nil {
			present[r.GurID] = r.Name
		}
	}
	for _, row := range c.Rows {
		if row.SponsoredDomains <= 0 {
			continue
		}
		name := interfaces.ExploreRegistrarName{Name: row.ReportedName, Basis: interfaces.ExploreNameReported}
		if then, seen, ok := entities.IANARegistrarNameIn(history[row.IANAID], c.Month); ok && then.Name != "" {
			name = interfaces.ExploreRegistrarName{Name: then.Name, Basis: interfaces.ExploreNameDirectoryOtherTime}
			if seen {
				name.Basis = interfaces.ExploreNameDirectory
			}
		} else if now := present[row.IANAID]; now != "" {
			name = interfaces.ExploreRegistrarName{Name: now, Basis: interfaces.ExploreNameDirectoryOtherTime}
		}
		names[row.IANAID] = name
	}
	return names, nil
}
