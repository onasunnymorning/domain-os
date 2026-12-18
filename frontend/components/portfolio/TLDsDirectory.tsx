'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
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
import { TLD_DIRECTORY_LIMIT, useTLDDirectory } from '@/lib/hooks/useTLDDirectory';
import { formatCount } from '@/lib/portfolio/format';
import {
  DNS_LABEL,
  STATUS_LABEL,
  facet,
  filterTLDRows,
  isFiltered,
  tldRowsToCSV,
  type DNSState,
  type FacetOption,
  type TLDFilter,
  type TLDRow,
  type TLDStatus,
} from '@/lib/portfolio/tldDirectory';
import { tldTypeLabel } from '@/lib/portfolio/tldFacts';

const FILTER_KEYS = ['q', 'type', 'status', 'dns'] as const;

/** The filter is kept in the address, so a filtered directory can be pinned, shared and returned to. */
function useTLDFilter() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();

  const filter: TLDFilter = useMemo(
    () => ({
      q: params.get('q') ?? '',
      type: params.get('type') ?? '',
      status: params.get('status') ?? '',
      dns: params.get('dns') ?? '',
    }),
    [params]
  );

  const query = useCallback((f: TLDFilter) => {
    const next = new URLSearchParams();
    for (const key of FILTER_KEYS) if (f[key]) next.set(key, f[key]);
    const text = next.toString();
    return text ? `?${text}` : '';
  }, []);

  const setFilter = useCallback(
    (change: Partial<TLDFilter>) =>
      router.replace(`${pathname}${query({ ...filter, ...change })}`, { scroll: false }),
    [router, pathname, query, filter]
  );

  return { filter, setFilter, href: `${pathname}${query(filter)}` };
}

function download(filename: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/csv;charset=utf-8' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

const dash = <span className="text-muted-foreground">—</span>;

function overviewHref(row: TLDRow): string {
  return `/portfolio?tld=${encodeURIComponent(row.name)}`;
}

function Net30({ row }: { row: TLDRow }) {
  return row.net30 === null ? dash : <Delta value={row.net30} />;
}

function facetOptions(all: string, options: FacetOption[], total: number) {
  return [
    { value: '', label: all, hint: String(total) },
    ...options.map((o) => ({ value: o.value, label: o.label, hint: String(o.count) })),
  ];
}

/**
 * Every TLD of the portfolio side by side: how many domains, how it moved in
 * the last 30 days, what it costs and how it is set up. Read-only; a row opens
 * the Portfolio Overview narrowed to that TLD, and the admin list at /tlds is
 * where a TLD is created or changed.
 */
export function TLDsDirectory() {
  const directory = useTLDDirectory();
  const { filter: urlFilter, setFilter, href } = useTLDFilter();
  const router = useRouter();

  // What is typed is kept here and copied to the address, never read back
  // from it while the field has focus: the address changes a moment after each
  // keystroke, and a field fed from it would lose the letters typed meanwhile.
  // The address still wins when it changes from elsewhere (Reset, a pin, the
  // back button).
  const [typed, setTyped] = useState(urlFilter.q);
  const searchRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!searchRef.current?.contains(document.activeElement)) setTyped(urlFilter.q);
  }, [urlFilter.q]);
  const filter = useMemo(() => ({ ...urlFilter, q: typed }), [urlFilter, typed]);
  const search = (q: string) => {
    setTyped(q);
    setFilter({ q });
  };
  const reset = () => {
    setTyped('');
    setFilter({ q: '', type: '', status: '', dns: '' });
  };

  const { rows } = directory;
  const shown = useMemo(() => filterTLDRows(rows, filter), [rows, filter]);
  const filtered = isFiltered(filter);

  const types = useMemo(() => facet(rows, (r) => r.type, tldTypeLabel), [rows]);
  const statuses = useMemo(() => facet(rows, (r) => r.status, (v) => STATUS_LABEL[v as TLDStatus]), [rows]);
  const dns = useMemo(() => facet(rows, (r) => r.dns, (v) => DNS_LABEL[v as DNSState]), [rows]);

  const columns: EditorialColumn<TLDRow>[] = [
    {
      id: 'name',
      header: 'Name',
      cell: (r) => (
        <span className="flex flex-col gap-0.5">
          <Link
            href={overviewHref(r)}
            onClick={(e) => e.stopPropagation()}
            className="rounded-sm font-headline text-title-md text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            .{r.name}
          </Link>
          <span className="text-xs text-muted-foreground">
            {r.typeLabel} · {directory.phasesPending && r.status === 'none' ? '…' : STATUS_LABEL[r.status]}
          </span>
        </span>
      ),
    },
    { id: 'domains', header: 'Domains', numeric: true, cell: (r) => formatCount(r.domains) },
    { id: 'net30', header: '30d net', numeric: true, cell: (r) => <Net30 row={r} /> },
    { id: 'registrars', header: 'Registrars', numeric: true, cell: (r) => formatCount(r.registrars) },
    {
      id: 'dns',
      header: 'DNS',
      from: 'md',
      cell: (r) => (
        <span className={r.dns === 'disabled' ? 'text-muted-foreground' : undefined}>{DNS_LABEL[r.dns]}</span>
      ),
    },
    {
      id: 'price',
      header: 'Create / Renew',
      numeric: true,
      from: 'md',
      cell: (r) => r.createRenew || dash,
    },
    { id: 'renewal', header: 'Renewal', from: 'lg', cell: () => <NotBuiltYet id="renewal-rate" /> },
    { id: 'premium', header: 'Premium list', from: 'lg', cell: (r) => r.premiumList || dash },
    { id: 'campaigns', header: 'Campaigns', from: 'xl', cell: () => <NotBuiltYet id="campaigns" /> },
    { id: 'escrow', header: 'Last escrow', from: 'xl', cell: () => <NotBuiltYet id="last-escrow" /> },
  ];

  if (directory.isError) {
    return (
      <div className="flex flex-col gap-10">
        <PageBar title="TLDs Directory" />
        <DataRefusal
          what="The TLD list"
          reason="The registry API did not return it."
          onRetry={() => void directory.refetch()}
        />
      </div>
    );
  }

  const empty = filtered ? (
    <span className="flex flex-col items-center gap-2">
      <span className="text-foreground">No TLDs match these filters</span>
      <span>Clear one or more filters to see all configured TLDs.</span>
    </span>
  ) : (
    'No TLDs are configured yet.'
  );

  return (
    <div className="flex flex-col gap-8">
      <PageBar
        title="TLDs Directory"
        actions={
          <>
            <button
              type="button"
              disabled={shown.length === 0}
              onClick={() => download('tlds.csv', tldRowsToCSV(shown))}
              className="inline-flex items-center gap-1.5 rounded-sm text-sm text-muted-foreground transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50"
            >
              <Download aria-hidden="true" className="size-4" />
              Export CSV
            </button>
            <PinViewButton href={href} label={filtered ? 'TLDs · filtered' : 'TLDs'} />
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
          <InlineSearch label="TLDs" value={typed} onChange={search} className="w-44" />
        </div>
        <InlineSelect
          label="Type"
          prefix="Type:"
          value={filter.type}
          options={facetOptions('All', types, rows.length)}
          onChange={(type) => setFilter({ type })}
        />
        <InlineSelect
          label="Status"
          prefix="Status:"
          value={filter.status}
          options={facetOptions('All', statuses, rows.length)}
          onChange={(status) => setFilter({ status })}
        />
        <InlineSelect
          label="DNS"
          prefix="DNS:"
          value={filter.dns}
          options={facetOptions('All', dns, rows.length)}
          onChange={(value) => setFilter({ dns: value })}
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
          Showing the first {formatCount(TLD_DIRECTORY_LIMIT)} TLDs. The rest are not listed here yet.
        </p>
      )}
      {directory.analyticsError && (
        <p role="note" className="text-sm text-muted-foreground">
          The 30-day figures could not be read: {directory.analyticsError}
        </p>
      )}

      {/* A table from the medium breakpoint up; below it, one block per TLD. */}
      <div className="hidden md:block">
        <EditorialTable
          caption="Configured TLDs"
          columns={columns}
          rows={shown}
          rowKey={(r) => r.name}
          onRowClick={(r) => router.push(overviewHref(r))}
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
          <ul aria-label="Configured TLDs" className="flex flex-col divide-y divide-border/60">
            {shown.map((r) => (
              <li key={r.name}>
                <Link
                  href={overviewHref(r)}
                  className="flex flex-col gap-2 rounded-sm py-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <span className="flex items-baseline justify-between gap-4">
                    <span className="truncate font-headline text-title-md text-foreground">.{r.name}</span>
                    <span className="shrink-0 font-mono text-mono-md tabular-nums">
                      <Net30 row={r} />
                    </span>
                  </span>
                  <span className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                    <span>
                      {r.typeLabel} · {STATUS_LABEL[r.status]}
                    </span>
                    <span className="font-mono tabular-nums">{formatCount(r.domains)} domains</span>
                    <span className="font-mono tabular-nums">{formatCount(r.registrars)} registrars</span>
                    {r.createRenew && <span className="font-mono tabular-nums">{r.createRenew}</span>}
                    <span>DNS {DNS_LABEL[r.dns].toLowerCase()}</span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
