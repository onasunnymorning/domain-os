import type { ProvisionRegistrarRequest } from "@/lib/types/registrar";
import type { RegistrarSuggestedField, RegistrarSuggestedValue, RegistrarSuggestion } from "@/lib/api/reference";

/** The fields the directory does not hold, as the form keeps them. */
export interface OnboardForm {
  email: string;
  voice: string;
  fax: string;
  street: string;
  street2: string;
  street3: string;
  city: string;
  stateProvince: string;
  postalCode: string;
  countryCode: string;
  url: string;
  whoisServer: string;
}

export const EMPTY_ONBOARD_FORM: OnboardForm = {
  email: "", voice: "", fax: "", street: "", street2: "", street3: "", city: "", stateProvince: "",
  postalCode: "", countryCode: "", url: "", whoisServer: "",
};

/** The suggestion's name for each field of the form (entities.RegistrarSuggestionFields). */
export const SUGGESTION_FIELD: Record<keyof OnboardForm, string> = {
  email: "email", voice: "voice", fax: "fax", street: "street1", street2: "street2", street3: "street3", city: "city",
  stateProvince: "stateProvince", postalCode: "postalCode", countryCode: "countryCode", url: "url", whoisServer: "whoisServer",
};

/** What is suggested for one field of the form; undefined when nothing is. */
export function suggestedField(suggestion: RegistrarSuggestion | undefined, key: keyof OnboardForm): RegistrarSuggestedField | undefined {
  return suggestion?.suggestion?.fields?.find((f) => f.field === SUGGESTION_FIELD[key]);
}

/**
 * The form as shown: what the administrator typed or picked, and for a field
 * they have not touched, the value the suggestion proposes. A field they
 * emptied stays empty: `edits` holds it as "".
 */
export function onboardFormWith(edits: Partial<OnboardForm>, suggestion: RegistrarSuggestion | undefined): OnboardForm {
  const form = { ...EMPTY_ONBOARD_FORM };
  for (const key of Object.keys(form) as (keyof OnboardForm)[]) {
    form[key] = edits[key] ?? suggestedField(suggestion, key)?.proposed?.value ?? "";
  }
  return form;
}

/** The suggested value a field currently holds, so its source can be shown; undefined for anything else. */
export function suggestedValueShown(field: RegistrarSuggestedField | undefined, value: string): RegistrarSuggestedValue | undefined {
  const shown = value.trim().toLowerCase();
  if (!field || shown === "") return undefined;
  return [field.proposed, ...(field.others ?? [])].find((v) => v && v.value.toLowerCase() === shown) ?? undefined;
}

/** The values offered for a field that it does not hold now. */
export function suggestedAlternatives(field: RegistrarSuggestedField | undefined, value: string): RegistrarSuggestedValue[] {
  const shown = value.trim().toLowerCase();
  const all = [field?.proposed, ...(field?.others ?? [])].filter((v): v is RegistrarSuggestedValue => !!v);
  return all.filter((v) => v.value.toLowerCase() !== shown);
}

const SOURCE_LABELS: Record<string, string> = {
  "icann-registrars": "ICANN's list of accredited registrars",
  "registrar-rdap": "the registrar's own RDAP service",
  "registry-rdap": "the registry's RDAP record of the registrar's domain",
  "registry-whois": "a registry WHOIS record, found by name",
};

/** A source as the form names it. */
export function suggestionSourceLabel(source: string): string {
  return SOURCE_LABELS[source] ?? source;
}

/**
 * What to say about where a suggested value came from and what it is worth.
 * A value from ICANN's list is about this registrar, since the list is keyed
 * by IANA ID; a lookup answer is only when the service named the ID.
 */
export function suggestedValueNotes(v: RegistrarSuggestedValue): string[] {
  const notes: string[] = [];
  if (v.caveat === "not-abuse-contact") notes.push("not listed as an abuse contact");
  if (v.source !== "icann-registrars") notes.push(v.verified ? "names this IANA ID" : "not verified");
  if (v.kept) notes.push("kept from an earlier lookup");
  return notes;
}

/**
 * What stops the form from being sent, field by field; empty when nothing
 * does. The server validates again: this only saves a round trip.
 */
export function onboardFormErrors(f: OnboardForm): Partial<Record<keyof OnboardForm, string>> {
  const errors: Partial<Record<keyof OnboardForm, string>> = {};
  if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(f.email.trim())) {
    errors.email = "An abuse contact email is required.";
  }
  if (f.city.trim() === "") {
    errors.city = "A city is required.";
  }
  if (!/^[A-Za-z]{2}$/.test(f.countryCode.trim())) {
    errors.countryCode = "A two-letter country code is required, such as NL.";
  }
  for (const key of ["voice", "fax"] as const) {
    if (f[key].trim() !== "" && !/^\+[0-9]{1,3}\.[0-9]{1,14}$/.test(f[key].trim())) {
      errors[key] = "Write the number as +CC.number, such as +31.201234567.";
    }
  }
  return errors;
}

/** An address the registry can store as "int" is all ASCII; anything else is "loc". */
export function postalInfoType(f: OnboardForm): "int" | "loc" {
  const address = [f.street, f.street2, f.street3, f.city, f.stateProvince, f.postalCode].join("");
  return /^[\x00-\x7F]*$/.test(address) ? "int" : "loc";
}

/** The request the form makes for this IANA ID: provisioned straight into onboarding. */
export function onboardRequest(gurID: number, f: OnboardForm): ProvisionRegistrarRequest {
  // Street lines are sent without gaps: a second line with no first is the first.
  const [street1, street2, street3] = [f.street, f.street2, f.street3].map((s) => s.trim()).filter((s) => s !== "");
  const req: ProvisionRegistrarRequest = {
    GurID: gurID,
    Email: f.email.trim(),
    PostalInfo: [
      {
        Type: postalInfoType(f),
        Address: {
          City: f.city.trim(),
          CC: f.countryCode.trim().toUpperCase(),
          ...(street1 ? { Street1: street1 } : {}),
          ...(street2 ? { Street2: street2 } : {}),
          ...(street3 ? { Street3: street3 } : {}),
          ...(f.stateProvince.trim() ? { SP: f.stateProvince.trim() } : {}),
          ...(f.postalCode.trim() ? { PC: f.postalCode.trim() } : {}),
        },
      },
      null,
    ],
    Connection: "onboarding",
  };
  if (f.voice.trim()) req.Voice = f.voice.trim();
  if (f.fax.trim()) req.Fax = f.fax.trim();
  if (f.url.trim()) req.URL = f.url.trim();
  if (f.whoisServer.trim()) req.WhoisInfo = { Name: f.whoisServer.trim().toLowerCase() };
  return req;
}

/**
 * What to tell the administrator when the run that looks a registrar up has
 * ended without storing a new lookup; undefined while it runs, and when it
 * stored one (the form then shows what it found). `status` is the workflow's
 * (RUNNING, COMPLETED, FAILED, ...) and `outcome` its own word for what it
 * did.
 */
export function lookupRunNote(status?: string, outcome?: unknown): string | undefined {
  if (!status || status === "RUNNING") return undefined;
  if (status !== "COMPLETED") return "The lookup failed. Nothing was changed; you can fill the form in by hand.";
  switch (outcome) {
    case "refreshed":
      return undefined;
    case "skipped":
      return "What is stored for this registrar is recent enough, so the services were not asked again.";
    case "disabled":
      return "This installation asks no public service about registrars, so nothing was looked up.";
    default:
      return "The lookup ended without storing anything. You can fill the form in by hand.";
  }
}

/** Shown when a lookup's result did not come while the page waited. */
export const LOOKUP_NO_RESULT_YET =
  "No result yet. The lookup may still be running, or may have ended with nothing to store. Reload the page in a minute.";
