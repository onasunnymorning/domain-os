import type { ProvisionRegistrarRequest } from "@/lib/types/registrar";

/** The fields the directory does not hold, as the form keeps them. */
export interface OnboardForm {
  email: string;
  street: string;
  city: string;
  postalCode: string;
  countryCode: string;
  voice: string;
  url: string;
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
  return errors;
}

/** The request the form makes for this IANA ID: provisioned straight into onboarding. */
export function onboardRequest(gurID: number, f: OnboardForm): ProvisionRegistrarRequest {
  const req: ProvisionRegistrarRequest = {
    GurID: gurID,
    Email: f.email.trim(),
    PostalInfo: [
      {
        Type: "int",
        Address: {
          City: f.city.trim(),
          CC: f.countryCode.trim().toUpperCase(),
          ...(f.street.trim() ? { Street1: f.street.trim() } : {}),
          ...(f.postalCode.trim() ? { PC: f.postalCode.trim() } : {}),
        },
      },
      null,
    ],
    Connection: "onboarding",
  };
  if (f.voice.trim()) req.Voice = f.voice.trim();
  if (f.url.trim()) req.URL = f.url.trim();
  return req;
}
