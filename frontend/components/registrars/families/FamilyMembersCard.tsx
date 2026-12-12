"use client";

import Link from "next/link";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { useRegistrars } from "@/lib/hooks/useRegistrars";

/** The most members one request reads; a family larger than this says so. */
const MAX_MEMBERS = 1000;

/** A family's members as saved, each with the domains it sponsors, the largest first. */
export function FamilyMembersCard({ family }: { family: string }) {
  const q = useRegistrars({ family_equals: family, pagesize: MAX_MEMBERS, sort_by: "domain_count", sort_order: "desc" });
  const members = q.data?.Data ?? [];
  const total = members.reduce((n, r) => n + (r.DomainCount ?? 0), 0);
  const more = !!q.data?.Meta?.PageCursor;

  return (
    <Card>
      <EPPSectionHeader
        title="Domains by member"
        count={q.data ? `${total.toLocaleString()} ${total === 1 ? "domain" : "domains"}${more ? ` in the first ${MAX_MEMBERS.toLocaleString()} members` : ""}` : undefined}
        description="The members as saved, with the domains each sponsors."
      />
      <CardContent>
        {q.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : q.error ? (
          <div className="text-sm text-red-700 dark:text-red-400">Could not read the members&apos; domains.</div>
        ) : members.length === 0 ? (
          <div className="text-sm text-muted-foreground">No members yet.</div>
        ) : (
          <div className="rounded-md border overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Client ID</TableHead>
                  <TableHead>Name</TableHead>
                  <TableHead>IANA ID</TableHead>
                  <TableHead>Domains</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {members.map((r) => (
                  <TableRow key={r.ClID}>
                    <TableCell>
                      <Link href={`/registrars/${encodeURIComponent(r.ClID)}`} className="font-mono text-primary hover:underline">
                        {r.ClID}
                      </Link>
                    </TableCell>
                    <TableCell>{r.Name}</TableCell>
                    <TableCell className="font-mono">{r.GurID || "-"}</TableCell>
                    <TableCell className="tabular-nums font-medium">{(r.DomainCount ?? 0).toLocaleString()}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
