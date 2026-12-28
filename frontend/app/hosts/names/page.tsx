/**
 * Host names across registrars. A host object is one registrar's, so the
 * name every registrar has a host of (a large DNS operator's nameserver) is
 * many objects; this list takes them together: how many registrars hold a
 * host of the name, and how many domains use them (ADR 0034).
 *
 * The figures are counted by a daily job, not on request, and the page says
 * how old they are.
 */

"use client";

import { Suspense, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { formatDistanceToNow } from "date-fns";
import { X } from "lucide-react";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import {
  DataRefusal,
  EditorialTable,
  FilterBar,
  InlineSearch,
  InlineSelect,
  PageBar,
  PinViewButton,
  Pinned,
  PinnedRegion,
  type EditorialColumn,
  type InlineOption,
} from "@/components/editorial";
import { ListFooter, Pager, rowLink, textAction } from "@/components/editorial/listParts";
import { HostViewLinks } from "@/components/hosts/HostViewLinks";
import {
  ALL,
  EMPTY_NAME_FILTERS,
  HELD_OPTIONS,
  NAME_SORT_OPTIONS,
  NAME_USAGE_OPTIONS,
  SEARCH_MIN,
  domainsOfNameHref,
  hostNameListParams,
  hostsOfNameHref,
  isNameFiltered,
  nameFilterSummary,
  nameFiltersFromSearch,
  nameFiltersToSearch,
  type HostNameFilters,
} from "@/lib/hosts/listFilters";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useHostNames } from "@/lib/hooks/useHosts";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { formatCount } from "@/lib/portfolio/format";
import type { HostNameListParams, HostNameUsage } from "@/lib/types/host";
import { cn } from "@/lib/utils";

const PAGE_SIZE = 50;

export default function HostNamesPage() {
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <HostNamesInner />
      </Suspense>
    </DashboardLayout>
  );
}

/** A text search here is on the name only: an address is not a name. */
function tooShort(f: HostNameFilters): boolean {
  const q = f.q.trim();
  return q.length > 0 && Array.from(q).length < SEARCH_MIN;
}

function HostNamesInner() {
  const router = useRouter();
  const pathname = usePathname();
  const urlSearch = useSearchParams();

  const [f, setF] = useState<HostNameFilters>(() => nameFiltersFromSearch(new URLSearchParams(urlSearch.toString())));
  const set = (patch: Partial<HostNameFilters>) => setF((prev) => ({ ...prev, ...patch }));

  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  const query = nameFiltersToSearch(f).toString();
  useEffect(() => {
    router.replace(`${pathname}${query ? `?${query}` : ""}`, { scroll: false });
  }, [query, pathname, router]);

  const asked = useDebounce(f, 300);
  const listParams = useMemo(() => hostNameListParams(asked), [asked]);

  // A cursor belongs to the filters and the order that issued it.
  const [place, setPlace] = useState<{ of: HostNameListParams; cursor?: string; stack: string[] }>({ of: listParams, stack: [] });
  const cursor = place.of === listParams ? place.cursor : undefined;
  const cursorStack = place.of === listParams ? place.stack : [];

  const params: HostNameListParams = useMemo(() => ({ pagesize: PAGE_SIZE, cursor, ...listParams }), [cursor, listParams]);
  const { data, isLoading, isPlaceholderData, error, refetch } = useHostNames(params, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);

  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;
  const counted = data?.Counted;
  const filtered = isNameFiltered(f);
  const short = tooShort(f);

  const withAll = (options: InlineOption<string>[]): InlineOption<string>[] => [{ value: ALL, label: "All" }, ...options];
  const reset = () => setF((prev) => ({ ...EMPTY_NAME_FILTERS, sort: prev.sort }));

  const columns: EditorialColumn<HostNameUsage>[] = [
    {
      id: "name",
      header: "Host name",
      cell: (n) => (
        <Link
          href={hostsOfNameHref(n.Name)}
          onClick={(e) => e.stopPropagation()}
          title={`The hosts named ${n.Name}`}
          className="whitespace-nowrap rounded-sm font-mono text-[15px] text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {n.Name}
        </Link>
      ),
    },
    {
      id: "registrars",
      header: "Registrars",
      className: "whitespace-nowrap font-mono text-mono-md tabular-nums",
      cell: (n) => formatCount(n.Hosts),
    },
    {
      id: "domains",
      header: "Domains",
      className: "whitespace-nowrap font-mono text-mono-md tabular-nums",
      cell: (n) =>
        n.Domains > 0 ? (
          <Link
            href={domainsOfNameHref(n.Name)}
            onClick={(e) => e.stopPropagation()}
            title={`The domains that use ${n.Name}`}
            className={rowLink}
          >
            {formatCount(n.Domains)}
          </Link>
        ) : (
          <span className="text-muted-foreground">0</span>
        ),
    },
  ];

  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;
  const paged = !error && !isLoading && (rows.length > 0 || Boolean(cursor));

  return (
    <PinnedRegion className="flex flex-col gap-4">
      <Pinned order={0}>
        <PageBar title="Hosts">
          <HostViewLinks current="names" />
          {counted && (
            <span
              className="text-xs text-muted-foreground"
              title={`${formatCount(counted.Names)} names, counted ${counted.CompletedAt}`}
            >
              Counted {formatDistanceToNow(new Date(counted.CompletedAt), { addSuffix: true })}
            </span>
          )}
        </PageBar>
      </Pinned>

      <Pinned order={1}>
        <FilterBar label="Filter host names">
          <div ref={searchRef}>
            <InlineSearch label="Host name" value={f.q} onChange={(q) => set({ q })} shortcut="/" inset className="w-80" />
          </div>
          <InlineSelect label="Held by" prefix="Held by:" value={f.held} options={[{ value: ALL, label: "Any number" }, ...HELD_OPTIONS]} onChange={(held) => set({ held })} />
          <InlineSelect label="Usage" prefix="Usage:" value={f.usage} options={withAll(NAME_USAGE_OPTIONS)} onChange={(usage) => set({ usage })} />
          {filtered && (
            <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
              <X aria-hidden="true" className="size-3.5" />
              Reset
            </button>
          )}
          <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
            <InlineSelect label="Sort" prefix="Sort:" value={f.sort} options={NAME_SORT_OPTIONS} onChange={(sort) => set({ sort })} />
            {query && <PinViewButton href={`${pathname}?${query}`} label={`Host names · ${nameFilterSummary(f)}`} />}
          </span>
          {short && (
            <p role="status" className="basis-full text-xs text-muted-foreground">
              Type at least {SEARCH_MIN} characters to search. Until then the list is not narrowed by the text.
            </p>
          )}
        </FilterBar>
      </Pinned>

      {error ? (
        <DataRefusal what="The host names" reason={refusal(error)} onRetry={() => void refetch()} />
      ) : (
        <div aria-busy={turning} className={cn("transition-opacity duration-(--duration-state-change)", turning && "opacity-60")}>
          <EditorialTable
            caption="Host names"
            pinnedHeader
            columns={columns}
            rows={rows}
            rowKey={(n) => n.Name}
            onRowClick={(n) => router.push(hostsOfNameHref(n.Name))}
            loading={isLoading}
            empty={
              cursor ? (
                "No more names: the page before this one was the last."
              ) : !counted && !filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">Host names have not been counted yet</span>
                  <span>The count runs once a day. An administrator can start it now from Workflows, as “refresh-host-names”.</span>
                </span>
              ) : filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No host names match these filters</span>
                  <span>Clear one or more filters to see every name.</span>
                </span>
              ) : (
                "No host names found"
              )
            }
          />
        </div>
      )}

      {paged && (
        <ListFooter
          pager={
            <Pager
              busy={turning}
              onPrevious={
                cursor
                  ? () => {
                      const stack = [...cursorStack];
                      setPlace({ of: listParams, cursor: stack.pop(), stack });
                    }
                  : undefined
              }
              onNext={
                nextCursor && rows.length === PAGE_SIZE
                  ? () => setPlace({ of: listParams, cursor: nextCursor, stack: cursor ? [...cursorStack, cursor] : cursorStack })
                  : undefined
              }
            />
          }
        >
          {rows.length > 0 && (
            <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
              {formatCount(first)}–{formatCount(first + rows.length - 1)}
              {counted && !filtered && ` of ${formatCount(counted.Names)}`}
            </span>
          )}
        </ListFooter>
      )}
    </PinnedRegion>
  );
}

function refusal(error: unknown): string {
  const said = (error as { response?: { data?: { error?: string } } })?.response?.data?.error;
  return said || (error as Error).message;
}
