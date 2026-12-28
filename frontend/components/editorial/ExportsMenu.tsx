"use client";

import { useState } from "react";
import { formatDistanceToNow } from "date-fns";
import { History } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { exportFileName, getExportFile, saveFile, type ExportRecord } from "@/lib/api/exports";
import { useExports } from "@/lib/hooks/useListExport";
import { cn } from "@/lib/utils";
import { textAction } from "./listParts";

const LIST_NAMES: Record<string, string> = { domains: "Domains", registrars: "Registrars", contacts: "Contacts", hosts: "Hosts" };

const rows = (n: number) => `${n.toLocaleString("en-US")} ${n === 1 ? "row" : "rows"}`;

/** What an export holds, in a line: its filters, or that it has none. */
function madeWith(e: ExportRecord): string | null {
  // An export from before filters were recorded says nothing either way.
  if (!e.criteria) return null;
  return e.criteria.length > 0 ? e.criteria.join(" · ") : "Whole list, no filters";
}

/** Whether a completed export's file can still be fetched. */
function fetchable(e: ExportRecord, now: number): boolean {
  return e.state === "completed" && (!e.expiresAt || new Date(e.expiresAt).getTime() > now);
}

/** Where one export is, in a line. */
function standing(e: ExportRecord, now: number): string {
  switch (e.state) {
    case "pending":
      return "Waiting to start";
    case "running":
      return e.rows > 0 ? `Preparing… ${rows(e.rows)}` : "Preparing…";
    case "failed":
      return e.error ? `Failed: ${e.error}` : "Failed";
    default:
      if (!fetchable(e, now)) return `${rows(e.rows)} · the file has expired`;
      return e.expiresAt
        ? `${rows(e.rows)} · kept for ${formatDistanceToNow(new Date(e.expiresAt))} more`
        : rows(e.rows);
  }
}

/**
 * The caller's background exports (ADR 0031): the ones too large to come back
 * in the request that asked for them. They are written whether or not the page
 * that asked is still open, so this is where one is picked up later.
 */
export function ExportsMenu({ className }: { className?: string }) {
  const { data, isLoading, error } = useExports();
  const [failed, setFailed] = useState<string | null>(null);
  const [fetching, setFetching] = useState<string | null>(null);
  const exports = data?.Data ?? [];
  const inProgress = exports.filter((e) => e.state === "pending" || e.state === "running").length;
  const now = Date.now();

  const download = async (e: ExportRecord) => {
    setFailed(null);
    setFetching(e.id);
    try {
      saveFile(exportFileName(e.kind, new Date(e.createdAt)), await getExportFile(e.id));
    } catch {
      setFailed(e.id);
    } finally {
      setFetching(null);
    }
  };

  return (
    <Popover>
      <PopoverTrigger asChild>
        <button
          type="button"
          title="Exports too large to download at once"
          className={cn(textAction, "gap-1.5 text-muted-foreground", className)}
        >
          <History aria-hidden="true" className="size-4" />
          Exports
          {inProgress > 0 && (
            <span className="font-mono text-xs tabular-nums text-primary" aria-label={`${inProgress} in progress`}>
              {inProgress}
            </span>
          )}
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-96 p-0">
        <div className="border-b border-border px-4 py-3">
          <p className="text-sm font-semibold text-foreground">Your exports</p>
          <p className="text-xs text-muted-foreground">
            An export too large to download at once is written in the background and kept here for seven days.
          </p>
        </div>
        {error ? (
          <p role="alert" className="px-4 py-3 text-sm text-destructive">
            Your exports could not be read.
          </p>
        ) : isLoading ? (
          <p role="status" className="px-4 py-3 text-sm text-muted-foreground">
            Loading…
          </p>
        ) : exports.length === 0 ? (
          <p role="status" className="px-4 py-3 text-sm text-muted-foreground">
            No background exports yet.
          </p>
        ) : (
          <ul aria-label="Your exports" className="max-h-80 divide-y divide-border overflow-y-auto">
            {exports.map((e) => (
              <li key={e.id} className="flex items-start justify-between gap-4 px-4 py-3">
                <span className="min-w-0">
                  <span className="block text-sm text-foreground">
                    {LIST_NAMES[e.kind] ?? e.kind}
                    <span className="text-muted-foreground"> · {formatDistanceToNow(new Date(e.createdAt), { addSuffix: true })}</span>
                  </span>
                  {madeWith(e) && (
                    <span className="block text-xs text-foreground/80" title="The filters this export was made with">
                      {madeWith(e)}
                    </span>
                  )}
                  <span className={cn("block text-xs", e.state === "failed" ? "text-destructive" : "text-muted-foreground")}>
                    {failed === e.id ? "The file could not be downloaded." : standing(e, now)}
                  </span>
                </span>
                {fetchable(e, now) && (
                  <button
                    type="button"
                    onClick={() => void download(e)}
                    disabled={fetching === e.id}
                    aria-label={`Download the ${LIST_NAMES[e.kind]?.toLowerCase() ?? e.kind} export of ${rows(e.rows)}`}
                    className={cn(textAction, "shrink-0 text-foreground")}
                  >
                    {fetching === e.id ? "Downloading…" : "Download"}
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </PopoverContent>
    </Popover>
  );
}
