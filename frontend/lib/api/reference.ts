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

/**
 * What the sources say about one TLD. `icannGtlds` is null when the list was
 * never fetched, which is how "not a contracted gTLD" differs from "not known
 * yet".
 */
export interface TLDReference {
  name: string;
  gtldContract: GTLDContract | null;
  icannGtlds: ReferenceSetStatus | null;
}

/** An operator as ICANN names it, with its gTLDs under an agreement in force. */
export interface ReferenceOperator {
  name: string;
  tlds: GTLDContract[];
}

export type ReferenceRefreshOutcome = 'refreshed' | 'unchanged' | 'disabled' | 'failed';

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
};
