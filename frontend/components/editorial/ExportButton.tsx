"use client";

import { Download } from "lucide-react";
import type { ExportList, ExportParams } from "@/lib/api/exports";
import { useListExport } from "@/lib/hooks/useListExport";
import { cn } from "@/lib/utils";
import { ExportsMenu } from "./ExportsMenu";
import { textAction } from "./listParts";

/**
 * Exports the rows a list's filters match as CSV (ADR 0031). The API writes
 * the file: at once for a small list, in the background for a large one, in
 * which case the button says how far it is. Beside it is the list of the
 * caller's background exports, where one is picked up after leaving the page.
 */
export function ExportButton({
  list,
  params,
  disabled,
  className,
}: {
  list: ExportList;
  /** The list's current filters, read when the button is pressed. */
  params: () => ExportParams;
  disabled?: boolean;
  className?: string;
}) {
  const { status, start, busy } = useListExport(list);

  let label = "Export CSV";
  if (status.phase === "requesting") label = "Exporting…";
  if (status.phase === "preparing") {
    label = status.rows > 0 ? `Preparing export… ${status.rows.toLocaleString("en-US")} rows` : "Preparing export…";
  }

  return (
    <span className={cn("inline-flex items-center gap-3", className)}>
      {status.phase === "failed" && (
        <span role="alert" className="text-sm text-destructive">
          {status.message}
        </span>
      )}
      <button
        type="button"
        onClick={() => start(params())}
        disabled={disabled || busy}
        title="Export every row these filters match"
        className={cn(textAction, "gap-1.5 text-muted-foreground")}
      >
        <Download aria-hidden="true" className="size-4" />
        <span aria-live="polite">{label}</span>
      </button>
      <ExportsMenu />
    </span>
  );
}
