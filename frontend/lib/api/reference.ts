import { apiClient } from './client';
import type { ListResponse } from './types';

/**
 * Ecosystem reference data (ADR 0027): what ICANN and IANA publish about TLDs
 * and their operators, as the registry last fetched it. It is for suggestions
 * only. Nothing here is the registry's own data, and nothing is applied
 * without an administrator accepting it.
 */

/** One source's freshness: when its publisher generated it and when we fetched it. */
export interface ReferenceSetStatus {
  source: string;
  generatedAt: string;
  fetchedAt: string;
  url: string;
  entries: number;
  rejected?: number;
}

/** A source with what is stored of it; `stored` is null when never fetched. */
export interface ReferenceSourceStatus {
  source: string;
  enabled: boolean;
  /** True for a source an administrator uploads; nothing fetches it. */
  uploaded?: boolean;
  stored: ReferenceSetStatus | null;
}

/** One entry of ICANN's gtlds.json: a gTLD and its Registry Agreement. */
export interface GTLDContract {
  /** A-label, lower-case, without a dot. */
  name: string;
  uLabel?: string;
  /** Empty for a terminated agreement. */
  registryOperator?: string;
  operatorCountryCode?: string;
  applicationId?: string;
  contractSignedOn?: string;
  delegatedOn?: string;
  removedOn?: string;
  contractTerminated: boolean;
  /** True for a brand TLD; absent where ICANN does not say. */
  specification13?: boolean;
  thirdOrLowerLevelRegistration?: boolean;
}

/** A contact of a TLD as IANA publishes it. Any part may be missing. */
export interface RootTLDContact {
  name?: string;
  organisation?: string;
  email?: string;
  phone?: string;
}

export interface RootDSRecord {
  keyTag: number;
  algorithm: number;
  digestType: number;
  digest: string;
}

/** IANA's own record of a TLD, read from its RDAP service one TLD at a time. */
export interface RootTLDRecord {
  name: string;
  manager?: string;
  administrative?: RootTLDContact;
  technical?: RootTLDContact;
  nameservers: string[] | null;
  dsRecords: RootDSRecord[] | null;
  registeredOn?: string;
  registryUrl?: string;
  /** When this one record was read; each TLD's record has its own age. */
  fetchedAt: string;
}

/** A TLD in the root zone. `record` is null until IANA's record of it was read. */
export interface RootTLD {
  name: string;
  uLabel?: string;
  /** Where the TLD's own RDAP service answers, from the bootstrap file. */
  rdapBaseUrl?: string;
  record: RootTLDRecord | null;
}

/** A variant applied for with an IDN string. */
export interface GTLDApplicationVariant {
  name: string;
  uLabel?: string;
}

/**
 * One application of ICANN's 2026 round: one applicant applying for one
 * string. `status` is ICANN's word; only `Active` is still in the round.
 */
export interface GTLDApplication {
  applicationId: string;
  /** The applied-for string as an A-label. */
  name: string;
  uLabel?: string;
  variants: GTLDApplicationVariant[] | null;
  brand: boolean;
  community: boolean;
  geoSelfDesignated: boolean;
  geoConfirmed: boolean;
  idn: boolean;
  applicant: string;
  /** "New gTLD", "Replacement String", ... as ICANN writes it. */
  type?: string;
  status: string;
  processingStage?: string;
  location?: string;
  region?: string;
  /** The export's "Label:" flags that are set, by name. */
  labels: string[] | null;
}

export type ReferenceTLDType = 'generic' | 'country-code' | 'second-level';

/**
 * What the sources say about one TLD. A source's status is null when it was
 * never fetched, which is how "not listed" differs from "not known yet". The
 * IANA fields are absent from an API older than this page.
 */
export interface TLDReference {
  name: string;
  gtldContract: GTLDContract | null;
  icannGtlds: ReferenceSetStatus | null;
  rootTld?: RootTLD | null;
  ianaTlds?: ReferenceSetStatus | null;
  ianaRdapBootstrap?: ReferenceSetStatus | null;
  ianaRdap?: ReferenceSetStatus | null;
  /**
   * The 2026 round applications for the string, every status. Null when the
   * applications were never uploaded, empty when nobody applied.
   */
  gtldApplications?: GTLDApplication[] | null;
  /** The upload the applications came from; its times are the upload's. */
  icannGtldApplications?: ReferenceSetStatus | null;
  /** The type the sources point to, when they are enough to say. A suggestion. */
  suggestedType?: ReferenceTLDType;
}

/** An applicant's active application, as the operator search carries it. */
export interface ReferenceOperatorApplication {
  applicationId: string;
  name: string;
  uLabel?: string;
}

/**
 * An organisation as ICANN names it: an operator with its gTLDs under an
 * agreement in force, or an applicant of the 2026 round. `contracted` is
 * false for one that holds no agreement and so operates nothing yet; it and
 * `applications` are absent from an API older than this page.
 */
export interface ReferenceOperator {
  name: string;
  contracted?: boolean;
  tlds: GTLDContract[];
  /** Applications whose status is Active; withdrawn ones are not counted. */
  applications?: ReferenceOperatorApplication[] | null;
}

/**
 * `deferred`: fetched one entry at a time by the schedule only, never on
 * request. `uploaded`: never fetched; an administrator uploads it.
 */
export type ReferenceRefreshOutcome = 'refreshed' | 'unchanged' | 'disabled' | 'failed' | 'deferred' | 'uploaded';

export interface ReferenceSourceRefresh {
  source: string;
  outcome: ReferenceRefreshOutcome;
  error?: string;
  status?: ReferenceSetStatus;
}

export interface ReferenceRefreshResult {
  startedAt: string;
  completedAt: string;
  sources: ReferenceSourceRefresh[];
}

/** What an upload stored, and what it left out. */
export interface ReferenceUploadResult {
  source: string;
  stored: number;
  rejected: number;
  /** The first rejected rows, each with its line in the file. */
  problems: string[] | null;
  status: ReferenceSetStatus | null;
}

export interface ReferenceOperatorParams {
  search?: string;
  pagesize?: number;
  cursor?: string;
}

export const referenceApi = {
  /** Every source this version knows, fetched or not. */
  status: async (): Promise<ReferenceSourceStatus[]> => {
    const { data } = await apiClient.get('/reference');
    return data?.sources ?? [];
  },

  /** What the sources say about a TLD (A-label or Unicode). */
  lookupTLD: async (name: string): Promise<TLDReference> => {
    const { data } = await apiClient.get(`/reference/tlds/${encodeURIComponent(name)}`);
    return data;
  },

  /** Operators holding an agreement in force, by name. */
  searchOperators: async (params?: ReferenceOperatorParams): Promise<ListResponse<ReferenceOperator>> => {
    const { data } = await apiClient.get('/reference/operators', { params });
    return { ...data, Data: data?.Data ?? [] };
  },

  /**
   * Fetch every enabled source now. Needs registry:policy:admin. The API
   * answers 502 with the per-source result when a source failed; that result
   * is returned here so the caller can say which one.
   */
  refresh: async (): Promise<ReferenceRefreshResult> => {
    try {
      const { data } = await apiClient.post('/reference/refresh');
      return data;
    } catch (err) {
      const e = err as { response?: { status?: number; data?: { result?: ReferenceRefreshResult } } };
      if (e.response?.status === 502 && e.response.data?.result) {
        return e.response.data.result;
      }
      throw err;
    }
  },

  /**
   * Upload the CSV that ICANN's 2026 round site exports, in place of the
   * applications stored. Needs registry:policy:admin. The site allows no
   * automated access, so this is the only way the applications get here.
   */
  uploadGTLDApplications: async (file: File): Promise<ReferenceUploadResult> => {
    const form = new FormData();
    form.append('file', file);
    // The client's default is JSON; for a form axios writes the boundary itself.
    const { data } = await apiClient.post('/reference/gtld-applications', form, {
      headers: { 'Content-Type': 'multipart/form-data' },
    });
    return data;
  },
};
