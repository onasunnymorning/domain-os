package reference

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The Public Suffix List (ADR 0027): a community list, maintained by
// volunteers at publicsuffix.org, of the names under which the public can
// register. Its maintainers ask that it be fetched from publicsuffix.org
// only and no more than once a day; the once a day is the reference
// service's to keep (entities.ReferenceSourceDaily), the one request and its
// validator are kept here.

// FetchPublicSuffixList downloads and parses the list. stored is what this
// installation holds of it, nil when nothing: with it the request carries
// the validator the server gave last time (If-None-Match), and a list that
// has not changed is entities.ErrReferenceNotModified, with no body sent.
func (s *Sources) FetchPublicSuffixList(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.PublicSuffixSet, error) {
	const source = entities.ReferenceSourcePublicSuffixList
	target := s.url(source)
	if target == "" {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, source)
	}
	var cond condition
	if stored != nil {
		cond = condition{since: stored.GeneratedAt, etag: stored.ETag}
	}
	body, header, err := s.fetch(ctx, source, target, "text/plain", cond, s.cfg.MaxBytes)
	if err != nil {
		return nil, err
	}
	return ParsePublicSuffixList(body, redacted(target), header.Get("ETag"), s.now())
}

// publicSuffixVersion finds when the list was generated, in its header:
// "// VERSION: 2026-12-18_13-31-53_UTC".
var publicSuffixVersion = regexp.MustCompile(`^//\s*VERSION:\s*(\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2})_UTC\s*$`)

// ParsePublicSuffixList reads public_suffix_list.dat and keeps the rules of
// its ICANN section only. The section is found by its two marker comments;
// a file without them, in that order and once each, is refused
// (entities.ErrPublicSuffixListNoSection), which is also what a download cut
// short is. Everything outside the section is ignored, the private section
// (github.io and the like) included.
//
// Inside the section a blank line ends a block. The comment lines before a
// block's first rule are its heading, kept with each of its rules; a comment
// further down the block is a sub-heading and is not. A rule is the line up
// to its first white space. A rule that is not valid is left out and
// counted; a section with no rule (entities.ErrPublicSuffixListEmpty), or
// one that loses more rules than it keeps, is refused.
func ParsePublicSuffixList(body []byte, source, etag string, now time.Time) (*entities.PublicSuffixSet, error) {
	var (
		generatedAt     time.Time
		begun, ended    bool
		heading         []string
		blockHasRule    bool
		suffixes        = make([]entities.PublicSuffix, 0, 8000)
		rejected        int
		noSection       = func(why string) error { return fmt.Errorf("%w: %s", entities.ErrPublicSuffixListNoSection, why) }
		lines           = bufio.NewScanner(bytes.NewReader(body))
		longestLineSeen = 64 << 10
	)
	lines.Buffer(make([]byte, 0, longestLineSeen), longestLineSeen)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		switch line {
		case entities.PublicSuffixICANNBegin:
			if begun {
				return nil, noSection("the begin marker is there twice")
			}
			begun, heading, blockHasRule = true, nil, false
			continue
		case entities.PublicSuffixICANNEnd:
			if !begun || ended {
				return nil, noSection("the end marker is not after one begin marker")
			}
			ended = true
			continue
		}
		if !begun {
			if m := publicSuffixVersion.FindStringSubmatch(line); m != nil && generatedAt.IsZero() {
				if t, err := time.Parse("2006-01-02_15-04-05", m[1]); err == nil {
					generatedAt = t.UTC()
				}
			}
			continue
		}
		if ended {
			continue
		}
		switch {
		case line == "":
			heading, blockHasRule = nil, false
		case strings.HasPrefix(line, "//"):
			if !blockHasRule {
				heading = append(heading, strings.TrimSpace(strings.TrimPrefix(line, "//")))
			}
		default:
			blockHasRule = true
			suffix, err := entities.NewPublicSuffix(strings.Fields(line)[0], heading)
			if err != nil {
				rejected++
				continue
			}
			suffixes = append(suffixes, *suffix)
		}
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("%w: the Public Suffix List: %w", entities.ErrReferenceMalformed, err)
	}
	if !begun || !ended {
		return nil, noSection("a marker is missing")
	}
	return entities.NewPublicSuffixSet(suffixes, rejected, generatedAt, source, etag, now)
}
