package reference

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

const publicSuffixURL = "https://publicsuffix.org/list/public_suffix_list.dat"

func TestParsePublicSuffixList_Fixture(t *testing.T) {
	set, err := ParsePublicSuffixList(testdata(t, "public_suffix_list.dat"), publicSuffixURL, `"07fd"`, rootNow)
	require.NoError(t, err)

	assert.Len(t, set.Suffixes, 104, "the rules of the ICANN section, and none of the private section's")
	assert.Zero(t, set.Rejected)
	assert.Equal(t, time.Date(2026, 12, 18, 13, 31, 53, 0, time.UTC), set.GeneratedAt, "the VERSION line")
	assert.Equal(t, rootNow, set.FetchedAt)
	status := set.Status()
	assert.Equal(t, entities.ReferenceSourcePublicSuffixList, status.Source)
	assert.Equal(t, 104, status.Entries)
	assert.Equal(t, `"07fd"`, status.ETag)
	assert.Equal(t, publicSuffixURL, status.URL)

	rules := map[string]entities.PublicSuffix{}
	for i, p := range set.Suffixes {
		rules[p.Rule] = p
		if i > 0 {
			assert.LessOrEqual(t, set.Suffixes[i-1].Suffix, p.Suffix, "sorted by suffix")
		}
	}

	t.Run("a ccTLD and its second-level zones share the block's heading", func(t *testing.T) {
		const heading = "uk : https://www.iana.org/domains/root/db/uk.html"
		assert.Equal(t, entities.PublicSuffix{Rule: "uk", Suffix: "uk", TLD: "uk", Kind: entities.PublicSuffixNormal, Comment: heading}, rules["uk"])
		assert.Equal(t, entities.PublicSuffix{Rule: "co.uk", Suffix: "co.uk", TLD: "uk", Kind: entities.PublicSuffixNormal, Comment: heading}, rules["co.uk"])
		assert.NotContains(t, rules["uk"].Comment, "Submitted by", "who submitted the block is not kept")
	})

	t.Run("the heading is the comment before the block's first rule, not the ones further down", func(t *testing.T) {
		const heading = "au : https://www.iana.org/domains/root/db/au.html\nhttps://www.auda.org.au/"
		assert.Equal(t, heading, rules["au"].Comment)
		assert.Equal(t, heading, rules["com.au"].Comment, "\"2LDs\" is a sub-heading")
		assert.Equal(t, heading, rules["wa.gov.au"].Comment)
		assert.Equal(t, 3, rules["act.edu.au"].Labels())
		assert.NotContains(t, rules, "eq.edu.au", "a name in a comment is not a rule")
	})

	t.Run("a wildcard and its exception", func(t *testing.T) {
		assert.Equal(t, entities.PublicSuffix{Rule: "*.ck", Suffix: "ck", TLD: "ck", Kind: entities.PublicSuffixWildcard, Comment: "ck : https://www.iana.org/domains/root/db/ck.html"}, rules["*.ck"])
		assert.Equal(t, entities.PublicSuffixException, rules["!www.ck"].Kind)
		assert.Equal(t, "www.ck", rules["!www.ck"].Suffix)
		assert.NotContains(t, rules, "ck", "ck has no rule of its own")
		assert.Equal(t, "sch.uk", rules["*.sch.uk"].Suffix, "a wildcard below the second level")
	})

	t.Run("names listed in Unicode", func(t *testing.T) {
		assert.Equal(t, "рф", rules["xn--p1ai"].ULabel)
		assert.Equal(t, "xn--p1ai", rules["xn--p1ai"].TLD)
		assert.Equal(t, "xn--p1ai (\"rf\", Russian-Cyrillic) : RU\nhttps://cctld.ru/files/pdf/docs/en/rules_ru-rf.pdf", rules["xn--p1ai"].Comment)
		assert.Equal(t, "公司.cn", rules["xn--55qx5d.cn"].ULabel)
		assert.Equal(t, "cn", rules["xn--55qx5d.cn"].TLD)
	})

	t.Run("a new gTLD carries its operator", func(t *testing.T) {
		assert.Equal(t, "amsterdam : Gemeente Amsterdam\nhttps://www.iana.org/domains/root/db/amsterdam.html", rules["amsterdam"].Comment)
	})

	t.Run("the private section is not registry data", func(t *testing.T) {
		for _, private := range []string{"github.io", "githubusercontent.com", "uk.app"} {
			assert.NotContains(t, rules, private)
		}
		assert.Contains(t, string(testdata(t, "public_suffix_list.dat")), "\ngithub.io\n", "it is in the file")
	})
}

func TestParsePublicSuffixList_Refusals(t *testing.T) {
	const (
		begin = entities.PublicSuffixICANNBegin + "\n"
		end   = entities.PublicSuffixICANNEnd + "\n"
		head  = "// VERSION: 2026-12-18_13-31-53_UTC\n\n"
	)
	parse := func(body string) (*entities.PublicSuffixSet, error) {
		return ParsePublicSuffixList([]byte(body), publicSuffixURL, "", rootNow)
	}

	for name, body := range map[string]string{
		"no markers at all":        head + "// be\nbe\nac.be\n",
		"an error page":            "<html>\n<head><title>502 Bad Gateway</title></head>\n</html>\n",
		"an empty body":            "",
		"a download cut short":     head + begin + "// be\nbe\nac.be\n",
		"only the end marker":      head + "be\n" + end,
		"the markers swapped":      head + end + "be\n" + begin,
		"the begin marker twice":   head + begin + "be\n" + begin + "uk\n" + end,
		"the end marker twice":     head + begin + "be\n" + end + "uk\n" + end,
		"only the private section": head + "// ===BEGIN PRIVATE DOMAINS===\ngithub.io\n// ===END PRIVATE DOMAINS===\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parse(body)
			assert.ErrorIs(t, err, entities.ErrPublicSuffixListNoSection)
		})
	}

	t.Run("a section with no rules would replace everything with nothing", func(t *testing.T) {
		_, err := parse(head + begin + "\n// nothing here\n\n" + end + "// ===BEGIN PRIVATE DOMAINS===\ngithub.io\n// ===END PRIVATE DOMAINS===\n")
		assert.ErrorIs(t, err, entities.ErrPublicSuffixListEmpty)
	})

	t.Run("more rules lost than kept", func(t *testing.T) {
		_, err := parse(head + begin + "be\n!be\na.*.be\n" + end)
		assert.ErrorIs(t, err, entities.ErrReferenceEntriesRejects)
	})

	t.Run("a rule that is not valid is left out and counted", func(t *testing.T) {
		set, err := parse(head + begin + "// be : DNS Belgium\nbe\nac.be\na.*.be\n\nuk\nuk\n" + end)
		require.NoError(t, err)
		assert.Len(t, set.Suffixes, 3)
		assert.Equal(t, 2, set.Rejected, "one invalid, one listed twice")
	})

	t.Run("the section is found by its markers, wherever they are", func(t *testing.T) {
		set, err := parse("// preamble\nnot-a-rule.example\n\n\n\n" + head + "\r\n" + begin + "\r\n// be : DNS Belgium\r\nbe   // trailing text is not part of the rule\r\n" + end + "after.example\n")
		require.NoError(t, err)
		require.Len(t, set.Suffixes, 1)
		assert.Equal(t, "be", set.Suffixes[0].Rule)
		assert.Equal(t, "be : DNS Belgium", set.Suffixes[0].Comment)
	})

	t.Run("a list that states no version is as old as its fetch", func(t *testing.T) {
		set, err := parse(begin + "be\n" + end)
		require.NoError(t, err)
		assert.Equal(t, rootNow, set.GeneratedAt)
		set, err = parse("// VERSION: soon\n" + begin + "be\n" + end)
		require.NoError(t, err)
		assert.Equal(t, rootNow, set.GeneratedAt)
	})

	t.Run("a VERSION line inside the section is a comment, not the version", func(t *testing.T) {
		set, err := parse(begin + "// VERSION: 2020-01-01_00-00-00_UTC\nbe\n" + end)
		require.NoError(t, err)
		assert.Equal(t, rootNow, set.GeneratedAt)
	})
}

func TestSources_FetchPublicSuffixList(t *testing.T) {
	ctx := context.Background()
	body := testdata(t, "public_suffix_list.dat")
	const etag = `"07fdf5994424c00d5c13c30dfdd47d25"`

	var seen http.Header
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		seen = r.Header.Clone()
		w.Header().Set("ETag", etag)
		// The server dates the file a few seconds after the file's own
		// VERSION, as publicsuffix.org does.
		w.Header().Set("Last-Modified", "Fri, 18 Dec 2026 13:32:02 GMT")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	sources := NewSources(Config{PublicSuffixListURL: srv.URL + "/list/public_suffix_list.dat?token=secret"}, nil)
	sources.now = func() time.Time { return rootNow }
	assert.True(t, sources.Enabled(entities.ReferenceSourcePublicSuffixList))

	set, err := sources.FetchPublicSuffixList(ctx, nil)
	require.NoError(t, err)
	assert.Len(t, set.Suffixes, 104)
	assert.Equal(t, etag, set.ETag, "the validator is kept for the next request")
	assert.Equal(t, srv.URL+"/list/public_suffix_list.dat", set.URL, "stored without its query string")
	assert.Empty(t, seen.Get("If-None-Match"), "nothing stored, nothing to be conditional on")
	assert.Empty(t, seen.Get("If-Modified-Since"))
	assert.Equal(t, "domain-os-reference/1", seen.Get("User-Agent"))

	stored := set.Status()
	_, err = sources.FetchPublicSuffixList(ctx, &stored)
	assert.ErrorIs(t, err, entities.ErrReferenceNotModified, "an unchanged list is not downloaded again")
	assert.Equal(t, etag, seen.Get("If-None-Match"))
	assert.Empty(t, seen.Get("If-Modified-Since"), "the tag is exact; the VERSION time is seconds older than the server's date and would never match")
	assert.Equal(t, 2, requests, "one request a call")

	t.Run("without a stored tag it falls back on the generation time", func(t *testing.T) {
		stored := set.Status()
		stored.ETag = ""
		_, err := sources.FetchPublicSuffixList(ctx, &stored)
		require.NoError(t, err)
		assert.Equal(t, "Fri, 18 Dec 2026 13:31:53 GMT", seen.Get("If-Modified-Since"))
	})

	t.Run("turned off", func(t *testing.T) {
		off := NewSources(Config{}, nil)
		assert.False(t, off.Enabled(entities.ReferenceSourcePublicSuffixList))
		_, err := off.FetchPublicSuffixList(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceSourceDisabled)
	})

	t.Run("a server error is a failed fetch, and the URL in it carries no query string", func(t *testing.T) {
		down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
		defer down.Close()
		_, err := NewSources(Config{PublicSuffixListURL: down.URL + "/list.dat?token=secret"}, nil).FetchPublicSuffixList(ctx, nil)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.NotContains(t, err.Error(), "secret")
	})

	t.Run("a file over the cap is refused", func(t *testing.T) {
		_, err := NewSources(Config{PublicSuffixListURL: srv.URL, MaxBytes: 1024}, nil).FetchPublicSuffixList(ctx, nil)
		assert.ErrorIs(t, err, entities.ErrReferenceResponseLarge)
	})
}

// TestParsePublicSuffixList_LiveFile parses a full copy of the list, to
// check that nothing in it is rejected. The list is not fetched by a test:
// download it once (its maintainers ask for no more than one request a day)
// and name the file in PUBLIC_SUFFIX_LIST_FILE.
func TestParsePublicSuffixList_LiveFile(t *testing.T) {
	path := os.Getenv("PUBLIC_SUFFIX_LIST_FILE")
	if path == "" {
		t.Skip("PUBLIC_SUFFIX_LIST_FILE names no downloaded copy of the list")
	}
	body, err := os.ReadFile(path) // #nosec G703 -- opt-in test; the path is one the developer running it names
	require.NoError(t, err)
	set, err := ParsePublicSuffixList(body, publicSuffixURL, "", rootNow)
	require.NoError(t, err)

	// Count the section's rules independently of the parser.
	text := string(body)
	section := text[strings.Index(text, entities.PublicSuffixICANNBegin):strings.Index(text, entities.PublicSuffixICANNEnd)]
	want := 0
	for _, line := range strings.Split(section, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "//") {
			want++
		}
	}
	assert.Zero(t, set.Rejected, "nothing in the live list is rejected")
	assert.Len(t, set.Suffixes, want)
	assert.NotEqual(t, rootNow, set.GeneratedAt, "the VERSION line was read")
	kinds := map[entities.PublicSuffixKind]int{}
	longest := 0
	for _, p := range set.Suffixes {
		kinds[p.Kind]++
		if len(p.Comment) > longest {
			longest = len(p.Comment)
		}
		assert.NotContains(t, p.Comment, "@", p.Rule)
	}
	t.Logf("%d rules (%d normal, %d wildcard, %d exception), generated %s, longest heading %d bytes",
		len(set.Suffixes), kinds[entities.PublicSuffixNormal], kinds[entities.PublicSuffixWildcard], kinds[entities.PublicSuffixException], set.GeneratedAt.Format(time.RFC3339), longest)
}
