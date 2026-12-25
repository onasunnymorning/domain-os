package services_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// stageContactDeposit builds a staging database the way the escrow import
// workflow does, from the contact CSVs through CSVToSQLiteService. Each
// argument is a file's rows, without its header. Every contact is sponsored by
// the registrar named in its row.
func stageContactDeposit(t *testing.T, contacts, postalInfo, statuses []string) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	base := filepath.Join(dir, "escrow")
	write := func(suffix, header string, rows []string) {
		t.Helper()
		body := strings.Join(append([]string{header}, rows...), "\n") + "\n"
		require.NoError(t, os.WriteFile(base+suffix, []byte(body), 0o600))
	}
	write("-contacts.csv", strings.Join(entities.RdeContactCSVHeader, ","), contacts)
	write("-contactPostalInfo.csv", "ContactID,"+strings.Join(entities.RdeContactPostalInfoCSVHeader, ","), postalInfo)
	write("-contactStatuses.csv", "ContactID,Status", statuses)

	dbPath := filepath.Join(dir, "staging.db")
	require.NoError(t, services.NewCSVToSQLiteService(base).ConvertToSQLite(dbPath, nil))
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// contactRow is a row of <base>-contacts.csv for a contact of registrar clID.
func contactRow(id, clID string) string {
	return strings.Join([]string{id, "R-" + id, "+1.5550100", "", id + "@example.invalid", clID, clID, "2020-01-01T00:00:00Z", "", ""}, ",")
}

func storedContact(t *testing.T, db *gorm.DB, id string) postgres.Contact {
	t.Helper()
	var c postgres.Contact
	require.NoError(t, db.Where("id = ?", id).First(&c).Error)
	return c
}

func importContacts(t *testing.T, staged *sql.DB) *services.DirectDBImporter {
	t.Helper()
	importer := newImporter(t)
	_, _, _, skipped, err := importer.ImportContacts(context.Background(), staged, nil, services.ImportCursor{}, func(services.ImportCursor) {})
	require.NoError(t, err)
	require.Zero(t, skipped)
	return importer
}

// A deposit's postal info and contact statuses reach the contacts table on the
// bulk path, as they do on the entity path (RDEContact.ToEntity). Before, the
// importer read the contacts table only, and every contact was stored with no
// name, no address and no status at all.
func TestDirectDBImporter_ImportContacts_WritesPostalInfoAndStatuses(t *testing.T) {
	db := authInfoTestDB(t)
	const tld = "cpimport"
	clID := seedFixtures(t, db, tld, 91101)

	staged := stageContactDeposit(t,
		[]string{contactRow("cp-both", clID), contactRow("cp-int", clID), contactRow("cp-loc", clID), contactRow("cp-none", clID)},
		[]string{
			"cp-both,int,A Registrant,An Organisation,1 Example Street,Floor 2,Suite 3,Exampleville,EX,1000,BE",
			"cp-both,loc,Ä Registrant,Än Organisation,1 Exämple Street,,,Exämpleville,,1000,BE",
			"cp-int,int,Another Registrant,,2 Example Street,,,Exampleton,,,nl",
			"cp-loc,loc,Third Registrant,,3 Example Street,,,Examplebourg,,2000,LU",
		},
		[]string{
			"cp-both,ok", "cp-both,linked",
			"cp-int,clientUpdateProhibited", "cp-int,clientDeleteProhibited", "cp-int,linked",
		},
	)
	importContacts(t, staged)

	both := storedContact(t, db, "cp-both")
	require.Equal(t, [9]string{"A Registrant", "An Organisation", "1 Example Street", "Floor 2", "Suite 3", "Exampleville", "EX", "1000", "BE"},
		[9]string{both.NameInt, both.OrgInt, both.Street1Int, both.Street2Int, both.Street3Int, both.CityInt, both.SPInt, both.PCInt, both.CCInt})
	require.Equal(t, [9]string{"Ä Registrant", "Än Organisation", "1 Exämple Street", "", "", "Exämpleville", "", "1000", "BE"},
		[9]string{both.NameLoc, both.OrgLoc, both.Street1Loc, both.Street2Loc, both.Street3Loc, both.CityLoc, both.SPLoc, both.PCLoc, both.CCLoc})
	require.Equal(t, entities.ContactStatus{OK: true, Linked: true}, both.ContactStatus)
	require.Equal(t, "+1.5550100", both.Voice, "what was imported before still is")

	onlyInt := storedContact(t, db, "cp-int")
	require.Equal(t, [3]string{"Another Registrant", "Exampleton", "NL"}, [3]string{onlyInt.NameInt, onlyInt.CityInt, onlyInt.CCInt})
	require.Empty(t, onlyInt.NameLoc)
	require.Equal(t, entities.ContactStatus{ClientUpdateProhibited: true, ClientDeleteProhibited: true, Linked: true}, onlyInt.ContactStatus)

	onlyLoc := storedContact(t, db, "cp-loc")
	require.Equal(t, [3]string{"Third Registrant", "Examplebourg", "LU"}, [3]string{onlyLoc.NameLoc, onlyLoc.CityLoc, onlyLoc.CCLoc})
	require.Empty(t, onlyLoc.NameInt)
	require.Equal(t, entities.ContactStatus{OK: true}, onlyLoc.ContactStatus, "a contact the deposit gives no status is ok (RFC 5733)")

	none := storedContact(t, db, "cp-none")
	require.Empty(t, none.NameInt+none.NameLoc+none.CityInt+none.CityLoc)
}

// A row that does not make valid postal info, a second one of its type and a
// status RFC 5733 does not have are left out and reported under the contact's
// ID. The contact is still imported, with what the deposit holds for it that
// is valid, and the batch does not fail.
func TestDirectDBImporter_ImportContacts_ReportsRowsLeftOut(t *testing.T) {
	db := authInfoTestDB(t)
	const tld = "cpskipped"
	clID := seedFixtures(t, db, tld, 91102)

	staged := stageContactDeposit(t,
		[]string{contactRow("sk-cc", clID), contactRow("sk-type", clID), contactRow("sk-twice", clID), contactRow("sk-moved", clID), contactRow("sk-status", clID)},
		[]string{
			"sk-cc,int,A Registrant,,1 Example Street,,,Exampleville,,1000,XX", // no such country
			"sk-cc,loc,A Registrant,,1 Example Street,,,Exampleville,,1000,BE", // kept
			"sk-type,postal,A Registrant,,1 Example Street,,,Exampleville,,1000,BE",
			"sk-twice,int,First Registrant,,1 Example Street,,,Exampleville,,1000,BE", // kept
			"sk-twice,int,Second Registrant,,2 Example Street,,,Exampleville,,1000,BE",
			// An int form that is not ASCII is stored as the loc form, as on
			// the other import path, so the loc form after it is a second one.
			"sk-moved,int,Ä Registrant,,1 Example Street,,,Exampleville,,1000,BE",
			"sk-moved,loc,B Registrant,,1 Example Street,,,Exampleville,,1000,BE",
		},
		[]string{
			"sk-status,serverDeleteProhibited", "sk-status,held", "sk-status,",
			"sk-cc,ok", "sk-cc,clientTransferProhibited",
		},
	)
	importer := importContacts(t, staged)

	cc := storedContact(t, db, "sk-cc")
	require.Empty(t, cc.NameInt+cc.CCInt)
	require.Equal(t, [2]string{"A Registrant", "BE"}, [2]string{cc.NameLoc, cc.CCLoc})
	require.Equal(t, entities.ContactStatus{ClientTransferProhibited: true}, cc.ContactStatus, "ok does not go with a prohibition")
	typ := storedContact(t, db, "sk-type")
	require.Empty(t, typ.NameInt+typ.NameLoc)
	require.Equal(t, "First Registrant", storedContact(t, db, "sk-twice").NameInt)
	moved := storedContact(t, db, "sk-moved")
	require.Equal(t, [2]string{"", "Ä Registrant"}, [2]string{moved.NameInt, moved.NameLoc})
	require.Equal(t, entities.ContactStatus{ServerDeleteProhibited: true}, storedContact(t, db, "sk-status").ContactStatus)

	reasons := func(items []services.SkippedItem) map[string][]string {
		out := map[string][]string{}
		for _, s := range items {
			out[s.Name] = append(out[s.Name], s.Reason)
		}
		return out
	}
	postal := reasons(importer.Report.SkippedContactPostalInfo)
	require.Len(t, importer.Report.SkippedContactPostalInfo, 4, "%+v", importer.Report.SkippedContactPostalInfo)
	require.Contains(t, postal["sk-cc"][0], `type "int"`)
	require.Contains(t, postal["sk-cc"][0], "country code")
	require.Contains(t, postal["sk-type"][0], `type "postal"`)
	require.Contains(t, postal["sk-twice"][0], `already has postal info of type "int"`)
	require.Contains(t, postal["sk-moved"][0], `already has postal info of type "loc"`)
	for _, s := range importer.Report.SkippedContactPostalInfo {
		require.NotContains(t, s.Reason, "Registrant", "the report names the row, not the person")
		require.NotContains(t, s.Reason, "Example Street")
	}

	status := reasons(importer.Report.SkippedContactStatuses)
	require.Len(t, importer.Report.SkippedContactStatuses, 3, "%+v", importer.Report.SkippedContactStatuses)
	require.Len(t, status["sk-status"], 2)
	require.Contains(t, strings.Join(status["sk-status"], "\n"), `status "held"`)
	require.Contains(t, status["sk-cc"][0], `status "ok"`)
}

// A contact the deposit has in transfer is imported without pendingTransfer
// and reported: the registry has no contact transfers, so nothing could ever
// answer the request and the contact would stay pending for good. The other
// pending statuses and the contact's prohibitions are imported as they are.
func TestDirectDBImporter_ImportContacts_DropsPendingTransfer(t *testing.T) {
	db := authInfoTestDB(t)
	const tld = "cptransfer"
	clID := seedFixtures(t, db, tld, 91105)

	staged := stageContactDeposit(t,
		[]string{contactRow("tr-only", clID), contactRow("tr-locked", clID), contactRow("tr-update", clID)},
		nil,
		[]string{
			"tr-only,pendingTransfer", "tr-only,linked",
			"tr-locked,pendingTransfer", "tr-locked,clientUpdateProhibited",
			"tr-update,pendingUpdate",
		},
	)
	importer := importContacts(t, staged)

	require.Equal(t, entities.ContactStatus{OK: true, Linked: true}, storedContact(t, db, "tr-only").ContactStatus)
	require.Equal(t, entities.ContactStatus{ClientUpdateProhibited: true}, storedContact(t, db, "tr-locked").ContactStatus)
	require.Equal(t, entities.ContactStatus{PendingUpdate: true}, storedContact(t, db, "tr-update").ContactStatus, "the other pending statuses are imported")

	var dropped []string
	for _, s := range importer.Report.DroppedContactPendingTransfers {
		dropped = append(dropped, s.Name)
		require.Contains(t, s.Reason, "no contact transfers")
	}
	require.ElementsMatch(t, []string{"tr-only", "tr-locked"}, dropped)
	require.Empty(t, importer.Report.SkippedContactStatuses)
}

// A re-import makes each deposited contact's postal info and statuses the
// deposit's: replaced where the deposit has others, cleared where it has
// none. A contact outside the deposit keeps its own, and importing the same
// deposit twice changes nothing.
func TestDirectDBImporter_ImportContacts_ReimportReplacesPostalInfoAndStatuses(t *testing.T) {
	db := authInfoTestDB(t)
	const tld = "cpreimport"
	clID := seedFixtures(t, db, tld, 91103)

	contacts := []string{contactRow("re-moved", clID), contactRow("re-lost-loc", clID), contactRow("re-cleared", clID)}
	importContacts(t, stageContactDeposit(t,
		append(contacts, contactRow("re-untouched", clID)),
		[]string{
			"re-moved,int,Old Registrant,Old Organisation,1 Old Street,Old Floor,Old Suite,Oldtown,OL,1000,BE",
			"re-moved,loc,Öld Registrant,Öld Organisation,1 Öld Street,Öld Floor,Öld Suite,Öldtown,ÖL,1000,BE",
			"re-lost-loc,int,A Registrant,,1 Example Street,,,Exampleville,,1000,BE",
			"re-lost-loc,loc,Ä Registrant,,1 Example Street,,,Exampleville,,1000,BE",
			"re-cleared,int,A Registrant,,1 Example Street,,,Exampleville,,1000,BE",
			"re-untouched,int,A Registrant,,1 Example Street,,,Exampleville,,1000,BE",
		},
		[]string{
			"re-moved,clientUpdateProhibited", "re-moved,linked",
			"re-lost-loc,serverTransferProhibited",
			"re-cleared,clientDeleteProhibited",
			"re-untouched,clientDeleteProhibited",
		},
	))
	untouched := storedContact(t, db, "re-untouched")
	authInfo := storedContact(t, db, "re-moved").AuthInfo

	again := stageContactDeposit(t, contacts,
		[]string{
			"re-moved,int,New Registrant,New Organisation,2 New Street,New Floor,New Suite,Newtown,NW,2000,NL",
			"re-moved,loc,Néw Registrant,Néw Organisation,2 Néw Street,Néw Floor,Néw Suite,Néwtown,NÉ,2000,NL",
			"re-lost-loc,int,A Registrant,,1 Example Street,,,Exampleville,,1000,BE",
		},
		[]string{"re-moved,serverDeleteProhibited", "re-lost-loc,ok"},
	)
	for run := 1; run <= 2; run++ {
		importContacts(t, again)

		moved := storedContact(t, db, "re-moved")
		require.Equal(t, [9]string{"New Registrant", "New Organisation", "2 New Street", "New Floor", "New Suite", "Newtown", "NW", "2000", "NL"},
			[9]string{moved.NameInt, moved.OrgInt, moved.Street1Int, moved.Street2Int, moved.Street3Int, moved.CityInt, moved.SPInt, moved.PCInt, moved.CCInt}, "run %d", run)
		require.Equal(t, [9]string{"Néw Registrant", "Néw Organisation", "2 Néw Street", "Néw Floor", "Néw Suite", "Néwtown", "NÉ", "2000", "NL"},
			[9]string{moved.NameLoc, moved.OrgLoc, moved.Street1Loc, moved.Street2Loc, moved.Street3Loc, moved.CityLoc, moved.SPLoc, moved.PCLoc, moved.CCLoc}, "run %d", run)
		require.Equal(t, entities.ContactStatus{ServerDeleteProhibited: true}, moved.ContactStatus, "run %d", run)
		require.Equal(t, authInfo, moved.AuthInfo, "a re-import does not mint a new authInfo")

		lostLoc := storedContact(t, db, "re-lost-loc")
		require.Equal(t, "A Registrant", lostLoc.NameInt)
		require.Empty(t, lostLoc.NameLoc+lostLoc.OrgLoc+lostLoc.Street1Loc+lostLoc.CityLoc+lostLoc.PCLoc+lostLoc.CCLoc, "run %d: the loc form is cleared", run)
		require.Equal(t, entities.ContactStatus{OK: true}, lostLoc.ContactStatus, "run %d", run)

		cleared := storedContact(t, db, "re-cleared")
		require.Empty(t, cleared.NameInt+cleared.Street1Int+cleared.CityInt+cleared.PCInt+cleared.CCInt, "run %d: the deposit has no postal info for it", run)
		require.Equal(t, entities.ContactStatus{OK: true}, cleared.ContactStatus, "run %d: no status in the deposit is ok", run)

		require.Equal(t, untouched, storedContact(t, db, "re-untouched"), "run %d: a contact outside the deposit is left alone", run)
	}
}

// A staging database without the postal info table, or without the statuses
// table, was built before they were staged and says nothing about them. That
// is told apart from one that has the tables and no row for a contact: what
// is stored is left alone here, and cleared there. The contact's other data
// is still imported.
func TestDirectDBImporter_ImportContacts_LeavesStoredDataAloneWhenNotStaged(t *testing.T) {
	db := authInfoTestDB(t)
	const tld = "cpnotstaged"
	clID := seedFixtures(t, db, tld, 91104)

	importContacts(t, stageContactDeposit(t,
		[]string{contactRow("ns-stored", clID)},
		[]string{"ns-stored,int,A Registrant,,1 Example Street,,,Exampleville,,1000,BE"},
		[]string{"ns-stored,clientUpdateProhibited"},
	))

	older := stageContactDeposit(t,
		[]string{strings.Replace(contactRow("ns-stored", clID), "+1.5550100", "+1.5550199", 1), contactRow("ns-new", clID)},
		nil, nil)
	for _, table := range []string{services.StagedContactPostalInfoTable, services.StagedContactStatusesTable} {
		_, err := older.Exec(`DROP TABLE ` + table) // #nosec G202 -- a constant table name
		require.NoError(t, err)
	}
	importer := importContacts(t, older)

	stored := storedContact(t, db, "ns-stored")
	require.Equal(t, "+1.5550199", stored.Voice, "the contact is still updated")
	require.Equal(t, [3]string{"A Registrant", "Exampleville", "BE"}, [3]string{stored.NameInt, stored.CityInt, stored.CCInt})
	require.Equal(t, entities.ContactStatus{ClientUpdateProhibited: true}, stored.ContactStatus)

	added := storedContact(t, db, "ns-new")
	require.Empty(t, added.NameInt+added.NameLoc)
	require.Equal(t, entities.ContactStatus{OK: true}, added.ContactStatus, "a new contact is ok")

	require.Empty(t, importer.Report.SkippedContactPostalInfo)
	require.Empty(t, importer.Report.SkippedContactStatuses)
}

// A name, city or country code the deposit left blank is stored blank:
// nothing is made up for it ("NA" as a country code is Namibia) and the rest
// of the form is kept. Each such form is in the report, by contact ID.
func TestDirectDBImporter_ImportContacts_KeepsBlankFieldsBlank(t *testing.T) {
	db := authInfoTestDB(t)
	const tld = "cpblank"
	clID := seedFixtures(t, db, tld, 91105)

	staged := stageContactDeposit(t,
		[]string{contactRow("bl-cc", clID), contactRow("bl-all", clID), contactRow("bl-bad", clID), contactRow("bl-whole", clID)},
		[]string{
			"bl-cc,int,A Registrant,An Organisation,1 Example Street,,,Exampleville,,1000,",
			"bl-all,loc,,An Organisation,1 Example Street,,,,,1000,",
			// A blank field does not excuse the others: this postal code is refused.
			"bl-bad,int,A Registrant,,1 Example Street,,,,,this postal code is far too long,BE",
			"bl-whole,int,A Registrant,,1 Example Street,,,Exampleville,,1000,BE",
		},
		nil,
	)
	importer := importContacts(t, staged)

	cc := storedContact(t, db, "bl-cc")
	require.Equal(t, [5]string{"A Registrant", "An Organisation", "1 Example Street", "Exampleville", ""},
		[5]string{cc.NameInt, cc.OrgInt, cc.Street1Int, cc.CityInt, cc.CCInt})
	all := storedContact(t, db, "bl-all")
	require.Equal(t, [6]string{"", "An Organisation", "1 Example Street", "", "1000", ""},
		[6]string{all.NameLoc, all.OrgLoc, all.Street1Loc, all.CityLoc, all.PCLoc, all.CCLoc})
	bad := storedContact(t, db, "bl-bad")
	require.Empty(t, bad.NameInt+bad.Street1Int+bad.CCInt)
	require.Equal(t, "BE", storedContact(t, db, "bl-whole").CCInt)

	blank := map[string]string{}
	for _, s := range importer.Report.ContactPostalInfoBlankFields {
		blank[s.Name] = s.Reason
		require.NotContains(t, s.Reason, "Registrant", "the report names the row, not the person")
		require.NotContains(t, s.Reason, "Example Street")
	}
	require.Equal(t, map[string]string{
		"bl-cc":  `postal info of type "int" has no country code in the deposit: imported with it blank`,
		"bl-all": `postal info of type "loc" has no name, city, country code in the deposit: imported with it blank`,
	}, blank)
	require.Equal(t, int64(2), importer.Report.ContactPostalInfoBlankFieldsTotal)
	require.Len(t, importer.Report.SkippedContactPostalInfo, 1)
	require.Equal(t, "bl-bad", importer.Report.SkippedContactPostalInfo[0].Name)

	// What is stored is not valid postal info, so a read of the contact
	// leaves that form out: nothing is shown as a made-up value.
	repository, err := entities.NewRepositoryID("EXAMPLE")
	require.NoError(t, err)
	read := postgres.FromDBContact(&cc, repository)
	require.Nil(t, read.PostalInfo[0])
}
