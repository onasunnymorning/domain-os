import type {
  RegistrarTerminationCase,
  SetTerminationDestinationRequest,
} from "@/lib/types/registrar";

/** ICANN's page naming the gaining registrar of each terminated registrar's gTLD domains. */
export const ICANN_BULK_TRANSFERS_URL =
  "https://www.icann.org/en/contracted-parties/accredited-registrars/resources/bulk-transfers";

/**
 * What the destination form holds: one IANA ID for every TLD, or one per TLD
 * where ICANN split them. The IDs are kept as typed.
 */
export interface DestinationForm {
  split: boolean;
  all: string;
  byTLD: Record<string, string>;
}

/** The form as it opens for a case: what is recorded, or empty. */
export function destinationFormFor(c: RegistrarTerminationCase): DestinationForm {
  const byTLD: Record<string, string> = {};
  for (const d of c.Domains) {
    byTLD[d.TLD] = "";
  }
  for (const dest of c.Destinations ?? []) {
    for (const tld of dest.TLDs) {
      byTLD[tld] = String(dest.GurID);
    }
  }
  const destinations = c.Destinations ?? [];
  return {
    split: destinations.length > 1,
    all: destinations.length === 1 ? String(destinations[0].GurID) : "",
    byTLD,
  };
}

/** A whole number above zero, or null. */
export function parseIANAID(raw: string): number | null {
  const s = raw.trim();
  if (!/^\d+$/.test(s)) return null;
  const n = Number(s);
  return Number.isSafeInteger(n) && n > 0 ? n : null;
}

/**
 * The request the form asks for, or why it cannot be sent. TLDs given to the
 * same registrar are sent together, as the API wants each registrar once.
 */
export function buildDestinationRequest(
  c: RegistrarTerminationCase,
  form: DestinationForm
): { request?: SetTerminationDestinationRequest; error?: string } {
  if (!form.split) {
    const id = parseIANAID(form.all);
    if (id === null) return { error: "Enter the gaining registrar's IANA ID." };
    if (id === c.GurID) return { error: "That is the terminated registrar's own IANA ID." };
    return { request: { Destinations: [{ GurID: id }] } };
  }
  const tldsByID = new Map<number, string[]>();
  for (const d of c.Domains) {
    const id = parseIANAID(form.byTLD[d.TLD] ?? "");
    if (id === null) return { error: `Enter the gaining registrar's IANA ID for .${d.TLD}.` };
    if (id === c.GurID) return { error: `.${d.TLD} is given to the terminated registrar itself.` };
    tldsByID.set(id, [...(tldsByID.get(id) ?? []), d.TLD]);
  }
  return {
    request: {
      Destinations: [...tldsByID.entries()].map(([GurID, TLDs]) => ({ GurID, TLDs })),
    },
  };
}

/** The IANA ID in the API's "not on the platform" refusal, to link to its onboarding page. */
export function notOnPlatformIANAID(err: unknown): number | null {
  const e = err as { response?: { status?: number; data?: { error?: string } } } | undefined;
  if (e?.response?.status !== 409) return null;
  const m = /not on the platform: IANA ID (\d+)/.exec(e.response?.data?.error ?? "");
  return m ? Number(m[1]) : null;
}

/** The total number of gTLD domains a case covers. */
export function totalDomains(c: RegistrarTerminationCase): number {
  return c.Domains.reduce((n, d) => n + d.Domains, 0);
}
