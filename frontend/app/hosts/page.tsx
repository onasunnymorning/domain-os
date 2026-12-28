/**
 * The hosts list: every host object in the registry, a page at a time, drawn
 * as type over the backdrop. A row says whose the host is and how much uses
 * it; the filters are kept in the address, so a filtered list can be linked
 * to (ADR 0034).
 *
 * A host object is one registrar's. Narrowed to one name, the list is every
 * registrar's host of that name, under what is known of the name as a whole.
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
  ExportButton,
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
import { DotText, ListFooter, Pager, dash, rowLink, textAction } from "@/components/editorial/listParts";
import { HostViewLinks } from "@/components/hosts/HostViewLinks";
import { CopyButton } from "@/components/ui/copy-button";
import {
  AGE_OPTIONS,
  ALL,
  EMPTY_FILTERS,
  SEARCH_MIN,
  SORT_OPTIONS,
  STATUS_OPTIONS,
  USAGE_OPTIONS,
  countLabel,
  domainsLabel,
  domainsOfNameHref,
  filterSummary,
  filtersFromSearch,
  filtersToSearch,
  hostCountParams,
  hostListParams,
  isFiltered,
  searchTooShort,
  type HostFilters,
} from "@/lib/hosts/listFilters";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useHostCount, useHostName, useHosts } from "@/lib/hooks/useHosts";
import { isNotFound, useRegistrars } from "@/lib/hooks/useRegistrars";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { formatCount } from "@/lib/portfolio/format";
import type { HostListItem, HostListParams } from "@/lib/types/host";
import { cn } from "@/lib/utils";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const PAGE_SIZE = 50;
/** How many of a host's addresses a row shows before it counts the rest. */
const ADDRESSES_SHOWN = 2;

function ago(date?: string) {
  return date ? formatDistanceToNow(new Date(date), { addSuffix: true }) : dash;
}

export default function HostsPage() {
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <HostsPageInner />
      </Suspense>
    </DashboardLayout>
  );
}

function HostsPageInner() {
  const router = useRouter();
  const pathname = usePathname();
  const urlSearch = useSearchParams();

  // Every filter in one value, read from the address once.
  const [f, setF] = useState<HostFilters>(() => filtersFromSearch(new URLSearchParams(urlSearch.toString())));
  const set = (patch: Partial<HostFilters>) => setF((prev) => ({ ...prev, ...patch }));

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  // The address follows the filters; replaced, so typing stacks no history.
  const query = filtersToSearch(f).toString();
  useEffect(() => {
    router.replace(`${pathname}${query ? `?${query}` : ""}`, { scroll: false });
  }, [query, pathname, router]);

  // What is asked of the API waits for typing to pause.
  const asked = useDebounce(f, 300);
  const listParams = useMemo(() => hostListParams(asked), [asked]);
  const countParams = useMemo(() => hostCountParams(asked), [asked]);

  // Where the reader is in the list. A cursor belongs to the filters and
  // the order that issued it, so the place is kept with them: once they
  // change it is the first page again, and no stale cursor is ever sent.
  const [place, setPlace] = useState<{ of: HostListParams; cursor?: string; stack: string[] }>({ of: listParams, stack: [] });
  const cursor = place.of === listParams ? place.cursor : undefined;
  const cursorStack = place.of === listParams ? place.stack : [];

  const params: HostListParams = useMemo(() => ({ pagesize: PAGE_SIZE, cursor, ...listParams }), [cursor, listParams]);

  // The page on screen stays, dimmed, while the next one is fetched.
  const { data, isLoading, isPlaceholderData, error, refetch } = useHosts(params, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);
  // The count reads the same filters as the list; the page works without it.
  const { data: countData } = useHostCount(countParams);
  const { data: registrarData } = useRegistrars({ pagesize: 200 });

  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;
  const filtered = isFiltered(f);
  const tooShort = searchTooShort(f);

  const registrarOptions: InlineOption<string>[] = [
    { value: ALL, label: "All" },
    ...(registrarData?.Data ?? []).map((r) => ({ value: r.ClID, label: r.Name || r.ClID, hint: r.Name ? r.ClID : undefined })),
  ];
  // A registrar named in the address is offered even when it is past the
  // first 200 the selector lists.
  if (f.clid !== ALL && !registrarOptions.some((o) => o.value === f.clid)) {
    registrarOptions.push({ value: f.clid, label: f.clid });
  }
  const registrarName = (clid: string) => registrarData?.Data?.find((r) => r.ClID === clid)?.Name;
  const withAll = (options: InlineOption<string>[]): InlineOption<string>[] => [{ value: ALL, label: "All" }, ...options];

  // The order is a choice, not a filter: Reset leaves it.
  const reset = () => setF((prev) => ({ ...EMPTY_FILTERS, sort: prev.sort }));

  const href = (h: HostListItem) => `/hosts/${encodeURIComponent(h.RoID)}`;

  const columns: EditorialColumn<HostListItem>[] = [
    {
      id: "host",
      header: "Host",
      cell: (h) => (
        <span className="group/name inline-flex items-center gap-1.5">
          <Link
            href={href(h)}
            onClick={(e) => e.stopPropagation()}
            className="whitespace-nowrap rounded-sm font-mono text-[15px] text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {h.Name}
          </Link>
          <CopyButton
            value={h.Name}
            variant="none"
            size="none"
            className="shrink-0 rounded p-0.5 text-muted-foreground/0 transition-colors hover:!text-foreground focus-visible:text-muted-foreground group-hover/name:text-muted-foreground"
            iconClassName="h-3.5 w-3.5"
            tooltip="Copy host name"
          />
        </span>
      ),
    },
    {
      id: "addresses",
      header: "Addresses",
      from: "lg",
      cell: (h) =>
        h.Addresses?.length ? (
          <span className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            {h.Addresses.slice(0, ADDRESSES_SHOWN).map((address) => (
              <button
                key={address}
                type="button"
                title={`Only hosts at ${address}`}
                onClick={(e) => {
                  e.stopPropagation();
                  set({ q: address });
                }}
                className={cn(textAction, "font-mono text-mono-md")}
              >
                {address}
              </button>
            ))}
            {h.Addresses.length > ADDRESSES_SHOWN && (
              <span className="text-xs text-muted-foreground" title={h.Addresses.slice(ADDRESSES_SHOWN).join(", ")}>
                +{h.Addresses.length - ADDRESSES_SHOWN}
              </span>
            )}
          </span>
        ) : (
          dash
        ),
    },
    {
      id: "registrar",
      header: "Registrar",
      cell: (h) => (
        <Link
          href={`/registrars/${encodeURIComponent(h.ClID)}`}
          onClick={(e) => e.stopPropagation()}
          title={registrarName(h.ClID) ? `${registrarName(h.ClID)} (${h.ClID})` : `View registrar ${h.ClID}`}
          className={cn(rowLink, "whitespace-nowrap font-mono text-mono-md")}
        >
          {h.ClID}
        </Link>
      ),
    },
    {
      id: "created",
      header: "Created",
      from: "xl",
      className: "whitespace-nowrap text-muted-foreground",
      cell: (h) => <span title={h.CrDate}>{ago(h.CrDate)}</span>,
    },
    {
      id: "domains",
      header: "Domains",
      className: "whitespace-nowrap font-mono text-mono-md tabular-nums",
      cell: (h) =>
        h.Domains > 0 ? (
          <span title={h.DomainsCapped ? `More than ${formatCount(h.Domains)} domains use this host; its page has the figure` : undefined}>
            {domainsLabel(h, formatCount)}
          </span>
        ) : (
          <span className="text-muted-foreground">0</span>
        ),
    },
    {
      id: "usage",
      header: "Usage",
      className: "whitespace-nowrap",
      cell: (h) => <DotText tone={h.Used ? "ok" : "muted"}>{h.Used ? "In use" : "Unused"}</DotText>,
    },
  ];

  // The cursor says where a page starts, not how many came before it; the
  // pages walked to get here do.
  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;
  const total = countData ? countLabel(countData, formatCount) : undefined;
  // A page past the first keeps its way back even when it turns out empty.
  const paged = !error && !isLoading && (rows.length > 0 || Boolean(cursor));

  return (
    <PinnedRegion className="flex flex-col gap-4">
      <Pinned order={0}>
        <PageBar title="Hosts">
          <HostViewLinks current="hosts" />
          {total !== undefined && countData && (
            <span
              className="font-mono text-xs tabular-nums text-muted-foreground"
              title={filtered ? `${total} hosts match these filters` : `${total} hosts`}
            >
              {countLabel(countData, formatCompactNumber)}
            </span>
          )}
        </PageBar>
      </Pinned>

      <Pinned order={1}>
        <FilterBar label="Filter hosts">
          <div ref={searchRef}>
            <InlineSearch label="Name or IP address" value={f.q} onChange={(q) => set({ q })} shortcut="/" inset className="w-80" />
          </div>
          <InlineSelect
            label="Registrar"
            prefix="Registrar:"
            value={f.clid}
            options={registrarOptions}
            onChange={(clid) => set({ clid })}
            searchable
          />
          <InlineSelect label="Usage" prefix="Usage:" value={f.usage} options={withAll(USAGE_OPTIONS)} onChange={(usage) => set({ usage })} />
          <InlineSelect
            label="Status"
            prefix="Status:"
            value={f.status}
            options={withAll(STATUS_OPTIONS)}
            onChange={(status) => set({ status })}
            searchable
          />
          <InlineSelect label="Age" prefix="Age:" value={f.age} options={[{ value: ALL, label: "Any" }, ...AGE_OPTIONS]} onChange={(age) => set({ age })} />
          {f.name && (
            <button type="button" onClick={() => set({ name: "" })} title="Show hosts of every name" className={cn(textAction, "font-mono text-mono-md")}>
              {f.name}
              <X aria-hidden="true" className="size-3.5" />
              <span className="sr-only">Clear the name</span>
            </button>
          )}
          {filtered && (
            <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
              <X aria-hidden="true" className="size-3.5" />
              Reset
            </button>
          )}
          <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
            <InlineSelect label="Sort" prefix="Sort:" value={f.sort} options={SORT_OPTIONS} onChange={(sort) => set({ sort })} />
            {query && <PinViewButton href={`${pathname}?${query}`} label={`Hosts · ${filterSummary(f)}`} />}
            <ExportButton list="hosts" params={() => ({ ...hostListParams(f) })} disabled={rows.length === 0 || tooShort} />
          </span>
          {tooShort && (
            <p role="status" className="basis-full text-xs text-muted-foreground">
              Type at least {SEARCH_MIN} characters to search. Until then the list is not narrowed by the text.
            </p>
          )}
          {f.usage === "unused" && f.age === ALL && (
            <p className="basis-full text-xs text-muted-foreground">
              Hosts created today are left out: a registrar makes a host moments before the domain that uses it.
            </p>
          )}
        </FilterBar>
      </Pinned>

      {f.name && <NameSummary name={f.name} />}

      {error ? (
        <DataRefusal what="The host list" reason={refusal(error)} onRetry={() => void refetch()} />
      ) : (
        <div aria-busy={turning} className={cn("transition-opacity duration-(--duration-state-change)", turning && "opacity-60")}>
          <EditorialTable
            caption="Hosts"
            pinnedHeader
            columns={columns}
            rows={rows}
            rowKey={(h) => h.RoID}
            onRowClick={(h) => router.push(href(h))}
            loading={isLoading}
            empty={
              cursor ? (
                "No more hosts: the page before this one was the last."
              ) : filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No hosts match these filters</span>
                  <span>Clear one or more filters to see every host.</span>
                </span>
              ) : (
                "No hosts found"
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
              {total !== undefined && ` of ${total}`}
            </span>
          )}
        </ListFooter>
      )}
    </PinnedRegion>
  );
}

/**
 * What is known of one host name across registrars, over the list of its
 * hosts: how many registrars hold one and how many domains use them. The
 * figures are the daily count's, and say how old they are.
 */
function NameSummary({ name }: { name: string }) {
  const { data, isLoading, error } = useHostName(name);
  if (isLoading) return null;
  if (error || !data) {
    return (
      <p role="note" className="text-sm text-muted-foreground">
        {error && !isNotFound(error)
          ? `The figures for ${name} could not be read.`
          : `No figures are kept for ${name} yet: no host had this name when host names were last counted.`}
      </p>
    );
  }
  return (
    <p role="note" className="text-sm text-muted-foreground">
      <span className="font-mono text-mono-md text-foreground">{data.Name}</span> is held by{" "}
      <span className="text-foreground">
        {formatCount(data.Hosts)} {data.Hosts === 1 ? "registrar" : "registrars"}
      </span>{" "}
      and used by{" "}
      {data.Domains > 0 ? (
        <Link href={domainsOfNameHref(data.Name)} className={rowLink}>
          {formatCount(data.Domains)} {data.Domains === 1 ? "domain" : "domains"}
        </Link>
      ) : (
        <span className="text-foreground">no domain</span>
      )}
      , as counted <span title={data.CountedAt}>{ago(data.CountedAt)}</span>.
    </p>
  );
}

/** Why the list could not be read, in the API's own words where it gave any. */
function refusal(error: unknown): string {
  const said = (error as { response?: { data?: { error?: string } } })?.response?.data?.error;
  return said || (error as Error).message;
}
