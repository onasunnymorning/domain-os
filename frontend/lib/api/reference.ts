import { apiClient } from './client';
import type { ListResponse } from './types';

/**
 * Ecosystem reference data (ADR 0027): what ICANN and IANA publish about TLDs
 * and their operators, and what the Public Suffix List (a community list, not
 * an authority) says of the zones below them, as the registry last fetched it. It is for suggestions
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

/**
 * One rule of the Public Suffix List's ICANN section. The list is maintained
 * by volunteers, not by ICANN, IANA or a registry.
 */
export interface PublicSuffixRule {
  /** The rule as listed, the name as an A-label: co.uk, *.ck, !www.ck. */
  rule: string;
  /** The name the rule is about, without its marker. */
  suffix: string;
  uLabel?: string;
  tld: string;
  /** `wildcard`: every name directly below. `exception`: taken out of a wildcard. */
  kind: 'normal' | 'wildcard' | 'exception';
  /** The comment heading the rule's block: usually the registry and its policy. */
  comment?: string;
}

/** What the Public Suffix List says about one name. */
export interface PublicSuffixFacts {
  /** The list has the name as a suffix. */
  listed: boolean;
  /** The rules that decide; empty for a name the list does not mention. */
  rules: PublicSuffixRule[] | null;
  /** For a top-level name: the second-level zones listed under it. */
  zones: PublicSuffixRule[] | null;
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
  /**
   * What the Public Suffix List (community list) says about the name. Null
   * when the list was never fetched, absent from an API older than this page.
   * The one fact a name below a TLD, such as co.uk, can have.
   */
  publicSuffix?: PublicSuffixFacts | null;
  publicSuffixList?: ReferenceSetStatus | null;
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
 * request. `uploaded`: never fetched; an administrator uploads it. `skipped`:
 * asked for at most once a day and already asked today, so no request was made.
 */
export type ReferenceRefreshOutcome = 'refreshed' | 'unchanged' | 'disabled' | 'failed' | 'deferred' | 'uploaded' | 'skipped';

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

/** A value a source has for one field of the onboarding form, in the form the registrar accepts. */
export interface RegistrarSuggestedValue {
  value: string;
  /** `icann-registrars`, `registrar-rdap`, `registry-rdap` or `registry-whois`. */
  source: string;
  /** The source named the registrar by its IANA ID. */
  verified: boolean;
  /** From an answer kept from an earlier lookup: the service failed when last asked. */
  kept?: boolean;
  /** When the source said it. */
  asOf?: string;
  /** `not-abuse-contact`: offered for the abuse contact, though its source does not call it one. */
  caveat?: string;
}

/** What is suggested for one field. */
export interface RegistrarSuggestedField {
  field: string;
  /** The value to put in the field for the administrator to confirm; null when none is good enough. */
  proposed: RegistrarSuggestedValue | null;
  /** Further values the administrator may pick instead. */
  others: RegistrarSuggestedValue[] | null;
}

/** One service's answer in a registrar's stored lookup. */
export interface RegistrarLookupAnswer {
  source: string;
  asked?: string;
  fetchedAt?: string;
  /** `answered`, `not-found`, `other-registrar`, `failed` or `not-asked`. */
  outcome: string;
  detail?: string;
  verified: boolean;
  kept?: boolean;
}

/** What the public services said about a registrar when it was last looked up. */
export interface RegistrarLookup {
  gurId: number;
  domain?: string;
  lookedUpAt: string;
  answers: RegistrarLookupAnswer[] | null;
}

/**
 * What to fill in when a registrar is onboarded (ADR 0027), with what it was
 * worked out from. It suggests and never decides: nothing is sent until the
 * administrator confirms the form.
 */
export interface RegistrarSuggestion {
  /** IANA's list has a registrar with this ID. */
  known: boolean;
  suggestion: {
    gurId: number;
    postalInfoType: 'int' | 'loc';
    fields: RegistrarSuggestedField[] | null;
  };
  reference: {
    gurId: number;
    accreditedRegistrar: { gurId: number; name: string } | null;
    /** Null until ICANN's list of accredited registrars was fetched. */
    icannRegistrars: ReferenceSetStatus | null;
    /** Null when the registrar was never looked up. */
    lookup: RegistrarLookup | null;
  };
  /** When a request to look the registrar up will next be accepted; null when now. */
  lookupAllowedAt: string | null;
}

/** What a request to have a registrar looked up did. */
export interface RegistrarLookupRequest {
  gurId: number;
  /** `started`, `running` (one was under way), `skipped` (looked up within the hour) or `disabled`. */
  outcome: 'started' | 'running' | 'skipped' | 'disabled' | string;
  dueAt?: string;
  run?: { workflowId: string; runId: string };
}

export const referenceApi = {
  /** What to fill in when the registrar with this IANA ID is onboarded. Asks nobody. */
  suggestRegistrar: async (gurID: number): Promise<RegistrarSuggestion> => {
    const { data } = await apiClient.get(`/reference/registrars/${gurID}/suggestion`);
    return data;
  },

  /**
   * Have the worker look a registrar up at the public services. Needs
   * registry:policy:admin. It returns before the lookup is made: read the
   * suggestion again to see what it found. `force` asks for a lookup when
   * the stored one is not due.
   */
  requestRegistrarLookup: async (gurID: number, force: boolean = false): Promise<RegistrarLookupRequest> => {
    const { data } = await apiClient.post(
      `/reference/registrars/${gurID}/lookup`,
      undefined,
      force ? { params: { force: 'true' } } : undefined,
    );
    return data;
  },

  /** Every source this version knows, fetched or not. */
  status: async (): Promise<ReferenceSourceStatus[]> => {
    const { data } = await apiClient.get('/reference');
    return data?.sources ?? [];
  },

  /** What the sources say about a TLD (A-label or Unicode), or about a zone below one. */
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
   * Fetch one source now. Needs registry:policy:admin. force is for the two
   * lists the registry acts on (iana-registrars, icann-spec5): it replaces
   * the stored list with a much shorter one, which is otherwise refused with
   * 409 and nothing changed.
   */
  refreshSource: async (source: string, force: boolean = false): Promise<ReferenceSourceRefresh> => {
    const { data } = await apiClient.post(
      `/reference/refresh/${encodeURIComponent(source)}`,
      undefined,
      force ? { params: { force: 'true' } } : undefined,
    );
    return data;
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
