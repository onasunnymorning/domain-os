'use client';

import { useState } from 'react';
import { AlertTriangle, CheckCircle2, Loader2, XCircle } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { signalWorkflow } from '@/lib/api/workflows';

/** The signal the import workflow waits for in phase pending_acknowledgement. */
export const ACKNOWLEDGE_REGISTRAR_READINESS = 'AcknowledgeRegistrarReadiness';

export interface QAAcknowledgement {
  rule: string;
  message: string;
  affectedCount: number;
}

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
 * The gate an escrow import stops at when QA passed but some sponsoring
 * registrars are not ready: the import provisioned them itself, or they are
 * not connected and cannot log in over EPP (ADR 0028). Importing anyway is
 * allowed, as a decision: this is where it is made. Accepting moves the
 * import on to its confirmation; declining ends it with nothing ingested.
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

  return (
    <div className="border-t pt-3 mt-3 space-y-3">
      <div className="flex items-start gap-2 rounded-md bg-warning/10 border border-warning/20 px-3 py-2">
        <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-warning" />
        <div className="space-y-1 text-xs">
          <p className="font-medium">QA passed, but some sponsoring registrars are not ready.</p>
          <p className="text-muted-foreground">
            Their domains will be imported under a registrar that cannot log in over EPP until it is onboarded.
            Nothing is ingested until you accept this and then confirm the import.
          </p>
        </div>
      </div>

      <ul className="space-y-1 text-xs">
        {findings.map((f) => (
          <li key={f.rule}>{f.message}</li>
        ))}
      </ul>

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
