"use client";

import Link from "next/link";
import { format, formatDistanceToNow } from "date-fns";
import { RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { RegistrarConnectionBadge } from "@/components/registrars/RegistrarConnectionBadge";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import { useUnconnectedRegistrarStanding } from "@/lib/hooks/usePlatformSettings";
import type { HeldRegistrar, RegistrarPollQueueDepth } from "@/lib/types/platform";

const nf = new Intl.NumberFormat("en-US");

function RegistrarLink({ clid }: { clid: string }) {
  return (
    <Link href={`/registrars/${encodeURIComponent(clid)}`} className="font-mono font-medium text-primary hover:underline">
      {clid}
    </Link>
  );
}

function HeldSince({ at }: { at: string }) {
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return <>{at || "–"}</>;
  return (
    <span title={d.toISOString()}>
      {format(d, "d MMM yyyy, HH:mm")} <span className="text-muted-foreground">({formatDistanceToNow(d, { addSuffix: true })})</span>
    </span>
  );
}

/**
 * Where registrars that are not connected stand against the rules: which are
 * held, and how deep their poll queues are.
 */
export function UnconnectedRegistrarStandingCard() {
  const q = useUnconnectedRegistrarStanding();
  const held = q.data?.held ?? [];
  const queues = q.data?.pollQueues ?? [];
  const threshold = q.data?.pollQueueWarning ?? 0;
  const over = queues.filter((p) => threshold > 0 && p.depth >= threshold).length;

  return (
    <Card>
      <EPPSectionHeader
        title="Where registrars stand"
        description="The registrars that are held now, and the poll queue of every registrar that is not connected and has messages waiting. A hold ends when the registrar is connected, or when the bounds above are saved."
        action={
          <Button size="sm" variant="outline" onClick={() => q.refetch()} disabled={q.isFetching}>
            <RefreshCw className={`mr-2 h-4 w-4 ${q.isFetching ? "animate-spin" : ""}`} aria-hidden="true" />
            Refresh
          </Button>
        }
      />
      <CardContent className="space-y-8">
        {q.isLoading ? (
          <Skeleton className="h-32 w-full" />
        ) : q.error ? (
          <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read where registrars stand.")}</div>
        ) : (
          <>
            <section aria-labelledby="held-registrars" className="space-y-3">
              <h3 id="held-registrars" className="text-sm font-medium">
                Held registrars <span className="font-normal text-muted-foreground">{nf.format(held.length)}</span>
              </h3>
              {held.length === 0 ? (
                <p className="rounded-md border border-dashed px-4 py-6 text-center text-sm text-muted-foreground">
                  No registrar is held. Every registrar that is not connected is within the bounds, or has no expired domains to decide yet.
                </p>
              ) : (
                <div className="overflow-x-auto rounded-md border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Registrar</TableHead>
                        <TableHead>Held since</TableHead>
                        <TableHead>Why</TableHead>
                        <TableHead className="text-right">Auto-renewals so far</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {held.map((h: HeldRegistrar) => (
                        <TableRow key={h.clid}>
                          <TableCell>
                            <RegistrarLink clid={h.clid} />
                          </TableCell>
                          <TableCell className="whitespace-nowrap">
                            <HeldSince at={h.heldAt} />
                          </TableCell>
                          <TableCell className="whitespace-normal text-muted-foreground">{h.reason || "–"}</TableCell>
                          <TableCell className="text-right tabular-nums">{nf.format(h.autoRenewals)}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}
            </section>

            <section aria-labelledby="unconnected-poll-queues" className="space-y-3">
              <h3 id="unconnected-poll-queues" className="text-sm font-medium">
                Poll queues of registrars that are not connected{" "}
                <span className="font-normal text-muted-foreground">
                  {queues.length === 0
                    ? ""
                    : `${nf.format(over)} of ${nf.format(queues.length)} at or above the warning of ${nf.format(threshold)} messages`}
                </span>
              </h3>
              {queues.length === 0 ? (
                <p className="rounded-md border border-dashed px-4 py-6 text-center text-sm text-muted-foreground">
                  No registrar that is not connected has poll messages waiting.
                </p>
              ) : (
                <div className="overflow-x-auto rounded-md border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Registrar</TableHead>
                        <TableHead>Connection</TableHead>
                        <TableHead className="text-right">Messages waiting</TableHead>
                        <TableHead>Against the warning</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {queues.map((p: RegistrarPollQueueDepth) => {
                        const warned = threshold > 0 && p.depth >= threshold;
                        return (
                          <TableRow key={p.clid} className={warned ? "bg-warning/10 hover:bg-warning/20" : undefined}>
                            <TableCell>
                              <RegistrarLink clid={p.clid} />
                            </TableCell>
                            <TableCell>
                              <RegistrarConnectionBadge connection={p.connection} />
                            </TableCell>
                            <TableCell className="text-right tabular-nums">{nf.format(p.depth)}</TableCell>
                            <TableCell>
                              {warned ? (
                                <Badge variant="outline" className="border-warning/30 bg-warning/10 text-warning">
                                  At or above the warning
                                </Badge>
                              ) : (
                                <span className="text-muted-foreground">Below</span>
                              )}
                            </TableCell>
                          </TableRow>
                        );
                      })}
                    </TableBody>
                  </Table>
                </div>
              )}
            </section>
          </>
        )}
      </CardContent>
    </Card>
  );
}
