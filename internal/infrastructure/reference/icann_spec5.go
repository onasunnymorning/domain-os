package reference

import (
	"context"
	"encoding/xml"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// sourceICANNSpec5 names ICANN's reserved names file in errors. It is not
// yet one of the sources the reference status reports on.
const sourceICANNSpec5 = "icann-spec5"

// spec5File is ReservedNames.xml as ICANN publishes it: one registry per
// list of Specification 5, each holding records of one or two labels.
type spec5File struct {
	XMLName    xml.Name        `xml:"registry"`
	Registries []spec5Registry `xml:"registry"`
}

type spec5Registry struct {
	ID      string        `xml:"id,attr"`
	Records []spec5Record `xml:"record"`
}

type spec5Record struct {
	Label1 string `xml:"label1"`
	Label2 string `xml:"label2"`
}

// ListSpec5Labels downloads and parses ICANN's reserved names and adds the
// lists of Specification 5 that ICANN does not publish as a file (sections
// 1, 2, 4 and 5; section 3 is label validation). It is the ICANN port
// (repositories.ICANNRepository).
func (s *Sources) ListSpec5Labels(ctx context.Context) ([]*entities.Spec5Label, error) {
	if s.cfg.Spec5URL == "" {
		return nil, fmt.Errorf("%w: %s", ErrDisabled, sourceICANNSpec5)
	}
	body, err := s.download(ctx, sourceICANNSpec5, s.cfg.Spec5URL, "application/xml", time.Time{}, s.cfg.MaxBytes)
	if err != nil {
		return nil, err
	}
	return ParseSpec5Labels(body)
}

// ParseSpec5Labels reads ReservedNames.xml and returns its labels with the
// static lists, each label once: the first list that names it wins. A file
// that holds no label is refused, since it would replace the published
// reservations with the static lists alone.
func ParseSpec5Labels(body []byte) ([]*entities.Spec5Label, error) {
	var file spec5File
	if err := xml.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("%w: ReservedNames.xml: %w", entities.ErrReferenceMalformed, err)
	}
	seen := map[string]struct{}{}
	labels := []*entities.Spec5Label{}
	add := func(label, list string) {
		if label == "" {
			return
		}
		if _, dup := seen[label]; dup {
			return
		}
		seen[label] = struct{}{}
		labels = append(labels, &entities.Spec5Label{Label: label, Type: list})
	}
	for _, registry := range file.Registries {
		for _, record := range registry.Records {
			add(record.Label1, registry.ID)
			add(record.Label2, registry.ID)
		}
	}
	if len(labels) == 0 {
		return nil, fmt.Errorf("%w: ReservedNames.xml holds no label", entities.ErrReferenceMalformed)
	}
	for _, static := range []struct {
		list   string
		labels []string
	}{
		{"spec5_1", SPEC5_1},
		{"spec5_2", SPEC5_2},
		{"spec5_4", SPEC5_4},
		{"spec5_5", SPEC5_5},
	} {
		for _, label := range static.labels {
			add(label, static.list)
		}
	}
	return labels, nil
}
