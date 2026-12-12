"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { Card, CardContent } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { eppErrorMessage, useRegistrarFamilyReport } from "@/lib/hooks/useEPP";
import { useTLDs } from "@/lib/hooks/useTLDs";
import type { RegistrarFamilyReportParams, RegistrarFamilyReportRow } from "@/lib/types/epp";

const ALL_TLDS = "__all__";

/** The periods the report can be narrowed to: domains created in the last N days. */
const PERIODS = [
  { value: "all", label: "All domains", days: 0 },
  { value: "30d", label: "Created in the last 30 days", days: 30 },
  { value: "365d", label: "Created in the last 12 months", days: 365 },
] as const;

/** A share of 0 to 1 as a percentage: one decimal, and "<0.1%" rather than a rounded-away 0. */
export function formatShare(share: number): string {
  if (share <= 0) return "0%";
  const pct = share * 100;
  if (pct < 0.1) return "<0.1%";
  return `${pct.toFixed(1)}%`;
}

/** Midnight UTC, N days ago: stable for a day, so the query is not refetched on every render. */
function daysAgo(days: number): string {
  const d = new Date();
  d.setUTCHours(0, 0, 0, 0);
  d.setUTCDate(d.getUTCDate() - days);
  return d.toISOString();
}

function ShareBar({ share }: { share: number }) {
  return (
    <div className="flex items-center gap-3">
      <div className="h-2 w-40 rounded bg-muted" role="img" aria-label={formatShare(share)}>
        <div className="h-2 rounded bg-primary" style={{ width: `${Math.min(100, Math.max(0, share * 100))}%` }} />
      </div>
      <span className="tabular-nums">{formatShare(share)}</span>
    </div>
  );
}

function Row({ row, label }: { row: RegistrarFamilyReportRow; label: React.ReactNode }) {
  return (
    <TableRow>
      <TableCell>{label}</TableCell>
      <TableCell className="tabular-nums">
        {row.members !== undefined ? `${row.active_registrars.toLocaleString()} of ${row.members.toLocaleString()}` : row.active_registrars.toLocaleString()}
      </TableCell>
      <TableCell className="tabular-nums font-medium">{row.domains.toLocaleString()}</TableCell>
      <TableCell>
        <ShareBar share={row.share} />
      </TableCell>
    </TableRow>
  );
}

/**
 * Domains under management by registrar family (ADR 0025): how concentrated
 * the registrars are, for every domain or for one TLD or a recent period.
 */
export function FamilyReportCard() {
  const [tld, setTld] = useState(ALL_TLDS);
  const [period, setPeriod] = useState<(typeof PERIODS)[number]["value"]>("all");
  const { data: tlds } = useTLDs({ pagesize: 1000 });

  const params = useMemo(() => {
    const p: RegistrarFamilyReportParams = {};
    if (tld !== ALL_TLDS) p.tld = tld;
    const days = PERIODS.find((x) => x.value === period)?.days ?? 0;
    if (days > 0) p.created_after = daysAgo(days);
    return p;
  }, [tld, period]);
  const q = useRegistrarFamilyReport(params);

  return (
    <Card>
      <EPPSectionHeader
        title="Domains by family"
        count={q.data ? `${q.data.domains.toLocaleString()} ${q.data.domains === 1 ? "domain" : "domains"}` : undefined}
        description="The domains each family's registrars sponsor together, and their share of all the domains counted. Registrars in no family are the last line."
        action={
          <div className="flex gap-2">
            <Select value={tld} onValueChange={setTld}>
              <SelectTrigger className="h-9 w-36" aria-label="TLD">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL_TLDS}>All TLDs</SelectItem>
                {tlds?.Data?.map((t: { Name: string }) => (
                  <SelectItem key={t.Name} value={t.Name}>
                    .{t.Name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select value={period} onValueChange={(v) => setPeriod(v as typeof period)}>
              <SelectTrigger className="h-9 w-60" aria-label="Period">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {PERIODS.map((p) => (
                  <SelectItem key={p.value} value={p.value}>
                    {p.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        }
      />
      <CardContent>
        {q.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : q.error || !q.data ? (
          <div className="text-sm text-red-700 dark:text-red-400">{eppErrorMessage(q.error, "Could not read the report.")}</div>
        ) : (
          <div className="rounded-md border overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Family</TableHead>
                  <TableHead title="Registrars that sponsor at least one of the domains counted, of the family's members">Registrars with domains</TableHead>
                  <TableHead>Domains</TableHead>
                  <TableHead>Share</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {q.data.families.map((row) => (
                  <Row
                    key={row.family}
                    row={row}
                    label={
                      <Link href={`/registrar-families/${encodeURIComponent(row.family ?? "")}`} className="font-medium text-primary hover:underline" title={row.family}>
                        {row.display_name || row.family}
                      </Link>
                    }
                  />
                ))}
                <Row row={q.data.unaffiliated} label={<span className="text-muted-foreground">In no family</span>} />
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
