/**
 * The registry operators list: every operator, with the TLDs it runs and the
 * domains under them, largest first, drawn as type over the backdrop.
 */

'use client';

import { useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Plus, X } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/DashboardLayout';
import {
  DataRefusal,
  EditorialTable,
  FilterBar,
  InlineSearch,
  PageBar,
  Pinned,
  PinnedRegion,
  type EditorialColumn,
} from '@/components/editorial';
import { ListFooter, dash, rowLink, textAction } from '@/components/editorial/listParts';
import { ROCreateDialog } from '@/components/registry-operators/ROCreateDialog';
import type { RegistryOperator } from '@/lib/api/types';
import type { TLD } from '@/lib/api/tlds';
import { useAllRegistryOperators } from '@/lib/hooks/useRegistryOperators';
import { useSearchShortcut } from '@/lib/hooks/useSearchShortcut';
import { useAllTLDs } from '@/lib/hooks/useTLDs';
import { formatCount } from '@/lib/portfolio/format';
import { cn } from '@/lib/utils';

/** How many of an operator's TLDs a row names before it counts the rest. */
const TLDS_SHOWN = 4;

interface OperatorRow {
  operator: RegistryOperator;
  /** Largest first. */
  tlds: TLD[];
  domains: number;
}

function TLDLinks({ tlds }: { tlds: TLD[] }) {
  if (tlds.length === 0) return dash;
  const more = tlds.length - TLDS_SHOWN;
  return (
    <span className="flex flex-wrap gap-x-3 gap-y-1 font-mono text-mono-md" title={tlds.map((t) => `.${t.Name}`).join(' ')}>
      {tlds.slice(0, TLDS_SHOWN).map((t) => (
        <Link key={t.Name} href={`/tlds/${t.Name}`} onClick={(e) => e.stopPropagation()} className={rowLink}>
          .{t.Name}
        </Link>
      ))}
      {more > 0 && <span className="text-muted-foreground">+{more}</span>}
    </span>
  );
}

export default function RegistryOperatorsPage() {
  const router = useRouter();
  // Every operator, not a first page: the search below only looks at what was read.
  const { data, isLoading, error, refetch } = useAllRegistryOperators();
  // Every TLD, shared out by operator, instead of a read per row.
  const { data: tldData, isLoading: tldsLoading, error: tldError, refetch: refetchTLDs } = useAllTLDs();
  // Without the TLDs there are no figures: a dash, never a zero that is not known.
  const noFigures = tldsLoading || Boolean(tldError);
  const [query, setQuery] = useState('');
  const [createOpen, setCreateOpen] = useState(false);

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  const all: OperatorRow[] = useMemo(() => {
    const byOperator = new Map<string, TLD[]>();
    for (const t of tldData?.tlds ?? []) {
      const list = byOperator.get(t.RyID) ?? [];
      list.push(t);
      byOperator.set(t.RyID, list);
    }
    return (data?.operators ?? [])
      .map((operator) => {
        const tlds = [...(byOperator.get(operator.RyID) ?? [])].sort(
          (a, b) => (b.DomainCount ?? 0) - (a.DomainCount ?? 0)
        );
        return { operator, tlds, domains: tlds.reduce((sum, t) => sum + (t.DomainCount ?? 0), 0) };
      })
      .sort((a, b) => b.domains - a.domains || a.operator.Name.localeCompare(b.operator.Name));
  }, [data, tldData]);

  const needle = query.trim().toLowerCase();
  const rows = needle
    ? all.filter(
        (r) =>
          r.operator.Name.toLowerCase().includes(needle) ||
          r.operator.RyID.toLowerCase().includes(needle) ||
          r.tlds.some((t) => t.Name.toLowerCase().includes(needle.replace(/^\./, '')))
      )
    : all;

  const figure = (value: number) => (noFigures ? dash : formatCount(value));

  const columns: EditorialColumn<OperatorRow>[] = [
    {
      id: 'name',
      header: 'Name',
      cell: (r) => (
        <span className="flex flex-col gap-0.5">
          <Link
            href={`/registry-operators/${encodeURIComponent(r.operator.RyID)}`}
            onClick={(e) => e.stopPropagation()}
            className="self-start rounded-sm font-headline text-title-md text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {r.operator.Name}
          </Link>
          <span className="font-mono text-xs text-muted-foreground">{r.operator.RyID}</span>
        </span>
      ),
    },
    {
      id: 'domains',
      header: 'Domains',
      numeric: true,
      cell: (r) => <span className="text-[15px] text-foreground">{figure(r.domains)}</span>,
    },
    { id: 'tldCount', header: 'TLDs', numeric: true, className: 'pr-8', cell: (r) => figure(r.tlds.length) },
    { id: 'tlds', header: 'Largest TLDs', cell: (r) => (noFigures ? dash : <TLDLinks tlds={r.tlds} />) },
    {
      id: 'email',
      header: 'Email',
      from: 'lg',
      cell: (r) => (r.operator.Email ? <span className="text-muted-foreground">{r.operator.Email}</span> : dash),
    },
  ];

  return (
    <DashboardLayout>
      <PinnedRegion className="flex flex-col gap-4">
        <Pinned order={0}>
          <PageBar
            title="Registry operators"
            actions={
              <button
                type="button"
                onClick={() => setCreateOpen(true)}
                className="inline-flex items-center gap-1.5 rounded-sm text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Plus aria-hidden="true" className="size-4" />
                Create operator
              </button>
            }
          />
        </Pinned>

        <Pinned order={1}>
          <FilterBar label="Filter registry operators">
            <div ref={searchRef}>
              <InlineSearch label="operators" value={query} onChange={setQuery} shortcut="/" inset className="w-64" />
            </div>
            {query !== '' && (
              <button type="button" onClick={() => setQuery('')} className={cn(textAction, 'text-muted-foreground')}>
                <X aria-hidden="true" className="size-3.5" />
                Reset
              </button>
            )}
          </FilterBar>
        </Pinned>

        {tldError && !error && (
          <DataRefusal what="The domains and TLDs of each operator" reason={tldError.message} onRetry={() => void refetchTLDs()} />
        )}

        {error ? (
          <DataRefusal what="The registry operators" reason={error.message} onRetry={() => void refetch()} />
        ) : (
          <EditorialTable
            caption="Registry operators"
            pinnedHeader
            columns={columns}
            rows={rows}
            rowKey={(r) => r.operator.RyID}
            onRowClick={(r) => router.push(`/registry-operators/${encodeURIComponent(r.operator.RyID)}`)}
            loading={isLoading}
            empty={
              needle ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No registry operators match this search</span>
                  <span>It looks at an operator&apos;s name, its ID and its TLDs.</span>
                </span>
              ) : (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No registry operators yet</span>
                  <button type="button" onClick={() => setCreateOpen(true)} className={rowLink}>
                    Create the first registry operator
                  </button>
                </span>
              )
            }
          />
        )}

        {!error && !isLoading && rows.length > 0 && (
          <ListFooter>
            <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
              {formatCount(rows.length)} {rows.length === 1 ? 'operator' : 'operators'}
            </span>
            {data?.complete === false && <span className="ml-3">There are more than this list reads.</span>}
            {tldData?.complete === false && <span className="ml-3">The figures leave out TLDs past the first 50,000.</span>}
          </ListFooter>
        )}
      </PinnedRegion>

      <ROCreateDialog open={createOpen} onOpenChange={setCreateOpen} />
    </DashboardLayout>
  );
}
