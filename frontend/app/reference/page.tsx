"use client";

import { useRef, useState } from "react";
import Link from "next/link";
import { formatDistanceToNow } from "date-fns";
import { ExternalLink, Library, Loader2, RefreshCw, Search, Upload } from "lucide-react";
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
import { GTLDApplicationsFacts } from "@/components/reference/GTLDApplicationsFacts";
import { PublicSuffixFacts } from "@/components/reference/PublicSuffixFacts";
import { RootTLDFacts } from "@/components/reference/RootTLDFacts";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import { useDebounce } from "@/lib/hooks/useDebounce";
import {
  useReferenceStatus,
  useRefreshReference,
  useTLDReference,
  useUploadGTLDApplications,
} from "@/lib/hooks/useReference";
import type {
  ReferenceRefreshResult,
  ReferenceSourceStatus,
  ReferenceUploadResult,
  TLDReference,
} from "@/lib/api/reference";
import {
  GTLD_APPLICATIONS_MAX_BYTES,
  GTLD_APPLICATIONS_PAGE,
  GTLD_APPLICATIONS_SOURCE,
  PUBLIC_SUFFIX_LIST_LABEL,
  REFERENCE_DAILY_SOURCES,
  REFERENCE_SOURCES,
  canLookUpReference,
  uploadedFileName,
} from "@/lib/utils/reference";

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
  // A deferred source is never fetched on request, an uploaded one is never fetched at all, and a skipped one was
  // left alone because it was already asked for today: none is one that could have been updated.
  const considered = result.sources.filter(
    (s) => s.outcome !== "disabled" && s.outcome !== "deferred" && s.outcome !== "uploaded" && s.outcome !== "skipped",
  ).length;
  // Said plainly: the list was not asked, so "nothing newer" would claim more than is known.
  // A request that failed today is not repeated either, and the source says so in its error.
  const skipped = result.sources
    .filter((s) => REFERENCE_DAILY_SOURCES.has(s.source) && s.outcome === "skipped")
    .map((s) => {
      const label = REFERENCE_SOURCES[s.source]?.label ?? s.source;
      return s.error
        ? ` The ${label} was asked for earlier today and that request failed; it is asked at most once a day, so it will be asked again tomorrow.`
        : ` The ${label} was already asked for today, so it was not asked again.`;
    })
    .join("");
  if (considered === 0) {
    return {
      failed: false,
      text: skipped ? `Nothing was fetched.${skipped}` : "Every source is turned off for this installation; nothing was fetched.",
    };
  }
  if (refreshed === 0) return { failed: false, text: `Nothing newer has been published. The stored data is current.${skipped}` };
  return { failed: false, text: `${refreshed} of ${considered} ${considered === 1 ? "source" : "sources"} updated.${skipped}` };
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
        {s.uploaded ? (
          <Badge variant="secondary">Uploaded by an administrator</Badge>
        ) : s.enabled ? (
          <Badge variant="secondary">
            {REFERENCE_DAILY_SOURCES.has(s.source) ? "Fetched at most once a day" : "Fetched on schedule"}
          </Badge>
        ) : (
          <Badge variant="outline">Turned off</Badge>
        )}
      </TableCell>
      {s.uploaded ? (
        // An upload has one time. ICANN's export does not say when it was generated.
        <>
          <TableCell>
            {s.stored ? "–" : <span className="text-muted-foreground">never uploaded</span>}
          </TableCell>
          <TableCell title={exact(s.stored?.fetchedAt)}>{s.stored ? `uploaded ${age(s.stored.fetchedAt)}` : "–"}</TableCell>
        </>
      ) : (
        <>
          <TableCell title={exact(s.stored?.generatedAt)}>
            {s.stored ? age(s.stored.generatedAt) : <span className="text-muted-foreground">never fetched</span>}
          </TableCell>
          <TableCell title={exact(s.stored?.fetchedAt)}>{s.stored ? age(s.stored.fetchedAt) : "–"}</TableCell>
        </>
      )}
      <TableCell className="text-right">
        {s.stored ? s.stored.entries.toLocaleString() : "–"}
        {!!s.stored?.rejected && (
          <div className="text-xs text-warning">{s.stored.rejected.toLocaleString()} left out as invalid</div>
        )}
      </TableCell>
    </TableRow>
  );
}

/**
 * The one source that is uploaded: ICANN's 2026 round applications. The
 * administrator downloads the CSV from ICANN's page and hands it over here;
 * the registry never asks ICANN's site for it.
 */
function GTLDApplicationsUpload({ status }: { status?: ReferenceSourceStatus }) {
  const upload = useUploadGTLDApplications();
  const fileRef = useRef<HTMLInputElement>(null);
  const [result, setResult] = useState<ReferenceUploadResult | null>(null);
  const stored = status?.stored ?? null;
  const file = uploadedFileName(stored?.url);

  const onFile = (chosen?: File) => {
    // The same file can be chosen again after a failed upload.
    if (fileRef.current) fileRef.current.value = "";
    if (!chosen) return;
    if (chosen.size > GTLD_APPLICATIONS_MAX_BYTES) {
      toast.error("That file is larger than 8 MB, which is more than ICANN's export has ever been. Nothing was uploaded.");
      return;
    }
    setResult(null);
    upload.mutate(chosen, {
      onSuccess: (r) => {
        setResult(r);
        const left = r.rejected > 0 ? ` ${r.rejected.toLocaleString()} ${r.rejected === 1 ? "row was" : "rows were"} left out as invalid.` : "";
        toast.success(`${r.stored.toLocaleString()} applications stored.${left}`);
      },
      onError: (err) => toast.error(eppErrorMessage(err, "The file could not be uploaded. What was stored is unchanged.")),
    });
  };

  return (
    <Card>
      <EPPSectionHeader
        title="2026 round applications"
        description="ICANN's site offers these as a CSV download only and does not allow programs to fetch them, so an administrator downloads the file and uploads it here. Uploading needs the registry:policy:admin permission."
        action={
          <>
            <input
              ref={fileRef}
              type="file"
              accept=".csv,text/csv"
              className="hidden"
              aria-label="Applications CSV file"
              onChange={(e) => onFile(e.target.files?.[0])}
            />
            <Button size="sm" onClick={() => fileRef.current?.click()} disabled={upload.isPending}>
              {upload.isPending ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <Upload className="mr-2 h-4 w-4" />}
              Upload CSV
            </Button>
          </>
        }
      />
      <CardContent className="space-y-3 text-sm">
        <p title={exact(stored?.fetchedAt)}>
          {stored ? (
            <>
              {stored.entries.toLocaleString()} applications stored, uploaded {age(stored.fetchedAt)}
              {file && (
                <>
                  {" "}
                  from <span className="font-mono text-xs">{file}</span>
                </>
              )}
              .
            </>
          ) : (
            <span className="text-muted-foreground">Not uploaded yet. Until it is, no applicant is suggested anywhere.</span>
          )}
        </p>
        <p className="text-muted-foreground">
          Get the file with the Download CSV button on{" "}
          <a
            href={GTLD_APPLICATIONS_PAGE}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-primary hover:underline"
          >
            ICANN&apos;s applications page
            <ExternalLink className="h-3 w-3" />
          </a>
          . An upload replaces the whole stored set, and its age is the time of the upload.
        </p>
        {result && result.rejected > 0 && (
          <div className="rounded-md border border-warning/30 bg-warning/5 px-3 py-2 text-xs">
            <p className="text-foreground/80">
              {result.rejected.toLocaleString()} {result.rejected === 1 ? "row" : "rows"} of the last upload{" "}
              {result.rejected === 1 ? "was" : "were"} left out as invalid
              {result.rejected > (result.problems ?? []).length ? `. The first ${(result.problems ?? []).length}:` : ":"}
            </p>
            <ul className="mt-1 list-disc space-y-0.5 pl-4 text-muted-foreground">
              {(result.problems ?? []).map((problem) => (
                <li key={problem}>{problem}</li>
              ))}
            </ul>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function TLDLookup() {
  const [input, setInput] = useState("");
  const name = useDebounce(input.trim().toLowerCase().replace(/^\.+|\.+$/g, ""), 300);
  const lookable = canLookUpReference(name);
  const below = name.includes(".");
  const q = useTLDReference(name, lookable);

  return (
    <Card>
      <EPPSectionHeader
        title="Look up a TLD"
        description="What the stored sources say about a top-level domain, whether or not this registry runs it. For a zone below one, such as co.uk, only the Public Suffix List (community list) has an answer."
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
          <p className="text-sm text-muted-foreground">Enter a name such as amsterdam, xn--3ds443g or co.uk.</p>
        ) : q.isLoading ? (
          <Skeleton className="h-16 w-full max-w-md" />
        ) : q.error ? (
          <p className="text-sm text-destructive">{eppErrorMessage(q.error, "The lookup failed.")}</p>
        ) : !q.data ? null : (
          <div className="max-w-md space-y-4">
            {below ? (
              <p className="text-sm text-muted-foreground">
                .{name} is a zone below a top-level domain. ICANN&apos;s and IANA&apos;s lists cover top-level domains only.
              </p>
            ) : (
              <>
                <TLDLookupICANN data={q.data} name={name} />
                <RootTLDFacts reference={q.data} />
                {q.data.icannGtldApplications !== undefined && (
                  <div className="space-y-2.5 border-t pt-4">
                    <h3 className="text-xs font-medium text-foreground">2026 round applications</h3>
                    <GTLDApplicationsFacts reference={q.data} />
                  </div>
                )}
              </>
            )}
            {q.data.publicSuffixList !== undefined && (
              <div className="space-y-2.5 border-t pt-4">
                <h3 className="text-xs font-medium text-foreground">{PUBLIC_SUFFIX_LIST_LABEL}</h3>
                <PublicSuffixFacts reference={q.data} />
              </div>
            )}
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
            What ICANN and IANA publish about TLDs and their operators, and what the Public Suffix List, a community list
            kept by volunteers, says of the zones below them, kept as a read-only copy. The registry uses it to
            suggest names and operators during setup and to show what the outside world says beside its own records. It
            never acts on it: nothing is applied unless an administrator accepts it.
          </p>
        </div>

        <Card>
          <EPPSectionHeader
            title="Sources"
            description="Each source is fetched on a schedule and replaced whole when its publisher has a newer version, except the 2026 round applications, which are uploaded below. The Public Suffix List is asked for at most once a day. Fetching now needs the registry:policy:admin permission."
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

        {(q.data ?? []).some((s) => s.source === GTLD_APPLICATIONS_SOURCE) && (
          <GTLDApplicationsUpload status={(q.data ?? []).find((s) => s.source === GTLD_APPLICATIONS_SOURCE)} />
        )}

        <TLDLookup />

        <Card>
          <EPPSectionHeader
            title="Registry reports"
            description="ICANN's monthly per-registrar transactions report and registry functions activity report for the TLDs that are followed, kept as versioned files with their original bytes. Needs the registry:policy:admin permission."
            action={
              <Button size="sm" variant="outline" asChild>
                <Link href="/reference/registry-reports">Stored reports</Link>
              </Button>
            }
          />
        </Card>
      </div>
    </DashboardLayout>
  );
}
