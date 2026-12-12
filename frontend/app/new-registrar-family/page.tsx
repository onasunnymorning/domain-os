"use client";

import { FamilyEditorPage } from "@/components/registrars/families/FamilyEditorPage";

/** Its own route, so a family named "new" stays reachable at /registrar-families/new. */
export default function NewRegistrarFamilyPage() {
  return <FamilyEditorPage creating />;
}
