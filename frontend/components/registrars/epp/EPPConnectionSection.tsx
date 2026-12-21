"use client";

import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { useSetRegistrarConnection } from "@/lib/hooks/useRegistrars";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import type { RegistrarConnection } from "@/lib/types/registrar";
import { CONNECTION_MEANING, RegistrarConnectionBadge } from "../RegistrarConnectionBadge";

/** The moves an operator makes from each state, the usual next one first. */
export const CONNECTION_MOVES: Record<RegistrarConnection, { to: RegistrarConnection; label: string }[]> = {
  provisioned: [{ to: "onboarding", label: "Start onboarding" }],
  onboarding: [
    { to: "connected", label: "Mark connected" },
    { to: "provisioned", label: "Back to provisioned" },
  ],
  connected: [{ to: "onboarding", label: "Back to onboarding" }],
};

const DONE: Record<RegistrarConnection, string> = {
  provisioned: "is provisioned again: a sponsor of record only.",
  onboarding: "is onboarding. Its logins are refused until it is connected.",
  connected: "is connected. Its logins are accepted from now on.",
};

/**
 * Whether the registrar's logins are accepted at all. Logins, networks and
 * certificates can be set up in any state; they work once it is connected.
 */
export function EPPConnectionSection({ clid, connection }: { clid: string; connection: RegistrarConnection }) {
  const set = useSetRegistrarConnection();

  const move = async (to: RegistrarConnection) => {
    try {
      await set.mutateAsync({ clid, connection: to });
      toast.success(`${clid} ${DONE[to]}`);
    } catch (err) {
      toast.error(eppErrorMessage(err, "Could not change the connection state"));
    }
  };

  return (
    <Card id="epp-connection">
      <EPPSectionHeader
        title="Connection"
        description="A registrar logs in over EPP only once it is connected. Until then its logins, networks and certificates can be prepared, and every login is refused. Taking a registrar out of connected refuses its next login; it does not end the sessions it has open."
        action={
          <div className="flex flex-wrap gap-2">
            {CONNECTION_MOVES[connection].map((m, i) => (
              <Button
                key={m.to}
                size="sm"
                variant={i === 0 ? "default" : "outline"}
                disabled={set.isPending}
                onClick={() => move(m.to)}
              >
                {m.label}
              </Button>
            ))}
          </div>
        }
      />
      <CardContent className="flex flex-wrap items-center gap-3 text-sm">
        <RegistrarConnectionBadge connection={connection} />
        <span className="text-muted-foreground">{CONNECTION_MEANING[connection]}</span>
      </CardContent>
    </Card>
  );
}
