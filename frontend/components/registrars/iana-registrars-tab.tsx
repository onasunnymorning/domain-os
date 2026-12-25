/**
 * The IANA directory: every registrar ID IANA lists, drawn as type over the
 * backdrop like the system registrars beside it. The name leads each row with
 * its IANA ID beneath it; a registrar is onboarded from its row.
 */

"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { Download, ExternalLink, Loader2, RefreshCw, X } from "lucide-react";
import { toast } from "sonner";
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
import { getIANARegistrars } from "@/lib/api/registrars";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useReferenceStatus } from "@/lib/hooks/useReference";
import {
  isNotFound,
  useIANARegistrar,
  useIANARegistrarCount,
  useIANARegistrars,
  useSyncIANARegistrars,
} from "@/lib/hooks/useRegistrars";
import { useSearchShortcut } from "@/lib/hooks/useSearchShortcut";
import { formatCount } from "@/lib/portfolio/format";
import { downloadCSV } from "@/lib/portfolio/table";
import { IANARegistrarStatus, type IANARegistrar, type IANARegistrarListParams } from "@/lib/types/registrar";
import { cn } from "@/lib/utils";
import { IANA_REGISTRARS_SOURCE, isShrunkListRefusal, referenceErrorMessage } from "@/lib/utils/reference";
import { DotText, ListFooter, Pager, csvCell, dash, rowLink, textAction, type DotTone } from "@/components/editorial/listParts";

const PAGE_SIZE = 50;
const IANA_REGISTRY_URL = "https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml";

const STATUS_OPTIONS: InlineOption<string>[] = [
  { value: "all", label: "All" },
  { value: IANARegistrarStatus.Accredited, label: "Accredited" },
  { value: IANARegistrarStatus.Terminated, label: "Terminated" },
  { value: IANARegistrarStatus.Reserved, label: "Reserved" },
  { value: IANARegistrarStatus.Unknown, label: "Unknown" },
];

const STATUS_TONE: Record<string, DotTone> = {
  [IANARegistrarStatus.Accredited]: "ok",
  [IANARegistrarStatus.Terminated]: "danger",
};

/** The list parameters the name and status ask for, shared by the page and the export. */
function listParams(query: string, status: string): IANARegistrarListParams {
  const params: IANARegistrarListParams = {};
  const q = query.trim();
  if (q) params.name_like = q;
  if (status !== "all") params.status = status;
  return params;
}

function toCSV(registrars: IANARegistrar[]): string {
  const headers = ["IANA ID", "Name", "Status", "RDAP URL", "CreatedAt"];
  const rows = registrars.map((r) => [r.GurID, r.Name, r.Status, r.RdapURL || "", r.CreatedAt || ""]);
  return [headers.join(","), ...rows.map((row) => row.map(csvCell).join(","))].join("\n");
}

const columns: EditorialColumn<IANARegistrar>[] = [
  {
    id: "name",
    header: "Name",
    cell: (r) => (
      <span className="flex flex-col gap-0.5">
        <span className="font-headline text-title-md text-foreground">{r.Name}</span>
        <span className="font-mono text-xs text-muted-foreground">IANA {r.GurID}</span>
      </span>
    ),
  },
  {
    id: "status",
    header: "Status",
    cell: (r) => <DotText tone={STATUS_TONE[r.Status] ?? "muted"}>{r.Status}</DotText>,
  },
  {
    id: "rdap",
    header: "RDAP URL",
    from: "md",
    cell: (r) =>
      r.RdapURL ? (
        <a href={r.RdapURL} target="_blank" rel="noopener noreferrer" className={cn(rowLink, "font-mono text-mono-md")}>
          {r.RdapURL}
        </a>
      ) : (
        dash
      ),
  },
  {
    id: "platform",
    header: "On this platform",
    cell: (r) =>
      r.Status === IANARegistrarStatus.Reserved ? (
        <span title="A reserved ID is not a registrar">{dash}</span>
      ) : (
        <Link href={`/registrars/onboard/${r.GurID}`} aria-label={`Onboard ${r.Name}`} className={rowLink}>
          Onboard
        </Link>
      ),
  },
];

export function IANARegistrarsTab() {
  const [searchQuery, setSearchQuery] = useState("");
  const debouncedQuery = useDebounce(searchQuery, 300);
  const [ianaIdQuery, setIanaIdQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [cursorStack, setCursorStack] = useState<string[]>([]);
  const [exporting, setExporting] = useState(false);

  // "/" anywhere on the page puts the caret in the search field.
  const searchRef = useRef<HTMLDivElement>(null);
  useSearchShortcut(searchRef);

  const filters = useMemo(() => listParams(debouncedQuery || "", statusFilter), [debouncedQuery, statusFilter]);

  // The list cannot be asked for an ID, so a whole IANA ID is looked up on
  // its own and the name and status then only say whether it still matches.
  const idText = ianaIdQuery.trim();
  const byIdWanted = /^\d+$/.test(idText);
  const id = byIdWanted ? parseInt(idText, 10) : 0;

  const list = useIANARegistrars({ pagesize: PAGE_SIZE, cursor, ...filters }, { keepPrevious: true });
  const one = useIANARegistrar(id, byIdWanted);
  const { data: countData } = useIANARegistrarCount();
  const syncMutation = useSyncIANARegistrars();

  const { data: sources } = useReferenceStatus();
  const directory = sources?.find((s) => s.source === IANA_REGISTRARS_SOURCE);

  // A changed filter starts again from the first page.
  useEffect(() => {
    setCursor(undefined);
    setCursorStack([]);
  }, [filters]);

  const turning = !byIdWanted && Boolean(list.isPlaceholderData);
  const isLoading = byIdWanted ? one.isLoading : list.isLoading;
  // An ID IANA does not list is an empty answer; any other failure of the
  // lookup is a failure, as it is for the list.
  const error = byIdWanted ? (one.error && !isNotFound(one.error) ? one.error : null) : list.error;
  const retry = () => void (byIdWanted ? one.refetch() : list.refetch());

  const rows = useMemo(() => {
    if (!byIdWanted) return list.data?.Data ?? [];
    const r = one.data;
    if (!r) return [];
    const name = (filters.name_like ?? "").toLowerCase();
    if (name && !r.Name.toLowerCase().includes(name)) return [];
    if (filters.status && r.Status !== filters.status) return [];
    return [r];
  }, [byIdWanted, list.data, one.data, filters]);

  // The API names a next page whenever this one has rows; only a full page
  // can have one after it.
  const nextCursor = !byIdWanted && rows.length === PAGE_SIZE ? list.data?.Meta?.PageCursor : undefined;

  const filtered = searchQuery !== "" || ianaIdQuery !== "" || statusFilter !== "all";
  const reset = () => {
    setSearchQuery("");
    setIanaIdQuery("");
    setStatusFilter("all");
  };

  const handleSync = async (force: boolean = false) => {
    try {
      const result = await syncMutation.mutateAsync(force);
      if (result?.outcome === "unchanged") {
        toast.info("IANA has not changed its list since it was last fetched.");
      } else if (result?.outcome === "disabled") {
        toast.warning("This installation has the IANA registrar source turned off.");
      } else {
        const entries = result?.status?.entries;
        toast.success(entries ? `Directory updated: ${entries.toLocaleString()} registrars listed by IANA.` : "The directory has been updated from IANA.");
      }
      void list.refetch();
    } catch (error) {
      if (!force && isShrunkListRefusal(error)) {
        // Nothing was changed. Replacing is for an operator who has looked
        // at IANA's file and knows the shorter list is right.
        toast.error(referenceErrorMessage(error, "IANA's list is much shorter than the stored directory.") + " Nothing was changed.", {
          action: { label: "Replace anyway", onClick: () => handleSync(true) },
          duration: 20000,
        });
        return;
      }
      toast.error(referenceErrorMessage(error, "The directory could not be refreshed from IANA."));
    }
  };

  const handleExportCSV = async () => {
    setExporting(true);
    try {
      // Every registrar the filters match, not only the page shown; with an
      // IANA ID given, the one row shown.
      const all = byIdWanted ? rows : (await getIANARegistrars({ pagesize: 10000, ...filters })).Data || [];
      downloadCSV("iana_registrars.csv", toCSV(all));
    } catch (err) {
      console.error("Failed to export IANA registrars CSV:", err);
    } finally {
      setExporting(false);
    }
  };

  const first = (cursorStack.length + (cursor ? 1 : 0)) * PAGE_SIZE + 1;
  const total = countData?.Count;
  // A page past the first keeps its way back even when it turns out empty:
  // the API offers a next page after every full one, the last included.
  const paged = !error && !isLoading && !byIdWanted && (rows.length > 0 || Boolean(cursor));

  return (
    <div className="flex flex-col gap-4">
      <Pinned order={1}>
        <FilterBar label="Filter the IANA directory">
          <div ref={searchRef}>
            <InlineSearch
              label="directory"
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
              title="Look up one IANA Registrar ID, exactly"
              className="w-14 bg-transparent font-mono text-mono-md text-foreground outline-none placeholder:font-sans placeholder:text-sm placeholder:text-muted-foreground/70"
            />
          </label>
          <InlineSelect label="Status" prefix="Status:" value={statusFilter} options={STATUS_OPTIONS} onChange={setStatusFilter} />
          {filtered && (
            <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
              <X aria-hidden="true" className="size-3.5" />
              Reset
            </button>
          )}
          <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
            <button
              type="button"
              onClick={() => void handleSync()}
              disabled={syncMutation.isPending}
              title="Fetch IANA's list now and update the directory from it"
              className={cn(textAction, "gap-1.5 text-muted-foreground")}
            >
              {syncMutation.isPending ? (
                <Loader2 aria-hidden="true" className="size-4 animate-spin" />
              ) : (
                <RefreshCw aria-hidden="true" className="size-4" />
              )}
              {syncMutation.isPending ? "Refreshing…" : "Refresh from IANA"}
            </button>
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
        <DataRefusal what="The IANA directory" reason={error.message} onRetry={retry} />
      ) : (
        <div aria-busy={turning} className={cn("transition-opacity duration-(--duration-state-change)", turning && "opacity-60")}>
          <EditorialTable
            caption="IANA directory"
            pinnedHeader
            columns={columns}
            rows={rows}
            rowKey={(r) => String(r.GurID)}
            loading={isLoading}
            empty={
              cursor && !byIdWanted ? (
                "No more registrars: the page before this one was the last."
              ) : filtered ? (
                <span className="flex flex-col items-center gap-2">
                  <span className="text-foreground">No registrars match these filters</span>
                  <span>Clear one or more filters to see the whole directory.</span>
                </span>
              ) : (
                "No registrars found: the directory has not been fetched from IANA yet"
              )
            }
          />
        </div>
      )}

      <ListFooter
        pager={
          paged ? (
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
          ) : undefined
        }
      >
        <span className="flex flex-wrap items-center gap-x-6 gap-y-2">
          {paged && rows.length > 0 && (
            <span className="font-mono text-mono-md tabular-nums" aria-live="polite">
              {formatCount(first)}–{formatCount(first + rows.length - 1)}
              {!filtered && total !== undefined && ` of ${formatCount(total)}`}
            </span>
          )}
          <span>
            Source:{" "}
            <a href={IANA_REGISTRY_URL} target="_blank" rel="noopener noreferrer" className={cn(rowLink, "inline-flex items-center gap-1")}>
              IANA Registrar IDs Registry
              <ExternalLink aria-hidden="true" className="size-3" />
            </a>
            {directory && (
              <span title={directory.stored ? `Checked ${new Date(directory.stored.fetchedAt).toLocaleString()}` : undefined}>
                {" · "}
                {!directory.enabled
                  ? "this installation does not fetch it"
                  : directory.stored
                    ? `IANA last changed it ${new Date(directory.stored.generatedAt).toLocaleDateString()} · checked ${new Date(directory.stored.fetchedAt).toLocaleDateString()}`
                    : "never fetched"}
              </span>
            )}
          </span>
        </span>
      </ListFooter>
    </div>
  );
}
