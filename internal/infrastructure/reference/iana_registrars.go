package reference

import (
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ianaRegistrarRegistry is registrar-ids.xml as IANA publishes it: a
// registry that holds one registry of records.
type ianaRegistrarRegistry struct {
	XMLName  xml.Name `xml:"registry"`
	Updated  string   `xml:"updated"`
	Registry struct {
		Records []ianaRegistrarRecord `xml:"record"`
	} `xml:"registry"`
}

// ianaRegistrarRecord is one registrar of the file.
type ianaRegistrarRecord struct {
	Value   string `xml:"value"`
	Name    string `xml:"name"`
	Status  string `xml:"status"`
	RdapURL struct {
		Server string `xml:"server"`
	} `xml:"rdapurl"`
}

// FetchIANARegistrars downloads and parses IANA's registrar ID registry.
// stored is what the installation holds of it: with it the request is
// conditional, and an unchanged file is entities.ErrReferenceNotModified.
func (s *Sources) FetchIANARegistrars(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.IANARegistrarSet, error) {
	body, modified, shown, err := s.getList(ctx, entities.ReferenceSourceIANARegistrars, stored)
	if err != nil {
		return nil, err
	}
	return ParseIANARegistrars(body, shown, modified, s.now())
}

// ParseIANARegistrars reads registrar-ids.xml. A record whose ID is not a
// number is left out and counted; a file that lists no registrar is
// refused, since it would replace everything stored with nothing. modified
// is when the server says the file last changed, zero when it did not say.
func ParseIANARegistrars(body []byte, url string, modified, now time.Time) (*entities.IANARegistrarSet, error) {
	var file ianaRegistrarRegistry
	if err := xml.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("%w: registrar-ids.xml: %w", entities.ErrReferenceMalformed, err)
	}
	registrars := make([]*entities.IANARegistrar, 0, len(file.Registry.Records))
	rejected := 0
	for _, record := range file.Registry.Records {
		gurID, err := strconv.Atoi(strings.TrimSpace(record.Value))
		if err != nil {
			rejected++
			continue
		}
		registrars = append(registrars, &entities.IANARegistrar{
			GurID:   gurID,
			Name:    record.Name,
			Status:  entities.IANARegistrarStatus(record.Status),
			RdapURL: record.RdapURL.Server,
		})
	}
	if len(registrars) == 0 {
		return nil, fmt.Errorf("%w: registrar-ids.xml lists no registrar", entities.ErrReferenceMalformed)
	}
	return &entities.IANARegistrarSet{
		Registrars: registrars, GeneratedAt: listGeneratedAt(modified, file.Updated, now), FetchedAt: now.UTC(),
		URL: url, Rejected: rejected,
	}, nil
}
