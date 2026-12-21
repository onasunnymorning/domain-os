package entities

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPublicSuffix(t *testing.T) {
	t.Run("a second-level zone", func(t *testing.T) {
		p, err := NewPublicSuffix("co.uk", []string{"uk : https://www.iana.org/domains/root/db/uk.html", "Submitted by registry <someone@example.org>"})
		require.NoError(t, err)
		assert.Equal(t, PublicSuffix{Rule: "co.uk", Suffix: "co.uk", TLD: "uk", Kind: PublicSuffixNormal, Comment: "uk : https://www.iana.org/domains/root/db/uk.html"}, *p,
			"the line naming who submitted the block is not kept")
		assert.Equal(t, 2, p.Labels())
	})

	t.Run("a top-level domain", func(t *testing.T) {
		p, err := NewPublicSuffix(" BE ", nil)
		require.NoError(t, err)
		assert.Equal(t, "be", p.Suffix)
		assert.Equal(t, "be", p.TLD)
		assert.Equal(t, 1, p.Labels())
		assert.Empty(t, p.Comment)
	})

	t.Run("a wildcard", func(t *testing.T) {
		p, err := NewPublicSuffix("*.ck", nil)
		require.NoError(t, err)
		assert.Equal(t, PublicSuffixWildcard, p.Kind)
		assert.Equal(t, "ck", p.Suffix, "the rule is about ck")
		assert.Equal(t, "*.ck", p.Rule)
	})

	t.Run("an exception", func(t *testing.T) {
		p, err := NewPublicSuffix("!www.ck", nil)
		require.NoError(t, err)
		assert.Equal(t, PublicSuffixException, p.Kind)
		assert.Equal(t, "www.ck", p.Suffix)
		assert.Equal(t, "ck", p.TLD)
		assert.Equal(t, "!www.ck", p.Rule)
	})

	t.Run("a name listed in Unicode keeps that form beside its A-label", func(t *testing.T) {
		p, err := NewPublicSuffix("公司.cn", nil)
		require.NoError(t, err)
		assert.Equal(t, "xn--55qx5d.cn", p.Suffix)
		assert.Equal(t, "公司.cn", p.ULabel)
		assert.Equal(t, "cn", p.TLD)

		p, err = NewPublicSuffix("рф", nil)
		require.NoError(t, err)
		assert.Equal(t, "xn--p1ai", p.Suffix)
		assert.Equal(t, "xn--p1ai", p.TLD)
		assert.Equal(t, "рф", p.ULabel)
	})

	t.Run("a name listed as an A-label gets the Unicode form it decodes to", func(t *testing.T) {
		p, err := NewPublicSuffix("xn--p1ai", nil)
		require.NoError(t, err)
		assert.Equal(t, "рф", p.ULabel)
	})

	t.Run("a heading line with an email address in it is not kept", func(t *testing.T) {
		p, err := NewPublicSuffix("pk", []string{"pk : https://www.pknic.net.pk/domain-structure.html", "Contact Email: staff@pknic.net.pk", "Confirmed by registry 2008-06-08", "added at request of <tech-team@nic.ir>, 2010-04-16", "see @handle"})
		require.NoError(t, err)
		assert.Equal(t, "pk : https://www.pknic.net.pk/domain-structure.html\nsee @handle", p.Comment)
	})

	t.Run("a long heading is cut at a line end", func(t *testing.T) {
		line := strings.Repeat("x", 400)
		p, err := NewPublicSuffix("be", []string{line, line, line})
		require.NoError(t, err)
		assert.Equal(t, line+"\n"+line, p.Comment)
	})

	for name, rule := range map[string]string{
		"empty":                         "",
		"only a marker":                 "*.",
		"only an exception mark":        "!",
		"a wildcard in the middle":      "a.*.uk",
		"two markers":                   "!*.uk",
		"an exception for a TLD":        "!uk",
		"an empty label":                "co..uk",
		"a trailing dot":                "co.uk.",
		"a space":                       "co uk",
		"a URL":                         "https://example.org/",
		"a label longer than DNS takes": strings.Repeat("a", 64) + ".uk",
		"markup":                        "<html>",
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			_, err := NewPublicSuffix(rule, nil)
			assert.ErrorIs(t, err, ErrReferenceEntryInvalid)
		})
	}
}

func TestNormalizeReferenceDomainName(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"uk", "uk"},
		{" .CO.UK. ", "co.uk"},
		{"公司.cn", "xn--55qx5d.cn"},
		{"xn--p1ai", "xn--p1ai"},
	} {
		got, err := NormalizeReferenceDomainName(tc.raw)
		require.NoError(t, err, tc.raw)
		assert.Equal(t, tc.want, got)
	}
	for _, raw := range []string{"", " . ", "co..uk", "two words", strings.Repeat("a", 64), strings.Repeat("abcdefgh.", 32) + "uk"} {
		_, err := NormalizeReferenceDomainName(raw)
		assert.ErrorIs(t, err, ErrReferenceEntryInvalid, raw)
	}
}

func TestNewPublicSuffixSet(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	version := time.Date(2026, 12, 18, 13, 31, 53, 0, time.UTC)
	rule := func(r string) PublicSuffix {
		p, err := NewPublicSuffix(r, nil)
		require.NoError(t, err)
		return *p
	}

	t.Run("sorted, with its freshness", func(t *testing.T) {
		set, err := NewPublicSuffixSet([]PublicSuffix{rule("uk"), rule("co.uk"), rule("be")}, 1, version, "https://publicsuffix.org/list/public_suffix_list.dat", `"abc"`, now)
		require.NoError(t, err)
		assert.Equal(t, []string{"be", "co.uk", "uk"}, []string{set.Suffixes[0].Suffix, set.Suffixes[1].Suffix, set.Suffixes[2].Suffix})
		assert.Equal(t, ReferenceSetStatus{Source: ReferenceSourcePublicSuffixList, GeneratedAt: version, FetchedAt: now, URL: "https://publicsuffix.org/list/public_suffix_list.dat", Entries: 3, Rejected: 1, ETag: `"abc"`}, set.Status())
	})

	t.Run("no rules is refused: it would replace everything with nothing", func(t *testing.T) {
		_, err := NewPublicSuffixSet(nil, 0, version, "u", "", now)
		assert.ErrorIs(t, err, ErrPublicSuffixListEmpty)
	})

	t.Run("more rules lost than kept is refused", func(t *testing.T) {
		_, err := NewPublicSuffixSet([]PublicSuffix{rule("be")}, 2, version, "u", "", now)
		assert.ErrorIs(t, err, ErrReferenceEntriesRejects)
	})

	t.Run("a rule listed twice is kept once and counted", func(t *testing.T) {
		set, err := NewPublicSuffixSet([]PublicSuffix{rule("be"), rule("ac.be"), rule("be")}, 0, version, "u", "", now)
		require.NoError(t, err)
		assert.Len(t, set.Suffixes, 2)
		assert.Equal(t, 1, set.Rejected)
	})

	t.Run("a list that states no version is as old as its fetch", func(t *testing.T) {
		set, err := NewPublicSuffixSet([]PublicSuffix{rule("be")}, 0, time.Time{}, "u", "", now)
		require.NoError(t, err)
		assert.Equal(t, now, set.GeneratedAt)
	})

	t.Run("a tag that is not a short printable line is not kept", func(t *testing.T) {
		for _, etag := range []string{"\"a\nb\"", strings.Repeat("a", 256), "\"é\""} {
			set, err := NewPublicSuffixSet([]PublicSuffix{rule("be")}, 0, version, "u", etag, now)
			require.NoError(t, err)
			assert.Empty(t, set.ETag)
		}
	})
}

func TestNewPublicSuffixFacts(t *testing.T) {
	rule := func(r, comment string) PublicSuffix {
		p, err := NewPublicSuffix(r, []string{comment})
		require.NoError(t, err)
		return *p
	}
	ck, www := rule("*.ck", "ck"), rule("!www.ck", "ck")

	t.Run("a name the list does not mention", func(t *testing.T) {
		f := NewPublicSuffixFacts("shop.uk", []PublicSuffix{rule("uk", "uk")}, nil)
		assert.False(t, f.Listed)
		assert.Empty(t, f.Rules, "the rule of the name above is not about this name")
		assert.NotNil(t, f.Rules)
		assert.NotNil(t, f.Zones)
	})

	t.Run("a rule of its own", func(t *testing.T) {
		f := NewPublicSuffixFacts("co.uk", []PublicSuffix{rule("co.uk", "uk"), rule("uk", "uk")}, nil)
		assert.True(t, f.Listed)
		require.Len(t, f.Rules, 1)
		assert.Equal(t, "co.uk", f.Rules[0].Rule)
	})

	t.Run("the wildcard of the name above", func(t *testing.T) {
		f := NewPublicSuffixFacts("co.ck", []PublicSuffix{ck}, nil)
		assert.True(t, f.Listed)
		assert.Equal(t, "*.ck", f.Rules[0].Rule)
	})

	t.Run("a wildcard of the name's own is about the names below it", func(t *testing.T) {
		f := NewPublicSuffixFacts("ck", []PublicSuffix{ck}, nil)
		assert.False(t, f.Listed, "*.ck lists co.ck, not ck")
		require.Len(t, f.Rules, 1, "and is still shown")

		f = NewPublicSuffixFacts("kawasaki.jp", []PublicSuffix{rule("*.kawasaki.jp", "jp"), rule("jp", "jp")}, nil)
		assert.False(t, f.Listed)
		require.Len(t, f.Rules, 1)

		f = NewPublicSuffixFacts("ck", []PublicSuffix{ck, rule("ck", "ck")}, nil)
		assert.True(t, f.Listed, "a rule that names it lists it")
	})

	t.Run("an exception takes the name out", func(t *testing.T) {
		f := NewPublicSuffixFacts("www.ck", []PublicSuffix{ck, www}, nil)
		assert.False(t, f.Listed)
		assert.Len(t, f.Rules, 2)
	})

	t.Run("a TLD with zones, said without their comments", func(t *testing.T) {
		f := NewPublicSuffixFacts("uk", []PublicSuffix{rule("uk", "uk : nominet")}, []PublicSuffix{rule("co.uk", "uk : nominet")})
		assert.True(t, f.Listed)
		assert.Equal(t, "uk : nominet", f.Rules[0].Comment)
		require.Len(t, f.Zones, 1)
		assert.Empty(t, f.Zones[0].Comment)
	})
}

func TestReferenceAskedOnDay(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 2, 0, time.UTC)
	assert.True(t, ReferenceAskedOnDay(now.Add(-time.Second), now))
	assert.True(t, ReferenceAskedOnDay(time.Date(2026, 12, 21, 23, 59, 59, 0, time.UTC), now))
	assert.False(t, ReferenceAskedOnDay(now.Add(-3*time.Second), now), "yesterday, however recent")
	assert.False(t, ReferenceAskedOnDay(time.Time{}, now), "never asked")
	// The day is UTC's, whatever zone the times are in.
	cet := time.FixedZone("CET", 3600)
	assert.True(t, ReferenceAskedOnDay(time.Date(2026, 12, 22, 0, 30, 0, 0, cet), time.Date(2026, 12, 21, 23, 45, 0, 0, time.UTC)))

	assert.True(t, ReferenceSourceDaily(ReferenceSourcePublicSuffixList))
	assert.False(t, ReferenceSourceDaily(ReferenceSourceICANNGTLDs))
}
