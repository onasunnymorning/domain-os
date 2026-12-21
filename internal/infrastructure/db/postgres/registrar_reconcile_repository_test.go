package postgres

import (
	"context"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The reconcile job's reads and writes (ADR 0028): registrars with an IANA
// ID are listed, the IANA status is the only column written, a registrar's
// gTLD domains are counted by TLD and it has one open termination case.
func (s *RegistrarSuite) TestReconcileRepository() {
	tx := s.db.Begin()
	defer tx.Rollback()
	ctx := context.Background()
	rars := NewGormRegistrarRepository(tx)
	repo := NewRegistrarReconcileRepository(tx)

	linked, _ := entities.NewRegistrar("rcl-linked", "Reconcile Linked Inc.", "contact@linked.com", 880101, getValidRegistrarPostalInfoArr())
	linked.Status = entities.RegistrarStatusOK
	linked.IANAStatus = entities.IANARegistrarStatusAccredited
	_, err := rars.Create(ctx, linked)
	require.NoError(s.T(), err)
	byHand, _ := entities.NewRegistrar("rcl-by-hand", "Reconcile By Hand Inc.", "contact@byhand.com", 0, getValidRegistrarPostalInfoArr())
	_, err = rars.Create(ctx, byHand)
	require.NoError(s.T(), err)

	items, err := repo.ListDirectoryLinked(ctx)
	require.NoError(s.T(), err)
	var found *entities.RegistrarListItem
	for _, item := range items {
		require.NotEqual(s.T(), "rcl-by-hand", item.ClID.String(), "a registrar without an IANA ID is not reconciled")
		if item.ClID == "rcl-linked" {
			found = item
		}
	}
	require.NotNil(s.T(), found)
	require.Equal(s.T(), 880101, found.GurID)
	require.Equal(s.T(), "Reconcile Linked Inc.", found.Name)
	require.Equal(s.T(), entities.IANARegistrarStatusAccredited, found.IANAStatus)

	require.NoError(s.T(), repo.SetIANAStatus(ctx, "rcl-linked", entities.IANARegistrarStatusTerminated))
	stored, err := rars.GetByClID(ctx, "rcl-linked", false)
	require.NoError(s.T(), err)
	require.Equal(s.T(), entities.IANARegistrarStatusTerminated, stored.IANAStatus)
	require.Equal(s.T(), entities.RegistrarStatusOK, stored.Status, "the registrar's own status is not touched")
	require.ErrorIs(s.T(), repo.SetIANAStatus(ctx, "rcl-nobody", entities.IANARegistrarStatusTerminated), entities.ErrRegistrarNotFound)

	// Two generic TLDs and a country-code one; only the generic count.
	require.NoError(s.T(), tx.Create(&RegistryOperator{RyID: "rclRy", Name: "Reconcile Registry", Email: "ry@reconcile.example"}).Error)
	for _, tld := range []TLD{{Name: "rclgen", Type: entities.TLDTypeGTLD, RyID: "rclRy"}, {Name: "rclshop", Type: entities.TLDTypeGTLD, RyID: "rclRy"}, {Name: "rc", Type: entities.TLDTypeCCTLD, RyID: "rclRy"}} {
		require.NoError(s.T(), tx.Create(&tld).Error)
	}
	for i, name := range []string{"a.rclgen", "b.rclgen", "c.rclshop", "d.rc"} {
		tld := name[2:]
		require.NoError(s.T(), tx.Create(&Domain{RoID: int64(880101000 + i), Name: name, ClID: "rcl-linked", TLDName: tld, ExpiryDate: time.Now().AddDate(1, 0, 0)}).Error)
	}
	counts, err := repo.SponsoredGTLDDomains(ctx, "rcl-linked")
	require.NoError(s.T(), err)
	require.Equal(s.T(), []entities.TerminationCaseTLDCount{{TLD: "rclgen", Domains: 2}, {TLD: "rclshop", Domains: 1}}, counts)
	none, err := repo.SponsoredGTLDDomains(ctx, "rcl-by-hand")
	require.NoError(s.T(), err)
	require.Empty(s.T(), none)

	c, err := entities.NewRegistrarTerminationCase("rcl-linked", 880101, "Reconcile Linked Inc.", counts, time.Now())
	require.NoError(s.T(), err)
	opened, created, err := repo.OpenTerminationCase(ctx, c)
	require.NoError(s.T(), err)
	require.True(s.T(), created)
	require.NotZero(s.T(), opened.ID)
	require.Equal(s.T(), int64(3), opened.TotalDomains())

	again, created, err := repo.OpenTerminationCase(ctx, c)
	require.NoError(s.T(), err)
	require.False(s.T(), created, "a registrar has one open case")
	require.Equal(s.T(), opened.ID, again.ID)

	// Once the case is closed a new termination opens a new one.
	require.NoError(s.T(), tx.Model(&RegistrarTerminationCaseRecord{}).Where("id = ?", opened.ID).Update("closed_at", time.Now()).Error)
	second, created, err := repo.OpenTerminationCase(ctx, c)
	require.NoError(s.T(), err)
	require.True(s.T(), created)
	require.NotEqual(s.T(), opened.ID, second.ID)

	open, err := repo.ListTerminationCases(ctx, true)
	require.NoError(s.T(), err)
	all, err := repo.ListTerminationCases(ctx, false)
	require.NoError(s.T(), err)
	require.Equal(s.T(), len(open)+1, len(all))
	require.Equal(s.T(), second.ID, open[0].ID, "newest first")
	require.Equal(s.T(), counts, open[0].Domains)

	// A destination is recorded on an open case and read back; nothing
	// else of the case is written.
	require.Empty(s.T(), open[0].Destinations, "an empty list until one is recorded")
	require.False(s.T(), open[0].HasDestination())
	got, err := repo.GetTerminationCase(ctx, second.ID)
	require.NoError(s.T(), err)
	require.NoError(s.T(), got.SetDestinations([]entities.TerminationDestination{
		{GurID: 880146, ClID: "rcl-gain", RegistrarName: "Reconcile Gaining LLC", TLDs: []string{"rclgen"}},
		{GurID: 880200, ClID: "rcl-gain2", RegistrarName: "Reconcile Second Ltd", TLDs: []string{"rclshop"}},
	}, "operator@registry.example", time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)))
	require.NoError(s.T(), repo.SaveTerminationDestinations(ctx, got))
	withDest, err := repo.GetTerminationCase(ctx, second.ID)
	require.NoError(s.T(), err)
	require.Equal(s.T(), got.Destinations, withDest.Destinations)
	require.NotNil(s.T(), withDest.DestinationSetAt)
	require.True(s.T(), got.DestinationSetAt.Equal(*withDest.DestinationSetAt))
	require.Equal(s.T(), "operator@registry.example", withDest.DestinationSetBy)
	require.Equal(s.T(), counts, withDest.Domains)
	require.True(s.T(), withDest.IsOpen())
	require.Equal(s.T(), 880200, withDest.DestinationFor("rclshop").GurID)

	// A closed case is not written, and an unknown one is not found.
	closedCase, err := repo.GetTerminationCase(ctx, opened.ID)
	require.NoError(s.T(), err)
	closedCase.Destinations = got.Destinations
	require.ErrorIs(s.T(), repo.SaveTerminationDestinations(ctx, closedCase), entities.ErrTerminationCaseClosed)
	unchanged, err := repo.GetTerminationCase(ctx, opened.ID)
	require.NoError(s.T(), err)
	require.Empty(s.T(), unchanged.Destinations)
	_, err = repo.GetTerminationCase(ctx, 1<<40)
	require.ErrorIs(s.T(), err, entities.ErrTerminationCaseNotFound)
	closedCase.ID = 1 << 40
	require.ErrorIs(s.T(), repo.SaveTerminationDestinations(ctx, closedCase), entities.ErrTerminationCaseNotFound)
}

// PruneUnusedRegistrars takes only the registrars the old first sync made
// that nothing uses, and lists the same ones whether or not it deletes.
func (s *RegistrarSuite) TestPruneUnusedRegistrars() {
	tx := s.db.Begin()
	defer tx.Rollback()
	ctx := context.Background()
	rars := NewGormRegistrarRepository(tx)

	mk := func(clid, name string, gurID int, connection entities.RegistrarConnection) {
		rar, _ := entities.NewRegistrar(clid, name, "contact@"+clid+".com", gurID, getValidRegistrarPostalInfoArr())
		rar.Connection = connection
		_, err := rars.Create(ctx, rar)
		require.NoError(s.T(), err, clid)
	}
	mk("prn-unused", "Prune Unused Inc.", 880201, entities.RegistrarConnectionProvisioned)
	mk("prn-onboarding", "Prune Onboarding Inc.", 880202, entities.RegistrarConnectionOnboarding)
	mk("prn-by-hand", "Prune By Hand Inc.", 0, entities.RegistrarConnectionProvisioned)
	mk("prn-reserved", "Prune Reserved Inc.", 9996, entities.RegistrarConnectionProvisioned)
	mk("prn-sponsor", "Prune Sponsor Inc.", 880203, entities.RegistrarConnectionProvisioned)
	mk("prn-login", "Prune Login Inc.", 880204, entities.RegistrarConnectionProvisioned)
	require.NoError(s.T(), tx.Create(&RegistryOperator{RyID: "prnRy", Name: "Prune Registry", Email: "ry@prune.example"}).Error)
	require.NoError(s.T(), tx.Create(&TLD{Name: "prntld", Type: entities.TLDTypeGTLD, RyID: "prnRy"}).Error)
	require.NoError(s.T(), tx.Create(&Domain{RoID: 880203000, Name: "a.prntld", ClID: "prn-sponsor", TLDName: "prntld", ExpiryDate: time.Now().AddDate(1, 0, 0)}).Error)
	require.NoError(s.T(), tx.Create(&EPPLoginRecord{LoginID: "prn-login-1", ClID: "prn-login", Role: "admin", CreatedAt: time.Now(), UpdatedAt: time.Now()}).Error)

	mine := func(clids []string) []string {
		out := []string{}
		for _, clid := range clids {
			if len(clid) > 4 && clid[:4] == "prn-" {
				out = append(out, clid)
			}
		}
		return out
	}
	listed, err := PruneUnusedRegistrars(ctx, tx, false)
	require.NoError(s.T(), err)
	require.Equal(s.T(), []string{"prn-unused"}, mine(listed))
	_, err = rars.GetByClID(ctx, "prn-unused", false)
	require.NoError(s.T(), err, "a dry run deletes nothing")

	deleted, err := PruneUnusedRegistrars(ctx, tx, true)
	require.NoError(s.T(), err)
	require.ElementsMatch(s.T(), listed, deleted)
	_, err = rars.GetByClID(ctx, "prn-unused", false)
	require.ErrorIs(s.T(), err, entities.ErrRegistrarNotFound)
	for _, kept := range []string{"prn-onboarding", "prn-by-hand", "prn-reserved", "prn-sponsor", "prn-login"} {
		_, err = rars.GetByClID(ctx, kept, false)
		require.NoError(s.T(), err, kept)
	}
}
