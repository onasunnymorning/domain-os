"use client";

import { Button } from "@/components/ui/button";

/** Shown when a save was refused because someone else saved first (412). */
export function VersionConflictNotice({ what, onReload }: { what: string; onReload: () => void }) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-warning/30 bg-warning/10 p-3 text-sm text-warning"
    >
      <span>
        This {what} was changed by someone else since you opened it, so your save was not applied. Reload to see
        the current values, then make your change again.
      </span>
      <Button type="button" size="sm" variant="outline" onClick={onReload}>
        Reload
      </Button>
    </div>
  );
}
