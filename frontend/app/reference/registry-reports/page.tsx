"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { formatDistanceToNow } from "date-fns";
import { ArrowLeft, Download, FileSpreadsheet, Loader2, Undo2 } from "lucide-react";
import { toast } from "sonner";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import {
  REGISTRY_REPORT_KIND_ORDER,
  registryReportFileName,
  registryReportsApi,
  type RegistryReportCoverage,
  type RegistryReportFile,
  type RegistryReportFileState,
  type RegistryReportKind,
  type RegistryReportSeries,
} from "@/lib/api/registryReports";

const KIND_LABEL: Record<RegistryReportKind, string> = { transactions: "Transactions", activity: "Activity" };

const STATE_CLASS: Record<RegistryReportFileState, string> = {
  published: "border-emerald-600/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400",
  quarantined: "border-amber-600/40 bg-amber-500/10 text-amber-700 dark:text-amber-400",
  superseded: "border-muted-foreground/30 bg-muted text-muted-foreground",
  withdrawn: "border-destructive/40 bg-destructive/10 text-destructive",
};

function StateBadge({ state }: { state: RegistryReportFileState }) {
  return (
    <Badge variant="outline" className={STATE_CLASS[state]}>
      {state}
    </Badge>
  );
}

function age(value?: string): string {
  if (!value) return "–";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? "–" : formatDistanceToNow(d, { addSuffix: true });
}

/** Saves a Blob through a temporary object URL. */
function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  // Revoke after the click has been handled, not synchronously.
  setTimeout(() => URL.revokeObjectURL(url), 0);
}

/** What one kind of report holds for a TLD, in a line. */
function seriesSummary(s?: RegistryReportSeries): string {
  if (!s) return "none stored";
  const months = `${s.months} ${s.months === 1 ? "month" : "months"}`;
  const range = s.first === s.latest ? s.latest : `${s.first} to ${s.latest}`;
  const held = [
    s.quarantined > 0 ? `${s.quarantined} quarantined` : "",
    s.withdrawn > 0 ? `${s.withdrawn} withdrawn` : "",
  ].filter(Boolean);
  return [`${months}, ${range}`, ...held].join(" · ");
}

interface TLDSeries {
  tld: string;
  byKind: Partial<Record<RegistryReportKind, RegistryReportSeries>>;
  lastRetrievedAt: string;
}

function groupByTLD(series: RegistryReportSeries[]): TLDSeries[] {
  const byTLD = new Map<string, TLDSeries>();
  for (const s of series) {
    const entry = byTLD.get(s.tld) ?? { tld: s.tld, byKind: {}, lastRetrievedAt: s.lastRetrievedAt };
    entry.byKind[s.kind] = s;
    if (s.lastRetrievedAt > entry.lastRetrievedAt) entry.lastRetrievedAt = s.lastRetrievedAt;
    byTLD.set(s.tld, entry);
  }
  return [...byTLD.values()].sort((a, b) => a.tld.localeCompare(b.tld));
}

interface Cell {
  month: string;
  kind: RegistryReportKind;
}

/** The versions of one month and kind, with the download and the withdrawal. */
function Versions({ coverage, onWithdraw }: { coverage: RegistryReportCoverage; onWithdraw: (file: RegistryReportFile) => void }) {
  const [downloading, setDownloading] = useState<number | null>(null);
  const [shown, setShown] = useState<number | null>(null);

  const download = async (file: RegistryReportFile) => {
    setDownloading(file.id);
    try {
      saveBlob(await registryReportsApi.original(file.id), registryReportFileName(file));
    } catch (err) {
      toast.error(eppErrorMessage(err, "The file could not be downloaded."));
    } finally {
      setDownloading(null);
    }
  };

  // Newest first: the version that counts is the one people look for.
  const versions = [...coverage.versions].sort((a, b) => b.version - a.version);
  return (
    <div className="space-y-3">
      <div className="overflow-x-auto rounded-md border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Version</TableHead>
              <TableHead>State</TableHead>
              <TableHead>Fetched</TableHead>
              <TableHead className="text-right">Bytes</TableHead>
              <TableHead>SHA-256</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {versions.map((file) => (
              <TableRow key={file.id} data-testid={`version-${file.id}`}>
                <TableCell className="font-medium">v{file.version}</TableCell>
                <TableCell>
                  <div className="space-y-1">
                    <StateBadge state={file.state} />
                    {(file.problems ?? []).map((problem) => (
                      <p key={problem} className="max-w-md text-xs text-amber-700 dark:text-amber-400">
                        {problem}
                      </p>
                    ))}
                  </div>
                </TableCell>
                <TableCell title={file.retrievedAt}>
                  <div>{age(file.retrievedAt)}</div>
                  <a href={file.sourceUrl} target="_blank" rel="noopener noreferrer" className="text-xs text-muted-foreground underline">
                    source
                  </a>
                </TableCell>
                <TableCell className="text-right tabular-nums">{file.byteSize.toLocaleString()}</TableCell>
                <TableCell className="font-mono text-xs" title={file.sha256}>
                  {file.sha256.slice(0, 12)}…
                </TableCell>
                <TableCell>
                  <div className="flex justify-end gap-2">
                    <Button variant="ghost" size="sm" onClick={() => setShown(shown === file.id ? null : file.id)}>
                      {shown === file.id ? "Hide contents" : "Contents"}
                    </Button>
                    <Button variant="outline" size="sm" onClick={() => download(file)} disabled={downloading === file.id}>
                      {downloading === file.id ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <Download className="mr-2 h-4 w-4" />}
                      Original
                    </Button>
                    {file.state === "published" && (
                      <Button variant="outline" size="sm" onClick={() => onWithdraw(file)}>
                        <Undo2 className="mr-2 h-4 w-4" />
                        Withdraw
                      </Button>
                    )}
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {shown !== null && <Contents id={shown} />}
    </div>
  );
}

/** What was read from one version: a transactions report's registrars or an activity report's fields. */
function Contents({ id }: { id: number }) {
  const q = useQuery({ queryKey: ["registry-reports", "file", id], queryFn: () => registryReportsApi.file(id) });
  if (q.isLoading) return <Skeleton className="h-24 w-full" />;
  if (q.error || !q.data) {
    return <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read what this version holds.")}</div>;
  }
  const { file, rows = [], values = [] } = q.data;
  if (rows.length === 0 && values.length === 0) {
    return <p className="text-sm text-muted-foreground">Nothing was read from v{file.version}.</p>;
  }
  return (
    <div className="max-h-96 overflow-auto rounded-md border">
      {file.kind === "activity" ? (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Field</TableHead>
              <TableHead className="text-right">Value</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {values.map((v) => (
              <TableRow key={v.field}>
                <TableCell className="font-mono text-xs">{v.field}</TableCell>
                <TableCell className="text-right tabular-nums">{v.text ? v.text : v.value.toLocaleString()}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>IANA ID</TableHead>
              <TableHead>Name in the report</TableHead>
              <TableHead>Class</TableHead>
              <TableHead className="text-right">Domains</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => (
              <TableRow key={`${r.ianaId}-${r.reportedName}`}>
                <TableCell className="tabular-nums">{r.ianaId}</TableCell>
                <TableCell>{r.reportedName}</TableCell>
                <TableCell className="text-xs text-muted-foreground">{r.class}</TableCell>
                <TableCell className="text-right tabular-nums">{r.totalDomains.toLocaleString()}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </div>
  );
}

/** One TLD: its months by kind, and the versions of the month picked. */
function TLDReports({ tld }: { tld: string }) {
  const queryClient = useQueryClient();
  const q = useQuery({ queryKey: ["registry-reports", "tld", tld], queryFn: () => registryReportsApi.coverage(tld) });
  const [cell, setCell] = useState<Cell | null>(null);
  const [withdrawing, setWithdrawing] = useState<RegistryReportFile | null>(null);

  const withdraw = useMutation({
    mutationFn: (file: RegistryReportFile) => registryReportsApi.withdraw(file.id),
    onSuccess: (result) => {
      const { file, republished } = result;
      toast.success(
        republished
          ? `Withdrew v${file.version} of ${file.tld} ${file.kind} ${file.month}. v${republished.version} is published again.`
          : `Withdrew v${file.version} of ${file.tld} ${file.kind} ${file.month}. The month has no published version now.`,
      );
      queryClient.invalidateQueries({ queryKey: ["registry-reports"] });
    },
    onError: (err) => toast.error(eppErrorMessage(err, "The version could not be withdrawn.")),
    onSettled: () => setWithdrawing(null),
  });

  const { months, byCell } = useMemo(() => {
    const cells = new Map<string, RegistryReportCoverage>();
    const seen = new Set<string>();
    for (const c of q.data ?? []) {
      cells.set(`${c.month} ${c.kind}`, c);
      seen.add(c.month);
    }
    // Newest month first.
    return { months: [...seen].sort().reverse(), byCell: cells };
  }, [q.data]);

  const picked = cell ? byCell.get(`${cell.month} ${cell.kind}`) : undefined;

  return (
    <Card>
      <EPPSectionHeader
        title={`.${tld}`}
        description="Each month by kind of report, newest first, with the state that counts: published, or why nothing is. Pick one to see every version received for it."
        action={
          <Button size="sm" variant="outline" asChild>
            <Link href={`/workflows?launch=refresh-registry-reports&tlds=${encodeURIComponent(tld)}`}>Backfill</Link>
          </Button>
        }
      />
      <CardContent className="space-y-4">
        {q.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : q.error ? (
          <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read this TLD's reports.")}</div>
        ) : months.length === 0 ? (
          <p className="text-sm text-muted-foreground">No report is stored for .{tld}.</p>
        ) : (
          <div className="max-h-96 overflow-auto rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Month</TableHead>
                  {REGISTRY_REPORT_KIND_ORDER.map((kind) => (
                    <TableHead key={kind}>{KIND_LABEL[kind]}</TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {months.map((month) => (
                  <TableRow key={month}>
                    <TableCell className="font-medium tabular-nums">{month}</TableCell>
                    {REGISTRY_REPORT_KIND_ORDER.map((kind) => {
                      const c = byCell.get(`${month} ${kind}`);
                      const selected = cell?.month === month && cell.kind === kind;
                      return (
                        <TableCell key={kind}>
                          {c ? (
                            <button
                              type="button"
                              aria-label={`${KIND_LABEL[kind]} ${month}: ${c.state}`}
                              aria-pressed={selected}
                              onClick={() => setCell(selected ? null : { month, kind })}
                              className={`rounded-md px-1 py-0.5 ${selected ? "ring-2 ring-primary" : "hover:bg-muted"}`}
                            >
                              <StateBadge state={c.state} />
                              {c.versions.length > 1 && (
                                <span className="ml-2 text-xs text-muted-foreground">{c.versions.length} versions</span>
                              )}
                            </button>
                          ) : (
                            <span className="text-xs text-muted-foreground">not stored</span>
                          )}
                        </TableCell>
                      );
                    })}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}

        {picked && (
          <div className="space-y-2">
            <h3 className="text-sm font-semibold">
              {KIND_LABEL[picked.kind]} report, {picked.month}
            </h3>
            {/* Keyed by the cell: the contents shown belong to a version of this month and kind only. */}
            <Versions key={`${picked.month} ${picked.kind}`} coverage={picked} onWithdraw={setWithdrawing} />
          </div>
        )}
      </CardContent>

      <AlertDialog open={withdrawing !== null} onOpenChange={(open) => !open && setWithdrawing(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Withdraw this version?</AlertDialogTitle>
            <AlertDialogDescription>
              {withdrawing && (
                <>
                  v{withdrawing.version} of the {withdrawing.kind} report of .{withdrawing.tld} for {withdrawing.month} stops
                  being the published one. The version before it, if there is one that was superseded, is published again;
                  otherwise the month has no published version. The file stays stored. A withdrawal is not undone from
                  here.
                </>
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => withdrawing && withdraw.mutate(withdrawing)}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              Withdraw
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}

/**
 * What is stored of ICANN's monthly registry reports (ADR 0029 decision 4):
 * the TLDs that have reports, their months by kind, every version received
 * and its original bytes. Needs registry:policy:admin; nothing here is public.
 */
export default function RegistryReportsPage() {
  const q = useQuery({ queryKey: ["registry-reports", "series"], queryFn: () => registryReportsApi.series() });
  const [selected, setSelected] = useState<string | null>(null);
  const tlds = useMemo(() => groupByTLD(q.data ?? []), [q.data]);

  return (
    <DashboardLayout>
      <div className="space-y-6">
        <div className="space-y-2">
          <Link href="/reference" className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:underline">
            <ArrowLeft className="h-3 w-3" />
            Reference Data
          </Link>
          <div className="flex items-baseline gap-3">
            <FileSpreadsheet className="h-10 w-10 text-muted-foreground" />
            <h1 className="text-5xl font-bold tracking-tight">Registry Reports</h1>
          </div>
          <p className="ml-[52px] max-w-prose text-sm text-muted-foreground">
            The monthly reports every gTLD registry files with ICANN, which ICANN publishes three months later: the
            per-registrar transactions report and the registry functions activity report. Each file fetched is kept as a
            version with its original bytes. Fetching is done by the refresh-registry-reports workflow, which follows a
            TLD once a report is stored for it.
          </p>
        </div>

        <Card>
          <EPPSectionHeader
            title="TLDs with reports"
            description="A TLD is listed once a report is stored for it. To add one, launch a backfill for it. Reading this page needs the registry:policy:admin permission."
            action={
              <Button size="sm" asChild>
                <Link href="/workflows?launch=refresh-registry-reports">Fetch reports</Link>
              </Button>
            }
          />
          <CardContent>
            {q.isLoading ? (
              <Skeleton className="h-24 w-full" />
            ) : q.error ? (
              <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read the stored reports.")}</div>
            ) : tlds.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No report is stored yet. Launch a backfill for the TLDs to follow; the schedule keeps them current from then on.
              </p>
            ) : (
              <div className="overflow-x-auto rounded-md border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>TLD</TableHead>
                      {REGISTRY_REPORT_KIND_ORDER.map((kind) => (
                        <TableHead key={kind}>{KIND_LABEL[kind]}</TableHead>
                      ))}
                      <TableHead>Last fetched</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {tlds.map((t) => (
                      <TableRow key={t.tld} data-state={selected === t.tld ? "selected" : undefined}>
                        <TableCell>
                          <button
                            type="button"
                            className="font-medium underline-offset-2 hover:underline"
                            aria-pressed={selected === t.tld}
                            onClick={() => setSelected(selected === t.tld ? null : t.tld)}
                          >
                            .{t.tld}
                          </button>
                        </TableCell>
                        {REGISTRY_REPORT_KIND_ORDER.map((kind) => (
                          <TableCell key={kind} className="text-sm">
                            {seriesSummary(t.byKind[kind])}
                          </TableCell>
                        ))}
                        <TableCell title={t.lastRetrievedAt}>{age(t.lastRetrievedAt)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </CardContent>
        </Card>

        {selected && <TLDReports key={selected} tld={selected} />}
      </div>
    </DashboardLayout>
  );
}
