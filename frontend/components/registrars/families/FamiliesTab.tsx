"use client";

import Link from "next/link";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { useRegistrarFamilies, eppErrorMessage } from "@/lib/hooks/useEPP";
import { FamilySuggestionsCard } from "./FamilySuggestionsCard";
import { FamilyReportCard } from "./FamilyReportCard";

export function FamiliesTab() {
  const q = useRegistrarFamilies();
  return (
    <div className="space-y-6">
    <FamilySuggestionsCard />
    <Card>
      <EPPSectionHeader
        title="Families"
        description="A family groups the registrars one company holds. A registrar is in at most one family. A family given an EPP policy is also limited together: that policy sets the shared limits, and each member keeps its own policy for its own."
        action={
          <Button size="sm" asChild>
            <Link href="/new-registrar-family">New family</Link>
          </Button>
        }
      />
      <CardContent>
        {q.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : q.error ? (
          <div className="text-sm text-red-700 dark:text-red-400">{eppErrorMessage(q.error, "Could not read the families.")}</div>
        ) : (q.data ?? []).length === 0 ? (
          <div className="text-sm text-muted-foreground">No families yet.</div>
        ) : (
          <div className="rounded-md border overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead>Description</TableHead>
                  <TableHead>EPP policy</TableHead>
                  <TableHead>Members</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(q.data ?? []).map((f) => (
                  <TableRow key={f.name}>
                    <TableCell>
                      <Link href={`/registrar-families/${encodeURIComponent(f.name)}`} className="font-mono font-medium text-primary hover:underline">
                        {f.name}
                      </Link>
                      {f.display_name && <span className="ml-2 text-muted-foreground">{f.display_name}</span>}
                    </TableCell>
                    <TableCell className="max-w-[320px] truncate text-muted-foreground" title={f.description}>
                      {f.description || "–"}
                    </TableCell>
                    <TableCell>
                      {f.epp_policy ? <span className="font-mono">{f.epp_policy}</span> : <span className="text-muted-foreground">none</span>}
                    </TableCell>
                    <TableCell>
                      <span title={f.members.join(", ")}>
                        {f.members.length} {f.members.length === 1 ? "registrar" : "registrars"}
                      </span>
                      {f.members.length > 0 && (
                        <span className="ml-2 font-mono text-xs text-muted-foreground">
                          {f.members.slice(0, 3).join(", ")}
                          {f.members.length > 3 ? ", …" : ""}
                        </span>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
    {/* Also with no family: every domain is then on the "in no family" line. */}
    <FamilyReportCard />
    </div>
  );
}
