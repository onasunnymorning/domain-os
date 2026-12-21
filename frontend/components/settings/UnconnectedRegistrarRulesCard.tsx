"use client";

import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import { format } from "date-fns";
import { AlertTriangle } from "lucide-react";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { EPPSectionHeader } from "@/components/epp/EPPSectionHeader";
import { eppErrorMessage } from "@/lib/hooks/useEPP";
import { useSetUnconnectedRegistrarRules, useUnconnectedRegistrarRules } from "@/lib/hooks/usePlatformSettings";
import type { PermissionState } from "@/lib/hooks/usePermission";
import {
  DEFAULT_UNCONNECTED_REGISTRAR_BOUNDS,
  UNCONNECTED_REGISTRAR_BOUNDS,
  areDefaultUnconnectedRegistrarRules,
  type UnconnectedRegistrarBounds,
  type UnconnectedRegistrarRules,
} from "@/lib/types/platform";

const nf = new Intl.NumberFormat("en-US");

/** The three bounds: what each is called, what it does, and its unit. */
export const UNCONNECTED_RULE_FIELDS: { key: keyof UnconnectedRegistrarBounds; label: string; unit: string; help: string }[] = [
  {
    key: "autoRenewDays",
    label: "Auto-renew for",
    unit: "days",
    help: "For how many days after a registrar was created on the platform its domains go on auto-renewing while it is not connected. Past that, the registrar is held. 0 holds every such registrar at once.",
  },
  {
    key: "autoRenewLimit",
    label: "Auto-renewals in all",
    unit: "renewals",
    help: "How many auto-renewals a registrar gets in all while it is not connected. At that number it is held. The count is never reset, even if the registrar is connected in between. 0 holds at once.",
  },
  {
    key: "pollQueueWarning",
    label: "Poll queue warning",
    unit: "messages",
    help: "The number of poll messages waiting at which a registrar that is not connected is reported, each day while it holds. Nothing is held or deleted: it is a warning that nobody is reading the queue.",
  },
];

const bound = (key: keyof UnconnectedRegistrarBounds, label: string) => {
  const { min, max } = UNCONNECTED_REGISTRAR_BOUNDS[key];
  const range = `${label} must be ${nf.format(min)} to ${nf.format(max)}`;
  return z.number({ message: `${label} is required` }).int(`${label} must be a whole number`).min(min, range).max(max, range);
};

export const unconnectedRulesSchema = z.object({
  autoRenewDays: bound("autoRenewDays", "The number of days"),
  autoRenewLimit: bound("autoRenewLimit", "The number of renewals"),
  pollQueueWarning: bound("pollQueueWarning", "The warning threshold"),
});

type FormValues = z.infer<typeof unconnectedRulesSchema>;

/** An emptied field is undefined, so "required" is what the user reads, not 0. */
const parseInt10 = (raw: string): number | undefined => {
  if (raw.trim() === "") return undefined;
  const n = Number(raw);
  return Number.isFinite(n) ? n : undefined;
};

const boundsOf = (r: UnconnectedRegistrarBounds): UnconnectedRegistrarBounds => ({
  autoRenewDays: r.autoRenewDays,
  autoRenewLimit: r.autoRenewLimit,
  pollQueueWarning: r.pollQueueWarning,
});

interface Props {
  /** Whether this session may change the rules (registry:policy:admin). */
  permission: PermissionState;
  /** How many registrars are held now, when known: a save releases them all. */
  heldCount?: number;
}

/**
 * The bounds within which a registrar that is not connected has its domains
 * auto-renewed, and the poll queue depth at which it is reported. Editable by
 * registry:policy:admin; shown read-only to a session known not to carry it.
 */
export function UnconnectedRegistrarRulesCard({ permission, heldCount }: Props) {
  const q = useUnconnectedRegistrarRules();
  return (
    <Card>
      <EPPSectionHeader
        title="Auto-renewal and poll queue bounds"
        description="A registrar that is provisioned or onboarding sponsors domains that nobody at the registrar can act on. Its domains go on auto-renewing, the charges accruing to it, within these bounds; the registrar's own auto-renew setting still decides whether they renew at all. Past either bound the registrar is held: its expired domains are neither renewed nor expired until it is connected or the bounds are changed."
        action={q.data ? <RulesAge rules={q.data} /> : undefined}
      />
      <CardContent>
        {q.isLoading ? (
          <Skeleton className="h-40 w-full" />
        ) : q.error || !q.data ? (
          <div className="text-sm text-destructive">{eppErrorMessage(q.error, "Could not read the rules for registrars that are not connected.")}</div>
        ) : (
          <RulesForm rules={q.data} permission={permission} heldCount={heldCount} />
        )}
      </CardContent>
    </Card>
  );
}

function RulesAge({ rules }: { rules: UnconnectedRegistrarRules }) {
  if (areDefaultUnconnectedRegistrarRules(rules)) {
    return (
      <Badge variant="secondary" title="Nobody has set these yet: the installation runs on the built-in defaults.">
        Defaults
      </Badge>
    );
  }
  const at = new Date(rules.updatedAt);
  return (
    <span className="text-xs text-muted-foreground">
      Last set {Number.isNaN(at.getTime()) ? rules.updatedAt : format(at, "d MMM yyyy, HH:mm")}
    </span>
  );
}

function RulesForm({ rules, permission, heldCount }: Props & { rules: UnconnectedRegistrarRules }) {
  const save = useSetUnconnectedRegistrarRules();
  const readOnly = permission === "missing";
  // What the warning asks about. It outlives the dialog (open says whether
  // it shows), so the text does not change while the dialog closes.
  const [pending, setPending] = useState<{ bounds: UnconnectedRegistrarBounds; was: UnconnectedRegistrarBounds; held?: number } | null>(null);
  const [open, setOpen] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);

  const form = useForm<FormValues>({
    resolver: zodResolver(unconnectedRulesSchema),
    defaultValues: boundsOf(rules),
    mode: "onSubmit",
  });

  // What was read changed (a save here or elsewhere): show it, unless the
  // user is in the middle of an edit.
  const { autoRenewDays, autoRenewLimit, pollQueueWarning } = rules;
  useEffect(() => {
    if (!form.formState.isDirty) form.reset({ autoRenewDays, autoRenewLimit, pollQueueWarning });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a new read resets the form
  }, [autoRenewDays, autoRenewLimit, pollQueueWarning]);

  const submit = form.handleSubmit((values) => {
    setRefusal(null);
    setPending({ bounds: values, was: boundsOf(rules), held: heldCount });
    setOpen(true);
  });

  const confirm = async () => {
    if (!pending) return;
    try {
      const saved = await save.mutateAsync(pending.bounds);
      form.reset(boundsOf(saved));
      toast.success("The rules were saved. Every auto-renew hold was released; the next expiry run decides each registrar again.");
    } catch (err) {
      const text = eppErrorMessage(err, "The rules could not be saved.");
      setRefusal(text);
      toast.error(text);
    } finally {
      setOpen(false);
    }
  };

  return (
    <Form {...form}>
      <form onSubmit={submit} className="space-y-6" noValidate>
        <div className="grid gap-6 md:grid-cols-3">
          {UNCONNECTED_RULE_FIELDS.map((f) => (
            <FormField
              key={f.key}
              control={form.control}
              name={f.key}
              render={({ field }) => (
                <FormItem>
                  <FormLabel>
                    {f.label} <span className="font-normal text-muted-foreground">({f.unit})</span>
                  </FormLabel>
                  <FormControl>
                    <Input
                      type="number"
                      inputMode="numeric"
                      min={UNCONNECTED_REGISTRAR_BOUNDS[f.key].min}
                      max={UNCONNECTED_REGISTRAR_BOUNDS[f.key].max}
                      step={1}
                      readOnly={readOnly}
                      value={field.value ?? ""}
                      onChange={(e) => field.onChange(parseInt10(e.target.value))}
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {f.help}{" "}
                    <span className="whitespace-nowrap">
                      Default {nf.format(DEFAULT_UNCONNECTED_REGISTRAR_BOUNDS[f.key])}; {nf.format(UNCONNECTED_REGISTRAR_BOUNDS[f.key].min)} to{" "}
                      {nf.format(UNCONNECTED_REGISTRAR_BOUNDS[f.key].max)}.
                    </span>
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          ))}
        </div>

        {refusal && (
          <div role="alert" className="rounded-md border border-destructive/50 px-4 py-3 text-sm text-destructive">
            {refusal}
          </div>
        )}

        {readOnly ? (
          <p className="text-sm text-muted-foreground">
            Changing these needs the <span className="font-mono">registry:policy:admin</span> permission, which this session does not carry.
          </p>
        ) : (
          <div className="flex flex-wrap items-center gap-3">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? "Saving…" : "Save"}
            </Button>
            {form.formState.isDirty && (
              <Button
                type="button"
                variant="ghost"
                disabled={save.isPending}
                onClick={() => {
                  form.reset(boundsOf(rules));
                  setRefusal(null);
                }}
              >
                Discard changes
              </Button>
            )}
            <p className="text-sm text-muted-foreground">
              Saving releases every auto-renew hold, even with no number changed. Needs the <span className="font-mono">registry:policy:admin</span> permission.
            </p>
          </div>
        )}
      </form>

      <AlertDialog open={open} onOpenChange={(next) => !next && !save.isPending && setOpen(false)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle className="flex items-center gap-2">
              <AlertTriangle className="h-5 w-5 text-warning" aria-hidden="true" />
              Save the rules and release every hold?
            </AlertDialogTitle>
            <AlertDialogDescription asChild>
              <div className="space-y-3 text-sm text-muted-foreground">
                <p>
                  Saving releases every auto-renew hold
                  {pending?.held === undefined
                    ? ""
                    : pending.held === 0
                      ? " (no registrar is held now)"
                      : ` (${nf.format(pending.held)} registrar${pending.held === 1 ? " is" : "s are"} held now)`}
                  , even if no number changed. The next expiry run decides each registrar again under the bounds you save: one still past a bound is held
                  again and its event raised again; one now within them has its expired domains renewed or expired.
                </p>
                {pending && (
                  <ul className="space-y-1 text-foreground">
                    {UNCONNECTED_RULE_FIELDS.map((f) => (
                      <li key={f.key}>
                        {f.label}: <span className="font-mono">{nf.format(pending.bounds[f.key])}</span> {f.unit}
                        {pending.bounds[f.key] !== pending.was[f.key] && (
                          <span className="text-muted-foreground"> (was {nf.format(pending.was[f.key])})</span>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
                {pending && (pending.bounds.autoRenewDays === 0 || pending.bounds.autoRenewLimit === 0) && (
                  <p className="text-foreground">A bound of 0 holds every registrar that is not connected on the next run.</p>
                )}
              </div>
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={save.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault();
                confirm();
              }}
              disabled={save.isPending}
            >
              {save.isPending ? "Saving…" : "Save and release holds"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Form>
  );
}
