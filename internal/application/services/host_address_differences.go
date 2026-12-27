package services

import (
	"net/netip"
	"sort"
	"strings"
)

// MaxHostAddressDifferences caps HostImportVerification.AddressDifferences:
// the list is there to say which addresses to look at, and a verification
// report is not the place for every address of a TLD.
const MaxHostAddressDifferences = 50

// HostAddressDifference is an address that the staged database gives to a
// different number of the hosts of a name than the database holds it for.
// Hosts are per registrar (ADR 0006), so a name has a host for every
// registrar that uses it and the numbers count those.
type HostAddressDifference struct {
	// Host is the host name, in lower case.
	Host string
	// Address is the address as the database writes it, or as it was staged
	// when NotAnAddress.
	Address string
	// Staged is the number of staged hosts of the name that are imported
	// with the address; Stored the number of stored hosts of the name, used
	// by a domain of the TLD, that hold it.
	Staged, Stored int64
	// Registrars are the registrars of the stored hosts that hold it.
	Registrars []string
	// NotAnAddress says the staged value is not an IP address. The import
	// leaves such a value out, so it is never stored.
	NotAnAddress bool
	// OtherTLDLinks is the number of links from domains of other TLDs to
	// the stored hosts of the name that a domain of the TLD uses. An address
	// that is stored and was not staged, on a host other TLDs use, was most
	// likely stored for one of them: an import adds addresses and removes
	// none.
	OtherTLDLinks int64
}

// stagedHostAddress is an address staged for one registrar's host.
type stagedHostAddress struct {
	Host, ClID, Address string
}

// storedHostAddress is an address the stored hosts of a name hold, with the
// registrars of the hosts that hold it.
type storedHostAddress struct {
	Host, Address string
	Registrars    []string
}

// canonicalHostAddress writes an address the way the import stores it. A
// value the database returns with a prefix length is read without it.
func canonicalHostAddress(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil {
		return a.String(), true
	}
	if p, err := netip.ParsePrefix(s); err == nil && p.Bits() == p.Addr().BitLen() {
		return p.Addr().String(), true
	}
	return s, false
}

// diffHostAddresses returns every address that is not staged for as many
// hosts of a name as it is stored for, by host and then address. An address
// staged in two spellings for one host counts once, as the import stores it
// once; a staged value that is not an address is listed as staged and not
// stored, in its own spelling.
func diffHostAddresses(staged []stagedHostAddress, stored []storedHostAddress) []HostAddressDifference {
	type key struct{ host, address string }
	type tally struct {
		stagedFor    map[string]bool
		registrars   []string
		notAnAddress bool
	}
	tallies := map[key]*tally{}
	at := func(host, address string) (*tally, bool) {
		canonical, ok := canonicalHostAddress(address)
		k := key{strings.ToLower(strings.TrimSpace(host)), canonical}
		t := tallies[k]
		if t == nil {
			t = &tally{stagedFor: map[string]bool{}}
			tallies[k] = t
		}
		return t, ok
	}
	for _, s := range staged {
		t, ok := at(s.Host, s.Address)
		t.stagedFor[strings.TrimSpace(s.ClID)] = true
		if !ok {
			t.notAnAddress = true
		}
	}
	for _, s := range stored {
		t, _ := at(s.Host, s.Address)
		t.registrars = append(t.registrars, s.Registrars...)
	}

	var diffs []HostAddressDifference
	for k, t := range tallies {
		if len(t.stagedFor) == len(t.registrars) {
			continue
		}
		sort.Strings(t.registrars)
		diffs = append(diffs, HostAddressDifference{
			Host: k.host, Address: k.address,
			Staged: int64(len(t.stagedFor)), Stored: int64(len(t.registrars)),
			Registrars:   t.registrars,
			NotAnAddress: t.notAnAddress && len(t.registrars) == 0,
		})
	}
	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].Host != diffs[j].Host {
			return diffs[i].Host < diffs[j].Host
		}
		return diffs[i].Address < diffs[j].Address
	})
	return diffs
}
