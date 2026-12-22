package postgres

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ExploreRepository is the Postgres repositories.ExploreRepository: the
// reads of Explore's public service (ADR 0029). It writes nothing and
// reads reference tables only, so the role it runs under needs SELECT on
// those and nothing else.
type ExploreRepository struct{ db *gorm.DB }

// NewExploreRepository returns the repository on db.
func NewExploreRepository(db *gorm.DB) *ExploreRepository { return &ExploreRepository{db: db} }

// WithoutStatementLog returns db with its statement log off. GORM's own
// logger prints a failed statement, a slow one and every "record not
// found" with the values it was given, and one of those values can be what
// a visitor typed into Explore's search (ADR 0029: it is logged nowhere).
// The public binary opens its database through this, so that the rule
// holds for every repository it reads through and not only for the ones
// written with it in mind. A failure still reaches the request's own log,
// which says which route failed.
func WithoutStatementLog(db *gorm.DB) *gorm.DB {
	return db.Session(&gorm.Session{Logger: logger.Discard})
}

// quiet is the handle for a query that carries what a visitor typed. GORM's
// default logger prints a slow or failed statement with its values filled
// in, which would put a search in the process's output; a search is never
// logged (ADR 0029).
func (r *ExploreRepository) quiet(ctx context.Context) *gorm.DB {
	return dbFrom(ctx, r.db).Session(&gorm.Session{Logger: logger.Discard})
}

// exploreSearchable selects the applications a search finds: the SQL form
// of entities.GTLDApplication.ExploreSearchable.
func exploreSearchable(db *gorm.DB) *gorm.DB {
	return db.Where("lower(status) <> ? AND lower(COALESCE(application_type, '')) <> ?",
		strings.ToLower(entities.GTLDApplicationStatusDeactivated), strings.ToLower(entities.GTLDApplicationTypeReplacement))
}

// likeEscaper makes a text literal inside a LIKE pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// nameMatch restricts a query to rows in which one of the columns holds
// text, and orders it: rows in which a column starts with text first, then
// by the order column. Columns are names from this file, never input.
func nameMatch(db *gorm.DB, text, order string, columns ...string) *gorm.DB {
	text = likeEscaper.Replace(strings.ToLower(text))
	holds, starts := make([]string, 0, len(columns)), make([]string, 0, len(columns))
	var holdArgs, startArgs []any
	for _, column := range columns {
		holds = append(holds, "lower("+column+`) LIKE ? ESCAPE '\'`)
		starts = append(starts, "lower("+column+`) LIKE ? ESCAPE '\'`)
		holdArgs = append(holdArgs, "%"+text+"%")
		startArgs = append(startArgs, text+"%")
	}
	return db.Where("("+strings.Join(holds, " OR ")+")", holdArgs...).
		Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL:  "CASE WHEN " + strings.Join(starts, " OR ") + " THEN 0 ELSE 1 END, " + order,
			Vars: startArgs,
		}})
}

// GetApplication returns the application with this ID, nil when not stored.
func (r *ExploreRepository) GetApplication(ctx context.Context, applicationID string) (*entities.GTLDApplication, error) {
	var recs []ReferenceGTLDApplicationRecord
	if err := r.quiet(ctx).Where("application_id = ?", applicationID).Limit(1).Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("read a gTLD application: %w", err)
	}
	if len(recs) == 0 {
		return nil, nil
	}
	a := recs[0].toEntity()
	return &a, nil
}

// ListApplicationsByIDs returns the stored applications with these IDs.
func (r *ExploreRepository) ListApplicationsByIDs(ctx context.Context, applicationIDs []string) ([]entities.GTLDApplication, error) {
	if len(applicationIDs) == 0 {
		return []entities.GTLDApplication{}, nil
	}
	var recs []ReferenceGTLDApplicationRecord
	if err := dbFrom(ctx, r.db).Where("application_id IN ?", applicationIDs).Order("application_id").Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("read gTLD applications: %w", err)
	}
	return applicationEntities(recs), nil
}

func applicationEntities(recs []ReferenceGTLDApplicationRecord) []entities.GTLDApplication {
	out := make([]entities.GTLDApplication, 0, len(recs))
	for _, rec := range recs {
		out = append(out, rec.toEntity())
	}
	return out
}

func contractEntities(recs []ReferenceGTLDContractRecord) []entities.GTLDContract {
	out := make([]entities.GTLDContract, 0, len(recs))
	for _, rec := range recs {
		out = append(out, rec.toEntity())
	}
	return out
}

// SearchApplications matches the applied-for string of searchable
// applications.
func (r *ExploreRepository) SearchApplications(ctx context.Context, text string, limit int) ([]entities.GTLDApplication, error) {
	var recs []ReferenceGTLDApplicationRecord
	q := nameMatch(exploreSearchable(r.quiet(ctx)), text, "name, application_id", "name", "u_label")
	if err := q.Limit(limit).Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("search the gTLD applications: %w", err)
	}
	return applicationEntities(recs), nil
}

// SearchApplicants matches the applicant names of searchable applications.
func (r *ExploreRepository) SearchApplicants(ctx context.Context, text string, limit int) ([]string, error) {
	names := []string{}
	q := nameMatch(exploreSearchable(r.quiet(ctx)).Model(&ReferenceGTLDApplicationRecord{}), text, "applicant", "applicant")
	// Grouped, not DISTINCT: the order is by an expression, which a
	// SELECT DISTINCT may only order by when it selects it.
	if err := q.Group("applicant").Limit(limit).Pluck("applicant", &names).Error; err != nil {
		return nil, fmt.Errorf("search the gTLD applicants: %w", err)
	}
	return names, nil
}

// SearchContracts matches the names of the gTLDs in ICANN's list.
func (r *ExploreRepository) SearchContracts(ctx context.Context, text string, limit int) ([]entities.GTLDContract, error) {
	var recs []ReferenceGTLDContractRecord
	if err := nameMatch(r.quiet(ctx), text, "name", "name", "u_label").Limit(limit).Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("search the gTLDs: %w", err)
	}
	return contractEntities(recs), nil
}

// SearchOperators matches the registry operator names in ICANN's list.
func (r *ExploreRepository) SearchOperators(ctx context.Context, text string, limit int) ([]string, error) {
	names := []string{}
	q := nameMatch(r.quiet(ctx).Model(&ReferenceGTLDContractRecord{}).Where("registry_operator <> ''"), text, "registry_operator", "registry_operator")
	if err := q.Group("registry_operator").Limit(limit).Pluck("registry_operator", &names).Error; err != nil {
		return nil, fmt.Errorf("search the registry operators: %w", err)
	}
	return names, nil
}

// SearchRegistrars matches the names in the registrar directory.
func (r *ExploreRepository) SearchRegistrars(ctx context.Context, text string, limit int) ([]*entities.IANARegistrar, error) {
	var recs []IANARegistrar
	if err := nameMatch(r.quiet(ctx), text, "name, gur_id", "name").Limit(limit).Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("search the registrar directory: %w", err)
	}
	return registrarEntities(recs), nil
}

func registrarEntities(recs []IANARegistrar) []*entities.IANARegistrar {
	out := make([]*entities.IANARegistrar, 0, len(recs))
	for _, rec := range recs {
		out = append(out, &entities.IANARegistrar{
			GurID: rec.GurID, Name: rec.Name, Status: entities.IANARegistrarStatus(rec.Status), RdapURL: rec.RdapURL, CreatedAt: rec.CreatedAt,
		})
	}
	return out
}

// OrganisationNames returns every applicant and registry operator name.
func (r *ExploreRepository) OrganisationNames(ctx context.Context) (applicants, operators []string, err error) {
	applicants, operators = []string{}, []string{}
	err = exploreSearchable(dbFrom(ctx, r.db)).Model(&ReferenceGTLDApplicationRecord{}).
		Distinct("applicant").Order("applicant").Pluck("applicant", &applicants).Error
	if err != nil {
		return nil, nil, fmt.Errorf("read the gTLD applicants: %w", err)
	}
	err = dbFrom(ctx, r.db).Model(&ReferenceGTLDContractRecord{}).Where("registry_operator <> ''").
		Distinct("registry_operator").Order("registry_operator").Pluck("registry_operator", &operators).Error
	if err != nil {
		return nil, nil, fmt.Errorf("read the registry operators: %w", err)
	}
	return applicants, operators, nil
}

// ListApplicationsByApplicant returns an applicant's searchable
// applications.
func (r *ExploreRepository) ListApplicationsByApplicant(ctx context.Context, applicant string, limit int) ([]entities.GTLDApplication, error) {
	var recs []ReferenceGTLDApplicationRecord
	err := exploreSearchable(dbFrom(ctx, r.db)).Where("applicant = ?", applicant).Order("name, application_id").Limit(limit).Find(&recs).Error
	if err != nil {
		return nil, fmt.Errorf("read an applicant's gTLD applications: %w", err)
	}
	return applicationEntities(recs), nil
}

// ListContractsByOperator returns a registry operator's gTLDs.
func (r *ExploreRepository) ListContractsByOperator(ctx context.Context, operator string, limit int) ([]entities.GTLDContract, error) {
	var recs []ReferenceGTLDContractRecord
	if err := dbFrom(ctx, r.db).Where("registry_operator = ?", operator).Order("name").Limit(limit).Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("read a registry operator's gTLDs: %w", err)
	}
	return contractEntities(recs), nil
}

// ListRegistrarsByIDs returns the directory's entries for these IANA IDs.
func (r *ExploreRepository) ListRegistrarsByIDs(ctx context.Context, ianaIDs []int) ([]*entities.IANARegistrar, error) {
	if len(ianaIDs) == 0 {
		return []*entities.IANARegistrar{}, nil
	}
	var recs []IANARegistrar
	if err := dbFrom(ctx, r.db).Where("gur_id IN ?", ianaIDs).Order("gur_id").Find(&recs).Error; err != nil {
		return nil, fmt.Errorf("read the registrar directory: %w", err)
	}
	return registrarEntities(recs), nil
}

// exploreRegistrarTLDRow is a published file with the one row of it that
// is the registrar's.
type exploreRegistrarTLDRow struct {
	RegistryReportFileRecord
	ReportedName string
	TotalDomains int64
	RowClass     string
}

// ListRegistrarTLDs returns the registrar's row in the latest published
// transactions report of each TLD that gives it at least one domain.
func (r *ExploreRepository) ListRegistrarTLDs(ctx context.Context, ianaID int, limit int) ([]entities.ExploreRegistrarTLD, error) {
	published, kind := string(entities.RegistryReportFilePublished), entities.RegistryReportKindTransactions
	var rows []exploreRegistrarTLDRow
	err := dbFrom(ctx, r.db).Table("reference_registry_report_files AS f").
		Select("f.*, x.reported_name, x.total_domains, x.row_class").
		Joins("JOIN reference_registrar_month_facts AS x ON x.file_id = f.id").
		Where("f.state = ? AND f.kind = ? AND x.iana_id = ? AND x.total_domains > 0", published, kind, ianaID).
		// YYYY-MM sorts as text the way it sorts as a month.
		Where("f.report_month = (SELECT MAX(g.report_month) FROM reference_registry_report_files AS g WHERE g.tld = f.tld AND g.kind = f.kind AND g.state = ?)", published).
		Order("x.total_domains DESC, f.tld").Limit(limit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read a registrar's rows in the published registry reports: %w", err)
	}
	out := make([]entities.ExploreRegistrarTLD, 0, len(rows))
	for _, row := range rows {
		file, err := row.toEntity()
		if err != nil {
			return nil, err
		}
		out = append(out, entities.ExploreRegistrarTLD{
			TLD: file.TLD, Month: file.Month, ReportedName: row.ReportedName, Domains: row.TotalDomains,
			Class: entities.RegistryReportRowClass(row.RowClass), File: file,
		})
	}
	return out, nil
}

// ListApprovedPeerLinksByPeers returns the approved links to these peers.
func (r *ExploreRepository) ListApprovedPeerLinksByPeers(ctx context.Context, peers []string, limit int) ([]entities.PeerLink, error) {
	if len(peers) == 0 {
		return []entities.PeerLink{}, nil
	}
	var recs []PeerLinkRecord
	err := dbFrom(ctx, r.db).Where("peer_tld IN ? AND review_state = ?", peers, string(entities.PeerLinkApproved)).
		Order("subject_kind, subject_id, peer_tld").Limit(limit).Find(&recs).Error
	if err != nil {
		return nil, fmt.Errorf("read the peer links to a registrar's TLDs: %w", err)
	}
	out := make([]entities.PeerLink, 0, len(recs))
	for _, rec := range recs {
		link, err := rec.toEntity()
		if err != nil {
			return nil, err
		}
		out = append(out, link)
	}
	return out, nil
}
