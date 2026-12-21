/**
 * EPP admin types. Field names mirror the admin API's JSON exactly
 * (pkg/domain/entities/eppRegistrarAccess.go, eppPolicy.go, eppSession.go,
 * eppFailedCreates.go). See docs/epp/POLICY_REFERENCE.md.
 */

export type EPPCredentialState = 'active' | 'retiring' | 'retired';
export type EPPRetireKind = 'normal' | 'compromise' | 'replaced';
export type EPPLoginRole = 'transform' | 'readonly';

/** Shared by passwords, certificate pins and allowed networks. */
export interface EPPCredentialLifecycle {
  id: string;
  created_at: string;
  created_by?: string;
  retire_at?: string;
  retire_kind?: EPPRetireKind;
  retired_by?: string;
  last_used_at?: string;
  last_used_from?: string;
  /** Computed by the API for "now". */
  state: EPPCredentialState;
}

export type EPPPassword = EPPCredentialLifecycle;

export interface EPPCertificatePin extends EPPCredentialLifecycle {
  spki_sha256: string;
  subject: string;
  issuer: string;
  serial: string;
  not_before: string;
  not_after: string;
  /** Empty or absent means every login. */
  logins?: string[];
  expiry_notice_days?: number;
}

export interface EPPAllowedNetwork extends EPPCredentialLifecycle {
  prefix: string;
  note?: string;
}

export interface EPPLogin {
  login_id: string;
  role: EPPLoginRole;
  enabled: boolean;
  /** 0 means the policy default. */
  session_cap: number;
  created_at: string;
  created_by?: string;
  updated_at: string;
  passwords: EPPPassword[];
}

/** GET /registrars/{clid}/epp */
export interface EPPRegistrarAccess {
  clid: string;
  /** The registrar's connection state. No login is admitted unless it is "connected". */
  connection?: "provisioned" | "onboarding" | "connected";
  logins: EPPLogin[];
  certificate_pins: EPPCertificatePin[];
  allowed_networks: EPPAllowedNetwork[];
}

/** A pin across registrars, as GET /epp/certificate-pins returns it. */
export interface EPPExpiringCertificatePin extends EPPCertificatePin {
  clid: string;
}

export interface EPPRate {
  per_second: number;
  burst: number;
}

export interface EPPCommandRates {
  check: EPPRate;
  info: EPPRate;
  transform: EPPRate;
  poll: EPPRate;
}

export interface EPPFailedCreateBudget {
  failures: number;
  ratio_percent: number;
}

export interface EPPPolicyLimits {
  sessions_per_registrar: number;
  sessions_per_login: number;
  sessions_per_family: number;
  check_names: number;
  rates: EPPCommandRates;
  family_rates: EPPCommandRates;
  /** 0 means no cap. */
  creates_per_day: number;
  failed_creates: EPPFailedCreateBudget;
  family_failed_creates: EPPFailedCreateBudget;
}

export interface EPPPolicy {
  name: string;
  description?: string;
  limits: EPPPolicyLimits;
  updated_at: string;
  updated_by?: string;
}

/** A registrar family (ADR 0025): /registrar-families */
export interface RegistrarFamily {
  name: string;
  /** The family as people know it; absent shows the name. */
  display_name?: string;
  description?: string;
  /** The EPP policy whose family limits cap the members together. Absent means none: the family only groups. */
  epp_policy?: string;
  members: string[];
  /** The members that joined by an accepted catalogue suggestion; the others were added by hand. */
  catalogue_members?: string[];
  updated_at: string;
  updated_by?: string;
}

export type RegistrarFamilySuggestionKind = 'create_family' | 'add_member' | 'move_member' | 'remove_member';

/** A registrar as the catalogue of known groups matches it. */
export interface SuggestedRegistrar {
  clid: string;
  name: string;
  iana_id: number;
}

/** One change the shipped catalogue of known registrar groups would make (ADR 0025). */
export interface RegistrarFamilySuggestion {
  id: string;
  kind: RegistrarFamilySuggestionKind;
  /** The catalogue family the change is to. */
  family: string;
  display_name?: string;
  description?: string;
  /** Several only for create_family. */
  registrars: SuggestedRegistrar[];
  /** The family a move takes the registrar out of. */
  from_family?: string;
  /** It changes the members of a family that has an EPP policy: needs epp:policy:admin as well. */
  changes_epp_limits?: boolean;
}

/** GET /registrar-family-suggestions */
export interface RegistrarFamilySuggestions {
  /** The day the shipped catalogue was last reviewed, YYYY-MM-DD. */
  catalogue_as_of: string;
  suggestions: RegistrarFamilySuggestion[];
  /** How many more would be suggested if the dismissed ones were restored. */
  dismissed: number;
}

/** POST /registrar-family-suggestions/apply: ids, or all. */
export type ApplyRegistrarFamilySuggestionsRequest = { ids: string[] } | { all: true };

export interface RegistrarFamilySuggestionsApplied {
  applied: RegistrarFamilySuggestion[];
  skipped: { id: string; reason: string }[];
}

/** One family's line of the report; family and members are absent on the unaffiliated line. */
export interface RegistrarFamilyReportRow {
  family?: string;
  display_name?: string;
  /** How many registrars the family has. */
  members?: number;
  /** How many of them sponsor at least one of the domains counted. */
  active_registrars: number;
  domains: number;
  /** Its domains as a fraction of the report's, 0 to 1. */
  share: number;
}

export interface RegistrarFamilyReportParams {
  tld?: string;
  /** RFC 3339 */
  created_after?: string;
  created_before?: string;
}

/** GET /registrar-family-report: domains under management by family. */
export interface RegistrarFamilyReport {
  filter: RegistrarFamilyReportParams;
  /** Every domain counted. */
  domains: number;
  /** Every family, the largest first. */
  families: RegistrarFamilyReportRow[];
  /** The registrars in no family, together. */
  unaffiliated: RegistrarFamilyReportRow;
}

/** GET /registrars/{clid}/epp/policy */
export interface EPPRegistrarPolicy {
  policy: EPPPolicy;
  family?: RegistrarFamily;
  /** Absent for a family that only groups. */
  family_policy?: EPPPolicy;
}

export interface EPPSession {
  id: string;
  node: string;
  client_ip: string;
  clid?: string;
  login_id?: string;
  role?: EPPLoginRole;
  credential_ids?: string[];
  family?: string;
  connected_at: string;
  authenticated_at?: string;
  last_command_at?: string;
  commands: number;
}

export interface EPPSessionListParams {
  clid?: string;
  login?: string;
  client_ip?: string;
  credential_id?: string;
  pagesize?: number;
  cursor?: string;
}

/** The shared list shape (internal/interface/rest/response): PageCursor is the next page's cursor, empty on the last. */
export interface EPPListMeta {
  PageSize: number;
  PageCursor: string;
  NextLink?: string;
}

export interface EPPSessionListResponse {
  Meta: EPPListMeta;
  Data: EPPSession[];
}

export interface EPPExpiringPinsResponse {
  Meta: EPPListMeta;
  Data: EPPExpiringCertificatePin[];
}

export interface EPPLoginLockout {
  clid: string;
  login: string;
  client_ip: string;
  ends_at: string;
}

export interface EPPLoginSuspension {
  clid: string;
  login: string;
  scope: 'registrar' | 'family';
  family?: string;
  ends_at: string;
}

export interface EPPCreateOutcomes {
  clid: string;
  day: string;
  succeeded: number;
  failed: number;
}

// Request bodies (internal/application/commands/epp_*_commands.go)

export interface CreateEPPLoginRequest {
  login_id: string;
  role?: EPPLoginRole;
}

export interface UpdateEPPLoginRequest {
  role?: EPPLoginRole;
  enabled?: boolean;
  session_cap?: number;
}

export interface AddEPPPasswordRequest {
  password?: string;
}

/** The server's answer to adding a password: `password` is set once, only when generated. */
export interface AddEPPPasswordResponse extends EPPPassword {
  password?: string;
}

export interface AddEPPCertificatePinRequest {
  certificate_pem: string;
  logins?: string[];
}

export interface AddEPPAllowedNetworkRequest {
  network: string;
  note?: string;
}

export interface RetireEPPCredentialRequest {
  kind?: 'normal' | 'compromise';
  at?: string;
}

export type EPPCredentialKind = 'password' | 'certificate_pin' | 'allowed_network';

export interface AssignEPPPolicyRequest {
  policy: string;
}

export interface SaveEPPPolicyRequest {
  description?: string;
  limits: EPPPolicyLimits;
}

/** The family's EPP policy is not part of it: see AssignFamilyEPPPolicyRequest. */
export interface SaveRegistrarFamilyRequest {
  display_name?: string;
  description?: string;
  members: string[];
}

/** PUT /registrar-families/{name}/epp/policy. "" removes it; "default" is a policy like any other. */
export interface AssignFamilyEPPPolicyRequest {
  policy: string;
}
