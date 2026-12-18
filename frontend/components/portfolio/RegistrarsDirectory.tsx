'use client';

import { useMemo } from 'react';
import Link from 'next/link';
import { Download, X } from 'lucide-react';
import {
  DataRefusal,
  Delta,
  EditorialTable,
  InlineSearch,
  InlineSelect,
  NotBuiltYet,
  PageBar,
  PageBarDivider,
  PinViewButton,
  type EditorialColumn,
} from '@/components/editorial';
import { Skeleton } from '@/components/ui/skeleton';
import { useAddressFilter } from '@/lib/hooks/useAddressFilter';
import { REGISTRAR_DIRECTORY_LIMIT, useRegistrarDirectory } from '@/lib/hooks/useRegistrarDirectory';
import { formatCount } from '@/lib/portfolio/format';
import {
  filterRegistrarRows,
  registrarRowsToCSV,
  registrarStatusLabel,
  type RegistrarRow,
} from '@/lib/portfolio/registrarDirectory';
import { downloadCSV, facet, facetOptions } from '@/lib/portfolio/table';
import { cn } from '@/lib/utils';

const FILTER_KEYS = ['q', 'tld', 'status'] as const;
/** How many accredited TLDs a row names before it counts the rest. */
const TLDS_SHOWN = 4;

const dash = <span className="text-muted-foreground">—</span>;

function Net30({ row }: { row: RegistrarRow }) {
  return row.net30 === null ? dash : <Delta value={row.net30} />;
}

/** The registrar's ID and, when it has one, its IANA ID. */
function ids(row: RegistrarRow): string {
  return row.gurid ? `${row.clid} · IANA ${row.gurid}` : row.clid;
}

/** The TLDs a registrar is accredited in; each opens the overview narrowed to it. */
function AccreditedTLDs({ row }: { row: RegistrarRow }) {
  if (row.tlds.length === 0) return dash;
  const rest = row.tlds.length - TLDS_SHOWN;
  return (
    <span className="flex flex-wrap gap-x-2 gap-y-0.5">
      {row.tlds.slice(0, TLDS_SHOWN).map((tld) => (
        <Link
          key={tld}
          href={`/portfolio?tld=${encodeURIComponent(tld)}`}
          className="rounded-sm text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          .{tld}
        </Link>
      ))}
      {rest > 0 && (
        <span className="text-muted-foreground" title={row.tlds.slice(TLDS_SHOWN).map((t) => `.${t}`).join(' ')}>
          +{rest} more
        </span>
      )}
    </span>
  );
}

/**
 * The registrars accredited in the portfolio, side by side: how many domains
 * each sponsors, how that moved in the last 30 days, and where it is
 * accredited. Read-only; registrars are created, accredited and grouped into
 * families in the admin area at /registrars.
 */
export function RegistrarsDirectory() {
  const { filter, setFilter, reset, isFiltered: filtered, href, searchRef } = useAddressFilter(FILTER_KEYS);
  const directory = useRegistrarDirectory(filter.tld);
  // Narrowed to a TLD, the figures are that TLD's, and the headers say so.
  const within = filter.tld ? ` in .${filter.tld}` : '';

  const { rows } = directory;
  const shown = useMemo(() => filterRegistrarRows(rows, filter), [rows, filter]);
  const tlds = useMemo(() => facet(rows, (r) => r.tlds, (v) => `.${v}`), [rows]);
  const statuses = useMemo(() => facet(rows, (r) => r.status, registrarStatusLabel), [rows]);

  const columns: EditorialColumn<RegistrarRow>[] = [
    {
      id: 'registrar',
      header: 'Registrar',
      cell: (r) => (
        <span className="flex flex-col gap-0.5">
          <span className="font-headline text-title-md text-foreground">{r.name}</span>
          <span className="text-xs text-muted-foreground">
            {ids(r)}
            {r.status !== 'ok' && (
              <span className={cn('ml-2', r.status === 'terminated' ? 'text-destructive' : 'text-warning')}>
                {registrarStatusLabel(r.status)}
              </span>
            )}
          </span>
        </span>
      ),
    },
    {
      id: 'domains',
      header: `Domains${within}`,
      numeric: true,
      cell: (r) => (r.domains === null ? dash : formatCount(r.domains)),
    },
    { id: 'net30', header: `30d net adds${within}`, numeric: true, cell: (r) => <Net30 row={r} /> },
    { id: 'renewal', header: 'Renewal', from: 'lg', cell: () => <NotBuiltYet id="renewal-rate" /> },
    { id: 'standing', header: 'Standing', from: 'lg', cell: () => <NotBuiltYet id="registrar-standing" /> },
    { id: 'tlds', header: 'Accredited TLDs', from: 'md', cell: (r) => <AccreditedTLDs row={r} /> },
    { id: 'credit', header: 'EPP credit', from: 'xl', cell: () => <NotBuiltYet id="epp-credit" /> },
    { id: 'last-epp', header: 'Last EPP', from: 'xl', cell: () => <NotBuiltYet id="last-epp" /> },
  ];

  if (directory.isError) {
    return (
      <div className="flex flex-col gap-10">
        <PageBar title="Registrars Directory" />
        <DataRefusal
          what="The registrar list"
          reason="The registry API did not return it."
          onRetry={() => void directory.refetch()}
        />
      </div>
    );
  }

  const empty = filtered ? (
    <span className="flex flex-col items-center gap-2">
      <span className="text-foreground">No registrars match these filters</span>
      <span>Clear one or more filters to see all accredited registrars.</span>
    </span>
  ) : (
    'No registrars yet.'
  );

  return (
    <div className="flex flex-col gap-8">
      <PageBar
        title="Registrars Directory"
        actions={
          <>
            <button
              type="button"
              disabled={shown.length === 0}
              onClick={() => downloadCSV('registrars.csv', registrarRowsToCSV(shown))}
              className="inline-flex items-center gap-1.5 rounded-sm text-sm text-muted-foreground transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50"
            >
              <Download aria-hidden="true" className="size-4" />
              Export CSV
            </button>
            <PinViewButton
              href={href}
              label={filter.tld ? `Registrars · .${filter.tld}` : filtered ? 'Registrars · filtered' : 'Registrars'}
            />
          </>
        }
      >
        <PageBarDivider />
        <span className="font-mono text-mono-md tabular-nums text-muted-foreground" aria-live="polite">
          {directory.isLoading ? '…' : `${formatCount(shown.length)} of ${formatCount(rows.length)}`}
        </span>
      </PageBar>

      <div className="flex flex-wrap items-center gap-x-6 gap-y-3 text-sm">
        <div ref={searchRef}>
          <InlineSearch label="registrars" value={filter.q} onChange={(q) => setFilter({ q })} className="w-48" />
        </div>
        <InlineSelect
          label="TLD"
          prefix="TLD:"
          value={filter.tld}
          options={facetOptions(tlds, rows.length)}
          onChange={(tld) => setFilter({ tld })}
        />
        <InlineSelect
          label="Status"
          prefix="Status:"
          value={filter.status}
          options={facetOptions(statuses, rows.length)}
          onChange={(status) => setFilter({ status })}
        />
        {filtered && (
          <button
            type="button"
            onClick={reset}
            className="inline-flex items-center gap-1 rounded-sm text-muted-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <X aria-hidden="true" className="size-3.5" />
            Reset
          </button>
        )}
      </div>

      {directory.truncated && (
        <p role="note" className="text-sm text-warning">
          Showing the first {formatCount(REGISTRAR_DIRECTORY_LIMIT)} registrars. The rest are not listed here yet.
        </p>
      )}
      {directory.analyticsError && (
        <p role="note" className="text-sm text-muted-foreground">
          The 30-day figures could not be read: {directory.analyticsError}
        </p>
      )}

      {/* A table from the medium breakpoint up; below it, one block per registrar. */}
      <div className="hidden md:block">
        <EditorialTable
          caption="Accredited registrars"
          columns={columns}
          rows={shown}
          rowKey={(r) => r.clid}
          loading={directory.isLoading}
          empty={empty}
        />
      </div>

      <div className="md:hidden">
        {directory.isLoading ? (
          <div className="flex flex-col gap-6">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-20 w-full" />
            ))}
          </div>
        ) : shown.length === 0 ? (
          <div role="status" className="py-12 text-center text-sm text-muted-foreground">
            {empty}
          </div>
        ) : (
          <ul aria-label="Accredited registrars" className="flex flex-col divide-y divide-border/60">
            {shown.map((r) => (
              <li key={r.clid} className="flex flex-col gap-2 py-4">
                <span className="flex items-baseline justify-between gap-4">
                  <span className="truncate font-headline text-title-md text-foreground">{r.name}</span>
                  <span className="shrink-0 font-mono text-mono-md tabular-nums">
                    <Net30 row={r} />
                  </span>
                </span>
                <span className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                  {r.domains !== null && (
                    <span className="font-mono tabular-nums">
                      {formatCount(r.domains)} domains{within}
                    </span>
                  )}
                  {r.status !== 'ok' && <span>{registrarStatusLabel(r.status)}</span>}
                  <span>{ids(r)}</span>
                </span>
                <span className="text-xs">
                  <AccreditedTLDs row={r} />
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
