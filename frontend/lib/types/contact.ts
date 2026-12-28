/** A row of the contacts list: enough to recognise a contact and say whose it is. */
export interface ContactListItem {
  ID: string;
  RoID: string;
  /** The internationalised form's, or the localised form's where there is none. */
  Name: string;
  Org: string;
  Email: string;
  CC: string;
  /** The sponsoring registrar. */
  ClID: string;
  CrDate?: string;
  UpDate?: string;
  /** A domain or an open launch application names the contact. */
  Used: boolean;
}

export interface ContactListParams {
  pagesize?: number;
  cursor?: string;
  q?: string;
  id_equals?: string;
  clid_equals?: string;
  country_equals?: string;
  status?: string;
  usage?: 'used' | 'unused';
  created_after?: string;
  created_before?: string;
  sort_order?: 'asc' | 'desc';
}

export interface ContactListResponse {
  Data: ContactListItem[];
  Meta?: { PageCursor?: string; PageSize?: number; NextLink?: string };
}

export interface ContactCountResponse {
  ObjectType: string;
  Count: number;
  /** There are more than Count, and the database had no estimate. */
  Capped?: boolean;
  /** Count is the database's estimate, not a count of rows. */
  Estimated?: boolean;
  Timestamp: string;
}

export interface ContactAddress {
  Street1?: string;
  Street2?: string;
  Street3?: string;
  City?: string;
  SP?: string;
  PC?: string;
  CC?: string;
}

export interface ContactPostalInfo {
  /** int (internationalised, ASCII) or loc (localised). */
  Type: string;
  Name?: string;
  Org?: string;
  Address?: ContactAddress | null;
  /** On an incomplete form: what it lacks. */
  Missing?: string[];
}

/** A contact as the registry holds it. The authorisation code is not read here. */
export interface ContactDetail {
  ID: string;
  RoID: string;
  PostalInfo?: (ContactPostalInfo | null)[];
  IncompletePostalInfo?: (ContactPostalInfo | null)[];
  Voice?: string;
  Fax?: string;
  Email: string;
  ClID: string;
  CrRr?: string;
  CrDate?: string;
  UpRr?: string;
  UpDate?: string;
  Status?: Record<string, boolean>;
  Disclose?: Record<string, boolean>;
}

/**
 * Where a contact is used. The domain figures are read from at most 100,000
 * domains: when Capped, more name the contact, Domains is that cap, and the
 * figures per role describe the domains read.
 */
export interface ContactUsage {
  ContactID: string;
  ClID: string;
  Domains: number;
  Registrant: number;
  Admin: number;
  Tech: number;
  Billing: number;
  /** How many of those domains another registrar sponsors. */
  OtherRegistrarDomains: number;
  Capped: boolean;
  /** Launch applications not yet final that name the contact. */
  OpenApplications: number;
}
