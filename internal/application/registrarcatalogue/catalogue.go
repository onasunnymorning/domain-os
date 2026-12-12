// Package registrarcatalogue is the shipped catalogue of known registrar
// groups (entities.RegistrarFamilyCatalogue, ADR 0025 §7).
//
// The catalogue is a file in this package, embedded in the binary: it is
// reviewed and released like code, and an installation cannot run without
// it or with another one. To change it, edit catalogue.json (and its as_of
// date) and release; installations then see the difference as suggestions.
package registrarcatalogue

import (
	"bytes"
	_ "embed" // the catalogue is embedded
	"encoding/json"
	"fmt"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

//go:embed catalogue.json
var catalogueJSON []byte

// Load returns the shipped catalogue, validated. An error is a build that
// shipped a broken catalogue; this package's tests fail on it first.
func Load() (*entities.RegistrarFamilyCatalogue, error) {
	dec := json.NewDecoder(bytes.NewReader(catalogueJSON))
	dec.DisallowUnknownFields()
	c := &entities.RegistrarFamilyCatalogue{}
	if err := dec.Decode(c); err != nil {
		return nil, fmt.Errorf("registrar family catalogue: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}
