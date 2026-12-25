/**
 * IANA Registrar Types
 * Based on backend entities in internal/domain/entities/ianaRegistrar.go
 */

/**
 * IANA Registrar Status enum
 * Represents the accreditation status of an IANA registrar
 */
export enum IANARegistrarStatus {
  Accredited = "Accredited",
  Reserved = "Reserved",
  Terminated = "Terminated",
  Unknown = "Unknown",
}

/**
 * IANA Registrar entity
 * Represents a registrar from the IANA registry
 */
export interface IANARegistrar {
  GurID: number;
  Name: string;
  Status: IANARegistrarStatus;
  RdapURL: string;
  CreatedAt: string;
}

/**
 * Query parameters for listing IANA registrars
 */
export interface IANARegistrarListParams {
  pagesize?: number;
  cursor?: string;
  name_like?: string;
  status?: IANARegistrarStatus | string;
}

/**
 * Response for IANA registrar list endpoint
 */
export interface IANARegistrarListResponse {
  Data: IANARegistrar[];
  Meta?: {
    /** Where the next page starts, as the API encodes it. */
    PageCursor?: string;
    PageSize: number;
    NextLink?: string;
  };
}

/**
 * Response for count endpoint
 */
export interface IANARegistrarCountResponse {
  ObjectType: string;
  Count: number;
  Timestamp: string;
}

/**
 * System Registrar Status enum
 * Based on backend entities in internal/domain/entities/registrar.go
 */
export enum RegistrarStatus {
  OK = "ok",
  Readonly = "readonly",
  Terminated = "terminated",
}

/**
 * Postal info type for system registrars
 */
export type RegistrarPostalInfoType = "int" | "loc";

/**
 * System Registrar entity (basic list item)
 * This is a simplified version used in list views
 */
export interface RegistrarListItem {
  ClID: string;
  Name: string;
  GurID: number;
  Status: RegistrarStatus;
  /** Absent from servers that predate the connection state. */
  Connection?: RegistrarConnection;
  Autorenew: boolean;
  DomainCount?: number;
  TLDCount?: number;
  TLDList?: string[];
  /** The registrar family it is in (ADR 0025); absent when in none. */
  Family?: RegistrarFamilyRef;
}

/**
 * How far a registrar is from transacting here: a sponsor of record only,
 * being set up, or onboarded. Only a connected registrar logs in over EPP.
 */
export type RegistrarConnection = "provisioned" | "onboarding" | "connected";

/** POST /registrars/provision: the IANA ID and what the directory does not hold. */
export interface ProvisionRegistrarRequest {
  GurID: number;
  Email: string;
  PostalInfo: [
    {
      Type: "int" | "loc";
      Address: { Street1?: string; Street2?: string; Street3?: string; City: string; SP?: string; PC?: string; CC: string };
    },
    null,
  ];
  Voice?: string;
  Fax?: string;
  URL?: string;
  /** The registrar's WHOIS server, by host name. */
  WhoisInfo?: { Name: string };
  /** "provisioned" (the default) or "onboarding"; never "connected". */
  Connection?: "provisioned" | "onboarding";
}

/** What POST /registrars/provision answered: the registrar, and whether this call created it. */
export interface ProvisionedRegistrar {
  registrar: Registrar;
  /** False when a registrar already had the IANA ID; it was returned untouched. */
  created: boolean;
}

/** A registrar family as other objects name it. */
export interface RegistrarFamilyRef {
  name: string;
  /** The family as people know it; absent shows the name. */
  display_name?: string;
}

/**
 * Full System Registrar entity
 * Complete registrar object with all details
 */
export interface Registrar {
  ClID: string;
  Name: string;
  NickName: string;
  GurID: number;
  Status: RegistrarStatus;
  IANAStatus: IANARegistrarStatus;
  /** Absent from servers that predate the connection state. */
  Connection?: RegistrarConnection;
  Autorenew: boolean;
  PostalInfo: any[]; // Simplified for now
  Voice: string;
  Fax: string;
  Email: string;
  URL: string;
  WhoisInfo: any; // Simplified for now
  RdapBaseURL: string;
  CreatedAt: string;
  UpdatedAt: string;
  TLDs?: any[]; // Simplified for now
}

/**
 * Query parameters for listing system registrars
 */
export interface RegistrarListParams {
  pagesize?: number;
  cursor?: string;
  // Filters (match backend query params)
  clid_like?: string;
  name_like?: string;
  nick_name_like?: string;
  gurid_equals?: number;
  email_like?: string;
  status_equals?: string;
  iana_status_equals?: string;
  /** Only registrars in this connection state. */
  connection_equals?: RegistrarConnection;
  autorenew_equals?: "true" | "false";
  tld?: string;
  /** Only members of this family. */
  family_equals?: string;
  /** Only registrars in no family. */
  no_family?: "true";
  sort_by?: string;
  sort_order?: string;
}

/**
 * Response for system registrar list endpoint
 */
export interface RegistrarListResponse {
  Data: RegistrarListItem[];
  Meta?: {
    PageCursor?: string; // Base64 cursor for next page
    PageSize?: number;
    NextLink?: string;   // Optional absolute URL for next page
  };
}

/**
 * Response for registrar count endpoint
 */
export interface RegistrarCountResponse {
  ObjectType: string;
  Count: number;
  Timestamp: string;
}

// =============================================================================
// Termination cases (ADR 0028, decision 8)
// =============================================================================

/** How many domains a terminated registrar sponsored in one gTLD when its case was opened. */
export interface TerminationCaseTLDCount {
  TLD: string;
  Domains: number;
}

/** The registrar that gains a terminated registrar's domains in some or all of the case's gTLDs. */
export interface TerminationDestination {
  GurID: number;
  ClID: string;
  RegistrarName: string;
  TLDs: string[];
}

/**
 * A registrar whose accreditation IANA lists as terminated, tracked until its
 * gTLD domains have landed with a gaining registrar. A case locks nothing and
 * moves nothing; recording a destination moves nothing either.
 */
export interface RegistrarTerminationCase {
  ID: number;
  ClID: string;
  GurID: number;
  RegistrarName: string;
  OpenedAt: string;
  ClosedAt?: string;
  Domains: TerminationCaseTLDCount[];
  Destinations: TerminationDestination[];
  DestinationSetAt?: string;
  DestinationSetBy?: string;
}

/** One gaining registrar, by IANA ID. No TLDs means all of the case's, which only a single destination may say. */
export interface TerminationDestinationRequest {
  GurID: number;
  TLDs?: string[];
}

/** Body of PUT /registrar-termination-cases/:id/destination. */
export interface SetTerminationDestinationRequest {
  Destinations: TerminationDestinationRequest[];
}
