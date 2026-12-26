export interface DomainStatus {
  OK?: boolean;
  Inactive?: boolean;
  ClientTransferProhibited?: boolean;
  ClientUpdateProhibited?: boolean;
  ClientDeleteProhibited?: boolean;
  ClientRenewProhibited?: boolean;
  ClientHold?: boolean;
  ServerTransferProhibited?: boolean;
  ServerUpdateProhibited?: boolean;
  ServerDeleteProhibited?: boolean;
  ServerRenewProhibited?: boolean;
  ServerHold?: boolean;
  PendingCreate?: boolean;
  PendingRenew?: boolean;
  PendingTransfer?: boolean;
  PendingUpdate?: boolean;
  PendingRestore?: boolean;
  PendingDelete?: boolean;
}

export interface DomainRGPStatus {
  addPeriodEnd?: string;
  renewPeriodEnd?: string;
  autoRenewPeriodEnd?: string;
  // The transfer grace period (RFC 3915 transferPeriod), after a transfer.
  transferPeriodEnd?: string;
  // The transfer lock: no transfer until then (after a registration or a transfer).
  transferLockPeriodEnd?: string;
  redemptionPeriodEnd?: string;
  purgeDate?: string;
  // When a requested restore lapses unless its report is sent (RFC 3915 pendingRestore).
  pendingRestoreEnd?: string;
}

export interface DomainListItem {
  Name: string;
  TLDName: string;
  ClID: string;
  ExpiryDate?: string;
  CreatedAt?: string;
  UpdatedAt?: string;
  Status?: DomainStatus;
  RGPStatus?: DomainRGPStatus;
}

// Detail types extend beyond list item
export interface HostStatus {
  OK?: boolean;
  Linked?: boolean;
  PendingCreate?: boolean;
  PendingDelete?: boolean;
  PendingUpdate?: boolean;
  PendingTransfer?: boolean;
  ClientDeleteProhibited?: boolean;
  ClientUpdateProhibited?: boolean;
  ServerDeleteProhibited?: boolean;
  ServerUpdateProhibited?: boolean;
}

export interface HostItem {
  RoID?: string;
  Name: string;
  Addresses?: string[]; // backend sends as IP strings
  ClID?: string;
  CrRr?: string;
  UpRr?: string;
  InBailiwick?: boolean;
  CreatedAt?: string;
  UpdatedAt?: string;
  Status?: HostStatus;
}

export interface DomainGrandFathering {
  Amount?: number;
  Currency?: string;
  ExpiryCondition?: string; // transfer | delete | date
  VoidDate?: string | null;
}

export interface DomainDetail extends DomainListItem {
  RoID?: string;
  OriginalName?: string;
  UName?: string;
  CrRr?: string;
  UpRr?: string;
  DropCatch?: boolean;
  RenewedYears?: number;
  // RFC 9154: the registry never returns a transfer code, only whether one is set.
  AuthInfoSet?: boolean;
  // When the domain last moved to another registrar; the zero time if never.
  TransferredAt?: string;
  RegistrantID?: string;
  AdminID?: string;
  TechID?: string;
  BillingID?: string;
  GrandFathering?: DomainGrandFathering;
  Hosts?: HostItem[];
}

export interface DomainListParams {
  pagesize?: number;
  cursor?: string;
  clid_equals?: string;
  tld_equals?: string;
  name_equals?: string;
  name_like?: string;
  roid_greater_than?: string;
  roid_less_than?: string;
  created_after?: string;
  created_before?: string;
  expires_after?: string;
  expires_before?: string;
  /** EPP statuses the domain carries, comma-separated (all must hold). */
  status?: string;
  lifecycle?: string;
  contact_id?: string;
  nameserver?: string;
  no_nameservers?: string;
  dnssec?: string;
  registration_phase?: string;
  transferred_after?: string;
  family_equals?: string;
  idn?: string;
  /** roid (default), name, expiry or created. */
  sort_by?: string;
  sort_order?: 'asc' | 'desc';
}

export interface DomainListResponse {
  Data: DomainListItem[];
  Meta?: {
    PageCursor?: string;
    PageSize?: number;
    NextLink?: string;
    Filter?: Record<string, unknown>;
  };
}

export interface DomainCountResponse {
  ObjectType: string;
  Count: number;
  /** There are more than Count: counting stopped there. */
  Capped?: boolean;
  /** Count is an estimate of the whole table. */
  Estimated?: boolean;
  Timestamp: string;
  Filter?: Record<string, unknown>;
}

// Payload aligned with commands.CreateDomainCommand (admin/import create)
export interface DomainCreateRequest {
  // Required
  Name: string;
  ClID: string;
  // A transfer code to set, or empty for none (RFC 9154's normal state).
  AuthInfo?: string;
  // time.RFC3339 string expected by backend
  ExpiryDate: string;

  // Optional fields commonly used
  RegistrantID?: string;
  AdminID?: string;
  TechID?: string;
  BillingID?: string;
  EnforcePhasePolicy?: boolean;

  // Less common/advanced (kept optional for completeness)
  RoID?: string;
  OriginalName?: string;
  UName?: string;
  CrRr?: string;
  UpRr?: string;
  DropCatch?: boolean;
  RenewedYears?: number;
  CreatedAt?: string;
  UpdatedAt?: string;
  // Status and RGPStatus types are complex; omit from UI for now.
}

export interface QuoteRequest {
  DomainName: string;
  TransactionType: string;
  Currency: string;
  Years: number;
  ClID: string;
  PhaseName?: string;
}

export interface QuoteFee {
  name?: string;
  amount?: number;
  currency?: string;
  refundable?: boolean;
}

export interface Quote {
  TimeStamp: string;
  DomainName: string;
  TransactionType: string;
  Clid: string;
  Years: number;
  Price: any; // e.g. from go-money struct
  Class: string;
  Fees: QuoteFee[];
}

export interface DomainEvent {
  id: string;
  source: string;
  type: string;
  subject: string;
  description?: string;
  time: string;
  trace_id?: string;
  correlation_id?: string;
  data?: any;
  command?: any;
  before_state?: any;
  after_state?: any;
  actor?: string;
  roid?: string;
}

