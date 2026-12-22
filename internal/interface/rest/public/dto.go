package public

import (
	"time"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The response types of Explore's public API. They are the allowlist of
// ADR 0029 decision 2 in code: a value leaves this process only as a field
// of one of these types, each copied by name from what the service
// returned. No entity is embedded or marshalled as it is, so a field added
// to an entity or a table publishes nothing. TestPublicFieldsAreAllowlisted
// fails when a type here gains a field that testdata/public_fields.txt does
// not list.
//
// Nothing here calculates: every count is one a report states or one
// entities.NewExploreComparison returned, and a share is written from the
// methods of entities.ExploreShare.

// comparisonMethod names how the calculated values of a comparison were
// made (ADR 0029 decision 9): entities.NewExploreComparison, decision 7.
const comparisonMethod = "explore-comparison/1"

type applicationDTO struct {
	ApplicationID string `json:"applicationId"`
	String        string `json:"string"`
	ULabel        string `json:"uLabel,omitempty"`
	Applicant     string `json:"applicant"`
	// ApplicantSlug addresses the applicant's page. It is left out for an
	// application a search does not find, whose applicant may have no page.
	ApplicantSlug   string `json:"applicantSlug,omitempty"`
	Type            string `json:"type,omitempty"`
	Status          string `json:"status"`
	ProcessingStage string `json:"processingStage,omitempty"`
}

func newApplicationDTO(a entities.GTLDApplication) applicationDTO {
	d := applicationDTO{
		ApplicationID: a.ApplicationID, String: a.Name, ULabel: a.ULabel, Applicant: a.Applicant,
		Type: a.Type, Status: a.Status, ProcessingStage: a.ProcessingStage,
	}
	if a.ExploreSearchable() {
		d.ApplicantSlug = entities.ExploreOrganisationSlug(a.Applicant)
	}
	return d
}

func newApplicationDTOs(as []entities.GTLDApplication) []applicationDTO {
	out := make([]applicationDTO, 0, len(as))
	for _, a := range as {
		out = append(out, newApplicationDTO(a))
	}
	return out
}

type tldDTO struct {
	Name                 string     `json:"name"`
	ULabel               string     `json:"uLabel,omitempty"`
	RegistryOperator     string     `json:"registryOperator,omitempty"`
	RegistryOperatorSlug string     `json:"registryOperatorSlug,omitempty"`
	ContractSignedOn     *time.Time `json:"contractSignedOn,omitempty"`
	DelegatedOn          *time.Time `json:"delegatedOn,omitempty"`
	RemovedOn            *time.Time `json:"removedOn,omitempty"`
	ContractTerminated   bool       `json:"contractTerminated"`
}

func newTLDDTO(c entities.GTLDContract) tldDTO {
	d := tldDTO{
		Name: c.Name, ULabel: c.ULabel, RegistryOperator: c.RegistryOperator,
		ContractSignedOn: c.ContractSignedOn, DelegatedOn: c.DelegatedOn, RemovedOn: c.RemovedOn, ContractTerminated: c.ContractTerminated,
	}
	if c.RegistryOperator != "" {
		d.RegistryOperatorSlug = entities.ExploreOrganisationSlug(c.RegistryOperator)
	}
	return d
}

type registrarDTO struct {
	IANAID int    `json:"ianaId"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func newRegistrarDTO(r entities.IANARegistrar) registrarDTO {
	return registrarDTO{IANAID: r.GurID, Name: r.Name, Status: r.Status.String()}
}

// Search.

type searchResponse struct {
	Applications []applicationHitDTO  `json:"applications"`
	TLDs         []tldHitDTO          `json:"tlds"`
	Applicants   []organisationHitDTO `json:"applicants"`
	Operators    []organisationHitDTO `json:"operators"`
	Registrars   []registrarHitDTO    `json:"registrars"`
	// More names the groups that have more results than are returned.
	More []string `json:"more"`
}

type applicationHitDTO struct {
	Application applicationDTO `json:"application"`
	Match       string         `json:"match"`
}

type tldHitDTO struct {
	TLD   tldDTO `json:"tld"`
	Match string `json:"match"`
}

type organisationHitDTO struct {
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Match string `json:"match"`
}

type registrarHitDTO struct {
	Registrar registrarDTO `json:"registrar"`
	Match     string       `json:"match"`
}

func newOrganisationHits(hits []interfaces.ExploreOrganisationHit) []organisationHitDTO {
	out := make([]organisationHitDTO, 0, len(hits))
	for _, h := range hits {
		out = append(out, organisationHitDTO{Name: h.Name, Slug: h.Slug, Match: string(h.Match)})
	}
	return out
}

func newSearchResponse(r *interfaces.ExploreSearchResults) searchResponse {
	out := searchResponse{
		Applications: make([]applicationHitDTO, 0, len(r.Applications)), TLDs: make([]tldHitDTO, 0, len(r.TLDs)),
		Applicants: newOrganisationHits(r.Applicants), Operators: newOrganisationHits(r.Operators),
		Registrars: make([]registrarHitDTO, 0, len(r.Registrars)), More: append([]string{}, r.More...),
	}
	for _, h := range r.Applications {
		out.Applications = append(out.Applications, applicationHitDTO{Application: newApplicationDTO(h.Application), Match: string(h.Match)})
	}
	for _, h := range r.TLDs {
		out.TLDs = append(out.TLDs, tldHitDTO{TLD: newTLDDTO(h.Contract), Match: string(h.Match)})
	}
	for _, h := range r.Registrars {
		out.Registrars = append(out.Registrars, registrarHitDTO{Registrar: newRegistrarDTO(h.Registrar), Match: string(h.Match)})
	}
	return out
}

// An application.

type applicationResponse struct {
	Application applicationDTO `json:"application"`
	// Listed is false when the stored list of applications no longer has
	// the application; application is then what was last observed of it.
	Listed bool `json:"listed"`
	// ListAsOf is when the stored list of applications was uploaded.
	ListAsOf     *time.Time       `json:"listAsOf,omitempty"`
	Observations []observationDTO `json:"observations"`
	// SameString are the other applications for the string.
	SameString []applicationDTO `json:"sameString"`
	Peers      []peerDTO        `json:"peers"`
	// Comparison is the comparison of the peers that has numbers.
	Comparison *suggestedComparisonDTO `json:"comparison,omitempty"`
}

type observationDTO struct {
	String          string    `json:"string"`
	ULabel          string    `json:"uLabel,omitempty"`
	Applicant       string    `json:"applicant"`
	Type            string    `json:"type,omitempty"`
	Status          string    `json:"status"`
	ProcessingStage string    `json:"processingStage,omitempty"`
	ObservedAt      time.Time `json:"observedAt"`
	LastObservedAt  time.Time `json:"lastObservedAt"`
}

// peerDTO is an approved peer link. The reviewer's name, the time of the
// review and the evidence text are not public (ADR 0029, "Peer links").
type peerDTO struct {
	TLD         tldDTO   `json:"tld"`
	Matching    []string `json:"matching"`
	Differences []string `json:"differences"`
	// Reviewed is whether a person reviewed the link.
	Reviewed bool `json:"reviewed"`
	// Basis is "application" for a link of this application and "string"
	// for one of its string.
	Basis       string `json:"basis"`
	LatestMonth string `json:"latestMonth,omitempty"`
}

type suggestedComparisonDTO struct {
	TLDs  []string `json:"tlds"`
	Month string   `json:"month"`
}

func newApplicationResponse(p *interfaces.ExploreApplicationProfile) applicationResponse {
	out := applicationResponse{
		Application: newApplicationDTO(p.Application), Listed: p.Listed, ListAsOf: p.ListAsOf,
		Observations: make([]observationDTO, 0, len(p.Observations)),
		SameString:   newApplicationDTOs(p.SameString),
		Peers:        make([]peerDTO, 0, len(p.Peers)),
	}
	for _, o := range p.Observations {
		out.Observations = append(out.Observations, observationDTO{
			String: o.Name, ULabel: o.ULabel, Applicant: o.Applicant, Type: o.Type, Status: o.Status, ProcessingStage: o.ProcessingStage,
			ObservedAt: o.ObservedAt, LastObservedAt: o.LastObservedAt,
		})
	}
	for _, peer := range p.Peers {
		d := peerDTO{
			TLD: newTLDDTO(peer.Contract), Matching: append([]string{}, peer.Link.Matching...), Differences: append([]string{}, peer.Link.Differences...),
			Reviewed: peer.Reviewed, Basis: string(peer.Link.Subject.Kind),
		}
		if peer.LatestMonth != nil {
			d.LatestMonth = peer.LatestMonth.String()
		}
		out.Peers = append(out.Peers, d)
	}
	if p.Comparison != nil {
		out.Comparison = &suggestedComparisonDTO{TLDs: append([]string{}, p.Comparison.TLDs...), Month: p.Comparison.Month.String()}
	}
	return out
}

// A TLD.

type tldResponse struct {
	TLD tldDTO `json:"tld"`
	// IANAManager is the organisation IANA's root data names. It is not
	// the registry operator.
	IANAManager string   `json:"ianaManager,omitempty"`
	Months      []string `json:"months"`
	LatestMonth string   `json:"latestMonth,omitempty"`
	// Leading is the comparison of this TLD alone for its latest month,
	// with its first registrars.
	Leading      *comparisonResponse `json:"leading,omitempty"`
	Applications []applicationDTO    `json:"applications"`
}

func newTLDResponse(p *interfaces.ExploreTLDProfile) tldResponse {
	out := tldResponse{TLD: newTLDDTO(p.Contract), IANAManager: p.IANAManager, Months: monthStrings(p.Months), Applications: newApplicationDTOs(p.Applications)}
	if n := len(p.Months); n > 0 {
		out.LatestMonth = p.Months[n-1].String()
	}
	if p.Leading != nil {
		leading := newComparisonResponse(p.Leading, entities.ExploreLeadingRegistrars)
		out.Leading = &leading
	}
	return out
}

func monthStrings(months []entities.ReportMonth) []string {
	out := make([]string, 0, len(months))
	for _, m := range months {
		out = append(out, m.String())
	}
	return out
}

// An organisation.

type organisationResponse struct {
	Name             string                       `json:"name"`
	Slug             string                       `json:"slug"`
	Applications     []organisationApplicationDTO `json:"applications"`
	MoreApplications bool                         `json:"moreApplications"`
	TLDs             []organisationTLDDTO         `json:"tlds"`
	MoreTLDs         bool                         `json:"moreTlds"`
}

type organisationApplicationDTO struct {
	Application applicationDTO `json:"application"`
	Role        string         `json:"role"`
}

type organisationTLDDTO struct {
	TLD  tldDTO `json:"tld"`
	Role string `json:"role"`
}

// The roles a name has on an organisation's page.
const (
	roleApplicant        = "applicant"
	roleRegistryOperator = "registry_operator"
)

func newOrganisationResponse(p *interfaces.ExploreOrganisationProfile) organisationResponse {
	out := organisationResponse{
		Name: p.Name, Slug: p.Slug, MoreApplications: p.MoreApplications, MoreTLDs: p.MoreTLDs,
		Applications: make([]organisationApplicationDTO, 0, len(p.Applications)), TLDs: make([]organisationTLDDTO, 0, len(p.TLDs)),
	}
	for _, a := range p.Applications {
		out.Applications = append(out.Applications, organisationApplicationDTO{Application: newApplicationDTO(a), Role: roleApplicant})
	}
	for _, c := range p.TLDs {
		out.TLDs = append(out.TLDs, organisationTLDDTO{TLD: newTLDDTO(c), Role: roleRegistryOperator})
	}
	return out
}

// A registrar.

type registrarResponse struct {
	Registrar registrarDTO       `json:"registrar"`
	Names     []registrarNameDTO `json:"names"`
	// TLDs are reported counts, each of its TLD's own latest month. They
	// are not a total and are not to be added up.
	TLDs                []registrarTLDDTO       `json:"tlds"`
	MoreTLDs            bool                    `json:"moreTlds"`
	RelatedApplications []relatedApplicationDTO `json:"relatedApplications"`
}

type registrarNameDTO struct {
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

type registrarTLDDTO struct {
	TLD          string    `json:"tld"`
	Month        string    `json:"month"`
	Domains      int64     `json:"domains"`
	Class        string    `json:"class"`
	ReportedName string    `json:"reportedName"`
	Source       sourceDTO `json:"source"`
}

// sourceDTO is the file a reported number came from (ADR 0029 decision 9).
type sourceDTO struct {
	FileVersion int        `json:"fileVersion"`
	SourceURL   string     `json:"sourceUrl"`
	RetrievedAt time.Time  `json:"retrievedAt"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
}

func newSourceDTO(f entities.RegistryReportFile) sourceDTO {
	return sourceDTO{FileVersion: f.Version, SourceURL: f.SourceURL, RetrievedAt: f.RetrievedAt, PublishedAt: f.PublishedAt}
}

type relatedApplicationDTO struct {
	Application applicationDTO `json:"application"`
	// Peers are the registrar's TLDs that are peers of the application.
	Peers []string `json:"peers"`
}

func newRegistrarResponse(p *interfaces.ExploreRegistrarProfile) registrarResponse {
	out := registrarResponse{
		Registrar: newRegistrarDTO(p.Registrar), MoreTLDs: p.MoreTLDs,
		Names: make([]registrarNameDTO, 0, len(p.Names)), TLDs: make([]registrarTLDDTO, 0, len(p.TLDs)),
		RelatedApplications: make([]relatedApplicationDTO, 0, len(p.Related)),
	}
	for _, n := range p.Names {
		out.Names = append(out.Names, registrarNameDTO{Name: n.Name, Status: n.Status.String(), FirstSeen: n.FirstSeen, LastSeen: n.LastSeen})
	}
	for _, t := range p.TLDs {
		out.TLDs = append(out.TLDs, registrarTLDDTO{
			TLD: t.TLD, Month: t.Month.String(), Domains: t.Domains, Class: string(t.Class), ReportedName: t.ReportedName, Source: newSourceDTO(t.File),
		})
	}
	for _, r := range p.Related {
		out.RelatedApplications = append(out.RelatedApplications, relatedApplicationDTO{Application: newApplicationDTO(r.Application), Peers: append([]string{}, r.Peers...)})
	}
	return out
}

// A comparison.

// comparisonResponse is one of three answers, told apart by status:
// "complete" has the numbers; "month_change_required" has none and names
// the month the selection can be compared for; "unavailable" has none and
// a reason. Only a complete answer carries a count, so a number that was
// never calculated cannot be read as a reported zero.
type comparisonResponse struct {
	Status    string   `json:"status"`
	Selection []string `json:"selection"`
	// Month is the month of the numbers: complete only.
	Month string `json:"month,omitempty"`
	// RequestedMonth is the month asked for, when the answer is not
	// complete and one was asked for.
	RequestedMonth string `json:"requestedMonth,omitempty"`
	// CommonMonth is the latest month every selected TLD has a published
	// report for: month_change_required only.
	CommonMonth string `json:"commonMonth,omitempty"`
	// Reason is why the answer is unavailable: unknown_tld, quarantined,
	// withdrawn, not_yet_published or no_common_month.
	Reason   string        `json:"reason,omitempty"`
	Coverage []coverageDTO `json:"coverage"`

	// Complete only.
	Method string     `json:"method,omitempty"`
	Totals *totalsDTO `json:"totals,omitempty"`
	// Rows are the registrars with at least one domain in a selected TLD,
	// ranked.
	Rows []rowDTO `json:"rows,omitempty"`
	// MoreRows is true when the answer holds only the first rows.
	MoreRows       bool               `json:"moreRows,omitempty"`
	Excluded       []excludedDTO      `json:"excluded,omitempty"`
	Reconciliation *reconciliationDTO `json:"reconciliation,omitempty"`
}

// coverageDTO is one selected TLD: the months it has, and in a complete
// answer the file its numbers came from and its own totals.
type coverageDTO struct {
	TLD string `json:"tld"`
	// Months are the months with a published report, oldest first.
	Months []string `json:"months"`
	Latest string   `json:"latest,omitempty"`
	// State is what is stored for the month asked for, when the answer is
	// not complete: published, quarantined, withdrawn, not_published or
	// unknown_tld.
	State string `json:"state,omitempty"`

	Source               *sourceDTO `json:"source,omitempty"`
	ReportedTotal        *int64     `json:"reportedTotal,omitempty"`
	SponsoredDomains     *int64     `json:"sponsoredDomains,omitempty"`
	SponsoringRegistrars *int       `json:"sponsoringRegistrars,omitempty"`
	ExcludedDomains      *int64     `json:"excludedDomains,omitempty"`
}

type totalsDTO struct {
	SponsoredDomains     int64    `json:"sponsoredDomains"`
	SponsoringRegistrars int      `json:"sponsoringRegistrars"`
	TopFiveShare         shareDTO `json:"topFiveShare"`
	// TopFiveCount is how many registrars the top-five share covers.
	TopFiveCount   int   `json:"topFiveCount"`
	TopFiveDomains int64 `json:"topFiveDomains"`
}

// shareDTO is a share with the two counts it is made of. basisPoints and
// percent are absent, not 0, when the share is unavailable.
type shareDTO struct {
	Available   bool   `json:"available"`
	Numerator   int64  `json:"numerator"`
	Denominator int64  `json:"denominator"`
	BasisPoints *int64 `json:"basisPoints,omitempty"`
	Percent     string `json:"percent,omitempty"`
}

func newShareDTO(s entities.ExploreShare) shareDTO {
	d := shareDTO{Available: s.Available, Numerator: s.Numerator, Denominator: s.Denominator}
	if bp, ok := s.BasisPoints(); ok {
		d.BasisPoints, d.Percent = &bp, s.String()
	}
	return d
}

type rowDTO struct {
	Rank   int    `json:"rank"`
	IANAID int    `json:"ianaId"`
	Name   string `json:"name"`
	// NameBasis is where name comes from: "directory" (the registrar
	// directory had it in the month of the report), "directory_other_time"
	// (the directory's name at the nearest time known) or "reported" (the
	// report's own spelling, for an ID the directory lacks).
	NameBasis    string `json:"nameBasis"`
	ReportedName string `json:"reportedName"`
	// PerTLD is the registrar's count in each selected TLD, by TLD.
	PerTLD       map[string]cellDTO `json:"perTld"`
	Combined     int64              `json:"combined"`
	Share        shareDTO           `json:"share"`
	PeerCoverage peerCoverageDTO    `json:"peerCoverage"`
}

type cellDTO struct {
	Domains int64 `json:"domains"`
	// Reported is false when the TLD's report does not list the registrar:
	// domains is then 0 without the registry having said so.
	Reported bool `json:"reported"`
}

type peerCoverageDTO struct {
	Covered  int    `json:"covered"`
	Selected int    `json:"selected"`
	Label    string `json:"label"`
}

type excludedDTO struct {
	Class   string `json:"class"`
	Domains int64  `json:"domains"`
	Rows    int    `json:"rows"`
}

type reconciliationDTO struct {
	ReportedTotal int64 `json:"reportedTotal"`
	Eligible      int64 `json:"eligible"`
	Excluded      int64 `json:"excluded"`
	Reconciles    bool  `json:"reconciles"`
}

// newComparisonResponse writes an answer. maxRows bounds the rows of a
// complete answer; 0 writes every registrar with at least one domain.
func newComparisonResponse(a *interfaces.ExploreComparisonAnswer, maxRows int) comparisonResponse {
	av := a.Availability
	out := comparisonResponse{Status: string(a.Status), Selection: append([]string{}, av.Selection...), Coverage: make([]coverageDTO, 0, len(av.TLDs))}
	complete := a.Status == interfaces.ExploreAnswerComplete && a.Comparison != nil
	for i, t := range av.TLDs {
		c := coverageDTO{TLD: t.TLD, Months: monthStrings(t.Months)}
		if latest, ok := t.Latest(); ok {
			c.Latest = latest.String()
		}
		if complete {
			if f, ok := a.Files[t.TLD]; ok {
				source := newSourceDTO(f)
				c.Source = &source
			}
			r := a.Comparison.TLDs[i]
			c.ReportedTotal, c.SponsoredDomains, c.SponsoringRegistrars, c.ExcludedDomains = &r.ReportedTotal, &r.SponsoredDomains, &r.SponsoringRegistrars, &r.ExcludedDomains
		} else {
			c.State = string(t.State)
		}
		out.Coverage = append(out.Coverage, c)
	}
	if !complete {
		if av.Requested != nil {
			out.RequestedMonth = av.Requested.String()
		}
		if a.Status == interfaces.ExploreAnswerMonthChange && av.Common != nil {
			out.CommonMonth = av.Common.String()
		}
		out.Reason = string(a.Reason)
		return out
	}

	cmp := a.Comparison
	out.Month, out.Method = cmp.Month.String(), comparisonMethod
	out.Totals = &totalsDTO{
		SponsoredDomains: cmp.SponsoredDomains, SponsoringRegistrars: cmp.SponsoringRegistrars,
		TopFiveShare: newShareDTO(cmp.TopFive.Share), TopFiveCount: cmp.TopFive.Included, TopFiveDomains: cmp.TopFive.Domains,
	}
	out.Rows = []rowDTO{}
	for _, row := range cmp.Rows {
		// A registrar a report lists with no domains is not a row here:
		// the rows are the sponsoring registrars, which totals counts.
		if row.SponsoredDomains <= 0 {
			continue
		}
		if maxRows > 0 && len(out.Rows) >= maxRows {
			out.MoreRows = true
			break
		}
		name := a.Names[row.IANAID]
		if name.Name == "" {
			name = interfaces.ExploreRegistrarName{Name: row.ReportedName, Basis: interfaces.ExploreNameReported}
		}
		d := rowDTO{
			Rank: row.Rank, IANAID: row.IANAID, Name: name.Name, NameBasis: string(name.Basis), ReportedName: row.ReportedName,
			PerTLD: make(map[string]cellDTO, len(row.PerTLD)), Combined: row.SponsoredDomains, Share: newShareDTO(row.Share),
			PeerCoverage: peerCoverageDTO{Covered: row.PeerCoverage.Covered, Selected: row.PeerCoverage.Selected, Label: row.PeerCoverage.String()},
		}
		for i, cell := range row.PerTLD {
			d.PerTLD[cmp.Selection[i]] = cellDTO{Domains: cell.Domains, Reported: cell.Reported}
		}
		out.Rows = append(out.Rows, d)
	}
	out.Excluded = make([]excludedDTO, 0, len(cmp.Excluded))
	for _, e := range cmp.Excluded {
		out.Excluded = append(out.Excluded, excludedDTO{Class: string(e.Class), Domains: e.Domains, Rows: e.Rows})
	}
	out.Reconciliation = &reconciliationDTO{
		ReportedTotal: cmp.Reconciliation.ReportedTotal, Eligible: cmp.Reconciliation.EligibleDomains,
		Excluded: cmp.Reconciliation.ExcludedDomains, Reconciles: cmp.Reconciliation.Reconciles,
	}
	return out
}

// errorResponse is every answer that is not a 200.
type errorResponse struct {
	Error errorDTO `json:"error"`
}

type errorDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
