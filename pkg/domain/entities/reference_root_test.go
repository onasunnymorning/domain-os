package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReferenceSources_IncludeIANA(t *testing.T) {
	assert.Equal(t, []string{ReferenceSourceICANNGTLDs, ReferenceSourceIANATLDs, ReferenceSourceIANARDAPBootstrap, ReferenceSourceIANARDAP, ReferenceSourceICANNGTLDApplications, ReferenceSourcePublicSuffixList, ReferenceSourceIANARegistrars, ReferenceSourceICANNRegistrars, ReferenceSourceICANNSpec5}, ReferenceSources())
	for _, source := range ReferenceSources() {
		assert.LessOrEqual(t, len(source), 32, "reference_sets keys a source in 32 characters")
		assert.Equal(t, source == ReferenceSourceIANARDAP, ReferenceSourceWalked(source))
		assert.Equal(t, source == ReferenceSourceIANARegistrars || source == ReferenceSourceICANNSpec5, ReferenceSourceGuarded(source))
	}
}

func TestNewRootTLD(t *testing.T) {
	be, err := NewRootTLD(" BE ")
	require.NoError(t, err)
	assert.Equal(t, RootTLD{Name: "be"}, *be)

	rf, err := NewRootTLD("XN--P1AI")
	require.NoError(t, err)
	assert.Equal(t, "xn--p1ai", rf.Name)
	assert.Equal(t, "рф", rf.ULabel)

	_, err = NewRootTLD("co.uk")
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
	_, err = NewRootTLD("")
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
}

func TestNewRootTLDRecord(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	registered := time.Date(1988, 8, 5, 2, 0, 0, 0, time.FixedZone("CEST", 2*3600))
	valid := func() RootTLDRecord {
		return RootTLDRecord{
			Name: " BE. ", Manager: "  DNS Belgium vzw/asbl ",
			Administrative: &RootTLDContact{Name: " CEO ", Organisation: "DNS Belgium vzw/asbl", Email: " iana-admin@dnsbelgium.be ", Phone: " +32 16 28 49 70 "},
			Technical:      &RootTLDContact{},
			Nameservers:    []string{"B.NSSET.BE.", "a.nsset.be", "a.nsset.be", " "},
			DSRecords:      []RootDSRecord{{KeyTag: 45588, Algorithm: 13, DigestType: 2, Digest: " 687575c3f0fa4570be3ac23af40ffafc5e28a8de69de855a2db1fb9b4d277319 "}},
			RegisteredOn:   &registered, RegistryURL: " https://www.dnsbelgium.be ", FetchedAt: now,
		}
	}

	r, err := NewRootTLDRecord(valid())
	require.NoError(t, err)
	assert.Equal(t, "be", r.Name)
	assert.Equal(t, "DNS Belgium vzw/asbl", r.Manager)
	assert.Equal(t, RootTLDContact{Name: "CEO", Organisation: "DNS Belgium vzw/asbl", Email: "iana-admin@dnsbelgium.be", Phone: "+32 16 28 49 70"}, *r.Administrative)
	assert.Nil(t, r.Technical, "a contact with nothing in it is no contact")
	assert.Equal(t, []string{"a.nsset.be", "b.nsset.be"}, r.Nameservers, "lower-case, no trailing dot, once, sorted")
	assert.Equal(t, "687575C3F0FA4570BE3AC23AF40FFAFC5E28A8DE69DE855A2DB1FB9B4D277319", r.DSRecords[0].Digest)
	assert.Equal(t, time.UTC, r.RegisteredOn.Location())
	assert.Equal(t, "https://www.dnsbelgium.be", r.RegistryURL)

	t.Run("what is optional and out of form is left out", func(t *testing.T) {
		for _, url := range []string{"javascript:alert(1)", "ftp://x.example", "www.dnsbelgium.be", "https://user:pw@x.example/", "https://"} {
			in := valid()
			in.RegistryURL = url
			r, err := NewRootTLDRecord(in)
			require.NoError(t, err)
			assert.Empty(t, r.RegistryURL, url)
		}
		for _, email := range []string{"no-at-sign", "@dnsbelgium.be", "admin@", "two words@dnsbelgium.be"} {
			in := valid()
			in.Administrative.Email = email
			r, err := NewRootTLDRecord(in)
			require.NoError(t, err)
			assert.Empty(t, r.Administrative.Email, email)
			assert.Equal(t, "CEO", r.Administrative.Name, "the rest of the contact stands")
		}
		long := valid()
		long.Manager = strings.Repeat("m", 256)
		long.RegistryURL = "https://www.dnsbelgium.be/" + strings.Repeat("p", 256)
		long.Administrative.Phone = strings.Repeat("1", 256)
		kept, err := NewRootTLDRecord(long)
		require.NoError(t, err, "a text too long to store does not cost the TLD its record")
		assert.Empty(t, kept.Manager)
		assert.Empty(t, kept.RegistryURL)
		assert.Empty(t, kept.Administrative.Phone)
		assert.Equal(t, "CEO", kept.Administrative.Name)
		assert.Len(t, kept.Nameservers, 2)

		in := valid()
		in.Nameservers, in.DSRecords = nil, nil
		r, err := NewRootTLDRecord(in)
		require.NoError(t, err)
		assert.NotNil(t, r.Nameservers, "empty lists, not null, in the answer")
		assert.NotNil(t, r.DSRecords)
	})

	refused := map[string]func(*RootTLDRecord){
		"no name":       func(r *RootTLDRecord) { r.Name = "" },
		"not a TLD":     func(r *RootTLDRecord) { r.Name = "dnsbelgium.be" },
		"no fetch time": func(r *RootTLDRecord) { r.FetchedAt = time.Time{} },
		"a name server with a space": func(r *RootTLDRecord) {
			r.Nameservers = []string{"a nsset.be"}
		},
		"too many name servers": func(r *RootTLDRecord) {
			r.Nameservers = nil
			for i := 0; i < 33; i++ {
				r.Nameservers = append(r.Nameservers, strings.Repeat("a", i+1)+".nsset.be")
			}
		},
		"too many DS records": func(r *RootTLDRecord) { r.DSRecords = make([]RootDSRecord, 17) },
		"a digest not in hex": func(r *RootTLDRecord) { r.DSRecords[0].Digest = "XYZ" },
		"no digest":           func(r *RootTLDRecord) { r.DSRecords[0].Digest = "" },
		"a key tag out of range": func(r *RootTLDRecord) {
			r.DSRecords[0].KeyTag = 70000
		},
	}
	for name, breakIt := range refused {
		t.Run(name, func(t *testing.T) {
			in := valid()
			breakIt(&in)
			_, err := NewRootTLDRecord(in)
			assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
		})
	}
}

func TestNewRootTLDList(t *testing.T) {
	gen := time.Date(2026, 12, 20, 7, 7, 2, 0, time.UTC)
	now := gen.Add(26 * time.Hour)
	tlds := []RootTLD{{Name: "nl"}, {Name: "be"}}

	list, err := NewRootTLDList(tlds, 1, gen, "https://data.iana.org/x", now)
	require.NoError(t, err)
	assert.Equal(t, "be", list.TLDs[0].Name, "sorted")
	assert.Equal(t, "nl", tlds[0].Name, "the caller's slice is left as it was")
	assert.Equal(t, ReferenceSetStatus{Source: ReferenceSourceIANATLDs, GeneratedAt: gen, FetchedAt: now, URL: "https://data.iana.org/x", Entries: 2, Rejected: 1}, list.Status())

	_, err = NewRootTLDList(tlds, 0, time.Time{}, "", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
	_, err = NewRootTLDList(nil, 0, gen, "", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
	_, err = NewRootTLDList(tlds, 3, gen, "", now)
	assert.ErrorIs(t, err, ErrReferenceEntriesRejects)
	_, err = NewRootTLDList([]RootTLD{{Name: "be"}, {Name: "be"}}, 0, gen, "", now)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
}

func TestNewRDAPBootstrap(t *testing.T) {
	gen := time.Date(2026, 12, 2, 20, 0, 3, 0, time.UTC)
	svc, err := NewRDAPService("AMSTERDAM", " https://rdap.nic.amsterdam/ ")
	require.NoError(t, err)
	assert.Equal(t, RDAPService{Name: "amsterdam", BaseURL: "https://rdap.nic.amsterdam/"}, *svc)
	_, err = NewRDAPService("kg", "http://rdap.cctld.kg/")
	assert.NoError(t, err, "http is still published for a few ccTLDs")
	for _, bad := range []string{"", "rdap.nic.amsterdam", "ftp://rdap.nic.amsterdam/", "https://" + strings.Repeat("a", 260) + ".example/"} {
		_, err = NewRDAPService("amsterdam", bad)
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid, bad)
	}
	_, err = NewRDAPService("nic.amsterdam", "https://rdap.nic.amsterdam/")
	assert.ErrorIs(t, err, ErrReferenceEntryInvalid)

	b, err := NewRDAPBootstrap([]RDAPService{{Name: "com", BaseURL: "https://c/"}, *svc}, 0, gen, "https://data.iana.org/rdap/dns.json", gen)
	require.NoError(t, err)
	assert.Equal(t, "amsterdam", b.Services[0].Name)
	assert.Equal(t, ReferenceSourceIANARDAPBootstrap, b.Status().Source)
	assert.Equal(t, 2, b.Status().Entries)
	_, err = NewRDAPBootstrap(nil, 0, gen, "", gen)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
	_, err = NewRDAPBootstrap([]RDAPService{*svc, *svc}, 0, gen, "", gen)
	assert.ErrorIs(t, err, ErrReferenceMalformed)
}

func TestTLDReference_SuggestTLDType(t *testing.T) {
	gtlds, root, contract := &ReferenceSetStatus{Source: ReferenceSourceICANNGTLDs}, &RootTLD{}, &GTLDContract{}
	cases := []struct {
		why  string
		ref  TLDReference
		want TLDType
	}{
		{"a contracted gTLD", TLDReference{Name: "amsterdam", GTLDContract: contract, ICANNGTLDs: gtlds, RootTLD: root}, TLDTypeGTLD},
		{"a contracted gTLD not delegated yet", TLDReference{Name: "hotel", GTLDContract: contract, ICANNGTLDs: gtlds}, TLDTypeGTLD},
		{"an IDN gTLD", TLDReference{Name: "xn--3ds443g", GTLDContract: contract, ICANNGTLDs: gtlds, RootTLD: root}, TLDTypeGTLD},
		{"a ccTLD", TLDReference{Name: "be", ICANNGTLDs: gtlds, RootTLD: root}, TLDTypeCCTLD},
		{"an IDN ccTLD, which its length takes for a gTLD", TLDReference{Name: "xn--p1ai", ICANNGTLDs: gtlds, RootTLD: root}, TLDTypeCCTLD},
		{"in the root, no agreement, neither two letters nor an IDN", TLDReference{Name: "arpa", ICANNGTLDs: gtlds, RootTLD: root}, ""},
		{"two letters that are not in the root", TLDReference{Name: "zz", ICANNGTLDs: gtlds}, ""},
		{"an IDN that is in no source", TLDReference{Name: "xn--p1ai", ICANNGTLDs: gtlds}, ""},
		{"a ccTLD while gtlds.json was never fetched", TLDReference{Name: "be", RootTLD: root}, ""},
		{"nothing known", TLDReference{Name: "example"}, ""},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, tc.ref.SuggestTLDType(), tc.why)
	}
}

func TestTLD_SetType(t *testing.T) {
	rf, err := NewTLD("xn--p1ai", "ry-id")
	require.NoError(t, err)
	assert.Equal(t, TLDType(TLDTypeGTLD), rf.Type, "the guess from the name's length takes an IDN ccTLD for a gTLD")
	require.NoError(t, rf.SetType(TLDTypeCCTLD))
	assert.Equal(t, TLDType(TLDTypeCCTLD), rf.Type)

	be, err := NewTLD("be", "ry-id")
	require.NoError(t, err)
	require.NoError(t, be.SetType(TLDTypeGTLD), "the caller's choice stands, whatever the name's length")
	assert.Equal(t, TLDType(TLDTypeGTLD), be.Type)

	for _, bad := range []TLDType{"", "ccTLD", "Generic", "sponsored"} {
		err := be.SetType(bad)
		assert.ErrorIs(t, err, ErrInvalidTLDType, string(bad))
	}
	assert.Equal(t, TLDType(TLDTypeGTLD), be.Type, "a refused type changes nothing")
	assert.ErrorIs(t, be.SetType(TLDTypeSLD), ErrInvalidTLDType, "a name without a dot is not a second-level TLD")

	couk, err := NewTLD("co.uk", "ry-id")
	require.NoError(t, err)
	assert.Equal(t, TLDType(TLDTypeSLD), couk.Type)
	assert.ErrorIs(t, couk.SetType(TLDTypeCCTLD), ErrInvalidTLDType, "a name with a dot is a second-level TLD")
	assert.NoError(t, couk.SetType(TLDTypeSLD))
}
