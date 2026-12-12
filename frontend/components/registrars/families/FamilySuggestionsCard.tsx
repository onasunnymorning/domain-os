"use client";

import { useState } from "react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import {
  eppErrorMessage,
  useApplyRegistrarFamilySuggestions,
  useDismissRegistrarFamilySuggestions,
  useRegistrarFamilySuggestions,
  useRestoreRegistrarFamilySuggestions,
} from "@/lib/hooks/useEPP";
import type { RegistrarFamilySuggestion, RegistrarFamilySuggestionsApplied } from "@/lib/types/epp";

/** How many suggestions are listed before "show all". */
const PAGE = 25;
/** How many of a new family's registrars are named in its row. */
const NAMED = 6;

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** One sentence for what a suggestion would do. */
export function describeSuggestion(s: RegistrarFamilySuggestion): string {
  const family = s.display_name || s.family;
  const r = s.registrars[0];
  switch (s.kind) {
    case "create_family":
      return `Create the family ${family} with ${plural(s.registrars.length, "registrar", "registrars")}`;
    case "add_member":
      return `Add ${r.clid} to ${family}`;
    case "move_member":
      return `Move ${r.clid} from ${s.from_family} to ${family}`;
    case "remove_member":
      return `Remove ${r.clid} from ${family}: the catalogue no longer lists it`;
  }
}

function detail(s: RegistrarFamilySuggestion): string {
  if (s.kind === "create_family") {
    const named = s.registrars.slice(0, NAMED).map((r) => r.clid).join(", ");
    return s.registrars.length > NAMED ? `${named} and ${s.registrars.length - NAMED} more` : named;
  }
  const r = s.registrars[0];
  return `${r.name}, IANA ID ${r.iana_id}`;
}

function report(out: RegistrarFamilySuggestionsApplied) {
  if (out.applied.length > 0) {
    toast.success(`${plural(out.applied.length, "suggestion", "suggestions")} accepted.`);
  }
  if (out.skipped.length > 0) {
    toast.warning(`${plural(out.skipped.length, "suggestion was", "suggestions were")} not applied: ${out.skipped[0].reason}.`);
  }
  if (out.applied.length === 0 && out.skipped.length === 0) {
    toast.info("Nothing to accept: the suggestions changed.");
  }
}

/**
 * What the shipped catalogue of known registrar groups would change here
 * (ADR 0025). Nothing changes until a suggestion is accepted. It shows
 * nothing when there is nothing to accept or restore, and to someone who may
 * not manage families (the API answers 403).
 */
export function FamilySuggestionsCard() {
  const q = useRegistrarFamilySuggestions();
  const apply = useApplyRegistrarFamilySuggestions();
  const dismiss = useDismissRegistrarFamilySuggestions();
  const restore = useRestoreRegistrarFamilySuggestions();
  const [showAll, setShowAll] = useState(false);

  if (!q.data) return null;
  const { suggestions, dismissed, catalogue_as_of } = q.data;
  if (suggestions.length === 0 && dismissed === 0) return null;

  const busy = apply.isPending || dismiss.isPending || restore.isPending;
  const failed = (what: string) => (err: unknown) => toast.error(eppErrorMessage(err, what));
  const accept = (body: { ids: string[] } | { all: true }) => apply.mutate(body, { onSuccess: report, onError: failed("The suggestions could not be accepted.") });
  const shown = showAll ? suggestions : suggestions.slice(0, PAGE);

  return (
    <Card>
      <EPPSectionHeader
        title="Suggestions from the catalogue"
        count={suggestions.length > 0 ? plural(suggestions.length, "suggestion", "suggestions") : undefined}
        description={
          <>
            The catalogue of known registrar groups{catalogue_as_of ? ` (reviewed ${catalogue_as_of})` : ""} is matched to the registrars here by IANA ID.
            Nothing changes until you accept a suggestion; a family it creates has no EPP policy. Families and members you
            made yourself are never suggested for removal.
          </>
        }
        action={
          suggestions.length > 0 ? (
            <Button size="sm" disabled={busy} onClick={() => accept({ all: true })}>
              Accept all
            </Button>
          ) : undefined
        }
      />
      <CardContent className="space-y-3">
        {suggestions.length > 0 && (
          <div className="rounded-md border overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Suggestion</TableHead>
                  <TableHead>Registrars</TableHead>
                  <TableHead className="w-48 text-right">Decision</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((s) => (
                  <TableRow key={s.id}>
                    <TableCell>
                      {describeSuggestion(s)}
                      {s.changes_epp_limits && (
                        <Badge variant="outline" className="ml-2" title="The family has an EPP policy, so this changes who is limited together. It needs the epp:policy:admin permission as well.">
                          changes EPP limits
                        </Badge>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground" title={s.registrars.map((r) => r.clid).join(", ")}>
                      {detail(s)}
                    </TableCell>
                    <TableCell className="text-right whitespace-nowrap">
                      <Button size="sm" variant="outline" disabled={busy} onClick={() => accept({ ids: [s.id] })} aria-label={`Accept: ${describeSuggestion(s)}`}>
                        Accept
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="ml-2"
                        disabled={busy}
                        onClick={() => dismiss.mutate([s.id], { onError: failed("The suggestion could not be dismissed.") })}
                        aria-label={`Dismiss: ${describeSuggestion(s)}`}
                      >
                        Dismiss
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
        <div className="flex items-center justify-between text-sm text-muted-foreground">
          <span>
            {suggestions.length > PAGE && (
              <Button variant="link" size="sm" className="h-auto p-0" onClick={() => setShowAll((v) => !v)}>
                {showAll ? `Show the first ${PAGE}` : `Show all ${suggestions.length}`}
              </Button>
            )}
          </span>
          {dismissed > 0 && (
            <span>
              {plural(dismissed, "dismissed suggestion", "dismissed suggestions")}.{" "}
              <Button
                variant="link"
                size="sm"
                className="h-auto p-0"
                disabled={busy}
                onClick={() => restore.mutate(undefined, { onError: failed("The dismissed suggestions could not be restored.") })}
              >
                Restore
              </Button>
            </span>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
