"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { ArrowLeft, UserPlus } from "lucide-react";
import { toast } from "sonner";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { useIANARegistrar, useProvisionRegistrar } from "@/lib/hooks/useRegistrars";
import { IANARegistrarStatus } from "@/lib/types/registrar";
import { FieldSuggestion, LookupCard } from "@/components/registrars/OnboardSuggestions";
import {
  LOOKUP_NO_RESULT_YET, lookupRunNote, onboardFormErrors, onboardFormWith, onboardRequest, suggestedField, type OnboardForm,
} from "@/components/registrars/onboardForm";
import { usePermission } from "@/lib/hooks/usePermission";
import { useRegistrarLookupRun, useRegistrarSuggestion, useRequestRegistrarLookup } from "@/lib/hooks/useReference";
import { referenceErrorMessage } from "@/lib/utils/reference";

// How often the suggestion is read again while a lookup is under way, and
// for how long: a lookup asks three services a second apart.
const LOOKUP_POLL_MS = 2000;
const LOOKUP_WAIT_MS = 45000;

export default function OnboardRegistrarPage() {
  const params = useParams();
  const router = useRouter();
  const gurID = Number(params?.gurid);
  const valid = Number.isInteger(gurID) && gurID > 0;
  const entry = useIANARegistrar(gurID, valid);
  const provision = useProvisionRegistrar();
  // What the administrator typed or picked. A field not in here shows the
  // value the suggestion proposes, so a lookup that finishes while the page
  // is open fills the fields they have not touched and no others.
  const [edits, setEdits] = useState<Partial<OnboardForm>>({});
  const [submitted, setSubmitted] = useState(false);
  // The lookup asked for from this page: the time of the lookup that was
  // stored when it was asked for (null when there was none) and the run that
  // makes it, until a newer lookup is stored, the run ends without storing
  // one, or the wait runs out.
  const [awaiting, setAwaiting] = useState<{ since: string | null; workflowId: string | null } | null>(null);
  const [note, setNote] = useState<string | undefined>(undefined);
  const reserved = entry.data?.Status === IANARegistrarStatus.Reserved;
  const canLookUp = usePermission("registry:policy:admin") !== "missing";
  const suggestion = useRegistrarSuggestion(gurID, valid && !reserved, awaiting ? LOOKUP_POLL_MS : false);
  const requestLookup = useRequestRegistrarLookup(gurID);
  const lookedUpAt = suggestion.data?.reference.lookup?.lookedUpAt ?? null;
  const waiting = requestLookup.isPending || (!!awaiting && awaiting.since === lookedUpAt);
  const run = useRegistrarLookupRun(awaiting?.workflowId ?? null, LOOKUP_POLL_MS);
  // Set when the run has ended without storing a lookup: there is nothing
  // more to wait for, and the administrator is told why.
  const runNote = awaiting ? lookupRunNote(run.data?.status, run.data?.result?.outcome) : undefined;

  useEffect(() => {
    if (!awaiting) return;
    const timer = setTimeout(() => {
      setAwaiting(null);
      setNote(LOOKUP_NO_RESULT_YET);
    }, LOOKUP_WAIT_MS);
    return () => clearTimeout(timer);
  }, [awaiting]);
  useEffect(() => {
    if (!awaiting || !runNote) return;
    setAwaiting(null);
    setNote(runNote);
  }, [awaiting, runNote]);
  useEffect(() => {
    // The lookup asked for is stored: stop reading the suggestion again.
    if (awaiting && awaiting.since !== lookedUpAt) setAwaiting(null);
  }, [awaiting, lookedUpAt]);

  const form = onboardFormWith(edits, suggestion.data);
  const errors = onboardFormErrors(form);
  const set = (key: keyof OnboardForm, value: string) => setEdits((prev) => ({ ...prev, [key]: value }));

  const lookUp = async (force: boolean) => {
    setNote(undefined);
    try {
      const result = await requestLookup.mutateAsync(force);
      if (result.outcome === "started" || result.outcome === "running") {
        setAwaiting({ since: lookedUpAt, workflowId: result.run?.workflowId ?? null });
      } else if (result.outcome === "skipped") {
        toast.info("This registrar was looked up within the last hour. What was found then is shown.");
      } else {
        toast.info("This installation makes no registrar lookups.");
      }
    } catch (err) {
      toast.error(referenceErrorMessage(err, "Could not start the lookup"));
    }
  };

  const field = (key: keyof OnboardForm) => ({
    id: `onboard-${key}`,
    value: form[key],
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => set(key, e.target.value),
    "aria-invalid": submitted && !!errors[key],
  });
  const problem = (key: keyof OnboardForm) =>
    submitted && errors[key] ? <p className="text-sm text-destructive">{errors[key]}</p> : null;
  const suggested = (key: keyof OnboardForm) => (
    <FieldSuggestion field={suggestedField(suggestion.data, key)} value={form[key]} onPick={(value) => set(key, value)} />
  );

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitted(true);
    if (Object.keys(errors).length > 0) return;
    try {
      const { registrar, created } = await provision.mutateAsync(onboardRequest(gurID, form));
      if (created) {
        toast.success(`${registrar.Name} is on the platform as ${registrar.ClID}, onboarding. Set up its EPP access next.`);
      } else {
        toast.info(`${registrar.Name} was already on the platform as ${registrar.ClID}. Nothing was changed.`);
      }
      router.push(`/registrars/${encodeURIComponent(registrar.ClID)}?tab=epp`);
    } catch (err) {
      const e = err as { response?: { data?: { error?: string } } };
      toast.error(e?.response?.data?.error || "Could not onboard the registrar");
    }
  };

  return (
    <DashboardLayout>
      <div className="max-w-3xl space-y-6">
        <div className="flex items-center gap-4">
          <Link href="/registrars">
            <Button variant="ghost" size="sm">
              <ArrowLeft className="h-4 w-4 mr-2" />
              Back
            </Button>
          </Link>
        </div>

        <div>
          <h1 className="text-3xl font-bold tracking-tight flex items-center gap-2">
            <UserPlus className="h-7 w-7" />
            Onboard a registrar
          </h1>
          <p className="text-muted-foreground">
            Bring a registrar from the IANA directory onto this platform. It starts as onboarding and cannot log in
            over EPP until it is marked connected.
          </p>
        </div>

        {!valid ? (
          <Card>
            <CardContent className="py-6 text-sm text-destructive">That is not an IANA registrar ID.</CardContent>
          </Card>
        ) : entry.isLoading ? (
          <Skeleton className="h-40 w-full" />
        ) : entry.error || !entry.data ? (
          <Card>
            <CardContent className="py-6 text-sm text-destructive">
              No registrar with IANA ID {gurID} is in the directory. Refresh the directory, or create the registrar by
              hand if it has no IANA ID.
            </CardContent>
          </Card>
        ) : (
          <>
            <Card>
              <CardHeader>
                <CardTitle>From the directory</CardTitle>
                <CardDescription>IANA decides these. They are not edited here.</CardDescription>
              </CardHeader>
              <CardContent className="grid gap-4 sm:grid-cols-3 text-sm">
                <div>
                  <div className="text-muted-foreground">Name</div>
                  <div className="font-medium">{entry.data.Name}</div>
                </div>
                <div>
                  <div className="text-muted-foreground">IANA ID</div>
                  <div className="font-mono">{entry.data.GurID}</div>
                </div>
                <div>
                  <div className="text-muted-foreground">IANA status</div>
                  <Badge variant={entry.data.Status === IANARegistrarStatus.Accredited ? "default" : "outline"}>
                    {entry.data.Status}
                  </Badge>
                </div>
              </CardContent>
            </Card>

            {reserved ? (
              <Card>
                <CardContent className="py-6 text-sm text-destructive">
                  IANA ID {gurID} is reserved. It is not a registrar and cannot be onboarded.
                </CardContent>
              </Card>
            ) : (
              <>
              <LookupCard
                suggestion={suggestion.data}
                failed={suggestion.isError}
                canLookUp={canLookUp}
                waiting={waiting}
                note={note}
                onLookUp={lookUp}
              />
              <Card>
                <CardHeader>
                  <CardTitle>What the directory does not hold</CardTitle>
                  <CardDescription>
                    Required fields are marked with *. Check what was filled in for you, fill in the rest, and confirm.
                    If the registrar is already on the platform, nothing is changed.
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  {entry.data.Status === IANARegistrarStatus.Terminated && (
                    <p className="mb-4 rounded-md border border-warning/30 bg-warning/10 p-3 text-sm">
                      IANA lists this accreditation as terminated. The registrar is created with the status
                      terminated: it can hold domains and cannot register new ones.
                    </p>
                  )}
                  <form onSubmit={submit} className="grid gap-4 sm:grid-cols-2" noValidate>
                    <div className="space-y-1 sm:col-span-2">
                      <Label htmlFor="onboard-email">Abuse contact email *</Label>
                      <Input type="email" placeholder="abuse@registrar.example" {...field("email")} />
                      {problem("email")}
                      {suggested("email")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-voice">Abuse contact phone</Label>
                      <Input placeholder="+31.201234567" {...field("voice")} />
                      {problem("voice")}
                      {suggested("voice")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-fax">Fax</Label>
                      <Input placeholder="+31.201234568" {...field("fax")} />
                      {problem("fax")}
                      {suggested("fax")}
                    </div>
                    <div className="space-y-1 sm:col-span-2">
                      <Label htmlFor="onboard-street">Street</Label>
                      <Input {...field("street")} />
                      {suggested("street")}
                      <Input aria-label="Street, line 2" {...field("street2")} />
                      {suggested("street2")}
                      <Input aria-label="Street, line 3" {...field("street3")} />
                      {suggested("street3")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-city">City *</Label>
                      <Input {...field("city")} />
                      {problem("city")}
                      {suggested("city")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-stateProvince">State or province</Label>
                      <Input {...field("stateProvince")} />
                      {suggested("stateProvince")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-postalCode">Postal code</Label>
                      <Input {...field("postalCode")} />
                      {suggested("postalCode")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-countryCode">Country code *</Label>
                      <Input placeholder="NL" maxLength={2} {...field("countryCode")} />
                      {problem("countryCode")}
                      {suggested("countryCode")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-url">Website</Label>
                      <Input placeholder="https://registrar.example" {...field("url")} />
                      {suggested("url")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-whoisServer">WHOIS server</Label>
                      <Input placeholder="whois.registrar.example" {...field("whoisServer")} />
                      {suggested("whoisServer")}
                    </div>
                    <div className="sm:col-span-2">
                      <Button type="submit" disabled={provision.isPending}>
                        {provision.isPending ? "Onboarding…" : "Confirm and onboard"}
                      </Button>
                    </div>
                  </form>
                </CardContent>
              </Card>
              </>
            )}
          </>
        )}
      </div>
    </DashboardLayout>
  );
}
