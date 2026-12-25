package services

import (
	"database/sql"
	"encoding/xml"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
)

// A deposit's host address is <rdeHost:addr ip="v4">192.0.2.1</rdeHost:addr>:
// the version is the attribute and the address the text. The analyzer wrote
// them to the CSV the other way round, so the staging database held "v4"
// where the address belongs and the import stored no address for any host.
// This goes from the deposit's XML to the staged row the importer reads.
func TestStreamingAnalyzerStagesHostAddresses(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewStreamingXMLEscrowServiceFromReader(strings.NewReader(""), dir, "escrow", 0)
	if err != nil {
		t.Fatalf("new streaming service: %v", err)
	}

	const deposit = `<rdeHost:host xmlns:rdeHost="urn:ietf:params:xml:ns:rdeHost-1.0">
		<rdeHost:name>NS1.Glue.Example</rdeHost:name>
		<rdeHost:roid>H1-TEST</rdeHost:roid>
		<rdeHost:status s="linked"/>
		<rdeHost:addr ip="v4">192.0.2.1</rdeHost:addr>
		<rdeHost:addr ip="v6">2001:db8::1</rdeHost:addr>
		<rdeHost:clID>rar1</rdeHost:clID>
	</rdeHost:host>`
	dec := xml.NewDecoder(strings.NewReader(deposit))
	tok, err := dec.Token()
	if err != nil {
		t.Fatalf("read start element: %v", err)
	}
	if err := svc.processHostTag(dec, tok.(xml.StartElement)); err != nil {
		t.Fatalf("processHostTag: %v", err)
	}
	if err := svc.closeCSVWriters(); err != nil {
		t.Fatalf("closeCSVWriters: %v", err)
	}

	dbPath := filepath.Join(dir, "staging.db")
	if err := NewCSVToSQLiteService(filepath.Join(dir, "escrow")).ConvertToSQLite(dbPath, nil); err != nil {
		t.Fatalf("ConvertToSQLite: %v", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open %s: %v", dbPath, err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT host_name, ip_address, ip_version FROM host_addresses ORDER BY ip_version`)
	if err != nil {
		t.Fatalf("query staged host addresses: %v", err)
	}
	defer rows.Close()
	var got [][3]string
	for rows.Next() {
		var r [3]string
		if err := rows.Scan(&r[0], &r[1], &r[2]); err != nil {
			t.Fatalf("scan: %v", err)
		}
		// What ImportHosts does with the column.
		if _, err := netip.ParseAddr(r[1]); err != nil {
			t.Errorf("staged ip_address %q of %s is not an address: %v", r[1], r[0], err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read staged host addresses: %v", err)
	}
	want := [][3]string{
		{"ns1.glue.example", "192.0.2.1", "v4"},
		{"ns1.glue.example", "2001:db8::1", "v6"},
	}
	if len(got) != len(want) {
		t.Fatalf("staged host addresses = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}
