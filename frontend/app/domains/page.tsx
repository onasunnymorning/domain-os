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
import { Plus, SlidersHorizontal, X } from "lucide-react";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import {
  DataRefusal,
  EditorialTable,
  ExportButton,
  FilterBar,
  InlineSearch,
  InlineSelect,
  PageBar,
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
import { WorkflowShortcuts } from "@/components/shared/WorkflowShortcuts";
import { CopyButton } from "@/components/ui/copy-button";
import { STATUS_LABELS, STATUS_DESCRIPTIONS, RGP_LABELS, RGP_DESCRIPTIONS } from "@/lib/constants/domainStatus";
import {
  ALL,
  EMPTY_FILTERS,
  LIFECYCLE_OPTIONS,
  SORT_OPTIONS,
  STATUS_OPTIONS,
  TRANSFERRED_OPTIONS,
  countLabel,
  domainCountParams,
  domainListParams,
  filtersFromSearch,
  filtersToSearch,
  hasMoreFilters,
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

const fieldLabel = "inline-flex items-center gap-1.5 text-muted-foreground/70";
const fieldInput =
  "border-b border-transparent bg-transparent pb-0.5 font-mono text-mono-md text-foreground outline-none transition-colors duration-(--duration-state-change) placeholder:font-sans placeholder:text-sm placeholder:text-muted-foreground/70 focus:border-primary";

/** Two ends of a range, written as "Created: … to …". */
function Range({
  label,
  type,
  from,
  to,
  onFrom,
  onTo,
  fromLabel,
  toLabel,
}: {
  label: string;
  type: "date" | "text";
  from: string;
  to: string;
  onFrom: (v: string) => void;
  onTo: (v: string) => void;
  fromLabel: string;
  toLabel: string;
}) {
  const width = type === "date" ? "w-32" : "w-24";
  return (
    <span className={fieldLabel}>
      {label}:
      <input
        type={type}
        value={from}
        onChange={(e) => onFrom(e.target.value)}
        aria-label={fromLabel}
        title={fromLabel}
        placeholder={type === "text" ? "any" : undefined}
        className={cn(fieldInput, width)}
      />
      to
      <input
        type={type}
        value={to}
        onChange={(e) => onTo(e.target.value)}
        aria-label={toLabel}
        title={toLabel}
        placeholder={type === "text" ? "any" : undefined}
        className={cn(fieldInput, width)}
      />
    </span>
  );
}

/** One typed filter, written as "Contact: …". */
function TextFilter({
  label,
  value,
  onChange,
  hint,
  disabled,
  wide,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  hint: string;
  disabled?: boolean;
  wide?: boolean;
}) {
  return (
    <span className={cn(fieldLabel, disabled && "opacity-50")}>
      {label}:
      <input
        type="text"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-label={label}
        title={hint}
        placeholder="any"
        disabled={disabled}
        className={cn(fieldInput, wide ? "w-44" : "w-28")}
      />
    </span>
  );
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

  // A link that carries a filter of the second row opens with it showing.
  const [showMore, setShowMore] = useState(() => hasMoreFilters(f));
  const more = hasMoreFilters(f);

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
  const familyOptions: InlineOption<string>[] = [
    { value: ALL, label: "Any" },
    ...(families ?? []).map((fam) => ({ value: fam.name, label: fam.display_name || fam.name })),
  ];
  if (f.family !== ALL && !familyOptions.some((o) => o.value === f.family)) {
    familyOptions.push({ value: f.family, label: f.family });
  }
  const withAll = (label: string, options: InlineOption<string>[]): InlineOption<string>[] => [{ value: ALL, label }, ...options];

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
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-muted-foreground" title="Find only the domain with exactly this name">
              <input
                type="checkbox"
                checked={f.exact}
                onChange={(e) => set({ exact: e.target.checked })}
                className="size-3.5 accent-primary"
              />
              Exact match
            </label>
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
            <InlineSelect
              label="Lifecycle"
              prefix="Lifecycle:"
              value={f.lifecycle}
              options={withAll("All", LIFECYCLE_OPTIONS)}
              onChange={(lifecycle) => set({ lifecycle })}
            />
            <button
              type="button"
              aria-expanded={showMore}
              aria-controls="domain-more-filters"
              onClick={() => setShowMore((v) => !v)}
              className={cn(textAction, "gap-1.5", showMore || more ? "text-foreground" : "text-muted-foreground")}
            >
              <SlidersHorizontal aria-hidden="true" className="size-3.5" />
              More filters
            </button>
            {filtered && (
              <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
                <X aria-hidden="true" className="size-3.5" />
                Reset
              </button>
            )}
            <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
              <InlineSelect label="Sort" prefix="Sort:" value={f.sort} options={SORT_OPTIONS} onChange={(sort) => set({ sort })} />
              <ExportButton list="domains" params={() => ({ ...domainListParams(f) })} disabled={rows.length === 0} />
            </span>
            {showMore && (
              <div id="domain-more-filters" className="flex basis-full flex-wrap items-center gap-x-6 gap-y-2 pb-1 pl-3.5">
                <Range
                  label="Created"
                  type="date"
                  from={f.createdAfter}
                  to={f.createdBefore}
                  onFrom={(createdAfter) => set({ createdAfter })}
                  onTo={(createdBefore) => set({ createdBefore })}
                  fromLabel="Created after"
                  toLabel="Created before"
                />
                <Range
                  label="Expires"
                  type="date"
                  from={f.expiresAfter}
                  to={f.expiresBefore}
                  onFrom={(expiresAfter) => set({ expiresAfter })}
                  onTo={(expiresBefore) => set({ expiresBefore })}
                  fromLabel="Expires after"
                  toLabel="Expires before"
                />
                <Range
                  label="RoID"
                  type="text"
                  from={f.roidMin}
                  to={f.roidMax}
                  onFrom={(roidMin) => set({ roidMin })}
                  onTo={(roidMax) => set({ roidMax })}
                  fromLabel="RoID greater than"
                  toLabel="RoID less than"
                />
                <TextFilter label="Contact" value={f.contact} onChange={(contact) => set({ contact })} hint="A contact ID, in any role" />
                <TextFilter
                  label="Nameserver"
                  value={f.nameserver}
                  onChange={(nameserver) => set({ nameserver })}
                  hint="A host name the domain is delegated to"
                  disabled={f.noNameservers}
                  wide
                />
                <TextFilter label="Phase" value={f.phase} onChange={(phase) => set({ phase })} hint="Name of the phase the domain was registered in" />
                <InlineSelect
                  label="DNSSEC"
                  prefix="DNSSEC:"
                  value={f.dnssec}
                  options={withAll("Any", [
                    { value: "signed", label: "Signed" },
                    { value: "unsigned", label: "Unsigned" },
                  ])}
                  onChange={(dnssec) => set({ dnssec })}
                />
                <InlineSelect
                  label="Registrar family"
                  prefix="Family:"
                  value={f.family}
                  options={familyOptions}
                  onChange={(family) => set({ family })}
                  searchable
                />
                <InlineSelect
                  label="Transferred"
                  prefix="Transferred:"
                  value={f.transferred}
                  options={withAll("Any time", TRANSFERRED_OPTIONS)}
                  onChange={(transferred) => set({ transferred })}
                />
                <label className="inline-flex cursor-pointer items-center gap-1.5 text-muted-foreground">
                  <input
                    type="checkbox"
                    checked={f.noNameservers}
                    onChange={(e) => set({ noNameservers: e.target.checked })}
                    className="size-3.5 accent-primary"
                  />
                  No nameservers
                </label>
                <label className="inline-flex cursor-pointer items-center gap-1.5 text-muted-foreground" title="Internationalised names (xn--)">
                  <input type="checkbox" checked={f.idn} onChange={(e) => set({ idn: e.target.checked })} className="size-3.5 accent-primary" />
                  IDN only
                </label>
              </div>
            )}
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
