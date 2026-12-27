'use client';

import { useState } from 'react';
import { AlertTriangle, CheckCircle2, Loader2, XCircle } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { signalWorkflow } from '@/lib/api/workflows';

/** The signal the import workflow waits for in phase pending_acknowledgement. */
export const ACKNOWLEDGE_REGISTRAR_READINESS = 'AcknowledgeRegistrarReadiness';

/** A host name the import staged under another name than the deposit gives it. */
export interface HostNameRepair {
  nameInDeposit: string;
  stagedAs: string;
  invisibleCharacters?: string[];
  links?: number;
  mergedIntoExistingHost?: boolean;
}

/** A contact the import filed under another registrar than the deposit gives it. */
export interface RefiledContact {
  registrarInDeposit: string;
  registrarName?: string;
  contact: string;
  filedUnder: string;
  domains?: number;
}

export interface QAAcknowledgement {
  rule: string;
  message: string;
  affectedCount: number;
  /** The things being accepted one by one: host name repairs, or refiled contacts. */
  items?: (HostNameRepair | RefiledContact)[];
  /** How many more the QA report lists than `items` carries. */
  itemsNotShown?: number;
}

/** The findings that are about registrars not being ready (ADR 0028). */
const REGISTRAR_RULES = new Set(['registrars_provisioned_by_import', 'sponsors_not_connected']);
const HOST_NAMES_REPAIRED = 'host_names_repaired';
const CONTACTS_REFILED = 'contacts_refiled_to_sponsor';

export interface ProvisionedRegistrar {
  escrowId: string;
  name: string;
  gurid: number;
  clid: string;
  domainCount: number;
}

interface Props {
  workflowId: string;
  findings: QAAcknowledgement[];
  provisioned: ProvisionedRegistrar[];
}

/**
 * The gate an escrow import stops at when QA passed with findings somebody
 * has to accept. Most are about sponsoring registrars that are not ready:
 * the import provisioned them itself, or they are not connected and cannot
 * log in over EPP (ADR 0028). Others are changes the import made to the
 * deposit's data, such as a host name staged without an invisible character
 * or a contact filed under the registrar whose domain uses it: those are
 * listed here item by item, because accepting is accepting each.
 * Importing anyway is allowed, as a decision: this is where it is made.
 * Accepting moves the import on to its confirmation; declining ends it with
 * nothing ingested.
 */
export function RegistrarReadinessAcknowledgement({ workflowId, findings, provisioned }: Props) {
  const [sending, setSending] = useState<'accept' | 'decline' | null>(null);
  const [sent, setSent] = useState(false);

  const send = async (accept: boolean) => {
    setSending(accept ? 'accept' : 'decline');
    try {
      await signalWorkflow(workflowId, ACKNOWLEDGE_REGISTRAR_READINESS, accept);
      setSent(true);
      toast.success(accept ? 'Acknowledged: the import can now be confirmed' : 'Import declined', {
        description: `Signal sent to ${workflowId}`,
      });
    } catch (err: any) {
      const msg =
        err?.response?.data?.error || err?.response?.data?.message || err?.message || 'Failed to send signal';
      toast.error('Signal failed', { description: msg });
    } finally {
      setSending(null);
    }
  };

  const aboutRegistrars = findings.some((f) => REGISTRAR_RULES.has(f.rule));
  const onlyRegistrars = findings.length > 0 && findings.every((f) => REGISTRAR_RULES.has(f.rule));
  const repaired = findings.find((f) => f.rule === HOST_NAMES_REPAIRED);
  const repairs = (repaired?.items ?? []) as HostNameRepair[];
  const repairsNotShown = repaired?.itemsNotShown ?? 0;
  const refiled = findings.find((f) => f.rule === CONTACTS_REFILED);
  const refiledContacts = (refiled?.items ?? []) as RefiledContact[];
  const refiledNotShown = refiled?.itemsNotShown ?? 0;

  return (
    <div className="border-t pt-3 mt-3 space-y-3">
      <div className="flex items-start gap-2 rounded-md bg-warning/10 border border-warning/20 px-3 py-2">
        <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-warning" />
        <div className="space-y-1 text-xs">
          <p className="font-medium">
            {onlyRegistrars
              ? 'QA passed, but some sponsoring registrars are not ready.'
              : 'QA passed, with findings you have to accept.'}
          </p>
          <p className="text-muted-foreground">
            {aboutRegistrars &&
              'Domains of a registrar that is not ready are imported under a registrar that cannot log in over EPP until it is onboarded. '}
            Nothing is ingested until you accept this and then confirm the import.
          </p>
        </div>
      </div>

      <ul className="space-y-1 text-xs">
        {findings.map((f) => (
          <li key={f.rule}>{f.message}</li>
        ))}
      </ul>

      {repairs.length > 0 && (
        <div className="overflow-hidden rounded-lg border">
          <table className="w-full text-xs">
            <thead>
              <tr className="bg-muted/50 text-muted-foreground">
                <th className="px-2 py-1.5 text-left font-medium">Host name in the deposit</th>
                <th className="px-2 py-1.5 text-left font-medium">Imported as</th>
                <th className="px-2 py-1.5 text-left font-medium">Removed</th>
                <th className="px-2 py-1.5 text-right font-medium">Links</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {repairs.map((r) => (
                <tr key={r.nameInDeposit}>
                  <td className="px-2 py-1.5 font-mono break-all">{r.nameInDeposit}</td>
                  <td className="px-2 py-1.5 font-mono break-all">
                    {r.stagedAs}
                    {r.mergedIntoExistingHost && (
                      <span className="block font-sans text-[10px] text-muted-foreground">
                        the deposit also has this host; the links moved to it
                      </span>
                    )}
                  </td>
                  <td className="px-2 py-1.5 font-mono">{(r.invisibleCharacters ?? []).join(' ')}</td>
                  <td className="px-2 py-1.5 text-right tabular-nums">{(r.links ?? 0).toLocaleString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {repairsNotShown > 0 && (
            <p className="border-t px-2 py-1.5 text-[10px] text-muted-foreground">
              {repairsNotShown.toLocaleString()} more are listed in the QA report under {HOST_NAMES_REPAIRED}.
            </p>
          )}
        </div>
      )}

      {refiledContacts.length > 0 && (
        <div className="overflow-hidden rounded-lg border">
          <table className="w-full text-xs">
            <thead>
              <tr className="bg-muted/50 text-muted-foreground">
                <th className="px-2 py-1.5 text-left font-medium">Contact</th>
                <th className="px-2 py-1.5 text-left font-medium">Registrar in the deposit</th>
                <th className="px-2 py-1.5 text-left font-medium">Filed under</th>
                <th className="px-2 py-1.5 text-right font-medium">Registrant of</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {refiledContacts.map((c) => (
                <tr key={c.contact}>
                  <td className="px-2 py-1.5 font-mono break-all">{c.contact}</td>
                  <td className="px-2 py-1.5">
                    {c.registrarName || c.registrarInDeposit}
                    {c.registrarName && (
                      <span className="block font-mono text-[10px] text-muted-foreground">{c.registrarInDeposit}</span>
                    )}
                  </td>
                  <td className="px-2 py-1.5 font-mono break-all">{c.filedUnder}</td>
                  <td className="px-2 py-1.5 text-right tabular-nums">
                    {(c.domains ?? 0).toLocaleString()} {(c.domains ?? 0) === 1 ? 'domain' : 'domains'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {refiledNotShown > 0 && (
            <p className="border-t px-2 py-1.5 text-[10px] text-muted-foreground">
              {refiledNotShown.toLocaleString()} more are listed in the QA report under {CONTACTS_REFILED}.
            </p>
          )}
        </div>
      )}

      {provisioned.length > 0 && (
        <div className="overflow-hidden rounded-lg border">
          <table className="w-full text-xs">
            <thead className="bg-muted/40 text-muted-foreground">
              <tr>
                <th className="px-2 py-1.5 text-left font-medium">Provisioned by this import</th>
                <th className="px-2 py-1.5 text-left font-medium">Name in the deposit</th>
                <th className="px-2 py-1.5 text-right font-medium">IANA ID</th>
                <th className="px-2 py-1.5 text-right font-medium">Domains</th>
              </tr>
            </thead>
            <tbody>
              {provisioned.map((r) => (
                <tr key={r.clid} className="border-t">
                  <td className="px-2 py-1.5 font-mono">{r.clid}</td>
                  <td className="px-2 py-1.5">{r.name}</td>
                  <td className="px-2 py-1.5 text-right tabular-nums">{r.gurid}</td>
                  <td className="px-2 py-1.5 text-right tabular-nums">{r.domainCount.toLocaleString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <div className="flex items-center gap-2">
        <Button size="sm" disabled={sent || sending !== null} onClick={() => send(true)} className="gap-1.5">
          {sending === 'accept' ? <Loader2 className="size-3 animate-spin" /> : <CheckCircle2 className="size-3" />}
          Accept and continue
        </Button>
        <Button
          size="sm"
          variant="destructive"
          disabled={sent || sending !== null}
          onClick={() => send(false)}
          className="gap-1.5"
        >
          {sending === 'decline' ? <Loader2 className="size-3 animate-spin" /> : <XCircle className="size-3" />}
          Decline import
        </Button>
        {sent && <span className="text-muted-foreground text-xs">Signal sent</span>}
      </div>
    </div>
  );
}
