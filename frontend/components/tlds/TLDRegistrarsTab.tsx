'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useQueryClient } from '@tanstack/react-query';
import { Download, Plus, X } from 'lucide-react';
import posthog from 'posthog-js';
import {
  DataRefusal,
  EditorialTable,
  FilterBar,
  InlineSearch,
  Pinned,
  type EditorialColumn,
} from '@/components/editorial';
import { csvCell, DotText, ListFooter, Pager, textAction, type DotTone } from '@/components/editorial/listParts';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { getRegistrars } from '@/lib/api/registrars';
import { useAccreditForTLD, useDeaccreditForTLD } from '@/lib/hooks/useAccreditations';
import { useDebounce } from '@/lib/hooks/useDebounce';
import { useRegistrars } from '@/lib/hooks/useRegistrars';
import { useSearchShortcut } from '@/lib/hooks/useSearchShortcut';
import { formatCount } from '@/lib/portfolio/format';
import type { RegistrarListItem, RegistrarListParams } from '@/lib/types/registrar';
import { cn } from '@/lib/utils';

const PAGE_SIZE = 50;

const STATUS_TONE: Record<string, DotTone> = { ok: 'ok', readonly: 'warning', terminated: 'danger' };

function StatusText({ status }: { status: string }) {
  return <DotText tone={STATUS_TONE[status.toLowerCase()] ?? 'muted'}>{status}</DotText>;
}

/** What the API said went wrong, or a fallback when it said nothing. */
function refusal(err: unknown, fallback: string): string {
  return (err as { response?: { data?: { error?: string } } })?.response?.data?.error || fallback;
}

function downloadCSV(filename: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8;' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  link.style.visibility = 'hidden';
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

/**
 * The registrars accredited for a TLD, largest holder of its domains first,
 * drawn as type over the backdrop like the registrars directory. A registrar
 * is accredited and de-accredited from here.
 */
export function TLDRegistrarsTab({ tldName }: { tldName: string }) {
  const router = useRouter();
  const queryClient = useQueryClient();

  const [searchQuery, setSearchQuery] = useState('');
  const [ianaIdQuery, setIanaIdQuery] = useState('');
  const debouncedSearch = useDebounce(searchQuery, 300);
  const debouncedIana = useDebounce(ianaIdQuery, 300);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [cursorStack, setCursorStack] = useState<string[]>([]);
  const [exporting, setExporting] = useState(false);

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  // The filters as the API takes them, shared by the page and the export.
  // Ordered server-side: sorting one page here would rank only the registrars
  // that happened to land on it.
  const filterParams: RegistrarListParams = useMemo(() => {
    const params: RegistrarListParams = { tld: tldName, sort_by: 'domain_count', sort_order: 'desc' };
    const q = (debouncedSearch || '').trim();
    if (q) params.name_like = q;
    const iid = (debouncedIana || '').trim();
    if (/^\d+$/.test(iid)) params.gurid_equals = parseInt(iid, 10);
    return params;
  }, [tldName, debouncedSearch, debouncedIana]);

  const listParams: RegistrarListParams = useMemo(
    () => ({ pagesize: PAGE_SIZE, cursor, ...filterParams }),
    [cursor, filterParams]
  );

  // The page on screen stays, dimmed, while the next one is fetched.
  const { data, isLoading, isPlaceholderData, error, refetch } = useRegistrars(listParams, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);
  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;

  // A changed filter, or another TLD, starts again from the first page.
  useEffect(() => {
    setCursor(undefined);
    setCursorStack([]);
  }, [filterParams]);

  const filtered = searchQuery !== '' || ianaIdQuery !== '';
  const reset = () => {
    setSearchQuery('');
    setIanaIdQuery('');
  };

  const exportCSV = async () => {
    setExporting(true);
    try {
      // DomainCount is scoped to this TLD by the `tld` filter.
      const res = await getRegistrars({ pagesize: 1000, ...filterParams });
      const header = ['Client ID', 'Name', 'IANA ID', 'Status', 'Auto-renew', 'DUMs'];
      const lines = (res.Data || []).map((r) =>
        [r.ClID, r.Name, r.GurID || '', r.Status, r.Autorenew ? 'Enabled' : 'Disabled', r.DomainCount ?? 0]
          .map(csvCell)
          .join(',')
      );
      downloadCSV(`${tldName}_accredited_registrars.csv`, [header.join(','), ...lines].join('\n'));
    } catch (err) {
      console.error('Failed to export CSV:', err);
    } finally {
      setExporting(false);
    }
  };

  // Accredit: search every registrar, by name.
  const [addOpen, setAddOpen] = useState(false);
  const [addSearch, setAddSearch] = useState('');
  const [addError, setAddError] = useState<string | null>(null);
  const debouncedAddSearch = useDebounce(addSearch, 300);
  const addParams: RegistrarListParams = useMemo(() => {
    const params: RegistrarListParams = { pagesize: 20 };
    const q = (debouncedAddSearch || '').trim();
    // By name only: the backend ANDs its filters, and name plus ClID finds too little.
    if (q) params.name_like = q;
    return params;
  }, [debouncedAddSearch]);
  const { data: candidates, isLoading: candidatesLoading } = useRegistrars(addParams);
  const accredit = useAccreditForTLD(tldName);

  // De-accredit: one registrar, confirmed by typing its client ID.
  const [leaving, setLeaving] = useState<RegistrarListItem | null>(null);
  const [confirmText, setConfirmText] = useState('');
  const [leaveError, setLeaveError] = useState<string | null>(null);
  const deaccredit = useDeaccreditForTLD(tldName);

  const refreshCounts = () => {
    queryClient.invalidateQueries({ queryKey: ['registrars'] });
    queryClient.invalidateQueries({ queryKey: ['tlds', tldName] });
    // The TLD's own record carries the count the tab and the figures show.
    queryClient.invalidateQueries({ queryKey: ['tld', tldName] });
  };

  const columns: EditorialColumn<RegistrarListItem>[] = [
    {
      id: 'name',
      header: 'Name',
      cell: (r) => (
        <span className="flex flex-col gap-0.5">
          <Link
            href={`/registrars/${encodeURIComponent(r.ClID)}`}
            onClick={(e) => e.stopPropagation()}
            className="self-start rounded-sm font-headline text-title-md text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {r.Name}
          </Link>
          <span className="flex flex-wrap items-baseline gap-x-2 font-mono text-xs text-muted-foreground">
            <span>{r.ClID}</span>
            {r.GurID ? (
              <>
                <span aria-hidden="true" className="text-muted-foreground/50">
                  ·
                </span>
                <span>IANA {r.GurID}</span>
              </>
            ) : null}
          </span>
        </span>
      ),
    },
    {
      id: 'dums',
      header: 'DUMs',
      numeric: true,
      className: 'pr-8',
      cell: (r) => (
        <span className="text-[15px] text-foreground" title={`Domains under management in .${tldName}`}>
          {formatCount(r.DomainCount ?? 0)}
        </span>
      ),
    },
    { id: 'status', header: 'Status', cell: (r) => <StatusText status={r.Status} /> },
    {
      id: 'autorenew',
      header: 'Auto-renew',
      from: 'md',
      cell: (r) => (
        <span className={r.Autorenew ? undefined : 'text-muted-foreground'}>{r.Autorenew ? 'Enabled' : 'Disabled'}</span>
      ),
    },
    {
      id: 'actions',
      header: '',
      className: 'text-right',
      cell: (r) => (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            setLeaving(r);
            setConfirmText('');
            setLeaveError(null);
          }}
          className={cn(textAction, 'text-muted-foreground hover:text-destructive')}
        >
          De-accredit
        </button>
      ),
    },
  ];

  // The cursor says where a page starts, not how many came before it; the
  // pages walked to get here do.
  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;

  return (
    <div className="flex flex-col gap-4">
      <Pinned order={1}>
        <FilterBar label="Filter accredited registrars">
          <div ref={searchRef}>
            <InlineSearch
              label="registrars"
              value={searchQuery}
              onChange={setSearchQuery}
              shortcut="/"
              inset
              className="w-64"
            />
          </div>
          <label className="inline-flex items-center gap-1.5 border-b border-transparent pb-0.5 text-muted-foreground/70 transition-colors duration-(--duration-state-change) focus-within:border-primary">
            IANA ID:
            <input
              inputMode="numeric"
              value={ianaIdQuery}
              onChange={(e) => setIanaIdQuery(e.target.value)}
              placeholder="any"
              title="Filter by IANA Registrar ID, exactly"
              className="w-14 bg-transparent font-mono text-mono-md text-foreground outline-none placeholder:font-sans placeholder:text-sm placeholder:text-muted-foreground/70"
            />
          </label>
          {filtered && (
            <button type="button" onClick={reset} className={cn(textAction, 'text-muted-foreground')}>
              <X aria-hidden="true" className="size-3.5" />
              Reset
            </button>
          )}
          <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
            <button
              type="button"
              onClick={() => void exportCSV()}
              disabled={exporting || rows.length === 0}
              title="Export every registrar these filters match"
              className={cn(textAction, 'gap-1.5 text-muted-foreground')}
            >
              <Download aria-hidden="true" className="size-4" />
              <span aria-live="polite">{exporting ? 'Exporting…' : 'Export CSV'}</span>
            </button>
            <button
              type="button"
              onClick={() => setAddOpen(true)}
              className={cn(textAction, 'gap-1.5 font-semibold text-primary underline-offset-4 hover:underline')}
            >
              <Plus aria-hidden="true" className="size-4" />
              Accredit registrar
            </button>
          </span>
        </FilterBar>
      </Pinned>

      {error ? (
        <DataRefusal what="The accredited registrars" reason={error.message} onRetry={() => void refetch()} />
      ) : (
        <div
          aria-busy={turning}
          className={cn('transition-opacity duration-(--duration-state-change)', turning && 'opacity-60')}
        >
          <EditorialTable
            caption={`Registrars accredited for .${tldName}`}
            pinnedHeader
            columns={columns}
            rows={rows}
            rowKey={(r) => r.ClID}
            onRowClick={(r) => router.push(`/registrars/${encodeURIComponent(r.ClID)}`)}
            loading={isLoading}
            empty={
              filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No accredited registrars match these filters</span>
                  <span>Clear the filters to see every registrar accredited for .{tldName}.</span>
                </span>
              ) : (
                `No registrars are accredited for .${tldName}`
              )
            }
          />
        </div>
      )}

      {!error && !isLoading && rows.length > 0 && (
        <ListFooter
          pager={
            <Pager
              busy={turning}
              onPrevious={
                cursorStack.length === 0 && !cursor
                  ? undefined
                  : () => {
                      const prev = [...cursorStack];
                      setCursor(prev.pop());
                      setCursorStack(prev);
                    }
              }
              onNext={
                nextCursor
                  ? () => {
                      setCursorStack((s) => (cursor ? [...s, cursor] : s));
                      setCursor(nextCursor);
                    }
                  : undefined
              }
            />
          }
        >
          <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
            {formatCount(first)}–{formatCount(first + rows.length - 1)}
          </span>
        </ListFooter>
      )}

      <Dialog
        open={addOpen}
        onOpenChange={(open) => {
          setAddOpen(open);
          if (!open) {
            setAddError(null);
            setAddSearch('');
          }
        }}
      >
        <DialogContent className="w-[min(95vw,1100px)] sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>Accredit registrar to .{tldName}</DialogTitle>
            <DialogDescription>Search for a registrar to accredit for this TLD.</DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-3">
            <Input
              placeholder="Search registrars by name…"
              value={addSearch}
              onChange={(e) => setAddSearch(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">
              Only registrars with status <span className="font-medium">ok</span> can be accredited.
            </p>
            {addError && (
              <div role="alert" className="text-sm text-destructive">
                {addError}
              </div>
            )}
            <div className="max-h-80 overflow-y-auto">
              {candidatesLoading ? (
                <p className="py-4 text-sm text-muted-foreground">Searching…</p>
              ) : (candidates?.Data?.length ?? 0) === 0 ? (
                <p className="py-4 text-sm text-muted-foreground">No registrars found</p>
              ) : (
                <ul className="flex flex-col">
                  {candidates!.Data!.map((r) => {
                    const eligible = r.Status === 'ok';
                    return (
                      <li
                        key={r.ClID}
                        className="flex items-center justify-between gap-4 border-b border-border/60 py-3 last:border-b-0"
                      >
                        <span className="flex min-w-0 flex-col gap-0.5">
                          <span className="truncate text-sm font-medium text-foreground">{r.Name}</span>
                          <span className="font-mono text-xs text-muted-foreground">{r.ClID}</span>
                        </span>
                        <span className="flex shrink-0 items-center gap-5 text-sm">
                          <StatusText status={r.Status} />
                          <Button
                            size="sm"
                            disabled={accredit.isPending || !eligible}
                            title={eligible ? undefined : `Registrar status is ${r.Status}`}
                            onClick={async () => {
                              setAddError(null);
                              try {
                                await accredit.mutateAsync(r.ClID);
                                posthog.capture('registrar_accredited_to_tld', {
                                  tld_name: tldName,
                                  registrar_clid: r.ClID,
                                  registrar_name: r.Name,
                                });
                                refreshCounts();
                                setAddOpen(false);
                                setAddSearch('');
                              } catch (err) {
                                setAddError(refusal(err, 'Failed to accredit'));
                              }
                            }}
                          >
                            {!eligible ? 'Not eligible' : accredit.isPending ? 'Adding…' : 'Accredit'}
                          </Button>
                        </span>
                      </li>
                    );
                  })}
                </ul>
              )}
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog
        open={leaving !== null}
        onOpenChange={(open) => {
          if (open) return;
          setLeaving(null);
          setLeaveError(null);
          setConfirmText('');
        }}
      >
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>De-accredit {leaving?.Name}</DialogTitle>
            <DialogDescription>This will remove this registrar’s accreditation for .{tldName}.</DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-3">
            <p className="text-sm text-muted-foreground">
              To confirm, type: <span className="font-mono">delete {leaving?.ClID}</span>
            </p>
            <Input
              autoFocus
              placeholder={`delete ${leaving?.ClID ?? ''}`}
              value={confirmText}
              onChange={(e) => setConfirmText(e.target.value)}
            />
            {leaveError && (
              <div role="alert" className="text-sm text-destructive">
                {leaveError}
              </div>
            )}
            <div className="flex items-center justify-end gap-2 pt-2">
              <Button variant="outline" onClick={() => setLeaving(null)} disabled={deaccredit.isPending}>
                Cancel
              </Button>
              <Button
                variant="destructive"
                disabled={deaccredit.isPending || !leaving || confirmText.trim() !== `delete ${leaving.ClID}`}
                onClick={async () => {
                  if (!leaving) return;
                  setLeaveError(null);
                  try {
                    await deaccredit.mutateAsync(leaving.ClID);
                    posthog.capture('registrar_deaccredited_from_tld', {
                      tld_name: tldName,
                      registrar_clid: leaving.ClID,
                      registrar_name: leaving.Name,
                    });
                    refreshCounts();
                    setLeaving(null);
                    setConfirmText('');
                  } catch (err) {
                    setLeaveError(refusal(err, 'Failed to de-accredit'));
                  }
                }}
              >
                {deaccredit.isPending ? 'Removing…' : 'Confirm de-accredit'}
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
