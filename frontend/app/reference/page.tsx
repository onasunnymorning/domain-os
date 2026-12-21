"use client";

import { useState } from "react";
import { formatDistanceToNow } from "date-fns";
import { Library, Loader2, RefreshCw, Search } from "lucide-react";
import { toast } from "sonner";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { GTLDContractFacts, GTLDContractStateBadge } from "@/components/reference/GTLDContractFacts";
import { RootTLDFacts } from "@/components/reference/RootTLDFacts";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import { useDebounce } from "@/lib/hooks/useDebounce";
import { useReferenceStatus, useRefreshReference, useTLDReference } from "@/lib/hooks/useReference";
import type { ReferenceRefreshResult, ReferenceSourceStatus, TLDReference } from "@/lib/api/reference";
import { REFERENCE_SOURCES, isReferenceLookupName } from "@/lib/utils/reference";

function age(value?: string): string {
  if (!value) return "–";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? "–" : formatDistanceToNow(d, { addSuffix: true });
}

function exact(value?: string): string | undefined {
  if (!value) return undefined;
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString();
}

/** One sentence for the toast: what the refresh did, source by source. */
function describeRefresh(result: ReferenceRefreshResult): { failed: boolean; text: string } {
  const failed = result.sources.filter((s) => s.outcome === "failed");
  if (failed.length > 0) {
    const first = failed[0];
    return { failed: true, text: `${REFERENCE_SOURCES[first.source]?.file ?? first.source} could not be refreshed: ${first.error ?? "unknown error"}` };
  }
  const refreshed = result.sources.filter((s) => s.outcome === "refreshed").length;
  // A deferred source is never fetched on request, so it is not one that could have been updated.
  const considered = result.sources.filter((s) => s.outcome !== "disabled" && s.outcome !== "deferred").length;
  if (considered === 0) return { failed: false, text: "Every source is turned off for this installation; nothing was fetched." };
  if (refreshed === 0) return { failed: false, text: "Nothing newer has been published. The stored data is current." };
  return { failed: false, text: `${refreshed} of ${considered} ${considered === 1 ? "source" : "sources"} updated.` };
}

function SourceRow({ s }: { s: ReferenceSourceStatus }) {
  const meta = REFERENCE_SOURCES[s.source];
  return (
    <TableRow>
      <TableCell>
        <div className="font-medium">{meta?.label ?? s.source}</div>
        <div className="max-w-[320px] whitespace-normal text-xs text-muted-foreground">{meta?.about}</div>
      </TableCell>
      <TableCell>
        {meta ? (
          <>
            {meta.publisher} <span className="font-mono text-xs text-muted-foreground">{meta.file}</span>
          </>
        ) : (
          "–"
        )}
      </TableCell>
      <TableCell>
        {s.enabled ? <Badge variant="secondary">Fetched on schedule</Badge> : <Badge variant="outline">Turned off</Badge>}
      </TableCell>
      <TableCell title={exact(s.stored?.generatedAt)}>
        {s.stored ? age(s.stored.generatedAt) : <span className="text-muted-foreground">never fetched</span>}
      </TableCell>
      <TableCell title={exact(s.stored?.fetchedAt)}>{s.stored ? age(s.stored.fetchedAt) : "–"}</TableCell>
      <TableCell className="text-right">
        {s.stored ? s.stored.entries.toLocaleString() : "–"}
        {!!s.stored?.rejected && (
          <div className="text-xs text-warning">{s.stored.rejected.toLocaleString()} left out as invalid</div>
        )}
      </TableCell>
    </TableRow>
  );
}

function TLDLookup() {
  const [input, setInput] = useState("");
  const name = useDebounce(input.trim().toLowerCase().replace(/^\.+|\.+$/g, ""), 300);
  const lookable = isReferenceLookupName(name);
  const q = useTLDReference(name, lookable);

  return (
    <Card>
      <EPPSectionHeader
        title="Look up a TLD"
        description="What the stored sources say about a top-level domain, whether or not this registry runs it."
      />
      <CardContent className="space-y-4">
        <div className="relative max-w-xs">
          <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
          <Input
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder="amsterdam"
            aria-label="TLD name"
            className="pl-8 font-mono"
          />
        </div>
        {!name ? null : !lookable ? (
          <p className="text-sm text-muted-foreground">Enter one label, such as amsterdam or xn--3ds443g.</p>
        ) : q.isLoading ? (
          <Skeleton className="h-16 w-full max-w-md" />
        ) : q.error ? (
          <p className="text-sm text-destructive">{eppErrorMessage(q.error, "The lookup failed.")}</p>
        ) : !q.data ? null : (
          <div className="max-w-md space-y-4">
            <TLDLookupICANN data={q.data} name={name} />
            <RootTLDFacts reference={q.data} />
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function TLDLookupICANN({ data, name }: { data: TLDReference; name: string }) {
  return (
    <>
        {!data.icannGtlds ? (
          <p className="text-sm text-muted-foreground">ICANN&apos;s list has not been fetched yet, so there is nothing to look in.</p>
        ) : data.gtldContract ? (
          <div className="max-w-md space-y-2 rounded-lg border p-3">
            <div className="flex items-center gap-2">
              <span className="font-mono text-sm font-medium">.{data.gtldContract.name}</span>
              <GTLDContractStateBadge contract={data.gtldContract} />
            </div>
            <GTLDContractFacts contract={data.gtldContract} />
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">
            .{name} is not in ICANN&apos;s list of contracted gTLDs. Country-code TLDs are not listed there.
          </p>
        )}
    </>
  );
}

export default function ReferenceDataPage() {
  const q = useReferenceStatus();
  const refresh = useRefreshReference();

  const onRefresh = () => {
    refresh.mutate(undefined, {
      onSuccess: (result) => {
        const { failed, text } = describeRefresh(result);
        if (failed) toast.error(text);
        else toast.success(text);
      },
      onError: (err) => toast.error(eppErrorMessage(err, "The sources could not be refreshed.")),
    });
  };

  return (
    <DashboardLayout>
      <div className="space-y-6">
        <div className="space-y-2">
          <div className="flex items-baseline gap-3">
            <Library className="h-10 w-10 text-muted-foreground" />
            <h1 className="text-5xl font-bold tracking-tight">Reference Data</h1>
          </div>
          <p className="ml-[52px] max-w-prose text-sm text-muted-foreground">
            What ICANN and IANA publish about TLDs and their operators, kept as a read-only copy. The registry uses it to
            suggest names and operators during setup and to show what the outside world says beside its own records. It
            never acts on it: nothing is applied unless an administrator accepts it.
          </p>
        </div>

        <Card>
          <EPPSectionHeader
            title="Sources"
            description="Each source is fetched on a schedule and replaced whole when its publisher has a newer version. Fetching now needs the registry:policy:admin permission."
            action={
              <Button size="sm" onClick={onRefresh} disabled={refresh.isPending}>
                {refresh.isPending ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <RefreshCw className="mr-2 h-4 w-4" />}
                Fetch now
              </Button>
            }
          />
          <CardContent>
            {q.isLoading ? (
              <Skeleton className="h-24 w-full" />
            ) : q.error ? (
              <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read the reference sources.")}</div>
            ) : (
              <div className="overflow-x-auto rounded-md border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Source</TableHead>
                      <TableHead>Published by</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead>Published</TableHead>
                      <TableHead>Last checked</TableHead>
                      <TableHead className="text-right">Entries</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(q.data ?? []).map((s) => (
                      <SourceRow key={s.source} s={s} />
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </CardContent>
        </Card>

        <TLDLookup />
      </div>
    </DashboardLayout>
  );
}
