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
import { Download, Plus, SlidersHorizontal, X } from "lucide-react";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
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
} from "@/components/editorial";
import {
  DotText,
  ListFooter,
  Pager,
  csvCell,
  dash,
  rowLink,
  textAction,
  type DotTone,
} from "@/components/editorial/listParts";
import { WorkflowShortcuts } from "@/components/shared/WorkflowShortcuts";
import { CopyButton } from "@/components/ui/copy-button";
import { getDomains } from "@/lib/api/domains";
import { STATUS_LABELS, STATUS_DESCRIPTIONS, RGP_LABELS, RGP_DESCRIPTIONS } from "@/lib/constants/domainStatus";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useDomains, useDomainCount } from "@/lib/hooks/useDomains";
import { useRegistrars } from "@/lib/hooks/useRegistrars";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { useTLDs } from "@/lib/hooks/useTLDs";
import { formatCount } from "@/lib/portfolio/format";
import { downloadCSV } from "@/lib/portfolio/table";
import type { DomainListItem, DomainListParams } from "@/lib/types/domain";
import { cn } from "@/lib/utils";
import { formatCompactNumber } from "@/lib/utils/numberUtils";

const PAGE_SIZE = 50;
const ALL = "all";

interface Filters {
  name: string;
  exact: boolean;
  clid: string;
  tld: string;
  roidMin: string;
  roidMax: string;
  createdAfter: string;
  createdBefore: string;
  expiresAfter: string;
  expiresBefore: string;
}

/** The list parameters a set of filters asks for, shared by the page and the export. */
function listParams(f: Filters): DomainListParams {
  const p: DomainListParams = {};
  const q = f.name.trim();
  if (q) {
    if (f.exact) p.name_equals = q;
    else p.name_like = q;
  }
  if (f.clid !== ALL) p.clid_equals = f.clid;
  if (f.tld !== ALL) p.tld_equals = f.tld;
  if (f.roidMin) p.roid_greater_than = f.roidMin;
  if (f.roidMax) p.roid_less_than = f.roidMax;
  if (f.createdAfter) p.created_after = `${f.createdAfter}T00:00:00Z`;
  if (f.createdBefore) p.created_before = `${f.createdBefore}T23:59:59Z`;
  if (f.expiresAfter) p.expires_after = `${f.expiresAfter}T00:00:00Z`;
  if (f.expiresBefore) p.expires_before = `${f.expiresBefore}T23:59:59Z`;
  return p;
}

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

function toCSV(domains: DomainListItem[]): string {
  const headers = ["Domain Name", "TLD", "Registrar (ClID)", "Created At", "Expiry Date", "Status", "Grace periods"];
  const rows = domains.map((d) => [
    d.Name,
    d.TLDName,
    d.ClID,
    d.CreatedAt || "",
    d.ExpiryDate || "",
    statusKeys(d).map(statusLabel).join("; "),
    activeGraceKeys(d)
      .map((key) => RGP_LABELS[key])
      .join("; "),
  ]);
  return [headers.join(","), ...rows.map((row) => row.map(csvCell).join(","))].join("\n");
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

  const [nameQuery, setNameQuery] = useState(() => urlSearch.get("q") || "");
  const debouncedName = useDebounce(nameQuery, 300);
  const [exactMatch, setExactMatch] = useState(() => {
    const urlVal = urlSearch.get("exact");
    if (urlVal !== null) return urlVal === "1";
    if (typeof window !== "undefined") {
      return sessionStorage.getItem("domainExactMatch") === "1";
    }
    return false;
  });
  useEffect(() => {
    if (typeof window !== "undefined") {
      sessionStorage.setItem("domainExactMatch", exactMatch ? "1" : "0");
    }
  }, [exactMatch]);

  const [clidFilter, setClidFilter] = useState(() => urlSearch.get("clid") || ALL);
  const [tldFilter, setTldFilter] = useState(() => urlSearch.get("tld") || ALL);
  const [roidMin, setRoidMin] = useState(() => urlSearch.get("roidMin") || "");
  const [roidMax, setRoidMax] = useState(() => urlSearch.get("roidMax") || "");
  const [createdAfter, setCreatedAfter] = useState(() => urlSearch.get("createdAfter") || "");
  const [createdBefore, setCreatedBefore] = useState(() => urlSearch.get("createdBefore") || "");
  const [expiresAfter, setExpiresAfter] = useState(() => urlSearch.get("expiresAfter") || "");
  const [expiresBefore, setExpiresBefore] = useState(() => urlSearch.get("expiresBefore") || "");
  const ranged = Boolean(roidMin || roidMax || createdAfter || createdBefore || expiresAfter || expiresBefore);
  // A link that carries a date or RoID range opens with those fields showing.
  const [showMore, setShowMore] = useState(ranged);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [cursorStack, setCursorStack] = useState<string[]>([]);
  const [exporting, setExporting] = useState(false);

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  // The address follows the filters; replaced, so typing stacks no history.
  useEffect(() => {
    const sp = new URLSearchParams();
    if (nameQuery) sp.set("q", nameQuery);
    if (exactMatch) sp.set("exact", "1");
    if (clidFilter !== ALL) sp.set("clid", clidFilter);
    if (tldFilter !== ALL) sp.set("tld", tldFilter);
    if (roidMin) sp.set("roidMin", roidMin);
    if (roidMax) sp.set("roidMax", roidMax);
    if (createdAfter) sp.set("createdAfter", createdAfter);
    if (createdBefore) sp.set("createdBefore", createdBefore);
    if (expiresAfter) sp.set("expiresAfter", expiresAfter);
    if (expiresBefore) sp.set("expiresBefore", expiresBefore);
    const q = sp.toString();
    router.replace(`${pathname}${q ? `?${q}` : ""}`, { scroll: false });
  }, [nameQuery, exactMatch, clidFilter, tldFilter, roidMin, roidMax, createdAfter, createdBefore, expiresAfter, expiresBefore, pathname, router]);

  const filters: Filters = useMemo(
    () => ({
      name: debouncedName || "",
      exact: exactMatch,
      clid: clidFilter,
      tld: tldFilter,
      roidMin,
      roidMax,
      createdAfter,
      createdBefore,
      expiresAfter,
      expiresBefore,
    }),
    [debouncedName, exactMatch, clidFilter, tldFilter, roidMin, roidMax, createdAfter, createdBefore, expiresAfter, expiresBefore]
  );

  const params: DomainListParams = useMemo(
    () => ({ pagesize: PAGE_SIZE, cursor, ...listParams(filters) }),
    [cursor, filters]
  );

  // The page on screen stays, dimmed, while the next one is fetched.
  const { data, isLoading, isPlaceholderData, error, refetch } = useDomains(params, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);
  const { data: countData } = useDomainCount();
  const { data: registrarData } = useRegistrars({ pagesize: 200 });
  const { data: tldData } = useTLDs({ pagesize: 200 });

  // A changed filter starts again from the first page.
  useEffect(() => {
    setCursor(undefined);
    setCursorStack([]);
  }, [filters]);

  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;
  const filtered = nameQuery !== "" || clidFilter !== ALL || tldFilter !== ALL || ranged;

  const registrarOptions: InlineOption<string>[] = [
    { value: ALL, label: "All" },
    ...(registrarData?.Data ?? []).map((r) => ({ value: r.ClID, label: r.Name || r.ClID, hint: r.Name ? r.ClID : undefined })),
  ];
  // A registrar or TLD named in the address is offered even when it is past
  // the first 200 the selectors list.
  if (clidFilter !== ALL && !registrarOptions.some((o) => o.value === clidFilter)) {
    registrarOptions.push({ value: clidFilter, label: clidFilter });
  }
  const tldOptions: InlineOption<string>[] = [
    { value: ALL, label: "All" },
    ...(tldData?.Data ?? []).map((t) => ({ value: t.Name, label: `.${t.Name}` })),
  ];
  if (tldFilter !== ALL && !tldOptions.some((o) => o.value === tldFilter)) {
    tldOptions.push({ value: tldFilter, label: `.${tldFilter}` });
  }

  const reset = () => {
    setNameQuery("");
    setExactMatch(false);
    setClidFilter(ALL);
    setTldFilter(ALL);
    setRoidMin("");
    setRoidMax("");
    setCreatedAfter("");
    setCreatedBefore("");
    setExpiresAfter("");
    setExpiresBefore("");
  };

  const handleExportCSV = async () => {
    setExporting(true);
    try {
      // The domains the filters match, not only the page shown.
      const res = await getDomains({ pagesize: 10000, ...listParams({ ...filters, name: nameQuery }) });
      downloadCSV("domains_export.csv", toCSV(res.Data || []));
    } catch (err) {
      console.error("Failed to export domains CSV:", err);
    } finally {
      setExporting(false);
    }
  };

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
  const total = countData?.Count;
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
              <span className="font-mono text-xs tabular-nums text-muted-foreground" title={`${formatCount(total)} domains`}>
                {formatCompactNumber(total)}
              </span>
            )}
          </PageBar>
        </Pinned>

        <Pinned order={1}>
          <FilterBar label="Filter domains">
            <div ref={searchRef}>
              <InlineSearch label="domains" value={nameQuery} onChange={setNameQuery} shortcut="/" inset className="w-64" />
            </div>
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-muted-foreground" title="Find only the domain with exactly this name">
              <input
                type="checkbox"
                checked={exactMatch}
                onChange={(e) => setExactMatch(e.target.checked)}
                className="size-3.5 accent-primary"
              />
              Exact match
            </label>
            <InlineSelect
              label="Registrar"
              prefix="Registrar:"
              value={clidFilter}
              options={registrarOptions}
              onChange={setClidFilter}
              searchable
            />
            <InlineSelect label="TLD" prefix="TLD:" value={tldFilter} options={tldOptions} onChange={setTldFilter} searchable />
            <button
              type="button"
              aria-expanded={showMore}
              aria-controls="domain-range-filters"
              onClick={() => setShowMore((v) => !v)}
              className={cn(textAction, "gap-1.5", showMore || ranged ? "text-foreground" : "text-muted-foreground")}
            >
              <SlidersHorizontal aria-hidden="true" className="size-3.5" />
              Dates and RoID
            </button>
            {filtered && (
              <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
                <X aria-hidden="true" className="size-3.5" />
                Reset
              </button>
            )}
            <button
              type="button"
              onClick={handleExportCSV}
              disabled={exporting || rows.length === 0}
              title="Export the domains these filters match, up to 10,000"
              className={cn(textAction, "ml-auto gap-1.5 text-muted-foreground")}
            >
              <Download aria-hidden="true" className="size-4" />
              {exporting ? "Exporting…" : "Export CSV"}
            </button>
            {showMore && (
              <div id="domain-range-filters" className="flex basis-full flex-wrap items-center gap-x-6 gap-y-2 pb-1 pl-3.5">
                <Range
                  label="Created"
                  type="date"
                  from={createdAfter}
                  to={createdBefore}
                  onFrom={setCreatedAfter}
                  onTo={setCreatedBefore}
                  fromLabel="Created after"
                  toLabel="Created before"
                />
                <Range
                  label="Expires"
                  type="date"
                  from={expiresAfter}
                  to={expiresBefore}
                  onFrom={setExpiresAfter}
                  onTo={setExpiresBefore}
                  fromLabel="Expires after"
                  toLabel="Expires before"
                />
                <Range
                  label="RoID"
                  type="text"
                  from={roidMin}
                  to={roidMax}
                  onFrom={setRoidMin}
                  onTo={setRoidMax}
                  fromLabel="RoID greater than"
                  toLabel="RoID less than"
                />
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
                        const prev = [...cursorStack];
                        setCursor(prev.pop());
                        setCursorStack(prev);
                      }
                    : undefined
                }
                onNext={
                  nextCursor && rows.length === PAGE_SIZE
                    ? () => {
                        setCursorStack((s) => (cursor ? [...s, cursor] : s));
                        setCursor(nextCursor);
                      }
                    : undefined
                }
              />
            }
          >
            {rows.length > 0 && (
              <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
                {formatCount(first)}–{formatCount(first + rows.length - 1)}
                {!filtered && total !== undefined && ` of ${formatCount(total)}`}
              </span>
            )}
          </ListFooter>
        )}
      </PinnedRegion>
    </>
  );
}
