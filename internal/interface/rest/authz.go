package rest

import (
	"net/http"

	"github.com/auth0/go-jwt-middleware/v2/validator"
	"github.com/gin-gonic/gin"
	"github.com/onasunnymorning/domain-os/internal/appcontext"
)

// authScopesKey is the gin key the authentication middleware stores granted
// OAuth scopes under before ContextPropagationMiddleware moves them onto the
// request context (appcontext.WithAuthScopes, INV-15).
const authScopesKey = "auth_scopes"

// Permissions checked by the admin API. They are the first per-permission
// checks in this API (ADR-0009); ADR-0002 will generalise them. With Auth0
// enabled a principal holds them through its Auth0 roles; with Auth0 disabled
// the static admin token holds them all, because it already reaches
// everything.
const (
	// ScopeEscrowKeysAdmin allows changing an operator's escrow parties, keys
	// and arrangements, for the operator in the request scope.
	ScopeEscrowKeysAdmin = "escrow:keys:admin"
	// ScopeEscrowPlatformKeysAdmin allows changing the platform's escrow
	// parties, keys and default arrangement, and reading the platform view.
	ScopeEscrowPlatformKeysAdmin = "escrow:platform-keys:admin" //nolint:gosec // G101: an OAuth scope name, not a credential
	// ScopeRegistryPlatformAdmin allows destructive registry operations —
	// deleting domains, NNDNs, phases and TLDs — across every TLD, rather than
	// within one operator's. Without it a request must name its operator in
	// X-Tenant-ID and is confined to that operator's TLDs (#415, ADR-0006).
	ScopeRegistryPlatformAdmin = "registry:platform:admin"
	// ScopeEPPCredentialsAdmin allows reading and changing registrars' EPP
	// logins, passwords, certificate pins and allowed networks (ADR 0014).
	// Registrars are not owned by an operator, so it is a platform permission.
	ScopeEPPCredentialsAdmin = "epp:credentials:admin" //nolint:gosec // G101: an OAuth scope name, not a credential
	// ScopeEPPSessionsAdmin allows listing live EPP sessions and ending them.
	// It is an operations duty, separate from managing credentials.
	ScopeEPPSessionsAdmin = "epp:sessions:admin"
	// ScopeEPPPolicyAdmin allows changing the EPP policies and their
	// assignment to registrars and registrar families (ADR 0019). Reading
	// them needs it too.
	ScopeEPPPolicyAdmin = "epp:policy:admin"
	// ScopeRegistrarFamiliesAdmin allows changing registrar families (ADR
	// 0025): platform-wide records, so tenant membership cannot scope a
	// change to them. Reading them needs only a valid token, since a family
	// is shown wherever its registrars are. Limiting a family on EPP is not
	// this permission's: that is assigning it a policy, under
	// ScopeEPPPolicyAdmin.
	ScopeRegistrarFamiliesAdmin = "registrar:families:admin"
	// ScopeRegistryPolicyAdmin allows changing the lifecycle policies (ADR
	// 0023): platform-wide records, so tenant membership cannot scope a
	// change to them. Reading them needs only a valid token, since a phase
	// editor picks from them; naming one on a phase is a phase edit under
	// the operator's tenant and needs no more than that.
	ScopeRegistryPolicyAdmin = "registry:policy:admin"
	// ScopeRDAPPolicyAdmin allows changing the RDAP publication policies and
	// their assignment to TLDs (ADR 0021), and from Phase 4 the access
	// policies (ADR 0022). Reading them needs it too.
	ScopeRDAPPolicyAdmin = "rdap:policy:admin"
	// ScopeRegistryLaunchAdmin allows deciding launch applications (ADR 0024
	// §3): validating, allocating and rejecting them. Allocation registers a
	// name to one registrar over others, so it is a permission of its own,
	// within the operator's tenant like every phase edit. Reading
	// applications needs only the tenant scope.
	ScopeRegistryLaunchAdmin = "registry:launch:admin"
)

// grantedPermissions returns the permissions an Auth0 access token grants,
// from its RBAC "permissions" claim only. The "scope" claim is deliberately
// ignored: when RBAC is off, Auth0 puts any scope a client requests into it, so
// a user could grant themselves a permission by asking for it. Without RBAC the
// permissions claim is absent and every check fails closed.
func grantedPermissions(claims *validator.ValidatedClaims) []string {
	custom, ok := claims.CustomClaims.(*CustomClaims)
	if !ok || custom == nil {
		return nil
	}
	return append([]string(nil), custom.Permissions...)
}

// hasAuthScope reports whether the request's principal was granted scope.
func hasAuthScope(c *gin.Context, scope string) bool {
	return appcontext.HasAuthScope(c.Request.Context(), scope)
}

// requireAuthScope aborts with 403 unless the principal holds scope.
func requireAuthScope(c *gin.Context, scope string) bool {
	if hasAuthScope(c, scope) {
		return true
	}
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "this action requires the " + scope + " permission"})
	return false
}
