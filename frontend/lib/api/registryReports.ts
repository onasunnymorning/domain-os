import { apiClient } from './client';

// What is stored of ICANN's monthly registry reports (ADR 0029 decision 4),
// read from the admin API under /reference/registry-reports. Every call needs
// the registry:policy:admin permission. None of this is public.

export type RegistryReportKind = 'transactions' | 'activity';
export type RegistryReportFileState = 'published' | 'quarantined' | 'superseded' | 'withdrawn';

/** The kinds in the order they are shown. */
export const REGISTRY_REPORT_KIND_ORDER: RegistryReportKind[] = ['transactions', 'activity'];

/** One line of the overview: what is stored for a TLD and a kind of report. */
export interface RegistryReportSeries {
  tld: string;
  kind: RegistryReportKind;
  months: number;
  /** A month, as YYYY-MM. */
  first: string;
  latest: string;
  versions: number;
  published: number;
  quarantined: number;
  superseded: number;
  withdrawn: number;
  lastRetrievedAt: string;
}

/** One file received for a TLD, month and kind. */
export interface RegistryReportFile {
  id: number;
  tld: string;
  month: string;
  kind: RegistryReportKind;
  version: number;
  sha256: string;
  byteSize: number;
  sourceUrl: string;
  retrievedAt: string;
  parserVersion: string;
  state: RegistryReportFileState;
  reportedTotal: number;
  rowTotal: number;
  problems?: string[];
  publishedAt?: string;
  supersededBy?: number;
  withdrawnAt?: string;
}

/** The versions of one month and kind. */
export interface RegistryReportCoverage {
  tld: string;
  month: string;
  kind: RegistryReportKind;
  /** published when a version is; otherwise the state of the latest version. */
  state: RegistryReportFileState;
  published?: RegistryReportFile;
  versions: RegistryReportFile[];
}

export interface RegistryReportRow {
  ianaId: number;
  reportedName: string;
  totalDomains: number;
  class: string;
}

export interface RegistryActivityValue {
  field: string;
  value: number;
  /** What the registry wrote where it gave no count. */
  text?: string;
}

/** A version with what was read from it: rows or values, by its kind. */
export interface RegistryReportFileDetail {
  file: RegistryReportFile;
  rows?: RegistryReportRow[];
  values?: RegistryActivityValue[];
}

export interface RegistryReportWithdrawn {
  file: RegistryReportFile;
  /** The earlier version that is published again, when there was one. */
  republished?: RegistryReportFile;
}

/** The name ICANN gives the file, with the version it is stored as. */
export function registryReportFileName(file: RegistryReportFile): string {
  return `${file.tld}-${file.kind}-${file.month.replace('-', '')}-en.v${file.version}.csv`;
}

export const registryReportsApi = {
  /** Every TLD that has a report stored, one line per kind. */
  series: async (): Promise<RegistryReportSeries[]> => {
    const { data } = await apiClient.get<{ series: RegistryReportSeries[] | null }>('/reference/registry-reports');
    return data.series ?? [];
  },

  /** One TLD's months and their versions, oldest month first. */
  coverage: async (tld: string): Promise<RegistryReportCoverage[]> => {
    const { data } = await apiClient.get<{ coverage: RegistryReportCoverage[] | null }>(
      `/reference/registry-reports/tlds/${encodeURIComponent(tld)}`,
    );
    return data.coverage ?? [];
  },

  /** One version with its rows or values. */
  file: async (id: number): Promise<RegistryReportFileDetail> => {
    const { data } = await apiClient.get<RegistryReportFileDetail>(`/reference/registry-reports/files/${id}`);
    return data;
  },

  /** The file as it was fetched, byte for byte. */
  original: async (id: number): Promise<Blob> => {
    const { data } = await apiClient.get<Blob>(`/reference/registry-reports/files/${id}/original`, { responseType: 'blob' });
    return data;
  },

  /** Takes a published version back. Its predecessor, if any, is published again. */
  withdraw: async (id: number): Promise<RegistryReportWithdrawn> => {
    const { data } = await apiClient.post<RegistryReportWithdrawn>(`/reference/registry-reports/files/${id}/withdraw`);
    return data;
  },
};
