import { Badge } from "@/components/ui/badge";
import type { RegistrarConnection } from "@/lib/types/registrar";

/** What each connection state means, in the words an operator reads. */
export const CONNECTION_MEANING: Record<RegistrarConnection, string> = {
  provisioned: "A sponsor of record only. Nobody at the registrar has been given access.",
  onboarding: "Being set up. Its logins are refused until it is connected.",
  connected: "Onboarding is complete. Its logins are accepted over EPP.",
};

const LABEL: Record<RegistrarConnection, string> = {
  provisioned: "Provisioned",
  onboarding: "Onboarding",
  connected: "Connected",
};

/**
 * A registrar's connection state. A server that predates the state sends
 * none, and nothing is shown for it.
 */
export function RegistrarConnectionBadge({ connection }: { connection?: RegistrarConnection }) {
  if (!connection) {
    return <span className="text-muted-foreground text-xs">-</span>;
  }
  const variant = connection === "connected" ? "default" : connection === "onboarding" ? "secondary" : "outline";
  return (
    <Badge variant={variant} title={CONNECTION_MEANING[connection]}>
      {LABEL[connection]}
    </Badge>
  );
}

/**
 * The same state as plain text, for a borderless directory: a connected
 * registrar reads at full strength, one still to connect is muted.
 */
export function RegistrarConnectionText({ connection }: { connection?: RegistrarConnection }) {
  if (!connection) {
    return <span className="text-muted-foreground">—</span>;
  }
  return (
    <span
      title={CONNECTION_MEANING[connection]}
      className={connection === "connected" ? "text-foreground" : "text-muted-foreground"}
    >
      {LABEL[connection]}
    </span>
  );
}
