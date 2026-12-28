"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getContact, getContactCount, getContacts, getContactUsage } from "@/lib/api/contacts";
import type { ContactListParams } from "@/lib/types/contact";

export function useContacts(params?: ContactListParams, options?: { keepPrevious?: boolean; enabled?: boolean }) {
  return useQuery({
    queryKey: ["contacts", params],
    queryFn: () => getContacts(params),
    enabled: options?.enabled ?? true,
    // A paged list keeps the page on screen until the next one arrives.
    placeholderData: options?.keepPrevious ? keepPreviousData : undefined,
  });
}

/** How many contacts the filters match. The list works without it, so it is not retried. */
export function useContactCount(params?: ContactListParams, enabled = true) {
  return useQuery({
    queryKey: ["contacts", "count", params],
    queryFn: () => getContactCount(params),
    enabled,
    retry: false,
  });
}

export function useContact(id: string) {
  return useQuery({
    queryKey: ["contact", id],
    queryFn: () => getContact(id),
    enabled: !!id,
  });
}

/** Where a contact is used: domains by role, and open launch applications. */
export function useContactUsage(id: string) {
  return useQuery({
    queryKey: ["contact", id, "usage"],
    queryFn: () => getContactUsage(id),
    enabled: !!id,
  });
}
