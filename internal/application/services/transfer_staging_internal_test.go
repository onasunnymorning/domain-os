package services

import (
	"database/sql"
	"encoding/csv"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// In <rdeDomain:trnData>, reRr is the registrar that requested the transfer
// (the gaining one) and acRr the one that has to act on it (the sponsor). The
// CSV used to head them the other way round, and the non-streaming parser
// wrote reRr in both columns.
func TestDomainTransferCSVRecord(t *testing.T) {
	d := &entities.RDEDomain{Name: "moving.example", ClID: "losing"}
	d.TrnData.TrStatus.State = "pending"
	d.TrnData.ReRr.RegID = "gaining"
	d.TrnData.ReDate = "2026-03-01T10:00:00Z"
	d.TrnData.AcRr.RegID = "losing"
	d.TrnData.AcDate = "2026-03-06T10:00:00Z"
	d.TrnData.ExDate = "2028-01-01T00:00:00Z"

	got := domainTransferCSVRecord(d)
	want := []string{"moving.example", "pending", "gaining", "2026-03-01T10:00:00Z", "losing", "2026-03-06T10:00:00Z", "2028-01-01T00:00:00Z"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("record = %q, want %q", got, want)
	}
	if len(DomainTransfersCSVHeader) != len(want) {
		t.Fatalf("header has %d columns, a record %d", len(DomainTransfersCSVHeader), len(want))
	}
	if DomainTransfersCSVHeader[2] != "RequestingRegistrar" || DomainTransfersCSVHeader[4] != "ActingRegistrar" {
		t.Fatalf("header = %q: reRr is the requesting registrar and acRr the acting one", DomainTransfersCSVHeader)
	}
}

func TestStreamingAnalyzerWritesTransfers(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewStreamingXMLEscrowServiceFromReader(strings.NewReader(""), dir, "escrow", 0)
	if err != nil {
		t.Fatalf("new streaming service: %v", err)
	}

	const deposit = `<rdeDomain:domain xmlns:rdeDomain="urn:ietf:params:xml:ns:rdeDomain-1.0">
		<rdeDomain:name>moving.example</rdeDomain:name>
		<rdeDomain:clID>losing</rdeDomain:clID>
		<rdeDomain:trnData>
			<rdeDomain:trStatus>pending</rdeDomain:trStatus>
			<rdeDomain:reRr>gaining</rdeDomain:reRr>
			<rdeDomain:reDate>2026-03-01T10:00:00Z</rdeDomain:reDate>
			<rdeDomain:acRr>losing</rdeDomain:acRr>
			<rdeDomain:acDate>2026-03-06T10:00:00Z</rdeDomain:acDate>
			<rdeDomain:exDate>2028-01-01T00:00:00Z</rdeDomain:exDate>
		</rdeDomain:trnData>
	</rdeDomain:domain>`
	dec := xml.NewDecoder(strings.NewReader(deposit))
	tok, err := dec.Token()
	if err != nil {
		t.Fatalf("read start element: %v", err)
	}
	if err := svc.processDomainTag(dec, tok.(xml.StartElement)); err != nil {
		t.Fatalf("processDomainTag: %v", err)
	}
	if err := svc.closeCSVWriters(); err != nil {
		t.Fatalf("closeCSVWriters: %v", err)
	}

	f, err := os.Open(filepath.Join(dir, "escrow-domainTransfers.csv"))
	if err != nil {
		t.Fatalf("open transfers csv: %v", err)
	}
	defer f.Close()
	got, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read transfers csv: %v", err)
	}
	want := [][]string{
		{"DomainName", "TransferStatus", "RequestingRegistrar", "RequestDate", "ActingRegistrar", "ActionDate", "ExpiryDate"},
		{"moving.example", "pending", "gaining", "2026-03-01T10:00:00Z", "losing", "2026-03-06T10:00:00Z", "2028-01-01T00:00:00Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("transfers csv = %q, want %q", got, want)
	}
}

func stagedTransferRows(t *testing.T, dbPath string) [][7]string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open staging db: %v", err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT domain_name, status, re_rr, re_date, ac_rr, ac_date, ex_date FROM ` + StagedDomainTransfersTable + ` ORDER BY id`)
	if err != nil {
		t.Fatalf("query staged transfers: %v", err)
	}
	defer rows.Close()
	var out [][7]string
	for rows.Next() {
		var r [7]string
		if err := rows.Scan(&r[0], &r[1], &r[2], &r[3], &r[4], &r[5], &r[6]); err != nil {
			t.Fatalf("scan staged transfer: %v", err)
		}
		out = append(out, r)
	}
	return out
}

// The transfers are staged by column position, so a CSV written under the old
// header (the registrars named the wrong way round) loads the same.
func TestConvertToSQLiteStagesTransfers(t *testing.T) {
	for name, header := range map[string]string{
		"current header": strings.Join(DomainTransfersCSVHeader, ","),
		"old header":     "DomainName,TransferStatus,RelinquishingRegistrar,RelinquishDate,AcquiringRegistrar,AcquireDate,ExpiryDate",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			base := filepath.Join(dir, "escrow")
			writeCSVFile(t, base+"-domains.csv", domainsCSVHeader,
				"Moving.Example,roid1,moving.example,,,c1,losing,,2020-01-01,2027-01-01,,")
			writeCSVFile(t, base+"-domainTransfers.csv", header,
				"Moving.Example,pending,gaining,2026-03-01T10:00:00Z,losing,2026-03-06T10:00:00Z,2028-01-01T00:00:00Z",
				"old.example,serverApproved,gaining,2025-03-01T10:00:00Z,losing,2025-03-06T10:00:00Z,",
				"short.example,pending,gaining", // short: skipped here, as every phase does
			)

			dbPath := filepath.Join(dir, "staging.db")
			if err := NewCSVToSQLiteService(base).ConvertToSQLite(dbPath, nil); err != nil {
				t.Fatalf("ConvertToSQLite: %v", err)
			}

			got := stagedTransferRows(t, dbPath)
			want := [][7]string{
				{"moving.example", "pending", "gaining", "2026-03-01T10:00:00Z", "losing", "2026-03-06T10:00:00Z", "2028-01-01T00:00:00Z"}, // name lower-cased to join the domains table
				{"old.example", "serverApproved", "gaining", "2025-03-01T10:00:00Z", "losing", "2025-03-06T10:00:00Z", ""},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("staged transfers = %q, want %q", got, want)
			}
		})
	}
}

// A deposit with no transfer in it still stages the table, empty. Without the
// CSV there is no table: the staging database then says nothing about
// transfers, which QA reports differently from "the deposit has none".
func TestConvertToSQLiteTransfersTableOnlyWhenStaged(t *testing.T) {
	staged := func(t *testing.T, write func(base string)) bool {
		t.Helper()
		dir := t.TempDir()
		base := filepath.Join(dir, "escrow")
		write(base)
		dbPath := filepath.Join(dir, "staging.db")
		if err := NewCSVToSQLiteService(base).ConvertToSQLite(dbPath, nil); err != nil {
			t.Fatalf("ConvertToSQLite: %v", err)
		}
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("open staging db: %v", err)
		}
		defer db.Close()
		exists, err := stagedTableExists(db, StagedDomainTransfersTable)
		if err != nil {
			t.Fatalf("stagedTableExists: %v", err)
		}
		return exists
	}

	if !staged(t, func(base string) {
		writeCSVFile(t, base+"-domainTransfers.csv", strings.Join(DomainTransfersCSVHeader, ","))
	}) {
		t.Error("a transfers CSV with no rows must still stage the table")
	}
	if staged(t, func(string) {}) {
		t.Error("no transfers CSV must leave the table out")
	}
}
