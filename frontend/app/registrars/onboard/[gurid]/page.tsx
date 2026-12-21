"use client";

import { useState } from "react";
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
import { onboardFormErrors, onboardRequest, type OnboardForm } from "@/components/registrars/onboardForm";

export default function OnboardRegistrarPage() {
  const params = useParams();
  const router = useRouter();
  const gurID = Number(params?.gurid);
  const valid = Number.isInteger(gurID) && gurID > 0;
  const entry = useIANARegistrar(gurID, valid);
  const provision = useProvisionRegistrar();
  const [form, setForm] = useState<OnboardForm>({
    email: "", street: "", city: "", postalCode: "", countryCode: "", voice: "", url: "",
  });
  const [submitted, setSubmitted] = useState(false);
  const errors = onboardFormErrors(form);
  const reserved = entry.data?.Status === IANARegistrarStatus.Reserved;

  const field = (key: keyof OnboardForm) => ({
    id: `onboard-${key}`,
    value: form[key],
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => setForm({ ...form, [key]: e.target.value }),
    "aria-invalid": submitted && !!errors[key],
  });
  const problem = (key: keyof OnboardForm) =>
    submitted && errors[key] ? <p className="text-sm text-destructive">{errors[key]}</p> : null;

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
              <Card>
                <CardHeader>
                  <CardTitle>What the directory does not hold</CardTitle>
                  <CardDescription>
                    Required fields are marked with *. If the registrar is already on the platform, nothing is changed.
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
                    </div>
                    <div className="space-y-1 sm:col-span-2">
                      <Label htmlFor="onboard-street">Street</Label>
                      <Input {...field("street")} />
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-city">City *</Label>
                      <Input {...field("city")} />
                      {problem("city")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-postalCode">Postal code</Label>
                      <Input {...field("postalCode")} />
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-countryCode">Country code *</Label>
                      <Input placeholder="NL" maxLength={2} {...field("countryCode")} />
                      {problem("countryCode")}
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="onboard-voice">Abuse contact phone</Label>
                      <Input placeholder="+31.201234567" {...field("voice")} />
                    </div>
                    <div className="space-y-1 sm:col-span-2">
                      <Label htmlFor="onboard-url">Website</Label>
                      <Input placeholder="https://registrar.example" {...field("url")} />
                    </div>
                    <div className="sm:col-span-2">
                      <Button type="submit" disabled={provision.isPending}>
                        {provision.isPending ? "Onboarding…" : "Onboard registrar"}
                      </Button>
                    </div>
                  </form>
                </CardContent>
              </Card>
            )}
          </>
        )}
      </div>
    </DashboardLayout>
  );
}
