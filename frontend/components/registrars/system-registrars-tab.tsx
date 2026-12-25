/**
 * The system registrars directory: every registrar that can transact on the
 * platform, drawn as type over the backdrop. The name leads each row, with the
 * client ID and IANA ID beneath it, and the domains it holds beside it.
 */

"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ChevronLeft, ChevronRight, Download, X } from "lucide-react";
import {
  DataRefusal,
  EditorialTable,
  FilterBar,
  InlineSearch,
  InlineSelect,
  Pinned,
  type EditorialColumn,
  type InlineOption,
} from "@/components/editorial";
import { getRegistrars } from "@/lib/api/registrars";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useRegistrarFamilies } from "@/lib/hooks/useEPP";
import { useRegistrars, useRegistrarCount } from "@/lib/hooks/useRegistrars";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { useTLDs } from "@/lib/hooks/useTLDs";
import { formatCount } from "@/lib/portfolio/format";
import { downloadCSV } from "@/lib/portfolio/table";
import {
  RegistrarStatus,
  type RegistrarConnection,
  type RegistrarListItem,
  type RegistrarListParams,
} from "@/lib/types/registrar";
import { cn } from "@/lib/utils";
import { RegistrarConnectionText } from "./RegistrarConnectionBadge";
import { FAMILY_FILTER_ALL, FAMILY_FILTER_NONE } from "./RegistrarSearchFilters";

const PAGE_SIZE = 50;
/** How many of a registrar's TLDs a row names before it counts the rest. */
const TLDS_SHOWN = 3;

const STATUS_OPTIONS: InlineOption<string>[] = [
  { value: "all", label: "All" },
  { value: RegistrarStatus.OK, label: "OK" },
  { value: RegistrarStatus.Readonly, label: "Readonly" },
  { value: RegistrarStatus.Terminated, label: "Terminated" },
];

const CONNECTION_OPTIONS: InlineOption<string>[] = [
  { value: "all", label: "Any" },
  { value: "provisioned", label: "Provisioned" },
  { value: "onboarding", label: "Onboarding" },
  { value: "connected", label: "Connected" },
];

const SORT_OPTIONS: InlineOption<string>[] = [
  { value: "domains_desc", label: "Domains, high to low" },
  { value: "domains_asc", label: "Domains, low to high" },
  { value: "clid_asc", label: "Client ID, A to Z" },
];

interface Filters {
  query: string;
  ianaId: string;
  status: string;
  connection: string;
  tld: string;
  family: string;
  sortBy: string;
}

/** The list parameters a set of filters asks for, shared by the page and the export. */
function listParams(f: Filters): RegistrarListParams {
  const params: RegistrarListParams = {};
  const q = f.query.trim();
  // By name only: the backend ANDs its filters, and name plus ClID finds too little.
  if (q) params.name_like = q;
  // The backend stores status in lowercase (ok, readonly, terminated).
  if (f.status !== "all") params.status_equals = f.status.toLowerCase();
  if (f.connection !== "all") params.connection_equals = f.connection as RegistrarConnection;
  const iid = f.ianaId.trim();
  if (/^\d+$/.test(iid)) params.gurid_equals = parseInt(iid, 10);
  if (f.tld !== "all") params.tld = f.tld;
  if (f.family === FAMILY_FILTER_NONE) params.no_family = "true";
  else if (f.family !== FAMILY_FILTER_ALL) params.family_equals = f.family;
  if (f.sortBy === "domains_desc" || f.sortBy === "domains_asc") {
    params.sort_by = "domain_count";
    params.sort_order = f.sortBy === "domains_desc" ? "desc" : "asc";
  }
  return params;
}

/**
 * A CSV cell. A spreadsheet runs a cell that starts with =, +, - or @ as a
 * formula, and these values (a registrar's name, a family's) come from outside:
 * such a value is led with an apostrophe so it stays text.
 */
function csvCell(val: string | number): string {
  const text = typeof val === "string" && /^[=+\-@\t\r]/.test(val) ? `'${val}` : String(val);
  return `"${text.replace(/"/g, '""')}"`;
}

function toCSV(registrars: RegistrarListItem[]): string {
  const headers = ["Client ID", "Name", "IANA ID", "Family", "Status", "Auto-renew", "Domains", "TLDs"];
  const rows = registrars.map((r) => [
    r.ClID,
    r.Name,
    r.GurID || "",
    r.Family?.name ?? "",
    r.Status,
    r.Autorenew ? "Enabled" : "Disabled",
    r.DomainCount ?? 0,
    (r.TLDList || []).join(" "),
  ]);
  return [
    headers.join(","),
    ...rows.map((row) => row.map(csvCell).join(",")),
  ].join("\n");
}

const dash = <span className="text-muted-foreground">—</span>;

const STATUS_TONE: Record<string, { dot: string; text: string }> = {
  ok: { dot: "bg-primary", text: "text-foreground" },
  readonly: { dot: "bg-warning", text: "text-warning" },
  terminated: { dot: "bg-destructive", text: "text-destructive" },
};

function StatusText({ status }: { status: string }) {
  const tone = STATUS_TONE[status.toLowerCase()] ?? { dot: "bg-muted-foreground", text: "text-muted-foreground" };
  return (
    <span className={cn("inline-flex items-center gap-2", tone.text)}>
      <span aria-hidden="true" className={cn("size-1.5 rounded-full", tone.dot)} />
      {status}
    </span>
  );
}

function TLDs({ list }: { list?: string[] }) {
  if (!list || list.length === 0) return dash;
  const more = list.length - TLDS_SHOWN;
  return (
    <span className="font-mono text-mono-md" title={list.map((t) => `.${t}`).join(" ")}>
      {list
        .slice(0, TLDS_SHOWN)
        .map((t) => `.${t}`)
        .join(" ")}
      {more > 0 && <span className="text-muted-foreground"> +{more}</span>}
    </span>
  );
}

const textAction =
  "inline-flex items-center gap-1 rounded-sm transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50";

export function SystemRegistrarsTab() {
  const [searchQuery, setSearchQuery] = useState("");
  const debouncedQuery = useDebounce(searchQuery, 300);
  const [statusFilter, setStatusFilter] = useState("all");
  // Provisioned or onboarding, largest holder of domains first, is the
  // queue of registrars still to connect.
  const [connectionFilter, setConnectionFilter] = useState("all");
  const [ianaIdQuery, setIanaIdQuery] = useState("");
  const [tldFilter, setTldFilter] = useState("all");
  const [familyFilter, setFamilyFilter] = useState(FAMILY_FILTER_ALL);
  const [sortBy, setSortBy] = useState("domains_desc");
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [cursorStack, setCursorStack] = useState<string[]>([]);
  const [exporting, setExporting] = useState(false);
  const router = useRouter();

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  const { data: tldData } = useTLDs({ pagesize: 1000 });
  const { data: families } = useRegistrarFamilies();

  const filters: Filters = useMemo(
    () => ({
      query: debouncedQuery || "",
      ianaId: ianaIdQuery,
      status: statusFilter,
      connection: connectionFilter,
      tld: tldFilter,
      family: familyFilter,
      sortBy,
    }),
    [debouncedQuery, ianaIdQuery, statusFilter, connectionFilter, tldFilter, familyFilter, sortBy]
  );

  const queryParams: RegistrarListParams = useMemo(
    () => ({ pagesize: PAGE_SIZE, cursor, ...listParams(filters) }),
    [cursor, filters]
  );

  // The page on screen stays, dimmed, while the next one is fetched: swapping
  // it for skeleton rows would collapse the list under whoever clicked Next.
  const { data, isLoading, isPlaceholderData, error, refetch } = useRegistrars(queryParams, { keepPrevious: true });
  const turning = Boolean(isPlaceholderData);
  const { data: countData } = useRegistrarCount();

  // A changed filter starts again from the first page.
  useEffect(() => {
    setCursor(undefined);
    setCursorStack([]);
  }, [filters]);

  const rows = data?.Data ?? [];
  const nextCursor = data?.Meta?.PageCursor;

  const filtered =
    searchQuery !== "" ||
    ianaIdQuery !== "" ||
    statusFilter !== "all" ||
    connectionFilter !== "all" ||
    tldFilter !== "all" ||
    familyFilter !== FAMILY_FILTER_ALL;

  const reset = () => {
    setSearchQuery("");
    setIanaIdQuery("");
    setStatusFilter("all");
    setConnectionFilter("all");
    setTldFilter("all");
    setFamilyFilter(FAMILY_FILTER_ALL);
    setSortBy("domains_desc");
  };

  const handleExportCSV = async () => {
    setExporting(true);
    try {
      // Every registrar the filters match, not only the page shown.
      const res = await getRegistrars({ pagesize: 10000, ...listParams(filters) });
      downloadCSV("system_registrars.csv", toCSV(res.Data || []));
    } catch (err) {
      console.error("Failed to export CSV:", err);
    } finally {
      setExporting(false);
    }
  };

  const tldOptions: InlineOption<string>[] = [
    { value: "all", label: "All" },
    ...(tldData?.Data ?? []).map((t: { Name: string }) => ({ value: t.Name, label: `.${t.Name}` })),
  ];
  const familyOptions: InlineOption<string>[] = [
    { value: FAMILY_FILTER_ALL, label: "All" },
    { value: FAMILY_FILTER_NONE, label: "No family" },
    ...(families ?? []).map((f) => ({ value: f.name, label: f.display_name || f.name })),
  ];

  const columns: EditorialColumn<RegistrarListItem>[] = [
    {
      id: "name",
      header: "Name",
      cell: (r) => (
        <span className="flex flex-col gap-0.5">
          <Link
            href={`/registrars/${r.ClID}`}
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
      id: "domains",
      header: "Domains",
      numeric: true,
      className: "pr-8",
      cell: (r) => <span className="text-[15px] text-foreground">{formatCount(r.DomainCount ?? 0)}</span>,
    },
    {
      id: "family",
      header: "Family",
      from: "md",
      cell: (r) =>
        r.Family ? (
          <Link
            href={`/registrar-families/${encodeURIComponent(r.Family.name)}`}
            title={r.Family.name}
            onClick={(e) => e.stopPropagation()}
            className="rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {r.Family.display_name || r.Family.name}
          </Link>
        ) : (
          dash
        ),
    },
    { id: "status", header: "Status", cell: (r) => <StatusText status={r.Status} /> },
    {
      id: "connection",
      header: "Connection",
      from: "md",
      cell: (r) => <RegistrarConnectionText connection={r.Connection} />,
    },
    {
      id: "autorenew",
      header: "Auto-renew",
      from: "lg",
      cell: (r) => (
        <span className={r.Autorenew ? undefined : "text-muted-foreground"}>{r.Autorenew ? "Enabled" : "Disabled"}</span>
      ),
    },
    { id: "tlds", header: "TLDs", from: "lg", cell: (r) => <TLDs list={r.TLDList} /> },
  ];

  // The cursor says where a page starts, not how many came before it; the
  // pages walked to get here do.
  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;
  const total = countData?.Count;

  return (
    <div className="flex flex-col gap-4">
      <Pinned order={1}>
      <FilterBar label="Filter registrars">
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
        <InlineSelect label="Status" prefix="Status:" value={statusFilter} options={STATUS_OPTIONS} onChange={setStatusFilter} />
        <InlineSelect
          label="Connection"
          prefix="Connection:"
          value={connectionFilter}
          options={CONNECTION_OPTIONS}
          onChange={setConnectionFilter}
        />
        <InlineSelect label="TLD" prefix="TLD:" value={tldFilter} options={tldOptions} onChange={setTldFilter} />
        <InlineSelect label="Family" prefix="Family:" value={familyFilter} options={familyOptions} onChange={setFamilyFilter} />
        {filtered && (
          <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
            <X aria-hidden="true" className="size-3.5" />
            Reset
          </button>
        )}
        <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
          <InlineSelect label="Sort" prefix="Sort:" value={sortBy} options={SORT_OPTIONS} onChange={setSortBy} />
          <button
            type="button"
            onClick={handleExportCSV}
            disabled={exporting || rows.length === 0}
            title="Export every registrar these filters match"
            className={cn(textAction, "gap-1.5 text-muted-foreground")}
          >
            <Download aria-hidden="true" className="size-4" />
            {exporting ? "Exporting…" : "Export CSV"}
          </button>
        </span>
      </FilterBar>
      </Pinned>

      {error ? (
        <DataRefusal what="The registrar list" reason={error.message} onRetry={() => void refetch()} />
      ) : (
        <div aria-busy={turning} className={cn("transition-opacity duration-(--duration-state-change)", turning && "opacity-60")}>
        <EditorialTable
          caption="System registrars"
          pinnedHeader
          columns={columns}
          rows={rows}
          rowKey={(r) => r.ClID}
          onRowClick={(r) => router.push(`/registrars/${r.ClID}`)}
          loading={isLoading}
          empty={
            filtered ? (
              <span className="flex flex-col items-center gap-2">
                <span className="text-foreground">No registrars match these filters</span>
                <span>Clear one or more filters to see every system registrar.</span>
              </span>
            ) : (
              "No system registrars found"
            )
          }
        />
        </div>
      )}

      {!error && !isLoading && rows.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 text-sm text-muted-foreground">
          <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
            {formatCount(first)}–{formatCount(first + rows.length - 1)}
            {!filtered && total !== undefined && ` of ${formatCount(total)}`}
          </span>
          <span className="flex items-center gap-6">
            <button
              type="button"
              disabled={turning || (cursorStack.length === 0 && !cursor)}
              onClick={() => {
                const prev = [...cursorStack];
                setCursor(prev.pop());
                setCursorStack(prev);
              }}
              className={textAction}
            >
              <ChevronLeft aria-hidden="true" className="size-4" />
              Previous
            </button>
            <button
              type="button"
              disabled={turning || !nextCursor}
              onClick={() => {
                if (!nextCursor) return;
                setCursorStack((s) => (cursor ? [...s, cursor] : s));
                setCursor(nextCursor);
              }}
              className={cn(textAction, "text-foreground")}
            >
              Next
              <ChevronRight aria-hidden="true" className="size-4" />
            </button>
          </span>
        </div>
      )}
    </div>
  );
}
