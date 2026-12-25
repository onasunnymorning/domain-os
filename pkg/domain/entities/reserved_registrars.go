package entities

import (
	"strconv"
	"strings"
)

// The IANA IDs reserved for reporting. A registry's monthly reports to
// ICANN carry rows under them, so a report row is classified by these
// (ClassifyRegistryReportRow).
const (
	// ReservedGurIDRegistryDirected is "Reserved for Registry Operator
	// acting as Registrar where directed by ICANN". No registrar is created
	// for it here; it is named because a report can carry a row for it.
	ReservedGurIDRegistryDirected = 9994
	// ReservedGurIDPreDelegationTest1 and 2 report pre-delegation testing.
	ReservedGurIDPreDelegationTest1 = 9995
	ReservedGurIDPreDelegationTest2 = 9996
	// ReservedGurIDSLAMonitoring reports ICANN's Registry SLA Monitoring
	// System.
	ReservedGurIDSLAMonitoring = 9997
	// ReservedGurIDRegistryBillable and NonBillable report the Registry
	// Operator acting as Registrar.
	ReservedGurIDRegistryBillable    = 9998
	ReservedGurIDRegistryNonBillable = 9999
)

// SpecialReservedGurIDs are the IANA reserved GurIDs that should be
// created as system registrars despite having "Reserved" IANA status.
// These are global (per-system) reservations that exist in every ICANN
// registry's registrar table.
//
// See: https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml
var SpecialReservedGurIDs = map[int]string{
	ReservedGurIDPreDelegationTest1: "Reserved for Pre-Delegation Testing transactions #1 reporting",
	ReservedGurIDPreDelegationTest2: "Reserved for Pre-Delegation Testing transactions #2 reporting",
	ReservedGurIDSLAMonitoring:      "Reserved for ICANN's Registry SLA Monitoring System transactions reporting",
}

// SpecialReservedClIDs provides explicit, descriptive ClIDs for the
// special reserved registrars. Without these, CreateClID() truncates
// their long names to indistinguishable slugs like "999x-reserved-fo".
var SpecialReservedClIDs = map[int]string{
	9995: "9995-pdt-1",
	9996: "9996-pdt-2",
	9997: "9997-sla-monitor",
}

// TLDScopedReservedGurIDs are the IANA reserved GurIDs that need a
// per-TLD registrar account (e.g. 9998-com, 9999-com). These represent
// transactions where the Registry Operator acts as Registrar.
var TLDScopedReservedGurIDs = map[int]string{
	ReservedGurIDRegistryBillable:    "Reserved for billable transactions where Registry Operator acts as Registrar",
	ReservedGurIDRegistryNonBillable: "Reserved for non-billable transactions where Registry Operator acts as Registrar",
}

// IsSpecialReservedGurID returns true if the given GurID is a global
// reserved registrar that should bypass the "skip reserved" filter
// during IANA sync. These registrars are created with platform status
// forced to OK so they can transact on the system.
func IsSpecialReservedGurID(gurID int) bool {
	_, ok := SpecialReservedGurIDs[gurID]
	return ok
}

// SpecialReservedClID returns the explicit ClID for a special reserved
// GurID, and true if one exists. Returns "", false for non-special IDs.
func SpecialReservedClID(gurID int) (string, bool) {
	clid, ok := SpecialReservedClIDs[gurID]
	return clid, ok
}

// OperatorRegistrarClID returns the ClID of the account a TLD's Registry
// Operator registers its own names under, for one of the IANA IDs in
// TLDScopedReservedGurIDs: "9998-co" and "9999-co" for .co. It reports false
// for any other IANA ID and for an empty TLD.
//
// Every TLD has its own pair, and all of them carry the same two IANA IDs.
// So such an ID never says which registrar is meant: the TLD does. Anything
// that finds a registrar by IANA ID has to come here first for these two.
func OperatorRegistrarClID(gurID int, tld string) (string, bool) {
	if _, ok := TLDScopedReservedGurIDs[gurID]; !ok {
		return "", false
	}
	tld = strings.ToLower(strings.Trim(strings.TrimSpace(tld), "."))
	if tld == "" {
		return "", false
	}
	return strconv.Itoa(gurID) + "-" + tld, true
}
