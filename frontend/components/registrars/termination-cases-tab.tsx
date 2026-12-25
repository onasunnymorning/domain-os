"use client";

import { useState } from "react";
import Link from "next/link";
import { ExternalLink } from "lucide-react";
import { toast } from "sonner";
import {
  DataRefusal,
  EditorialTable,
  FilterBar,
  InlineSelect,
  Pinned,
  type EditorialColumn,
  type InlineOption,
} from "@/components/editorial";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import { useSetTerminationDestination, useTerminationCases } from "@/lib/hooks/useRegistrars";
import type { RegistrarTerminationCase } from "@/lib/types/registrar";
import { cn } from "@/lib/utils";
import { DotText, dash, rowLink, textAction } from "@/components/editorial/listParts";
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

const SHOW_OPTIONS: InlineOption<string>[] = [
  { value: "open", label: "Open cases" },
  { value: "all", label: "All cases" },
];

/**
 * The termination cases (ADR 0028, decision 8): registrars whose accreditation
 * IANA lists as terminated, and where their gTLD domains are to land. Drawn
 * like the system registrars beside it.
 */
export function TerminationCasesTab() {
  const [show, setShow] = useState("open");
  const all = show === "all";
  const q = useTerminationCases(all);
  const [editing, setEditing] = useState<RegistrarTerminationCase | null>(null);
  const cases = q.data ?? [];

  const columns: EditorialColumn<RegistrarTerminationCase>[] = [
    {
      id: "registrar",
      header: "Terminated registrar",
      cell: (c) => (
        <span className="flex flex-col gap-0.5">
          <Link
            href={`/registrars/${encodeURIComponent(c.ClID)}`}
            className="self-start rounded-sm font-headline text-title-md text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {c.RegistrarName || c.ClID}
          </Link>
          <span className="flex flex-wrap items-baseline gap-x-2 font-mono text-xs text-muted-foreground">
            <span>{c.ClID}</span>
            <span aria-hidden="true" className="text-muted-foreground/50">
              ·
            </span>
            <span>IANA {c.GurID}</span>
          </span>
        </span>
      ),
    },
    {
      id: "opened",
      header: "Opened",
      className: "whitespace-nowrap",
      cell: (c) => (
        <span className="flex flex-col gap-0.5">
          <span>{formatDate(c.OpenedAt)}</span>
          {c.ClosedAt && <span className="text-xs text-muted-foreground">Closed {formatDate(c.ClosedAt)}</span>}
        </span>
      ),
    },
    {
      id: "domains",
      header: "gTLD domains when opened",
      cell: (c) =>
        c.Domains.length === 0 ? (
          <span className="text-muted-foreground">None</span>
        ) : (
          <span className="flex flex-col gap-0.5">
            <span className="font-mono text-[15px] tabular-nums text-foreground">{totalDomains(c).toLocaleString()}</span>
            <span className="font-mono text-xs text-muted-foreground">
              {c.Domains.map((d) => `.${d.TLD} ${d.Domains.toLocaleString()}`).join(" · ")}
            </span>
          </span>
        ),
    },
    {
      id: "destination",
      header: "Destination",
      cell: (c) =>
        (c.Destinations ?? []).length === 0 ? (
          c.ClosedAt ? (
            dash
          ) : (
            <DotText tone="warning">Awaiting destination</DotText>
          )
        ) : (
          <span className="flex flex-col gap-1">
            {c.Destinations.map((d) => (
              <span key={d.GurID}>
                <Link href={`/registrars/${encodeURIComponent(d.ClID)}`} className={rowLink}>
                  {d.RegistrarName || d.ClID}
                </Link>
                <span className="text-xs text-muted-foreground">
                  {" "}
                  IANA {d.GurID}
                  {c.Destinations.length > 1 && ` · ${d.TLDs.map((t) => `.${t}`).join(", ")}`}
                </span>
              </span>
            ))}
            <span className="text-xs text-muted-foreground">
              Recorded {formatDate(c.DestinationSetAt)}
              {c.DestinationSetBy && ` by ${c.DestinationSetBy}`}
              {!c.ClosedAt && " · not moved yet"}
            </span>
          </span>
        ),
    },
    {
      id: "action",
      header: "Action",
      className: "whitespace-nowrap",
      cell: (c) =>
        c.ClosedAt ? null : (
          <button type="button" onClick={() => setEditing(c)} className={cn(textAction, "text-primary underline-offset-4 hover:underline")}>
            {(c.Destinations ?? []).length === 0 ? "Record destination" : "Change destination"}
          </button>
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      <Pinned order={1}>
        <FilterBar label="Filter termination cases" className="pl-5">
          <InlineSelect label="Cases shown" prefix="Show:" value={show} options={SHOW_OPTIONS} onChange={setShow} />
          <a
            href={ICANN_BULK_TRANSFERS_URL}
            target="_blank"
            rel="noopener noreferrer"
            title="Where ICANN names the gaining registrar, sometimes a different one for different TLDs"
            className={cn(textAction, "ml-auto gap-1.5 text-muted-foreground")}
          >
            ICANN bulk transfers
            <ExternalLink aria-hidden="true" className="size-3.5" />
          </a>
        </FilterBar>
      </Pinned>

      {q.error ? (
        <DataRefusal
          what="The termination cases"
          reason={eppErrorMessage(q.error, "Could not read the termination cases.")}
          onRetry={() => void q.refetch()}
        />
      ) : (
        <EditorialTable
          caption="Termination cases"
          pinnedHeader
          columns={columns}
          rows={cases}
          rowKey={(c) => String(c.ID)}
          loading={q.isLoading}
          empty={
            all
              ? "No termination cases."
              : "No open termination cases: no registrar on the platform is listed by IANA as terminated with domains still to land."
          }
        />
      )}

      <div className="flex max-w-prose flex-col gap-2 text-sm text-muted-foreground">
        <p>
          A case opens when IANA lists a registrar&apos;s accreditation as terminated. It locks nothing and moves nothing: it tracks the
          termination until the registrar&apos;s gTLD domains have landed with a gaining registrar, which ICANN names on its bulk
          transfers page.
        </p>
        <p>
          Recording the destination here does not move the domains. It records the decision and raises an event; the transfer itself is a
          separate, approved step. The terminated registrar can still transact until an operator changes its status.
        </p>
      </div>

      {editing && <DestinationDialog key={editing.ID} termination={editing} onClose={() => setEditing(null)} />}
    </div>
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
