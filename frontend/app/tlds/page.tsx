/**
 * The TLDs list: every TLD the registry runs, largest first, drawn as type
 * over the backdrop.
 */

'use client';

import { Suspense, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { Download, Plus, X } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/DashboardLayout';
import {
  DataRefusal,
  EditorialTable,
  FilterBar,
  InlineSearch,
  InlineSelect,
  PageBar,
  Pinned,
  PinnedRegion,
  type EditorialColumn,
  type InlineOption,
} from '@/components/editorial';
import { DotText, ListFooter, csvCell, dash, rowLink, textAction } from '@/components/editorial/listParts';
import { WorkflowShortcuts } from '@/components/shared/WorkflowShortcuts';
import { TLDActivePhases } from '@/components/tlds/TLDActivePhases';
import { TLDCreateDialog } from '@/components/tlds/TLDCreateDialog';
import type { TLD } from '@/lib/api/tlds';
import { useDebounce } from '@/lib/hooks/useDebounce';
import { useRegistryOperators } from '@/lib/hooks/useRegistryOperators';
import { useSearchShortcut } from '@/lib/hooks/useSearchShortcut';
import { useTLDs } from '@/lib/hooks/useTLDs';
import { formatCount } from '@/lib/portfolio/format';
import { downloadCSV } from '@/lib/portfolio/table';
import { cn } from '@/lib/utils';

const ALL = 'all';

const TYPE_LABEL: Record<TLD['Type'], string> = {
  generic: 'gTLD',
  'country-code': 'ccTLD',
  'second-level': 'SLD',
};

const TYPE_OPTIONS: InlineOption<string>[] = [
  { value: ALL, label: 'All' },
  { value: 'generic', label: 'Generic (gTLD)' },
  { value: 'country-code', label: 'Country code (ccTLD)' },
  { value: 'second-level', label: 'Second level (SLD)' },
];

function toCSV(tlds: TLD[]): string {
  const headers = ['TLD Name', 'Domains Count', 'DNS Status', 'Escrow Status', 'Registry Operator ID'];
  const rows = tlds.map((t) => [
    t.Name,
    t.DomainCount ?? 0,
    t.EnableDNS ? 'Enabled' : 'Disabled',
    t.AllowEscrowImport ? 'Enabled' : 'Disabled',
    t.RyID || '',
  ]);
  return [headers.join(','), ...rows.map((row) => row.map(csvCell).join(','))].join('\n');
}

function OnOff({ on }: { on: boolean }) {
  return <DotText tone={on ? 'ok' : 'muted'}>{on ? 'Enabled' : 'Disabled'}</DotText>;
}

export default function TLDsPage() {
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <TLDsPageInner />
      </Suspense>
    </DashboardLayout>
  );
}

function TLDsPageInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [searchTerm, setSearchTerm] = useState('');
  const debouncedSearch = useDebounce(searchTerm, 300);
  const [typeFilter, setTypeFilter] = useState(ALL);
  // An operator's page links here with its TLDs already picked out.
  const [ryidFilter, setRyidFilter] = useState(() => searchParams.get('ryid_equals') || ALL);
  const [createOpen, setCreateOpen] = useState(false);

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  // Every TLD, to offer only the operators that have any and count theirs.
  const { data: allTLDsData } = useTLDs({ pagesize: 1000 });
  const { data: operatorsData } = useRegistryOperators({ pagesize: 100 });

  const { data, isLoading, error, refetch } = useTLDs({
    name_like: debouncedSearch || undefined,
    type_equals: typeFilter !== ALL ? (typeFilter as TLD['Type']) : undefined,
    ryid_equals: ryidFilter !== ALL ? ryidFilter : undefined,
  });

  // Largest first.
  const tlds = [...(data?.Data || [])].sort((a, b) => (b.DomainCount ?? 0) - (a.DomainCount ?? 0));

  const held = new Map<string, number>();
  for (const t of allTLDsData?.Data ?? []) held.set(t.RyID, (held.get(t.RyID) ?? 0) + 1);
  const operatorName = new Map((operatorsData?.Data ?? []).map((op) => [op.RyID, op.Name]));
  const operatorOptions: InlineOption<string>[] = [
    { value: ALL, label: 'All' },
    ...(operatorsData?.Data ?? [])
      .filter((op) => held.has(op.RyID))
      .map((op) => ({ value: op.RyID, label: op.Name || op.RyID, hint: `${held.get(op.RyID)}` })),
  ];
  if (ryidFilter !== ALL && !operatorOptions.some((o) => o.value === ryidFilter)) {
    operatorOptions.push({ value: ryidFilter, label: operatorName.get(ryidFilter) || ryidFilter });
  }

  const filtered = searchTerm !== '' || typeFilter !== ALL || ryidFilter !== ALL;
  const reset = () => {
    setSearchTerm('');
    setTypeFilter(ALL);
    setRyidFilter(ALL);
  };

  const columns: EditorialColumn<TLD>[] = [
    {
      id: 'name',
      header: 'Name',
      cell: (t) => (
        <span className="flex flex-col gap-0.5">
          <Link
            href={`/tlds/${t.Name}`}
            onClick={(e) => e.stopPropagation()}
            className="self-start rounded-sm font-headline text-title-md text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            .{t.Name}
          </Link>
          {t.UName && t.UName.toLowerCase() !== t.Name.toLowerCase() && (
            <span className="text-xs text-muted-foreground">{t.UName}</span>
          )}
        </span>
      ),
    },
    {
      id: 'domains',
      header: 'Domains',
      numeric: true,
      cell: (t) =>
        typeof t.DomainCount === 'number' ? (
          <span className="text-[15px] text-foreground">{formatCount(t.DomainCount)}</span>
        ) : (
          dash
        ),
    },
    {
      id: 'registrars',
      header: 'Registrars',
      numeric: true,
      className: 'pr-8',
      cell: (t) => formatCount(t.RegistrarCount ?? 0),
    },
    { id: 'type', header: 'Type', cell: (t) => TYPE_LABEL[t.Type] ?? t.Type },
    {
      id: 'operator',
      header: 'Operator',
      from: 'md',
      cell: (t) =>
        t.RyID ? (
          <Link
            href={`/registry-operators/${encodeURIComponent(t.RyID)}`}
            onClick={(e) => e.stopPropagation()}
            title={operatorName.get(t.RyID)}
            className={cn(rowLink, 'whitespace-nowrap font-mono text-mono-md')}
          >
            {t.RyID}
          </Link>
        ) : (
          dash
        ),
    },
    { id: 'phases', header: 'Active phases', from: 'md', cell: (t) => <TLDActivePhases tldName={t.Name} /> },
    { id: 'dns', header: 'DNS', from: 'lg', cell: (t) => <OnOff on={t.EnableDNS} /> },
    { id: 'escrow', header: 'Escrow import', from: 'lg', cell: (t) => <OnOff on={t.AllowEscrowImport} /> },
  ];

  return (
    <>
      <PinnedRegion className="flex flex-col gap-4">
        <Pinned order={0}>
          <PageBar
            title="TLDs"
            actions={
              <>
                <WorkflowShortcuts workflowKeys={['escrow-import', 'tld-cleanup']} variant="inline" />
                <button
                  type="button"
                  onClick={() => setCreateOpen(true)}
                  className="inline-flex items-center gap-1.5 rounded-sm text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <Plus aria-hidden="true" className="size-4" />
                  Create TLD
                </button>
              </>
            }
          />
        </Pinned>

        <Pinned order={1}>
          <FilterBar label="Filter TLDs">
            <div ref={searchRef}>
              <InlineSearch label="TLDs" value={searchTerm} onChange={setSearchTerm} shortcut="/" inset className="w-64" />
            </div>
            <InlineSelect label="Type" prefix="Type:" value={typeFilter} options={TYPE_OPTIONS} onChange={setTypeFilter} />
            <InlineSelect
              label="Operator"
              prefix="Operator:"
              value={ryidFilter}
              options={operatorOptions}
              onChange={setRyidFilter}
              searchable
            />
            {filtered && (
              <button type="button" onClick={reset} className={cn(textAction, 'text-muted-foreground')}>
                <X aria-hidden="true" className="size-3.5" />
                Reset
              </button>
            )}
            <button
              type="button"
              onClick={() => downloadCSV('tlds_export.csv', toCSV(tlds))}
              disabled={tlds.length === 0}
              className={cn(textAction, 'ml-auto gap-1.5 text-muted-foreground')}
            >
              <Download aria-hidden="true" className="size-4" />
              Export CSV
            </button>
          </FilterBar>
        </Pinned>

        {error ? (
          <DataRefusal what="The TLD list" reason={error.message} onRetry={() => void refetch()} />
        ) : (
          <EditorialTable
            caption="TLDs"
            pinnedHeader
            columns={columns}
            rows={tlds}
            rowKey={(t) => t.Name}
            onRowClick={(t) => router.push(`/tlds/${t.Name}`)}
            loading={isLoading}
            empty={
              filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No TLDs match these filters</span>
                  <span>Clear one or more filters to see every TLD.</span>
                </span>
              ) : (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No TLDs yet</span>
                  <button type="button" onClick={() => setCreateOpen(true)} className={rowLink}>
                    Create the first TLD
                  </button>
                </span>
              )
            }
          />
        )}

        {!error && !isLoading && tlds.length > 0 && (
          <ListFooter>
            <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
              {formatCount(tlds.length)} {tlds.length === 1 ? 'TLD' : 'TLDs'}
            </span>
          </ListFooter>
        )}
      </PinnedRegion>

      <TLDCreateDialog open={createOpen} onOpenChange={setCreateOpen} />
    </>
  );
}
