/**
 * The registrar families: the registrars one company holds, as a list drawn
 * like the system registrars beside it. What the catalogue would change is
 * one control away in the filter bar, and the report by family follows.
 */

"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ChevronDown, Plus, X } from "lucide-react";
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
import { eppErrorMessage, useRegistrarFamilies, useRegistrarFamilySuggestions } from "@/lib/hooks/useEPP";
import type { RegistrarFamily } from "@/lib/types/epp";
import { cn } from "@/lib/utils";
import { dash, textAction } from "@/components/editorial/listParts";
import { FamilyReportCard } from "./FamilyReportCard";
import { FamilySuggestionsCard } from "./FamilySuggestionsCard";

const POLICY_ANY = "__any__";
const POLICY_NONE = "__none__";
/** How many of a family's members a row names before it counts the rest. */
const MEMBERS_SHOWN = 3;

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

const columns: EditorialColumn<RegistrarFamily>[] = [
  {
    id: "name",
    header: "Name",
    cell: (f) => (
      <span className="flex flex-col gap-0.5">
        <Link
          href={`/registrar-families/${encodeURIComponent(f.name)}`}
          onClick={(e) => e.stopPropagation()}
          className="self-start rounded-sm font-mono text-[15px] font-medium text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {f.name}
        </Link>
        {f.display_name && <span className="text-xs text-muted-foreground">{f.display_name}</span>}
      </span>
    ),
  },
  {
    id: "description",
    header: "Description",
    from: "md",
    className: "max-w-[320px] text-muted-foreground",
    cell: (f) => (f.description ? <span title={f.description} className="line-clamp-2">{f.description}</span> : dash),
  },
  {
    id: "policy",
    header: "EPP policy",
    cell: (f) =>
      f.epp_policy ? (
        <span className="font-mono text-mono-md">{f.epp_policy}</span>
      ) : (
        <span className="text-muted-foreground" title="The family only groups: its members are not limited together">
          None
        </span>
      ),
  },
  {
    id: "members",
    header: "Members",
    cell: (f) => (
      <span className="flex flex-wrap items-baseline gap-x-2" title={f.members.join(", ")}>
        <span>{plural(f.members.length, "registrar", "registrars")}</span>
        {f.members.length > 0 && (
          <span className="font-mono text-xs text-muted-foreground">
            {f.members.slice(0, MEMBERS_SHOWN).join(", ")}
            {f.members.length > MEMBERS_SHOWN ? ", …" : ""}
          </span>
        )}
      </span>
    ),
  },
];

export function FamiliesTab() {
  const q = useRegistrarFamilies();
  const suggestions = useRegistrarFamilySuggestions();
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [policy, setPolicy] = useState(POLICY_ANY);
  const [showSuggestions, setShowSuggestions] = useState(false);

  const families = useMemo(() => q.data ?? [], [q.data]);

  const policyOptions: InlineOption<string>[] = useMemo(() => {
    const named = [...new Set(families.map((f) => f.epp_policy).filter((p): p is string => Boolean(p)))].sort();
    return [
      { value: POLICY_ANY, label: "Any" },
      { value: POLICY_NONE, label: "None" },
      ...named.map((p) => ({ value: p, label: p })),
    ];
  }, [families]);

  const rows = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return families.filter((f) => {
      if (policy === POLICY_NONE ? Boolean(f.epp_policy) : policy !== POLICY_ANY && f.epp_policy !== policy) return false;
      if (!needle) return true;
      return [f.name, f.display_name ?? "", f.description ?? "", ...f.members].some((v) => v.toLowerCase().includes(needle));
    });
  }, [families, query, policy]);

  const filtered = query !== "" || policy !== POLICY_ANY;
  const reset = () => {
    setQuery("");
    setPolicy(POLICY_ANY);
  };

  // The catalogue's suggestions, when there are any to accept or restore; the
  // card itself shows nothing otherwise, and to someone who may not manage families.
  const waiting = suggestions.data?.suggestions.length ?? 0;
  const dismissed = suggestions.data?.dismissed ?? 0;
  const suggestionsLabel = waiting > 0 ? `${waiting} suggested` : dismissed > 0 ? `${dismissed} dismissed` : null;

  return (
    <div className="flex flex-col gap-4">
      <Pinned order={1}>
        <FilterBar label="Filter families">
          <InlineSearch label="families" value={query} onChange={setQuery} inset className="w-64" />
          <InlineSelect label="EPP policy" prefix="EPP policy:" value={policy} options={policyOptions} onChange={setPolicy} />
          {filtered && (
            <button type="button" onClick={reset} className={cn(textAction, "text-muted-foreground")}>
              <X aria-hidden="true" className="size-3.5" />
              Reset
            </button>
          )}
          <span className="ml-auto flex flex-wrap items-center gap-x-6 gap-y-3">
            {suggestionsLabel && (
              <button
                type="button"
                aria-expanded={showSuggestions}
                aria-controls="family-suggestions"
                onClick={() => setShowSuggestions((v) => !v)}
                title="What the catalogue of known registrar groups would change here"
                className={cn(textAction, "text-muted-foreground", showSuggestions && "text-primary")}
              >
                {suggestionsLabel}
                <ChevronDown aria-hidden="true" className={cn("size-3.5 transition-transform", showSuggestions && "rotate-180")} />
              </button>
            )}
            <Link
              href="/new-registrar-family"
              className="inline-flex items-center gap-1.5 rounded-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Plus aria-hidden="true" className="size-4" />
              New family
            </Link>
          </span>
        </FilterBar>
      </Pinned>

      {showSuggestions && (
        <div id="family-suggestions">
          <FamilySuggestionsCard />
        </div>
      )}

      {q.error ? (
        <DataRefusal what="The families" reason={eppErrorMessage(q.error, "Could not read the families.")} onRetry={() => void q.refetch()} />
      ) : (
        <EditorialTable
          caption="Registrar families"
          pinnedHeader
          columns={columns}
          rows={rows}
          rowKey={(f) => f.name}
          onRowClick={(f) => router.push(`/registrar-families/${encodeURIComponent(f.name)}`)}
          loading={q.isLoading}
          empty={
            filtered ? (
              <span className="flex flex-col items-center gap-2">
                <span className="text-foreground">No families match these filters</span>
                <span>Clear one or more filters to see every family.</span>
              </span>
            ) : (
              "No families yet."
            )
          }
        />
      )}

      <p className="max-w-prose text-sm text-muted-foreground">
        A family groups the registrars one company holds. A registrar is in at most one family. A family given an EPP policy is also
        limited together: that policy sets the shared limits, and each member keeps its own policy for its own.
      </p>

      {/* Also with no family: every domain is then on the "in no family" line. */}
      <FamilyReportCard />
    </div>
  );
}
