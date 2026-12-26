/**
 * The domains list: every domain in the registry, a page at a time, drawn as
 * type over the backdrop. The name leads each row; the filters are kept in the
 * address, so a filtered list can be linked to.
 */

"use client";

import { Suspense, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { formatDistanceToNow } from "date-fns";
import { Plus, X } from "lucide-react";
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
import {
  DotText,
  ListFooter,
  Pager,
  dash,
  rowLink,
  textAction,
  type DotTone,
} from "@/components/editorial/listParts";
import { AddFilterMenu, FilterChips, type FamilyChoice } from "@/components/domains/DomainFilterChips";
import { WorkflowShortcuts } from "@/components/shared/WorkflowShortcuts";
import { CopyButton } from "@/components/ui/copy-button";
import { STATUS_LABELS, STATUS_DESCRIPTIONS, RGP_LABELS, RGP_DESCRIPTIONS } from "@/lib/constants/domainStatus";
import {
  ALL,
  EMPTY_FILTERS,
  activeChips,
  filterSummary,
  SORT_OPTIONS,
  STATUS_OPTIONS,
  countLabel,
  domainCountParams,
  domainListParams,
  filtersFromSearch,
  filtersToSearch,
  isFiltered,
  type DomainFilters,
} from "@/lib/domains/listFilters";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useDomains, useDomainCount } from "@/lib/hooks/useDomains";
import { useRegistrarFamilies } from "@/lib/hooks/useEPP";
import { useRegistrars } from "@/lib/hooks/useRegistrars";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { useTLDs } from "@/lib/hooks/useTLDs";
import { formatCount } from "@/lib/portfolio/format";
import type { DomainListItem, DomainListParams } from "@/lib/types/domain";
import { cn } from "@/lib/utils";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const PAGE_SIZE = 50;
/** The statuses a domain has, by their key. */
function statusKeys(d: DomainListItem): string[] {
  return Object.entries(d.Status ?? {})
    .filter(([, on]) => Boolean(on))
    .map(([key]) => key);
}

/** The grace periods and deadlines of a domain that have not passed yet. */
function activeGraceKeys(d: DomainListItem): string[] {
  const rgp = (d.RGPStatus ?? {}) as Record<string, string | undefined>;
  const now = Date.now();
  return Object.keys(RGP_LABELS).filter((key) => {
    const at = rgp[key] ? new Date(rgp[key] as string).getTime() : NaN;
    return Number.isFinite(at) && at > now;
  });
}

function statusLabel(key: string): string {
  return STATUS_LABELS[key] || key.replace(/([a-z])([A-Z])/g, "$1 $2");
}

function statusTone(key: string): DotTone {
  if (key === "OK") return "ok";
  if (key.includes("Hold")) return "danger";
  if (key.startsWith("Pending")) return "warning";
  return "muted";
}

function ago(date?: string) {
  return date ? formatDistanceToNow(new Date(date), { addSuffix: true }) : dash;
}

export default function DomainsPage() {
  return (
    <DashboardLayout>
      <Suspense fallback={null}>
        <DomainsPageInner />
      </Suspense>
    </DashboardLayout>
  );
}

function DomainsPageInner() {
  const router = useRouter();
  const pathname = usePathname();
  const urlSearch = useSearchParams();

  // Every filter in one value, read from the address once.
  const [f, setF] = useState<DomainFilters>(() => {
    const fromUrl = filtersFromSearch(new URLSearchParams(urlSearch.toString()));
    // "Exact match" is remembered for the tab unless the address says.
    if (urlSearch.get("exact") === null && typeof window !== "undefined") {
      fromUrl.exact = sessionStorage.getItem("domainExactMatch") === "1";
    }
    return fromUrl;
  });
  const set = (patch: Partial<DomainFilters>) => setF((prev) => ({ ...prev, ...patch }));
  useEffect(() => {
    if (typeof window !== "undefined") {
      sessionStorage.setItem("domainExactMatch", f.exact ? "1" : "0");
    }
  }, [f.exact]);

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
  const listParams = useMemo(() => domainListParams(asked), [asked]);
  const countParams = useMemo(() => domainCountParams(asked), [asked]);

  // Where the reader is in the list. A cursor belongs to the filters and
  // the order that issued it, so the place is kept with them: once they
  // change it is the first page again, and no stale cursor is ever sent.
  const [place, setPlace] = useState<{ of: DomainListParams; cursor?: string; stack: string[] }>({ of: listParams, stack: [] });
  const cursor = place.of === listParams ? place.cursor : undefined;
  const cursorStack = place.of === listParams ? place.stack : [];

  const params: DomainListParams = useMemo(() => ({ pagesize: PAGE_SIZE, cursor, ...listParams }), [cursor, listParams]);

  // The page on screen stays, dimmed, while the next one is fetched.
  const { data, isLoading, isPlaceholderData, error, refetch } = useDomains(params, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);
  // The count reads the same filters as the list; the page works without it.
  const { data: countData } = useDomainCount(countParams);
  const { data: registrarData } = useRegistrars({ pagesize: 200 });
  const { data: tldData } = useTLDs({ pagesize: 200 });
  const { data: families } = useRegistrarFamilies();

  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;
  const filtered = isFiltered(f);

  const registrarOptions: InlineOption<string>[] = [
    { value: ALL, label: "All" },
    ...(registrarData?.Data ?? []).map((r) => ({ value: r.ClID, label: r.Name || r.ClID, hint: r.Name ? r.ClID : undefined })),
  ];
  // A registrar or TLD named in the address is offered even when it is past
  // the first 200 the selectors list.
  if (f.clid !== ALL && !registrarOptions.some((o) => o.value === f.clid)) {
    registrarOptions.push({ value: f.clid, label: f.clid });
  }
  const tldOptions: InlineOption<string>[] = [
    { value: ALL, label: "All" },
    ...(tldData?.Data ?? []).map((t) => ({ value: t.Name, label: `.${t.Name}` })),
  ];
  if (f.tld !== ALL && !tldOptions.some((o) => o.value === f.tld)) {
    tldOptions.push({ value: f.tld, label: `.${f.tld}` });
  }
  const familyChoices: FamilyChoice[] = (families ?? []).map((fam) => ({ value: fam.name, label: fam.display_name || fam.name }));
  // A family named in the address is offered even when it is not listed.
  if (f.family !== ALL && !familyChoices.some((o) => o.value === f.family)) {
    familyChoices.push({ value: f.family, label: f.family });
  }
  const familyName = (name: string) => familyChoices.find((o) => o.value === name)?.label ?? name;
  const withAll = (label: string, options: InlineOption<string>[]): InlineOption<string>[] => [{ value: ALL, label }, ...options];
  // The filters behind "Filter" that are set, each shown as a chip.
  const chips = activeChips(f);

  // The order is a choice, not a filter: Reset leaves it.
  const reset = () => setF((prev) => ({ ...EMPTY_FILTERS, sort: prev.sort }));

  const open = (d: DomainListItem) => router.push(`/domains/${encodeURIComponent(d.Name)}`);

  const columns: EditorialColumn<DomainListItem>[] = [
    {
      id: "domain",
      header: "Domain",
      cell: (d) => (
        <span className="group/name inline-flex items-center gap-1.5">
          <Link
            href={`/domains/${encodeURIComponent(d.Name)}`}
            onClick={(e) => e.stopPropagation()}
            className="whitespace-nowrap rounded-sm font-mono text-[15px] text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {d.Name}
          </Link>
          <CopyButton
            value={d.Name}
            variant="none"
            size="none"
            className="shrink-0 rounded p-0.5 text-muted-foreground/0 transition-colors hover:!text-foreground focus-visible:text-muted-foreground group-hover/name:text-muted-foreground"
            iconClassName="h-3.5 w-3.5"
            tooltip="Copy domain name"
          />
        </span>
      ),
    },
    {
      id: "registrar",
      header: "Registrar",
      cell: (d) => (
        <Link
          href={`/registrars/${encodeURIComponent(d.ClID)}`}
          onClick={(e) => e.stopPropagation()}
          title={`View registrar ${d.ClID}`}
          className={cn(rowLink, "whitespace-nowrap font-mono text-mono-md")}
        >
          {d.ClID}
        </Link>
      ),
    },
    {
      id: "created",
      header: "Created",
      from: "md",
      className: "whitespace-nowrap text-muted-foreground",
      cell: (d) => <span title={d.CreatedAt}>{ago(d.CreatedAt)}</span>,
    },
    {
      id: "expires",
      header: "Expires",
      className: "whitespace-nowrap",
      cell: (d) => <span title={d.ExpiryDate}>{ago(d.ExpiryDate)}</span>,
    },
    {
      id: "status",
      header: "Status",
      cell: (d) => {
        const keys = statusKeys(d);
        if (keys.length === 0) return dash;
        return (
          <span className="flex flex-wrap gap-x-4 gap-y-1">
            {keys.map((key) => (
              <span key={key} className="whitespace-nowrap" title={STATUS_DESCRIPTIONS[key] || statusLabel(key)}>
                <DotText tone={statusTone(key)}>{statusLabel(key)}</DotText>
              </span>
            ))}
          </span>
        );
      },
    },
    {
      id: "grace",
      header: "Grace period",
      from: "lg",
      cell: (d) => {
        const keys = activeGraceKeys(d);
        if (keys.length === 0) return dash;
        return (
          <span className="flex flex-wrap gap-x-4 gap-y-1">
            {keys.map((key) => {
              const label = RGP_LABELS[key];
              return (
                <span
                  key={key}
                  title={RGP_DESCRIPTIONS[label] || label}
                  className={cn("whitespace-nowrap", key === "purgeDate" && "text-destructive")}
                >
                  {label}
                </span>
              );
            })}
          </span>
        );
      },
    },
  ];

  // The cursor says where a page starts, not how many came before it; the
  // pages walked to get here do.
  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;
  const total = countData ? countLabel(countData, formatCount) : undefined;
  // A page past the first keeps its way back even when it turns out empty.
  const paged = !error && !isLoading && (rows.length > 0 || Boolean(cursor));

  return (
    <>
      <PinnedRegion className="flex flex-col gap-4">
        <Pinned order={0}>
          <PageBar
            title="Domains"
            actions={
              <>
                <WorkflowShortcuts workflowKeys={["expiry-loop", "purge-loop", "restore-workflow"]} variant="inline" />
                <Link
                  href="/domains/create"
                  className="inline-flex items-center gap-1.5 rounded-sm text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <Plus aria-hidden="true" className="size-4" />
                  Create domain
                </Link>
              </>
            }
          >
            {total !== undefined && (
              <span
                className="font-mono text-xs tabular-nums text-muted-foreground"
                title={filtered ? `${total} domains match these filters` : `${total} domains`}
              >
                {countData ? countLabel(countData, formatCompactNumber) : total}
              </span>
            )}
          </PageBar>
        </Pinned>

        <Pinned order={1}>
          <FilterBar label="Filter domains">
            <div ref={searchRef}>
              <InlineSearch label="domains" value={f.name} onChange={(name) => set({ name })} shortcut="/" inset className="w-64" />
            </div>
            <InlineSelect
              label="Registrar"
              prefix="Registrar:"
              value={f.clid}
              options={registrarOptions}
              onChange={(clid) => set({ clid })}
              searchable
            />
            <InlineSelect label="TLD" prefix="TLD:" value={f.tld} options={tldOptions} onChange={(tld) => set({ tld })} searchable />
            <InlineSelect
              label="Status"
              prefix="Status:"
              value={f.status}
              options={withAll("All", STATUS_OPTIONS)}
              onChange={(status) => set({ status })}
              searchable
            />
            <AddFilterMenu f={f} set={set} families={familyChoices} />
            {(filtered || chips.length > 0) && (
              <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
                <X aria-hidden="true" className="size-3.5" />
                Reset
              </button>
            )}
            <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
              <InlineSelect label="Sort" prefix="Sort:" value={f.sort} options={SORT_OPTIONS} onChange={(sort) => set({ sort })} />
              {query && <PinViewButton href={`${pathname}?${query}`} label={`Domains · ${filterSummary(f, familyName)}`} />}
              <ExportButton list="domains" params={() => ({ ...domainListParams(f) })} disabled={rows.length === 0} />
            </span>
            <FilterChips f={f} set={set} families={familyChoices} />
          </FilterBar>
        </Pinned>

        {error ? (
          <DataRefusal what="The domain list" reason={error.message} onRetry={() => void refetch()} />
        ) : (
          <div aria-busy={turning} className={cn("transition-opacity duration-(--duration-state-change)", turning && "opacity-60")}>
            <EditorialTable
              caption="Domains"
              pinnedHeader
              columns={columns}
              rows={rows}
              rowKey={(d) => `${d.Name}-${d.ClID}`}
              onRowClick={open}
              loading={isLoading}
              empty={
                cursor ? (
                  "No more domains: the page before this one was the last."
                ) : filtered ? (
                  <span className="flex flex-col items-center gap-2">
                    <span className="text-foreground">No domains match these filters</span>
                    <span>Clear one or more filters to see every domain.</span>
                  </span>
                ) : (
                  "No domains found"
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
    </>
  );
}
