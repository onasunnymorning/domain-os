"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { ArrowLeft, Users } from "lucide-react";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { DeleteConfirmDialog } from "@/components/shared/DeleteConfirmDialog";
import { FamilyForm, type FamilyFormValues } from "./FamilyForm";
import { FamilyMembersCard } from "./FamilyMembersCard";
import {
  useAssignRegistrarFamilyEPPPolicy,
  useDeleteRegistrarFamily,
  useRegistrarFamily,
  useSaveRegistrarFamily,
  eppErrorMessage,
  isVersionConflict,
} from "@/lib/hooks/useEPP";
import { useFreshRead } from "@/components/epp/useFreshRead";
import { VersionConflictNotice } from "@/components/epp/VersionConflictNotice";

/**
 * Which member a 409 "already in another family" message is about. The API
 * says "…: <clid> is in <family>". A client ID is any 3 to 16 ASCII
 * characters, spaces included, so everything between the colon and the final
 * " is in <family>" (a family name has no spaces) is the ID, compared exactly:
 * rar-001 is never taken for rar-0011.
 */
export function memberNamedIn(message: string, members: string[]): string | undefined {
  const m = /:\s*(.+?) is in \S+\s*$/.exec(message);
  if (!m) return undefined;
  return members.find((c) => c === m[1]);
}

/** What a save of the family itself writes, as one comparable value: its names and its members, in any order. */
function familyRecord(displayName: string, description: string, members: string[]): string {
  return JSON.stringify([displayName, description, [...members].sort()]);
}

/** Creating (its own route) or editing the family `name`. */
export function FamilyEditorPage({ name = "", creating = false }: { name?: string; creating?: boolean }) {
  const router = useRouter();
  const family = useRegistrarFamily(name, !creating, { fresh: true });
  const save = useSaveRegistrarFamily();
  const assign = useAssignRegistrarFamilyEPPPolicy();
  const del = useDeleteRegistrarFamily();
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [memberError, setMemberError] = useState<{ clid: string; message: string } | null>(null);
  const { fetchedAt, initialError } = useFreshRead(family);
  // What the form was built on: the family's version and its policy. A later
  // refetch does not move it, so a save never undoes a policy change someone
  // else made meanwhile just because this form still shows the old one.
  const [loaded, setLoaded] = useState<{ at: number; updatedAt: string; policy: string; record: string } | null>(null);
  if (fetchedAt !== null && family.data && loaded?.at !== fetchedAt) {
    setLoaded({
      at: fetchedAt,
      updatedAt: family.data.updated_at,
      policy: family.data.epp_policy ?? "",
      record: familyRecord(family.data.display_name ?? "", family.data.description ?? "", family.data.members ?? []),
    });
  }
  // The version this page last saved. Once set, the family exists: a second
  // save (after a failed policy change) replaces it instead of creating it.
  const [savedVersion, setSavedVersion] = useState<string | null>(null);
  const [savedName, setSavedName] = useState("");
  // The family as this page last saved it: what a later save is compared
  // with, once there is one, instead of what was loaded.
  const [savedRecord, setSavedRecord] = useState<string | null>(null);
  const [conflict, setConflict] = useState(false);

  const onSave = async (v: FamilyFormValues) => {
    setMemberError(null);
    setConflict(false);
    const policyChanged = v.policy !== (creating ? "" : loaded?.policy ?? "");
    // A change of the policy alone is not a change of the family: it is not
    // saved again, so someone who may assign policies (epp:policy:admin) but
    // not change families can do so here.
    const policyOnly = !creating && policyChanged && loaded !== null && familyRecord(v.displayName, v.description, v.members) === (savedRecord ?? loaded.record);
    if (!policyOnly) {
      try {
        const saved = await save.mutateAsync({
          name: v.name,
          body: { display_name: v.displayName, description: v.description, members: v.members },
          createOnly: creating && savedVersion === null,
          ifUnchangedSince: savedVersion ?? (creating ? undefined : loaded?.updatedAt),
        });
        // The form now stands on the version just saved, so a second save
        // (after a failed policy change, below) is not taken for a conflict.
        setSavedVersion(saved.updated_at);
        setSavedName(v.name);
        setSavedRecord(familyRecord(v.displayName, v.description, v.members));
      } catch (err) {
        // A 412 on an edit means someone saved first. On a create it means the
        // name is taken (or built in): the API's message says so, in the toast.
        if ((!creating || savedVersion !== null) && isVersionConflict(err)) {
          setConflict(true);
          return;
        }
        const msg = eppErrorMessage(err, "Could not save the family");
        const clid = memberNamedIn(msg, v.members);
        if (clid) setMemberError({ clid, message: msg });
        toast.error(msg);
        return;
      }
    }
    // The policy is assigned apart from the family, under its own
    // permission, and only when it was changed. The family is saved by now:
    // if this fails, say so and keep the form, so saving again retries it.
    if (policyChanged) {
      try {
        await assign.mutateAsync({ name: v.name, policy: v.policy });
      } catch (err) {
        const reason = eppErrorMessage(err, "the request failed");
        toast.error(policyOnly ? `The EPP policy of family ${v.name} was not changed: ${reason}` : `Family ${v.name} was saved, but its EPP policy was not changed: ${reason}`);
        return;
      }
    }
    toast.success(creating ? `Family ${v.name} created.` : `Family ${v.name} saved.`);
    router.push("/registrars?tab=families");
  };

  const onDelete = async () => {
    try {
      await del.mutateAsync(name);
      toast.success(`Family ${name} deleted. Its members keep their own policies.`);
      router.push("/registrars?tab=families");
    } catch (err) {
      toast.error(eppErrorMessage(err, "Could not delete the family"));
      setConfirmDelete(false);
    }
  };

  return (
    <DashboardLayout>
      <div className="space-y-6">
        <Button variant="ghost" size="sm" asChild>
          <Link href="/registrars?tab=families">
            <ArrowLeft className="mr-1 h-4 w-4" /> All families
          </Link>
        </Button>
        <div className="space-y-2">
          <div className="flex items-baseline gap-3">
            <Users className="h-10 w-10 text-muted-foreground" />
            <h1 className="text-5xl font-bold tracking-tight">{creating ? "New family" : name}</h1>
          </div>
          <p className="ml-[52px] text-sm text-muted-foreground">
            The registrars one company holds. With an EPP policy, their sessions and commands are also counted together.
          </p>
        </div>

        {creating ? (
          <>
          {conflict && (
            <div role="alert" className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
              Family {savedName} was created, and then changed by someone else, so this save was not applied.{" "}
              <Link href={`/registrar-families/${encodeURIComponent(savedName)}`} className="font-medium underline">
                Open the family
              </Link>{" "}
              to see it as it is now and make your change there.
            </div>
          )}
          <FamilyForm mode="create" initial={{ name: "", displayName: "", description: "", policy: "", members: [] }} saving={save.isPending || assign.isPending} memberError={memberError} nameLocked={savedVersion !== null} onSave={onSave} />
          </>
        ) : initialError ? (
          <div className="rounded-md border border-red-300 bg-red-50 p-4 text-sm text-red-800 dark:border-red-900 dark:bg-red-950/40 dark:text-red-300">
            {eppErrorMessage(initialError, "Could not load the family.")}
          </div>
        ) : fetchedAt === null || !family.data ? (
          <Skeleton className="h-64 w-full" />
        ) : (
          <>
          {conflict && <VersionConflictNotice what="family" onReload={() => window.location.reload()} />}
          <FamilyForm
            key={fetchedAt}
            mode="edit"
            initial={{
              name: family.data.name,
              displayName: family.data.display_name ?? "",
              description: family.data.description ?? "",
              policy: family.data.epp_policy ?? "",
              members: family.data.members ?? [],
            }}
            saving={save.isPending || assign.isPending}
            memberError={memberError}
            onSave={onSave}
            onDelete={() => setConfirmDelete(true)}
          />
          <FamilyMembersCard family={name} />
          </>
        )}

        <DeleteConfirmDialog
          open={confirmDelete}
          onOpenChange={setConfirmDelete}
          title={`Delete family ${name}?`}
          description="Its members keep their own policies; they are no longer grouped, or counted together."
          onConfirm={onDelete}
          isDeleting={del.isPending}
        />
      </div>
    </DashboardLayout>
  );
}
