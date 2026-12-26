package entities

import "testing"

func TestNameWithoutInvisibleCharacters(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      string
		want    string
		removed []rune
		ok      bool
	}{
		{"zero-width space encoded in an A-label", "xn--ns3-4m0a.example.com", "ns3.example.com", []rune{0x200B}, true},
		{"word joiner encoded in an A-label", "xn--ns2-uw0a.example.com", "ns2.example.com", []rune{0x2060}, true},
		{"two of them in one label", "xn--dns1-u76a6200m.example.com", "dns1.example.com", []rune{0x200B, 0xFEFF}, true},
		{"raw in the name", "ns1\u200b.example.com", "ns1.example.com", []rune{0x200B}, true},
		{"upper case, trailing dot", "XN--NS3-4M0A.Example.COM.", "ns3.example.com", []rune{0x200B}, true},
		{"a valid name is left alone", "ns1.example.com", "", nil, false},
		{"a real IDN label is left alone", "xn--mnchen-3ya.example", "", nil, false},
		{"invalid for another reason", "-ns1.example.com", "", nil, false},
		{"nothing visible is left in the label", "\u200b.example.com", "", []rune{0x200B}, false},
		// "می" + zero-width non-joiner + "خواهم": the joiner is part of the word.
		{"a label of another script is not touched", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645.example", "", []rune{0x200C}, false},
		{"empty", "", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, removed, ok := NameWithoutInvisibleCharacters(tc.in)
			if got != tc.want || ok != tc.ok || string(removed) != string(tc.removed) {
				t.Errorf("NameWithoutInvisibleCharacters(%q) = %q, %U, %v; want %q, %U, %v", tc.in, got, removed, ok, tc.want, tc.removed, tc.ok)
			}
		})
	}
}
