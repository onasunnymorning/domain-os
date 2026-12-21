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

// sourceIANARegistrars names IANA's registrar ID registry in errors. It is
// not yet one of the sources the reference status reports on.
const sourceIANARegistrars = "iana-registrars"

// ianaRegistrarRegistry is registrar-ids.xml as IANA publishes it: a
// registry that holds one registry of records.
type ianaRegistrarRegistry struct {
	XMLName  xml.Name `xml:"registry"`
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

// ListRegistrars downloads and parses IANA's registrar ID registry. It is
// the IANA registrar port (repositories.IANARepository).
func (s *Sources) ListRegistrars(ctx context.Context) ([]*entities.IANARegistrar, error) {
	if s.cfg.RegistrarsURL == "" {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, sourceIANARegistrars)
	}
	body, err := s.download(ctx, sourceIANARegistrars, s.cfg.RegistrarsURL, "application/xml", time.Time{}, s.cfg.MaxBytes)
	if err != nil {
		return nil, err
	}
	return ParseIANARegistrars(body)
}

// ParseIANARegistrars reads registrar-ids.xml. A record whose ID is not a
// number is left out; a file that lists no registrar is refused, since it
// would replace everything stored with nothing.
func ParseIANARegistrars(body []byte) ([]*entities.IANARegistrar, error) {
	var file ianaRegistrarRegistry
	if err := xml.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("%w: registrar-ids.xml: %w", entities.ErrReferenceMalformed, err)
	}
	registrars := make([]*entities.IANARegistrar, 0, len(file.Registry.Records))
	for _, record := range file.Registry.Records {
		gurID, err := strconv.Atoi(strings.TrimSpace(record.Value))
		if err != nil {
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
	return registrars, nil
}
