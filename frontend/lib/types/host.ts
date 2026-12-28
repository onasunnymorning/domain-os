/** A row of the hosts list: its name, whose it is, its addresses and how much uses it. */
export interface HostListItem {
  RoID: string;
  Name: string;
  Addresses: string[];
  /** The sponsoring registrar. */
  ClID: string;
  CrDate?: string;
  UpDate?: string;
  /** Domains that have the host as a nameserver, counted to 1,000. */
  Domains: number;
  /** There are more than Domains. */
  DomainsCapped: boolean;
  /** A domain or an open launch application uses the host. */
  Used: boolean;
}

export interface HostListParams {
  pagesize?: number;
  cursor?: string;
  q?: string;
  name_equals?: string;
  clid_equals?: string;
  address?: string;
  status?: string;
  usage?: 'used' | 'unused';
  created_after?: string;
  created_before?: string;
  sort_order?: 'asc' | 'desc';
}

export interface HostListResponse {
  Data: HostListItem[];
  Meta?: { PageCursor?: string; PageSize?: number; NextLink?: string };
}

export interface HostCountResponse {
  ObjectType: string;
  Count: number;
  /** There are more than Count, and the database had no estimate. */
  Capped?: boolean;
  /** Count is the database's estimate, not a count of rows. */
  Estimated?: boolean;
  Timestamp: string;
}

/** A host as the registry holds it. */
export interface HostDetail {
  RoID: string;
  Name: string;
  Addresses?: string[] | null;
  ClID: string;
  CrRr?: string;
  UpRr?: string;
  CrDate?: string;
  UpDate?: string;
  InBailiwick?: boolean;
  Status?: Record<string, boolean>;
}

/**
 * Where a host is used. The domain figures are read from at most 100,000
 * domains: when Capped, more use the host, Domains is that cap, and
 * OtherRegistrarDomains describes the domains read.
 */
export interface HostUsage {
  RoID: string;
  Name: string;
  ClID: string;
  Domains: number;
  /** How many of those domains another registrar sponsors. */
  OtherRegistrarDomains: number;
  Capped: boolean;
  /** Launch applications not yet final that name the host. */
  OpenApplications: number;
  /** Host objects that carry this name, this one included: one per registrar. */
  SameName: number;
}

/**
 * What is kept for one host name, whichever registrars hold a host of it.
 * Counted by a daily job, so as old as the list's Counted says.
 */
export interface HostNameUsage {
  Name: string;
  /** Host objects that carry the name: one per registrar. */
  Hosts: number;
  /** Domains that use them, together. */
  Domains: number;
  CountedAt: string;
}

export interface HostNameListParams {
  pagesize?: number;
  cursor?: string;
  q?: string;
  shared?: boolean;
  usage?: 'used' | 'unused';
  sort_by?: 'domains' | 'hosts';
}

/** The last complete count the figures of the host names list come from. */
export interface HostNameCount {
  StartedAt: string;
  CompletedAt: string;
  Names: number;
  Changed: number;
  Removed: number;
}

export interface HostNameListResponse {
  Data: HostNameUsage[];
  Meta?: { PageCursor?: string; PageSize?: number; NextLink?: string };
  /** Absent when no count has finished. */
  Counted?: HostNameCount;
}
