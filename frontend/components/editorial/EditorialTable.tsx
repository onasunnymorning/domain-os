'use client';

import type { ReactNode } from 'react';
import { Skeleton } from '@/components/ui/skeleton';
import { cn } from '@/lib/utils';

export interface EditorialColumn<Row> {
  id: string;
  header: string;
  cell: (row: Row) => ReactNode;
  /** Figures: right-aligned, monospaced, tabular. */
  numeric?: boolean;
  /** Hidden below this breakpoint, so a narrow screen keeps the columns that matter. */
  from?: 'md' | 'lg' | 'xl';
  className?: string;
}

interface EditorialTableProps<Row> {
  /** What the table lists, for assistive technology. */
  caption: string;
  columns: EditorialColumn<Row>[];
  rows: Row[];
  rowKey: (row: Row) => string;
  /** Makes the whole row a target. The first cell should hold the link itself. */
  onRowClick?: (row: Row) => void;
  loading?: boolean;
  /** Shown in place of rows when there are none. */
  empty?: ReactNode;
  /**
   * Keeps the column headers in view on a wide screen, under the lines a
   * PinnedRegion holds. A narrow screen scrolls the table sideways instead,
   * and a box that scrolls cannot also pin its header to the window.
   */
  pinnedHeader?: boolean;
}

const fromClass = { md: 'hidden md:table-cell', lg: 'hidden lg:table-cell', xl: 'hidden xl:table-cell' };

const PINNED_HEADER =
  'shadow-[inset_0_-1px_0_var(--border)] lg:sticky lg:top-(--pinned-height,0px) lg:z-10 lg:pt-2 ' +
  'lg:group-data-[stuck=true]/pinned:bg-background/55 lg:group-data-[stuck=true]/pinned:backdrop-blur-xl';

/**
 * A table with no outer box: small uppercase headers, a hairline between
 * rows, figures in tabular monospace. For the directories of the operator
 * workspace; the admin lists keep shared/DataTable until they are ported.
 */
export function EditorialTable<Row>({
  caption,
  columns,
  rows,
  rowKey,
  onRowClick,
  loading,
  empty,
  pinnedHeader,
}: EditorialTableProps<Row>) {
  const cellClass = (c: EditorialColumn<Row>) =>
    cn(c.from && fromClass[c.from], c.numeric && 'text-right font-mono tabular-nums', c.className);

  return (
    <div className={cn('w-full overflow-x-auto', pinnedHeader && 'lg:overflow-visible')}>
      <table className="w-full border-collapse text-sm">
        <caption className="sr-only">{caption}</caption>
        <thead>
          {/* A pinned header draws its own rule: a row's border stays behind
              when its cells are pinned. */}
          <tr className={cn(!pinnedHeader && 'border-b border-border')}>
            {columns.map((c) => (
              <th
                key={c.id}
                scope="col"
                className={cn(
                  'px-3 pb-2 text-left text-[11px] font-semibold uppercase tracking-wider text-muted-foreground first:pl-0 last:pr-0',
                  cellClass(c),
                  // Headers are never monospaced, even over figures.
                  'font-sans',
                  pinnedHeader && PINNED_HEADER
                )}
              >
                {c.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {loading &&
            Array.from({ length: 5 }, (_, i) => (
              <tr key={`loading-${i}`} className="border-b border-border/60">
                {columns.map((c) => (
                  <td key={c.id} className={cn('px-3 py-3.5 first:pl-0 last:pr-0', c.from && fromClass[c.from])}>
                    <Skeleton className={cn('h-4', c.numeric ? 'ml-auto w-12' : 'w-24')} />
                  </td>
                ))}
              </tr>
            ))}
          {!loading &&
            rows.map((row) => (
              <tr
                key={rowKey(row)}
                onClick={onRowClick ? () => onRowClick(row) : undefined}
                className={cn(
                  'border-b border-border/60 transition-colors duration-(--duration-state-change)',
                  onRowClick && 'cursor-pointer hover:bg-accent/40'
                )}
              >
                {columns.map((c) => (
                  <td key={c.id} className={cn('px-3 py-3.5 align-baseline first:pl-0 last:pr-0', cellClass(c))}>
                    {c.cell(row)}
                  </td>
                ))}
              </tr>
            ))}
        </tbody>
      </table>
      {!loading && rows.length === 0 && (
        <div role="status" className="py-12 text-center text-sm text-muted-foreground">
          {empty ?? 'Nothing to show.'}
        </div>
      )}
    </div>
  );
}
