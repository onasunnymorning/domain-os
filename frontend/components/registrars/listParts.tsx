/**
 * The small parts the lists of the registrars page share: a text action, a
 * status as a dot and a word, the line under a list, and a safe CSV cell.
 */

import type { ReactNode } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "@/lib/utils";

/** A control drawn as text: Reset, Export CSV, Previous, Next. */
export const textAction =
  "inline-flex items-center gap-1 rounded-sm transition-colors duration-(--duration-state-change) hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50";

/** A link inside a row, in the primary colour. */
export const rowLink =
  "rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

/** What a cell shows when it has nothing to show. */
export const dash = <span className="text-muted-foreground">—</span>;

export type DotTone = "ok" | "warning" | "danger" | "muted";

const DOT_TONE: Record<DotTone, { dot: string; text: string }> = {
  ok: { dot: "bg-primary", text: "text-foreground" },
  warning: { dot: "bg-warning", text: "text-warning" },
  danger: { dot: "bg-destructive", text: "text-destructive" },
  muted: { dot: "bg-muted-foreground", text: "text-muted-foreground" },
};

/** A state as a dot and a word, where a badge would be a box in the row. */
export function DotText({ tone, children }: { tone: DotTone; children: ReactNode }) {
  const t = DOT_TONE[tone];
  return (
    <span className={cn("inline-flex items-center gap-2", t.text)}>
      <span aria-hidden="true" className={cn("size-1.5 shrink-0 rounded-full", t.dot)} />
      {children}
    </span>
  );
}

/**
 * A CSV cell. A spreadsheet runs a cell that starts with =, +, - or @ as a
 * formula, and these values (a registrar's name, a family's) come from outside:
 * such a value is led with an apostrophe so it stays text.
 */
export function csvCell(val: string | number): string {
  const text = typeof val === "string" && /^[=+\-@\t\r]/.test(val) ? `'${val}` : String(val);
  return `"${text.replace(/"/g, '""')}"`;
}

/** The line under a list: what it shows on the left, the way on on the right. */
export function ListFooter({ children, pager }: { children: ReactNode; pager?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 text-sm text-muted-foreground">
      <span>{children}</span>
      {pager}
    </div>
  );
}

/** Previous and Next, for a list read a page at a time. */
export function Pager({
  onPrevious,
  onNext,
  busy,
}: {
  /** Absent on the first page. */
  onPrevious?: () => void;
  /** Absent on the last page. */
  onNext?: () => void;
  busy?: boolean;
}) {
  return (
    <span className="flex items-center gap-6">
      <button type="button" disabled={busy || !onPrevious} onClick={onPrevious} className={textAction}>
        <ChevronLeft aria-hidden="true" className="size-4" />
        Previous
      </button>
      <button type="button" disabled={busy || !onNext} onClick={onNext} className={cn(textAction, "text-foreground")}>
        Next
        <ChevronRight aria-hidden="true" className="size-4" />
      </button>
    </span>
  );
}
