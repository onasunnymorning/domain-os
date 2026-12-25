package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// DomainTransferRecord is one transfer request of a domain
// (entities.DomainTransfer). A domain's transfers are kept after it is
// purged, like its events.
type DomainTransferRecord struct {
	ID             int64     `gorm:"primaryKey"`
	DomainRoID     int64     `gorm:"not null;index:idx_domain_transfers_domain,priority:1"`
	DomainName     string    `gorm:"not null"`
	Status         string    `gorm:"not null;index:idx_domain_transfers_pending,priority:1"`
	RequestingClID string    `gorm:"not null"`
	RequestedAt    time.Time `gorm:"not null"`
	LosingClID     string    `gorm:"not null"`
	ActingClID     string    `gorm:"not null"`
	ActionDate     time.Time `gorm:"not null;index:idx_domain_transfers_pending,priority:2"`
	Years          int       `gorm:"not null"`
	ExpiryDate     *time.Time
}

// TableName pins the table name.
func (DomainTransferRecord) TableName() string { return "domain_transfers" }

// PollMessageRecord is a message in a registrar's queue
// (entities.PollMessage), with the transfer it is about as it stood then.
type PollMessageRecord struct {
	ID        int64     `gorm:"primaryKey"`
	ClID      string    `gorm:"not null;index:idx_poll_messages_queue,priority:1"`
	CreatedAt time.Time `gorm:"not null"`
	Message   string    `gorm:"not null"`
	// The transfer, as <domain:trnData> shows it.
	TransferID     *int64 `gorm:"index"`
	DomainRoID     *int64
	DomainName     string
	TrStatus       string
	RequestingClID string
	RequestedAt    *time.Time
	LosingClID     string
	ActingClID     string
	ActionDate     *time.Time
	Years          int
	ExpiryDate     *time.Time
	// The launch application, as <launch:infData> shows it (ADR 0024 §3):
	// its ID, name (DomainName above), phase and status as they stood. A
	// message is about a transfer or an application, never both.
	ApplicationID *int64 `gorm:"index"`
	AppPhaseName  string `gorm:"size:16"`
	AppPhaseMode  string `gorm:"size:16"`
	AppStatus     string `gorm:"size:24"`
}

// TableName pins the table name.
func (PollMessageRecord) TableName() string { return "poll_messages" }

// DomainTransferRepository is the Postgres DomainTransferRepository and
// PollMessageRepository (pkg/domain/repositories).
type DomainTransferRepository struct {
	db         *gorm.DB
	repository entities.RepositoryID
}

// NewDomainTransferRepository returns the repository. repository is the
// installation's ROID repository ID (ADR 0017).
func NewDomainTransferRepository(db *gorm.DB, repository entities.RepositoryID) *DomainTransferRepository {
	return &DomainTransferRepository{db: db, repository: repository}
}

// RequestTransfer implements repositories.DomainTransferRepository.
func (r *DomainTransferRepository) RequestTransfer(ctx context.Context, d *entities.Domain, t *entities.DomainTransfer, msgs []*entities.PollMessage) (*entities.Domain, error) {
	dbDomain := ToDBDomain(d)
	stored := &Domain{}
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := updateDomainRowIfAt(tx, dbDomain, d.UpdatedAt); err != nil {
			return err
		}
		rec := toTransferRecord(t)
		if err := tx.Create(rec).Error; err != nil {
			return err
		}
		t.ID = rec.ID
		if err := queueMessages(tx, msgs, t.ID); err != nil {
			return err
		}
		return tx.Preload("Hosts").Preload("DSRecords", orderDS).First(stored, dbDomain.RoID).Error
	})
	if err != nil {
		return nil, r.notWritten(ctx, dbDomain.RoID, err)
	}
	return ToDomain(stored, r.repository), nil
}

// ResolveTransfer implements repositories.DomainTransferRepository. Locks
// are taken in the order the other domain and host writes take them: the
// domain's row, then hosts in ROID order.
func (r *DomainTransferRepository) ResolveTransfer(ctx context.Context, res *entities.TransferResolution) (*entities.Domain, error) {
	d, t := res.Domain, res.Transfer
	dbDomain := ToDBDomain(d)
	stored := &Domain{}
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		// Before the domain's row, which refers to them.
		if t.Status.IsApproved() {
			if err := r.copyTransferContacts(tx, res.GainingContacts, t); err != nil {
				return err
			}
		}
		if err := updateDomainRowIfAtFrom(tx, dbDomain, d.UpdatedAt, t.LosingClID.String()); err != nil {
			return err
		}
		rec := toTransferRecord(t)
		if err := written(tx.Model(&DomainTransferRecord{}).
			Where("id = ? AND status = ?", t.ID, string(entities.TransferStatusPending)).
			Select("status", "acting_cl_id", "action_date", "expiry_date").
			Updates(rec)); err != nil {
			return err
		}
		if t.Status.IsApproved() {
			stripped, err := moveHostsWithDomain(tx, dbDomain, t, d.Hosts, res.GainingHosts)
			if err != nil {
				return err
			}
			// The losing registrar is told which of its hosts lost their
			// addresses: known only now, from the hosts as this
			// transaction found them.
			entities.AddTransferHostNote(res.Messages, t, stripped)
		}
		if err := queueMessages(tx, res.Messages, t.ID); err != nil {
			return err
		}
		return tx.Preload("Hosts").Preload("DSRecords", orderDS).First(stored, dbDomain.RoID).Error
	})
	if err != nil {
		return nil, r.notWritten(ctx, dbDomain.RoID, err)
	}
	return ToDomain(stored, r.repository), nil
}

// ContactSponsors implements repositories.DomainTransferRepository.
func (r *DomainTransferRepository) ContactSponsors(ctx context.Context, ids []entities.ClIDType) (map[entities.ClIDType]entities.ClIDType, error) {
	out := map[entities.ClIDType]entities.ClIDType{}
	if len(ids) == 0 {
		return out, nil
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = id.String()
	}
	var rows []struct{ ID, ClID string }
	if err := dbFrom(ctx, r.db).Model(&Contact{}).Select("id", "cl_id").Where("id IN ?", names).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[entities.ClIDType(row.ID)] = entities.ClIDType(row.ClID)
	}
	return out, nil
}

// copyTransferContacts writes the gaining registrar's copy of each contact
// an approval copies, made by entities.Contact.TransferCopy from the source
// as it is stored now. The source is read and not locked: the copy is of
// the contact as the approval found it, and a later update of the source is
// the losing registrar's own business. A source deleted since the approval
// was planned, or a copy whose ID a contact already has, leaves the approval
// unwritten, to be planned again: the plan then finds the source gone and
// clears its role, or mints another ID.
func (r *DomainTransferRepository) copyTransferContacts(tx *gorm.DB, copies []entities.TransferContact, t *entities.DomainTransfer) error {
	for _, tc := range copies {
		source := &Contact{}
		if err := tx.Where("id = ?", tc.From.String()).First(source).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errNotWritten
			}
			return err
		}
		made := FromDBContact(source, r.repository).TransferCopy(tc, t.RequestingClID, t.ActionDate)
		// In a savepoint: a unique violation would otherwise abort the
		// transaction before it is turned into a write to plan again.
		err := tx.Transaction(func(sp *gorm.DB) error { return sp.Create(ToDBContact(made)).Error })
		if isUniqueViolation(err) {
			return errNotWritten
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// transferHostRef is a host row as an approval reads it.
type transferHostRef struct {
	RoID int64
	Name string
	ClID string
}

// transferHosts is the host rows an approval is decided from: the domain's
// nameservers, the losing registrar's hosts at or under the domain (RFC
// 5732 §1.1: the domain itself, or any name below it), and the gaining
// registrar's hosts of any of those names. Each in ROID order.
type transferHosts struct {
	links, under, held []transferHostRef
}

func readTransferHosts(tx *gorm.DB, dbDomain *Domain, losing, gaining string) (*transferHosts, error) {
	th := &transferHosts{}
	if err := tx.Raw(`SELECT h.ro_id, h.name, h.cl_id FROM domain_hosts dh JOIN hosts h ON h.ro_id = dh.host_ro_id
		WHERE dh.domain_ro_id = ? ORDER BY h.ro_id`, dbDomain.RoID).Scan(&th.links).Error; err != nil {
		return nil, err
	}
	if err := tx.Raw(`SELECT h.ro_id, h.name, h.cl_id FROM hosts h WHERE h.cl_id = ? AND (h.name = ? OR `+hostUnderDomainSQL+`)
		ORDER BY h.ro_id`, losing, dbDomain.Name, dbDomain.Name).Scan(&th.under).Error; err != nil {
		return nil, err
	}
	names := make([]string, 0, len(th.links)+len(th.under))
	for _, h := range slices.Concat(th.links, th.under) {
		names = append(names, h.Name)
	}
	if len(names) > 0 {
		if err := tx.Raw("SELECT ro_id, name, cl_id FROM hosts WHERE cl_id = ? AND name IN ? ORDER BY ro_id", gaining, names).Scan(&th.held).Error; err != nil {
			return nil, err
		}
	}
	return th, nil
}

// ids is the ROIDs of every row read, each once. A domain can have any
// number of hosts under it, so they are collected in one pass.
func (th *transferHosts) ids() []int64 {
	rows := slices.Concat(th.links, th.under, th.held)
	seen := make(map[int64]bool, len(rows))
	all := make([]int64, 0, len(rows))
	for _, h := range rows {
		if !seen[h.RoID] {
			seen[h.RoID] = true
			all = append(all, h.RoID)
		}
	}
	return all
}

func (th *transferHosts) equal(o *transferHosts) bool {
	return slices.Equal(th.links, o.links) && slices.Equal(th.under, o.under) && slices.Equal(th.held, o.held)
}

// moveHostsWithDomain makes the domain's nameservers the gaining
// registrar's host objects on an approved transfer: it reads the hosts
// concerned, has entities.PlanTransferHosts decide, and writes what it
// decided. snapshot is the domain's nameservers as the approval was planned
// from them, and gainingHosts the hosts to create from
// (entities.TransferResolution).
//
// The domain's row is locked already, so its links cannot change, and no
// host can be placed under it (host writes that place a host under a domain
// lock its row first). Every host read is then locked in one statement, in
// ROID order, as the other domain and host writes lock them, so two
// approvals, or an approval and an update, cannot deadlock; and read again,
// since a host can be renamed, deleted or linked by another domain until it
// is locked. A nameserver renamed or replaced since the approval was
// planned, a host changed between the read and the lock, a gaining
// registrar's host created meanwhile, or a host to create that the plan
// brought no entry for, is errNotWritten: the transfer is read and planned
// again.
//
// It returns the hosts the losing registrar still holds that it took
// addresses from, for the losing registrar's poll message
// (entities.AddTransferHostNote).
func moveHostsWithDomain(tx *gorm.DB, dbDomain *Domain, t *entities.DomainTransfer, snapshot, gainingHosts []*entities.Host) ([]entities.DomainName, error) {
	losing, gaining := t.LosingClID.String(), t.RequestingClID.String()
	now := dbDomain.UpdatedAt

	th, err := readTransferHosts(tx, dbDomain, losing, gaining)
	if err != nil {
		return nil, err
	}
	// The links must be the nameservers the plan was made from.
	planned := map[int64]string{}
	for _, h := range snapshot {
		id, err := h.RoID.Int64()
		if err != nil {
			return nil, err
		}
		planned[id] = h.Name.String()
	}
	if len(th.links) != len(planned) {
		return nil, errNotWritten
	}
	for _, l := range th.links {
		if name, ok := planned[l.RoID]; !ok || name != l.Name {
			return nil, errNotWritten
		}
	}

	// Lock them all, in ROID order, and read them again.
	all := th.ids()
	if len(all) > 0 {
		var locked []int64
		if err := tx.Raw("SELECT ro_id FROM hosts WHERE ro_id IN ? ORDER BY ro_id FOR UPDATE", all).Scan(&locked).Error; err != nil {
			return nil, err
		}
		if len(locked) != len(all) {
			return nil, errNotWritten // one was deleted since it was read
		}
		again, err := readTransferHosts(tx, dbDomain, losing, gaining)
		if err != nil {
			return nil, err
		}
		if !th.equal(again) {
			return nil, errNotWritten
		}
	}

	// The losing registrar's hosts under the domain that another domain
	// uses: read under the lock, which a domain update takes to link one.
	usedElsewhere := map[int64]bool{}
	underByName := map[string]int64{}
	if len(th.under) > 0 {
		ids := make([]int64, len(th.under))
		for i, h := range th.under {
			ids[i] = h.RoID
			underByName[h.Name] = h.RoID
		}
		var used []int64
		if err := tx.Raw("SELECT DISTINCT host_ro_id FROM domain_hosts WHERE host_ro_id IN ? AND domain_ro_id <> ?", ids, dbDomain.RoID).Scan(&used).Error; err != nil {
			return nil, err
		}
		for _, id := range used {
			usedElsewhere[id] = true
		}
	}
	heldByName := map[string]int64{}
	for _, h := range th.held {
		heldByName[h.Name] = h.RoID
	}

	// One state per name: the nameservers, then the losing registrar's
	// other hosts under the domain.
	linkByName := map[string]transferHostRef{}
	var states []entities.TransferHostState
	state := func(name string) entities.TransferHostState {
		under, losingHolds := underByName[name]
		_, gainingHolds := heldByName[name]
		return entities.TransferHostState{
			Name:          entities.DomainName(name),
			NameserverOf:  entities.ClIDType(linkByName[name].ClID),
			LosingHolds:   losingHolds,
			UsedElsewhere: usedElsewhere[under],
			GainingHolds:  gainingHolds,
		}
	}
	// Two links of one name are not something EPP makes, but nothing in
	// the schema refuses them: the name is then planned from a link that is
	// not the gaining registrar's, and re-linking removes them all.
	var linkNames []string
	for _, l := range th.links {
		if seen, ok := linkByName[l.Name]; !ok {
			linkNames = append(linkNames, l.Name)
			linkByName[l.Name] = l
		} else if seen.ClID == gaining {
			linkByName[l.Name] = l
		}
	}
	for _, name := range linkNames {
		states = append(states, state(name))
	}
	for _, h := range th.under {
		if _, isLink := linkByName[h.Name]; !isLink {
			states = append(states, state(h.Name))
		}
	}

	templates := map[string]*entities.Host{}
	for _, h := range gainingHosts {
		templates[h.Name.String()] = h
	}
	// The hosts that move change sponsor in one statement, before any step
	// is written: there can be as many as the domain has hosts under it.
	steps := entities.PlanTransferHosts(t, states)
	var moved []int64
	for _, step := range steps {
		if step.Source == entities.TransferHostMoved {
			moved = append(moved, underByName[step.Name.String()])
		}
	}
	if len(moved) > 0 {
		if err := tx.Exec("UPDATE hosts SET cl_id = ?, up_rr = ?, updated_at = ? WHERE ro_id IN ?", gaining, gaining, now, moved).Error; err != nil {
			if isUniqueViolation(err) {
				return nil, errNotWritten // the gaining registrar got a host of that name meanwhile
			}
			return nil, err
		}
	}
	affected := all
	var stripped []entities.DomainName
	for _, step := range steps {
		name := step.Name.String()
		var target int64
		switch step.Source {
		case entities.TransferHostKept:
			target = heldByName[name]
		case entities.TransferHostMoved:
			target = underByName[name] // moved above
		case entities.TransferHostCreated:
			template, ok := templates[name]
			if !ok {
				return nil, errNotWritten // a host the plan was not made for
			}
			h := *template
			h.ClID, h.CrRr, h.UpRr = t.RequestingClID, t.RequestingClID, ""
			h.CreatedAt, h.UpdatedAt = now, now
			h.Addresses = nil
			row := ToDBHost(&h)
			if err := tx.Create(row).Error; err != nil {
				if isUniqueViolation(err) {
					return nil, errNotWritten // the gaining registrar created it meanwhile
				}
				return nil, err
			}
			target = row.RoID
		default:
			return nil, fmt.Errorf("transfer of %s: host %s: unknown source %q", dbDomain.Name, name, step.Source)
		}
		if step.TakeAddresses {
			// The glue goes with the domain: to the gaining registrar's
			// host, in place of anything it held, and off the losing
			// registrar's.
			if err := tx.Exec("DELETE FROM host_addresses WHERE host_ro_id = ?", target).Error; err != nil {
				return nil, err
			}
			taken := tx.Exec("UPDATE host_addresses SET host_ro_id = ? WHERE host_ro_id = ?", target, underByName[name])
			if taken.Error != nil {
				return nil, taken.Error
			}
			if taken.RowsAffected > 0 {
				stripped = append(stripped, step.Name)
			}
		}
		if step.Relink {
			if err := tx.Exec(`DELETE FROM domain_hosts WHERE domain_ro_id = ? AND host_ro_id <> ?
				AND host_ro_id IN (SELECT ro_id FROM hosts WHERE name = ?)`, dbDomain.RoID, target, name).Error; err != nil {
				return nil, err
			}
			if err := tx.Exec("INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (?, ?) ON CONFLICT DO NOTHING", dbDomain.RoID, target).Error; err != nil {
				return nil, err
			}
		}
		if step.Source == entities.TransferHostCreated {
			affected = append(affected, target) // new, so in no list yet
		}
	}
	return stripped, recomputeHostLinks(tx, affected, now)
}

// queueMessages inserts msgs, about transfer id.
func queueMessages(tx *gorm.DB, msgs []*entities.PollMessage, transferID int64) error {
	for _, m := range msgs {
		if m.Transfer != nil {
			m.Transfer.ID = transferID
		}
		rec := toPollRecord(m)
		if err := tx.Create(rec).Error; err != nil {
			return err
		}
		m.ID = rec.ID
	}
	return nil
}

// notWritten turns a conditional write's errNotWritten into
// ErrDomainChanged, or ErrDomainNotFound if the domain is gone.
func (r *DomainTransferRepository) notWritten(ctx context.Context, roid int64, err error) error {
	return (&DomainRepository{db: r.db, repository: r.repository}).notWritten(ctx, roid, err)
}

// LatestTransfer implements repositories.DomainTransferRepository.
func (r *DomainTransferRepository) LatestTransfer(ctx context.Context, roid entities.RoidType) (*entities.DomainTransfer, error) {
	id, err := roid.Int64()
	if err != nil {
		return nil, err
	}
	var rec DomainTransferRecord
	err = dbFrom(ctx, r.db).Where("domain_ro_id = ?", id).Order("id DESC").First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, entities.ErrTransferNotPending
	}
	if err != nil {
		return nil, err
	}
	return r.fromTransferRecord(&rec), nil
}

// ListDueTransfers implements repositories.DomainTransferRepository. It
// reads idx_domain_transfers_pending (status, action_date). A transfer of a
// domain since deleted stays pending in the history and is left out.
func (r *DomainTransferRepository) ListDueTransfers(ctx context.Context, dueBy, afterDate time.Time, afterID int64, limit int) ([]*entities.DomainTransfer, error) {
	var recs []DomainTransferRecord
	if err := dbFrom(ctx, r.db).
		Where("status = ? AND action_date <= ?", string(entities.TransferStatusPending), dueBy).
		Where("(action_date, id) > (?, ?)", afterDate, afterID).
		Where("EXISTS (SELECT 1 FROM domains d WHERE d.ro_id = domain_transfers.domain_ro_id)").
		Order("action_date, id").Limit(limit).Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]*entities.DomainTransfer, len(recs))
	for i := range recs {
		out[i] = r.fromTransferRecord(&recs[i])
	}
	return out, nil
}

// OldestPollMessage implements repositories.PollMessageRepository.
func (r *DomainTransferRepository) OldestPollMessage(ctx context.Context, clid entities.ClIDType) (*entities.PollMessage, int64, error) {
	q := dbFrom(ctx, r.db).Model(&PollMessageRecord{}).Where("cl_id = ?", clid.String())
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return nil, 0, err
	}
	if n == 0 {
		return nil, 0, nil
	}
	var rec PollMessageRecord
	if err := dbFrom(ctx, r.db).Where("cl_id = ?", clid.String()).Order("id").First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, nil // acknowledged since it was counted
		}
		return nil, 0, err
	}
	return r.fromPollRecord(&rec), n, nil
}

// AckPollMessage implements repositories.PollMessageRepository.
func (r *DomainTransferRepository) AckPollMessage(ctx context.Context, clid entities.ClIDType, id int64) (int64, error) {
	var n int64
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ? AND cl_id = ?", id, clid.String()).Delete(&PollMessageRecord{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return entities.ErrPollMessageNotFound
		}
		return tx.Model(&PollMessageRecord{}).Where("cl_id = ?", clid.String()).Count(&n).Error
	})
	return n, err
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func toTransferRecord(t *entities.DomainTransfer) *DomainTransferRecord {
	roid, _ := t.DomainRoID.Int64()
	return &DomainTransferRecord{
		ID: t.ID, DomainRoID: roid, DomainName: t.DomainName.String(), Status: string(t.Status),
		RequestingClID: t.RequestingClID.String(), RequestedAt: t.RequestedAt, LosingClID: t.LosingClID.String(),
		ActingClID: t.ActingClID.String(), ActionDate: t.ActionDate, Years: t.Years, ExpiryDate: timePtr(t.ExpiryDate),
	}
}

func (r *DomainTransferRepository) fromTransferRecord(rec *DomainTransferRecord) *entities.DomainTransfer {
	roid, _ := entities.NewRoidType(rec.DomainRoID, entities.RoidTypeDomain, r.repository)
	return &entities.DomainTransfer{
		ID: rec.ID, DomainRoID: roid, DomainName: entities.DomainName(rec.DomainName), Status: entities.TransferStatus(rec.Status),
		RequestingClID: entities.ClIDType(rec.RequestingClID), RequestedAt: rec.RequestedAt, LosingClID: entities.ClIDType(rec.LosingClID),
		ActingClID: entities.ClIDType(rec.ActingClID), ActionDate: rec.ActionDate, Years: rec.Years, ExpiryDate: timeOf(rec.ExpiryDate),
	}
}

func toPollRecord(m *entities.PollMessage) *PollMessageRecord {
	rec := &PollMessageRecord{ClID: m.ClID.String(), CreatedAt: m.CreatedAt, Message: m.Message}
	if t := m.Transfer; t != nil {
		roid, _ := t.DomainRoID.Int64()
		id := t.ID
		rec.TransferID, rec.DomainRoID = &id, &roid
		rec.DomainName, rec.TrStatus = t.DomainName.String(), string(t.Status)
		rec.RequestingClID, rec.RequestedAt = t.RequestingClID.String(), timePtr(t.RequestedAt)
		rec.LosingClID, rec.ActingClID, rec.ActionDate = t.LosingClID.String(), t.ActingClID.String(), timePtr(t.ActionDate)
		rec.Years, rec.ExpiryDate = t.Years, timePtr(t.ExpiryDate)
	}
	if a := m.Application; a != nil {
		id, _ := a.ID.Int64()
		rec.ApplicationID, rec.DomainName = &id, a.Name.String()
		rec.AppPhaseName, rec.AppPhaseMode, rec.AppStatus = a.PhaseName.String(), string(a.PhaseMode), string(a.Status)
	}
	return rec
}

func (r *DomainTransferRepository) fromPollRecord(rec *PollMessageRecord) *entities.PollMessage {
	m := &entities.PollMessage{ID: rec.ID, ClID: entities.ClIDType(rec.ClID), CreatedAt: rec.CreatedAt, Message: rec.Message}
	if rec.TransferID != nil {
		var roid entities.RoidType
		if rec.DomainRoID != nil {
			roid, _ = entities.NewRoidType(*rec.DomainRoID, entities.RoidTypeDomain, r.repository)
		}
		m.Transfer = &entities.DomainTransfer{
			ID: *rec.TransferID, DomainRoID: roid, DomainName: entities.DomainName(rec.DomainName), Status: entities.TransferStatus(rec.TrStatus),
			RequestingClID: entities.ClIDType(rec.RequestingClID), RequestedAt: timeOf(rec.RequestedAt), LosingClID: entities.ClIDType(rec.LosingClID),
			ActingClID: entities.ClIDType(rec.ActingClID), ActionDate: timeOf(rec.ActionDate), Years: rec.Years, ExpiryDate: timeOf(rec.ExpiryDate),
		}
	}
	if rec.ApplicationID != nil {
		id, _ := entities.NewRoidType(*rec.ApplicationID, entities.RoidTypeApplication, r.repository)
		name := entities.DomainName(rec.DomainName)
		m.Application = &entities.LaunchApplication{
			ID: id, Name: name, TLDName: entities.DomainName(name.ParentDomain()),
			PhaseName: entities.ClIDType(rec.AppPhaseName), PhaseMode: entities.LaunchMode(rec.AppPhaseMode),
			ClID: entities.ClIDType(rec.ClID), Status: entities.ApplicationStatus(rec.AppStatus),
		}
	}
	return m
}
