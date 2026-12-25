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
// character ends up when a registrar's system encodes what was pasted.
//
// ok is true only when something was removed, every label it was removed
// from is plain ASCII afterwards, and what is left is a valid name
// (NewDomainName). The result is a proposal: whether the name without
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
		// Only a label that is plain ASCII once they are gone is proposed.
		// In a label of another script a format character can be part of
		// the word (the zero-width joiner and non-joiner in Persian and
		// Indic text), and without it the label is another name.
		left := kept.String()
		if left == "" || !isASCII(left) {
			return "", removed, false
		}
		labels[i] = left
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

// isASCII reports whether s holds only ASCII characters.
func isASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}
