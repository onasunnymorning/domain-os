"use client";

import { useState } from "react";
import Link from "next/link";
import { ExternalLink } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import { useSetTerminationDestination, useTerminationCases } from "@/lib/hooks/useRegistrars";
import type { RegistrarTerminationCase } from "@/lib/types/registrar";
import {
  DestinationForm,
  ICANN_BULK_TRANSFERS_URL,
  buildDestinationRequest,
  destinationFormFor,
  notOnPlatformIANAID,
  totalDomains,
} from "./terminationDestination";

function formatDate(iso?: string): string {
  return iso ? new Date(iso).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" }) : "–";
}

function ICANNLink({ children }: { children: React.ReactNode }) {
  return (
    <a href={ICANN_BULK_TRANSFERS_URL} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 text-primary hover:underline">
      {children}
      <ExternalLink className="h-3 w-3" />
    </a>
  );
}

/**
 * The termination cases (ADR 0028, decision 8): registrars whose accreditation
 * IANA lists as terminated, and where their gTLD domains are to land.
 */
export function TerminationCasesTab() {
  const [all, setAll] = useState(false);
  const q = useTerminationCases(all);
  const [editing, setEditing] = useState<RegistrarTerminationCase | null>(null);
  const cases = q.data ?? [];

  return (
    <Card>
      <CardHeader>
        <CardTitle>Termination cases</CardTitle>
        <CardDescription className="space-y-2">
          <span className="block">
            A case opens when IANA lists a registrar&apos;s accreditation as terminated. It locks nothing and moves nothing: it tracks the
            termination until the registrar&apos;s gTLD domains have landed with a gaining registrar. ICANN names that registrar on its{" "}
            <ICANNLink>bulk transfers page</ICANNLink>, sometimes a different one for different TLDs.
          </span>
          <span className="block">
            Recording the destination here does not move the domains. It records the decision and raises an event; the transfer itself is a
            separate, approved step. The terminated registrar can still transact until an operator changes its status.
          </span>
        </CardDescription>
        <div className="flex items-center gap-2 pt-2">
          <Checkbox id="termination-cases-all" checked={all} onCheckedChange={(v) => setAll(v === true)} />
          <Label htmlFor="termination-cases-all" className="text-sm font-normal">
            Include closed cases
          </Label>
        </div>
      </CardHeader>
      <CardContent>
        {q.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : q.error ? (
          <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read the termination cases.")}</div>
        ) : cases.length === 0 ? (
          <div className="text-sm text-muted-foreground">
            {all ? "No termination cases." : "No open termination cases: no registrar on the platform is listed by IANA as terminated with domains still to land."}
          </div>
        ) : (
          <div className="rounded-md border overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Terminated registrar</TableHead>
                  <TableHead>Opened</TableHead>
                  <TableHead>gTLD domains when opened</TableHead>
                  <TableHead>Destination</TableHead>
                  <TableHead className="text-right">Action</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {cases.map((c) => (
                  <TableRow key={c.ID}>
                    <TableCell>
                      <Link href={`/registrars/${encodeURIComponent(c.ClID)}`} className="font-medium text-primary hover:underline">
                        {c.RegistrarName || c.ClID}
                      </Link>
                      <div className="text-xs text-muted-foreground">
                        <span className="font-mono">{c.ClID}</span> · IANA {c.GurID}
                      </div>
                    </TableCell>
                    <TableCell>
                      {formatDate(c.OpenedAt)}
                      {c.ClosedAt && <div className="text-xs text-muted-foreground">Closed {formatDate(c.ClosedAt)}</div>}
                    </TableCell>
                    <TableCell>
                      {c.Domains.length === 0 ? (
                        <span className="text-muted-foreground">None</span>
                      ) : (
                        <>
                          <div className="font-medium">{totalDomains(c).toLocaleString()}</div>
                          <div className="text-xs text-muted-foreground">
                            {c.Domains.map((d) => `.${d.TLD} ${d.Domains.toLocaleString()}`).join(" · ")}
                          </div>
                        </>
                      )}
                    </TableCell>
                    <TableCell>
                      {(c.Destinations ?? []).length === 0 ? (
                        c.ClosedAt ? <span className="text-muted-foreground">–</span> : <Badge variant="outline">Awaiting destination</Badge>
                      ) : (
                        <div className="space-y-1">
                          {c.Destinations.map((d) => (
                            <div key={d.GurID}>
                              <Link href={`/registrars/${encodeURIComponent(d.ClID)}`} className="text-primary hover:underline">
                                {d.RegistrarName || d.ClID}
                              </Link>
                              <span className="text-xs text-muted-foreground">
                                {" "}
                                IANA {d.GurID}
                                {c.Destinations.length > 1 && ` · ${d.TLDs.map((t) => `.${t}`).join(", ")}`}
                              </span>
                            </div>
                          ))}
                          <div className="text-xs text-muted-foreground">
                            Recorded {formatDate(c.DestinationSetAt)}
                            {c.DestinationSetBy && ` by ${c.DestinationSetBy}`}
                            {!c.ClosedAt && " · not moved yet"}
                          </div>
                        </div>
                      )}
                    </TableCell>
                    <TableCell className="text-right">
                      {!c.ClosedAt && (
                        <Button size="sm" variant="outline" onClick={() => setEditing(c)}>
                          {(c.Destinations ?? []).length === 0 ? "Record destination" : "Change destination"}
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
      {editing && <DestinationDialog key={editing.ID} termination={editing} onClose={() => setEditing(null)} />}
    </Card>
  );
}

function DestinationDialog({ termination: c, onClose }: { termination: RegistrarTerminationCase; onClose: () => void }) {
  const [form, setForm] = useState<DestinationForm>(() => destinationFormFor(c));
  const [error, setError] = useState<string | null>(null);
  const [onboard, setOnboard] = useState<number | null>(null);
  const save = useSetTerminationDestination();
  const canSplit = c.Domains.length > 1;

  const submit = () => {
    setOnboard(null);
    const { request, error: invalid } = buildDestinationRequest(c, form);
    if (!request) {
      setError(invalid ?? "The destination is not complete.");
      return;
    }
    setError(null);
    save.mutate(
      { caseID: c.ID, req: request },
      {
        onSuccess: () => {
          toast.success(`Destination recorded for ${c.RegistrarName || c.ClID}. No domains have moved.`);
          onClose();
        },
        onError: (err) => {
          setOnboard(notOnPlatformIANAID(err));
          setError(eppErrorMessage(err, "Could not record the destination."));
        },
      }
    );
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Where do {c.RegistrarName || c.ClID}&apos;s domains go?</DialogTitle>
          <DialogDescription>
            Enter the IANA ID of the gaining registrar ICANN names on its <ICANNLink>bulk transfers page</ICANNLink>. This records the
            decision and moves no domain. It needs the registry:platform:admin permission.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          {canSplit && (
            <div className="flex items-center gap-2">
              <Checkbox id="destination-split" checked={form.split} onCheckedChange={(v) => setForm({ ...form, split: v === true })} />
              <Label htmlFor="destination-split" className="text-sm font-normal">
                ICANN named different registrars for different TLDs
              </Label>
            </div>
          )}
          {!form.split || !canSplit ? (
            <div className="space-y-1">
              <Label htmlFor="destination-all">Gaining registrar&apos;s IANA ID</Label>
              <Input
                id="destination-all"
                inputMode="numeric"
                placeholder="e.g. 146"
                value={form.all}
                onChange={(e) => setForm({ ...form, all: e.target.value })}
              />
              <p className="text-xs text-muted-foreground">
                {c.Domains.length === 0
                  ? "The case had no gTLD domains when it was opened."
                  : `Gains all ${totalDomains(c).toLocaleString()} domains in ${c.Domains.map((d) => `.${d.TLD}`).join(", ")}.`}
              </p>
            </div>
          ) : (
            <div className="space-y-2">
              {c.Domains.map((d) => (
                <div key={d.TLD} className="grid grid-cols-[1fr_10rem] items-center gap-3">
                  <Label htmlFor={`destination-${d.TLD}`} className="font-normal">
                    <span className="font-mono">.{d.TLD}</span>
                    <span className="text-muted-foreground"> · {d.Domains.toLocaleString()} domains</span>
                  </Label>
                  <Input
                    id={`destination-${d.TLD}`}
                    inputMode="numeric"
                    placeholder="IANA ID"
                    value={form.byTLD[d.TLD] ?? ""}
                    onChange={(e) => setForm({ ...form, byTLD: { ...form.byTLD, [d.TLD]: e.target.value } })}
                  />
                </div>
              ))}
            </div>
          )}

          {error && (
            <div role="alert" className="text-sm text-destructive">
              {error}
              {onboard !== null && (
                <div className="mt-1 text-foreground">
                  <Link href={`/registrars/onboard/${onboard}`} className="text-primary hover:underline">
                    Onboard IANA {onboard} from the directory
                  </Link>
                  , then record the destination again.
                </div>
              )}
            </div>
          )}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={save.isPending}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={save.isPending}>
            {save.isPending ? "Recording…" : "Record destination"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
