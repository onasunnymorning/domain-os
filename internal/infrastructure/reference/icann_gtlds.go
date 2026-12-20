package reference

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// GTLDsVersion is the version of gtlds.json this parser reads.
const GTLDsVersion = 2

// gtldsFile is gtlds.json, version 2, as ICANN publishes it.
type gtldsFile struct {
	Version   int         `json:"version"`
	UpdatedOn string      `json:"updatedOn"`
	GTLDs     []gtldEntry `json:"gTLDs"`
}

// gtldEntry is one gTLD of the file. Every field but the name can be null:
// a terminated agreement keeps its dates and loses the rest.
type gtldEntry struct {
	GTLD                          string  `json:"gTLD"`
	ULabel                        *string `json:"uLabel"`
	RegistryOperator              *string `json:"registryOperator"`
	RegistryOperatorCountryCode   *string `json:"registryOperatorCountryCode"`
	ApplicationID                 *string `json:"applicationId"`
	DateOfContractSignature       *string `json:"dateOfContractSignature"`
	DelegationDate                *string `json:"delegationDate"`
	RemovalDate                   *string `json:"removalDate"`
	ContractTerminated            *bool   `json:"contractTerminated"`
	Specification13               *bool   `json:"specification13"`
	ThirdOrLowerLevelRegistration *bool   `json:"thirdOrLowerLevelRegistration"`
}

// FetchGTLDContracts downloads and parses ICANN's gtlds.json. stored is
// what this installation holds of it, nil when nothing: with it, a file
// ICANN has not regenerated since is entities.ErrReferenceNotModified.
func (s *Sources) FetchGTLDContracts(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.GTLDContractSet, error) {
	body, err := s.get(ctx, entities.ReferenceSourceICANNGTLDs, "application/json", stored)
	if err != nil {
		return nil, err
	}
	return ParseGTLDs(body, redacted(s.cfg.GTLDsURL), s.now())
}

// ParseGTLDs reads gtlds.json. An entry that is not valid is left out and
// counted; a file of another version, with no generation time or that
// loses more entries than it keeps is refused.
func ParseGTLDs(body []byte, source string, now time.Time) (*entities.GTLDContractSet, error) {
	var file gtldsFile
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("%w: gtlds.json: %w", entities.ErrReferenceMalformed, err)
	}
	if file.Version != GTLDsVersion {
		return nil, fmt.Errorf("%w: gtlds.json version %d, this registry reads version %d", entities.ErrReferenceMalformed, file.Version, GTLDsVersion)
	}
	generatedAt, err := parseGTLDsTime(file.UpdatedOn)
	if err != nil {
		return nil, err
	}
	contracts := make([]entities.GTLDContract, 0, len(file.GTLDs))
	rejected := 0
	for _, e := range file.GTLDs {
		c, err := e.toContract()
		if err != nil {
			rejected++
			continue
		}
		contracts = append(contracts, *c)
	}
	return entities.NewGTLDContractSet(contracts, rejected, generatedAt, source, now)
}

func (e gtldEntry) toContract() (*entities.GTLDContract, error) {
	signed, err := parseGTLDsDate(e.DateOfContractSignature)
	if err != nil {
		return nil, err
	}
	delegated, err := parseGTLDsDate(e.DelegationDate)
	if err != nil {
		return nil, err
	}
	removed, err := parseGTLDsDate(e.RemovalDate)
	if err != nil {
		return nil, err
	}
	return entities.NewGTLDContract(entities.GTLDContract{
		Name:                          e.GTLD,
		ULabel:                        deref(e.ULabel),
		RegistryOperator:              deref(e.RegistryOperator),
		OperatorCountryCode:           deref(e.RegistryOperatorCountryCode),
		ApplicationID:                 deref(e.ApplicationID),
		ContractSignedOn:              signed,
		DelegatedOn:                   delegated,
		RemovedOn:                     removed,
		ContractTerminated:            e.ContractTerminated != nil && *e.ContractTerminated,
		Specification13:               e.Specification13,
		ThirdOrLowerLevelRegistration: e.ThirdOrLowerLevelRegistration,
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// gtldsTimeLayouts are how updatedOn has been written: ICANN's own form has
// milliseconds and a zone without a colon.
var gtldsTimeLayouts = []string{"2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700", time.RFC3339Nano}

func parseGTLDsTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range gtldsTimeLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: gtlds.json updatedOn %q", entities.ErrReferenceMalformed, raw)
}

// parseGTLDsDate reads a calendar date (2014-07-24); null and empty are no
// date.
func parseGTLDsDate(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*raw))
	if err != nil {
		return nil, fmt.Errorf("%w: date %q", entities.ErrReferenceEntryInvalid, *raw)
	}
	return &t, nil
}
