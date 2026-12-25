package entities

import (
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

// NameWithoutInvisibleCharacters returns name with the characters nobody
// can see taken out of its labels, and the characters it took out. It is for
// a host or domain name that was pasted with a zero-width space, a byte-order
// mark, a word joiner or the like in it: the name is not valid, looks right
// on every screen, and names nothing that resolves.
//
// An A-label ("xn--...") is decoded first, since that is where such a
// character ends up when a registrar's system encodes what was pasted, and
// encoded again afterwards if anything visible outside ASCII is left.
//
// ok is true only when something was removed and what is left is a valid
// name (NewDomainName). The result is a proposal: whether the name without
// the character is the name that was meant is for a person to say.
func NameWithoutInvisibleCharacters(name string) (clean string, removed []rune, ok bool) {
	labels := strings.Split(strings.ToLower(strings.Trim(strings.TrimSpace(name), ".")), ".")
	for i, label := range labels {
		decoded := label
		if strings.HasPrefix(label, "xn--") {
			u, err := idna.Punycode.ToUnicode(label)
			if err != nil {
				continue
			}
			decoded = u
		}
		var kept strings.Builder
		before := len(removed)
		for _, r := range decoded {
			if isInvisibleInName(r) {
				removed = append(removed, r)
				continue
			}
			kept.WriteRune(r)
		}
		if len(removed) == before {
			continue
		}
		a, err := idna.Punycode.ToASCII(kept.String())
		if err != nil || a == "" {
			// Nothing visible is left of the label: there is no name to propose.
			return "", removed, false
		}
		labels[i] = a
	}
	if len(removed) == 0 {
		return "", nil, false
	}
	dn, err := NewDomainName(strings.Join(labels, "."))
	if err != nil || dn == nil {
		return "", removed, false
	}
	return dn.String(), removed, true
}

// isInvisibleInName reports whether r draws nothing: a format character
// (zero-width space and joiners, word joiner, byte-order mark, direction
// marks, soft hyphen), a control character or white space.
func isInvisibleInName(r rune) bool {
	return unicode.Is(unicode.Cf, r) || unicode.IsControl(r) || unicode.IsSpace(r)
}
