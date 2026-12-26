import { useCallback, useEffect, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  exportFileName,
  getExport,
  getExportFile,
  listExports,
  requestExport,
  saveFile,
  type ExportList,
  type ExportParams,
} from '@/lib/api/exports';

/** Where an export the page asked for is. */
export type ListExportStatus =
  | { phase: 'idle' }
  /** Asked; the API has not answered yet. */
  | { phase: 'requesting' }
  /** Too large for one request: the worker is writing it. */
  | { phase: 'preparing'; rows: number }
  | { phase: 'failed'; message: string };

/** The query that holds the caller's background exports. */
export const exportsKey = ['exports'] as const;

/**
 * The caller's recent background exports, newest first. While one is being
 * written the list is read again every few seconds, so its progress shows
 * wherever the list does.
 */
export function useExports(options?: { pollEveryMs?: number }) {
  const pollEveryMs = options?.pollEveryMs ?? 3000;
  return useQuery({
    queryKey: exportsKey,
    queryFn: () => listExports({ pagesize: 10 }),
    refetchInterval: (query) =>
      query.state.data?.Data?.some((e) => e.state === 'pending' || e.state === 'running') ? pollEveryMs : false,
  });
}

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * Exports a list as CSV (ADR 0031) and saves the file. A small list comes back
 * in the request; a large one is written in the background, and the hook
 * follows it until its file can be fetched. Leaving the page stops following;
 * the export carries on, and is found again in the list of exports.
 */
export function useListExport(list: ExportList, options?: { pollEveryMs?: number }) {
  const pollEveryMs = options?.pollEveryMs ?? 2000;
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<ListExportStatus>({ phase: 'idle' });
  const mounted = useRef(true);
  const running = useRef(false);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const start = useCallback(
    async (params: ExportParams) => {
      if (running.current) return;
      running.current = true;
      const set = (s: ListExportStatus) => {
        if (mounted.current) setStatus(s);
      };
      set({ phase: 'requesting' });
      try {
        const answer = await requestExport(list, params);
        if (answer.file) {
          saveFile(exportFileName(list), answer.file);
          set({ phase: 'idle' });
          return;
        }
        let record = answer.export;
        // It is on the list of exports from now on, whatever happens here.
        void queryClient.invalidateQueries({ queryKey: exportsKey });
        while (record.state === 'pending' || record.state === 'running') {
          set({ phase: 'preparing', rows: record.rows });
          await wait(pollEveryMs);
          if (!mounted.current) return;
          record = await getExport(record.id);
        }
        void queryClient.invalidateQueries({ queryKey: exportsKey });
        if (record.state === 'failed') {
          set({ phase: 'failed', message: record.error || 'The export failed.' });
          return;
        }
        saveFile(exportFileName(list, new Date(record.createdAt)), await getExportFile(record.id));
        set({ phase: 'idle' });
      } catch {
        set({ phase: 'failed', message: 'The export could not be made.' });
      } finally {
        running.current = false;
      }
    },
    [list, pollEveryMs, queryClient],
  );

  return { status, start, busy: status.phase === 'requesting' || status.phase === 'preparing' };
}
