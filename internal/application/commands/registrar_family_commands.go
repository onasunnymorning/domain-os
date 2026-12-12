package commands

import (
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// SaveRegistrarFamilyCommand creates or replaces a registrar family (PUT
// /registrar-families/{name}), its members included. The family's EPP
// policy is not part of it (AssignFamilyEPPPolicyCommand).
type SaveRegistrarFamilyCommand struct {
	DisplayName string              `json:"display_name"`
	Description string              `json:"description"`
	Members     []entities.ClIDType `json:"members"`
	// CreateOnly refuses to replace an existing family (set from the
	// request's If-None-Match: *, never from the body).
	CreateOnly bool `json:"-"`
	// ExpectedUpdatedAt, when set, refuses the save unless the stored
	// family's UpdatedAt is exactly this (from If-Match, never the body):
	// an edit that started from a version since replaced is not applied.
	ExpectedUpdatedAt *time.Time `json:"-"`
	// MayChangeEPPLimits says the caller may change EPP limits (set from
	// the caller's permissions, never from the body). Without it, the
	// members of a family that has an EPP policy cannot be changed.
	MayChangeEPPLimits bool `json:"-"`
}

// DeleteRegistrarFamilyCommand deletes a registrar family (DELETE
// /registrar-families/{name}).
type DeleteRegistrarFamilyCommand struct {
	// MayChangeEPPLimits is as for SaveRegistrarFamilyCommand: without it,
	// a family that has an EPP policy cannot be deleted.
	MayChangeEPPLimits bool
}

// AssignFamilyEPPPolicyCommand assigns a registrar family its EPP policy
// (PUT /registrar-families/{name}/epp/policy). An empty policy removes it,
// and the family only groups. "default" is a policy like any other here:
// the family is limited by the default policy's family limits.
type AssignFamilyEPPPolicyCommand struct {
	Policy string `json:"policy"`
}
