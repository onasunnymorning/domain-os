"use client";

import { formatDistanceToNow } from "date-fns";
import { BookOpen, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import type { RegistrarLookupAnswer, RegistrarSuggestedField, RegistrarSuggestedValue, RegistrarSuggestion } from "@/lib/api/reference";
import { suggestedAlternatives, suggestedValueNotes, suggestedValueShown, suggestionSourceLabel } from "./onboardForm";

function age(value?: string): string {
  const d = value ? new Date(value) : null;
  return !d || Number.isNaN(d.getTime()) || d.getFullYear() < 2000 ? "" : formatDistanceToNow(d, { addSuffix: true });
}

function describe(v: RegistrarSuggestedValue): string {
  return [suggestionSourceLabel(v.source), ...suggestedValueNotes(v), age(v.asOf)].filter(Boolean).join(" · ");
}

interface FieldSuggestionProps {
  /** What is suggested for the field; nothing renders without it. */
  field: RegistrarSuggestedField | undefined;
  /** What the field holds now. */
  value: string;
  /** Called with the value picked. */
  onPick: (value: string) => void;
}

/**
 * Under a field of the onboarding form: where the value it holds came from,
 * when it is a suggested one, and the other values the sources have, each a
 * button that puts it in the field (ADR 0027). A value the administrator
 * typed has no source and gets no line.
 */
export function FieldSuggestion({ field, value, onPick }: FieldSuggestionProps) {
  const shown = suggestedValueShown(field, value);
  const others = suggestedAlternatives(field, value);
  if (!shown && others.length === 0) return null;
  return (
    <div className="space-y-1">
      {shown && (
        <p className="flex items-start gap-1.5 text-[11px] text-muted-foreground">
          <BookOpen className="h-3 w-3 text-primary shrink-0 mt-0.5" />
          <span>From {describe(shown)}. Check it before you confirm.</span>
        </p>
      )}
      {others.length > 0 && (
        <ul className="rounded-lg border border-border/60 bg-muted/30 p-1 space-y-0.5">
          {others.map((v) => (
            <li key={`${v.source}:${v.value}`}>
              <button
                type="button"
                onClick={() => onPick(v.value)}
                className="flex w-full flex-col gap-0.5 rounded-md px-2 py-1.5 text-left text-xs hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span className="min-w-0 break-all font-medium text-foreground">Use {v.value}</span>
                <span className="text-[11px] text-muted-foreground">{describe(v)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const OUTCOME_LABELS: Record<string, string> = {
  answered: "answered",
  "not-found": "nothing found",
  "other-registrar": "another registrar's",
  failed: "failed",
  "not-asked": "not asked",
};

function answerLine(a: RegistrarLookupAnswer): string {
  if (a.outcome === "answered") {
    return [a.verified ? "names this IANA ID" : "not verified", a.kept ? "kept from an earlier lookup" : ""].filter(Boolean).join(" · ");
  }
  return a.detail ?? "";
}

interface LookupCardProps {
  suggestion: RegistrarSuggestion | undefined;
  /** The suggestion could not be read. The form still works. */
  failed: boolean;
  /** Whether this session may ask for a lookup. */
  canLookUp: boolean;
  /** A lookup was asked for and its result is awaited. */
  waiting: boolean;
  /** What became of the lookup asked for, when it stored nothing new. */
  note?: string;
  onLookUp: (force: boolean) => void;
}

/**
 * Above the onboarding form: what the suggestions below were worked out
 * from, and the button that has the worker ask the public services about
 * this registrar. Opening the page asks nobody.
 */
export function LookupCard({ suggestion, failed, canLookUp, waiting, note, onLookUp }: LookupCardProps) {
  const lookup = suggestion?.reference.lookup ?? null;
  const list = suggestion?.reference.icannRegistrars ?? null;
  const onList = !!suggestion?.reference.accreditedRegistrar;
  const allowedAt = suggestion?.lookupAllowedAt ? new Date(suggestion.lookupAllowedAt) : null;
  const tooSoon = !!allowedAt && allowedAt.getTime() > Date.now();

  return (
    <Card>
      <CardHeader>
        <CardTitle>Suggestions</CardTitle>
        <CardDescription>
          Public sources fill in what they can below. Nothing is saved until you confirm, and every suggested value says
          where it came from.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        {failed ? (
          <p className="text-muted-foreground">The suggestions could not be read. Fill the form in by hand.</p>
        ) : !suggestion ? (
          <p className="text-muted-foreground">Reading what the sources have…</p>
        ) : (
          <>
            <p>
              <span className="font-medium">ICANN&apos;s list of accredited registrars: </span>
              {!list
                ? "not fetched yet."
                : onList
                  ? `lists this registrar (fetched ${age(list.fetchedAt)}).`
                  : `does not list this registrar (fetched ${age(list.fetchedAt)}).`}
            </p>
            {lookup ? (
              <div className="space-y-1">
                <p>
                  <span className="font-medium">Public lookup: </span>
                  made {age(lookup.lookedUpAt)}
                  {lookup.domain ? (
                    <>
                      {" "}
                      about <span className="font-mono">{lookup.domain}</span>
                    </>
                  ) : null}
                  .
                </p>
                <ul className="space-y-1">
                  {(lookup.answers ?? []).map((a) => (
                    <li key={a.source} className="flex flex-wrap items-baseline gap-2 text-xs">
                      <Badge variant={a.outcome === "answered" ? "default" : "outline"}>{OUTCOME_LABELS[a.outcome] ?? a.outcome}</Badge>
                      <span className="first-letter:uppercase">{suggestionSourceLabel(a.source)}</span>
                      <span className="text-muted-foreground">{answerLine(a)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : (
              <p>
                <span className="font-medium">Public lookup: </span>
                not made yet. It asks the registry and the registrar over RDAP, and a registry WHOIS service, for the
                registrar&apos;s abuse contact and address.
              </p>
            )}
            {canLookUp && (
              <div className="flex flex-wrap items-center gap-3">
                <Button type="button" variant="outline" size="sm" disabled={waiting || tooSoon} onClick={() => onLookUp(!!lookup)}>
                  <RefreshCw className={`h-4 w-4 mr-2 ${waiting ? "animate-spin" : ""}`} />
                  {waiting ? "Looking up…" : lookup ? "Look up again" : "Look up this registrar"}
                </Button>
                {tooSoon && !waiting && allowedAt && (
                  <span className="text-xs text-muted-foreground">
                    A registrar is looked up once an hour at most. Next {formatDistanceToNow(allowedAt, { addSuffix: true })}.
                  </span>
                )}
                {note && !waiting && <span className="text-xs text-muted-foreground">{note}</span>}
              </div>
            )}
          </>
        )}
      </CardContent>
    </Card>
  );
}
