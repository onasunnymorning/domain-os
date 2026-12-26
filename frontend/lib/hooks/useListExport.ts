import { useCallback, useEffect, useRef, useState } from 'react';
import {
  exportFileName,
  getExport,
  getExportFile,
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

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * Exports a list as CSV (ADR 0031) and saves the file. A small list comes back
 * in the request; a large one is written in the background, and the hook
 * follows it until its file can be fetched. Leaving the page stops following.
 */
export function useListExport(list: ExportList, options?: { pollEveryMs?: number }) {
  const pollEveryMs = options?.pollEveryMs ?? 2000;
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
        while (record.state === 'pending' || record.state === 'running') {
          set({ phase: 'preparing', rows: record.rows });
          await wait(pollEveryMs);
          if (!mounted.current) return;
          record = await getExport(record.id);
        }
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
    [list, pollEveryMs],
  );

  return { status, start, busy: status.phase === 'requesting' || status.phase === 'preparing' };
}
