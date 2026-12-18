"use client";

import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";
import { format } from "date-fns";
import type { EPPCredentialLifecycle } from "@/lib/types/epp";

/**
 * One badge, one colour per state, the same for passwords, certificates and
 * networks. Certificates add "Expired" and "Not yet valid" from their dates.
 */
export function CredentialStateBadge({
  credential,
  notBefore,
  notAfter,
  className,
}: {
  credential: Pick<EPPCredentialLifecycle, "state" | "retire_at" | "retire_kind">;
  notBefore?: string;
  notAfter?: string;
  className?: string;
}) {
  const now = Date.now();
  const retired = credential.state === "retired";

  let label: string;
  let classes: string;
  if (retired) {
    label = credential.retire_kind === "compromise" ? "Revoked" : "Retired";
    classes = "bg-muted text-muted-foreground border-transparent";
  } else if (notAfter && new Date(notAfter).getTime() <= now) {
    label = "Expired";
    classes = "bg-destructive/10 text-destructive border-transparent";
  } else if (notBefore && new Date(notBefore).getTime() > now) {
    label = "Not yet valid";
    classes = "bg-info/10 text-info border-transparent";
  } else if (credential.state === "retiring") {
    label = credential.retire_at ? `Retiring until ${format(new Date(credential.retire_at), "MMM d, HH:mm")}` : "Retiring";
    classes = "bg-warning/10 text-warning border-transparent";
  } else {
    label = "Active";
    classes = "bg-success/10 text-success border-transparent";
  }

  return (
    <Badge variant="outline" className={cn("whitespace-nowrap", classes, className)}>
      {label}
    </Badge>
  );
}
