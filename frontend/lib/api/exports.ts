import { apiClient } from './client';

/**
 * List exports (ADR 0031). An export takes the list's own filter parameters.
 * The API answers with the CSV when the list is small, and with the record of
 * a background export when it is not; the record is read until the export has
 * completed, and its file fetched then.
 */

/** The lists that can be exported. */
export type ExportList = 'domains' | 'registrars' | 'contacts' | 'hosts';

export type ExportState = 'pending' | 'running' | 'completed' | 'failed';

/** A background export, as the API records it. */
export interface ExportRecord {
  id: string;
  kind: ExportList;
  state: ExportState;
  /**
   * The filters the export was made with, a phrase each ("TLD co"); empty for
   * the whole list. Null on an export from before they were recorded.
   */
  criteria?: string[] | null;
  /** Rows written so far. */
  rows: number;
  /** Size of the file written so far. */
  bytes?: number;
  error?: string;
  createdAt: string;
  completedAt?: string;
  expiresAt?: string;
}

/** What asking for an export gives: the file, or the export that will write it. */
export type ExportAnswer = { file: Blob; export?: undefined } | { export: ExportRecord; file?: undefined };

/** Filter values as a list endpoint takes them. */
export type ExportParams = Record<string, string | number | boolean | undefined>;

/**
 * Asks for an export of a list with the filters given.
 * POST /{list}/exports
 */
export async function requestExport(list: ExportList, params: ExportParams): Promise<ExportAnswer> {
  // One response type for both answers: a 202 carries its JSON in the blob.
  const res = await apiClient.post<Blob>(`/${list}/exports`, null, { params, responseType: 'blob' });
  if (res.status === 202) {
    return { export: JSON.parse(await blobText(res.data)) as ExportRecord };
  }
  return { file: res.data };
}

/** The text of a blob. FileReader, because not every Blob has text(). */
function blobText(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsText(blob);
  });
}

/**
 * Reads a background export.
 * GET /exports/{id}
 */
export async function getExport(id: string): Promise<ExportRecord> {
  const { data } = await apiClient.get<ExportRecord>(`/exports/${encodeURIComponent(id)}`);
  return data;
}

/** One page of the caller's background exports, newest first. */
export interface ExportListResponse {
  Data: ExportRecord[];
  Meta?: { PageCursor?: string; PageSize?: number };
}

/**
 * Lists the background exports the caller asked for, newest first. An export
 * small enough to be answered at once leaves no record and is not listed.
 * GET /exports
 */
export async function listExports(params?: { pagesize?: number; cursor?: string }): Promise<ExportListResponse> {
  const { data } = await apiClient.get<ExportListResponse>('/exports', { params });
  return data;
}

/**
 * Fetches a completed export's file.
 * GET /exports/{id}/file
 */
export async function getExportFile(id: string): Promise<Blob> {
  const { data } = await apiClient.get<Blob>(`/exports/${encodeURIComponent(id)}/file`, { responseType: 'blob' });
  return data;
}

/** The name an export of a list is saved under. */
export function exportFileName(list: ExportList, at: Date = new Date()): string {
  const stamp = at.toISOString().slice(0, 19).replace(/[-:]/g, '').replace('T', '-');
  return `${list}-${stamp}.csv`;
}

/** Hands a file to the browser to save. */
export function saveFile(filename: string, file: Blob) {
  const url = URL.createObjectURL(file);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
