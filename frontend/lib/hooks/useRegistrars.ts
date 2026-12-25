/**
 * React Query Hooks for Registrar Management
 * Custom hooks for fetching and mutating IANA and System Registrars
 */

"use client";

import { keepPreviousData, useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  getIANARegistrars,
  getIANARegistrarByGurID,
  getIANARegistrarCount,
  syncIANARegistrars,
  getRegistrars,
  getRegistrarByClID,
  getRegistrarByGurID,
  getRegistrarCount,
  createRegistrar,
  updateRegistrar,
  updateRegistrarStatus,
  setRegistrarConnection,
  provisionRegistrar,
  deleteRegistrar,
  bulkCreateRegistrars,
  getTerminationCases,
  setTerminationDestination,
} from "@/lib/api/registrars";
import {
  IANARegistrarListParams,
  RegistrarListParams,
  Registrar,
  RegistrarConnection,
  ProvisionRegistrarRequest,
  SetTerminationDestinationRequest,
} from "@/lib/types/registrar";

/**
 * The key of the registrar family suggestions: the same value as
 * eppKeys.familySuggestions in useEPP, repeated so that these hooks do not
 * depend on the EPP ones. What the catalogue suggests depends on which
 * registrars exist and their IANA IDs, so every change to them makes it stale.
 */
const FAMILY_SUGGESTIONS_KEY = ["epp", "family-suggestions"] as const;

// =============================================================================
// IANA Registrar Hooks
// =============================================================================

/**
 * Hook to fetch IANA Registrars with filtering and pagination
 */
export function useIANARegistrars(params?: IANARegistrarListParams, options?: { keepPrevious?: boolean }) {
  return useQuery({
    queryKey: ["ianaRegistrars", params],
    queryFn: () => getIANARegistrars(params),
    staleTime: 5 * 60 * 1000, // 5 minutes
    // A paged list keeps the page on screen until the next one arrives.
    placeholderData: options?.keepPrevious ? keepPreviousData : undefined,
  });
}

/** Whether a request failed because what was asked for does not exist. */
export function isNotFound(error: unknown): boolean {
  return (error as { response?: { status?: number } } | null)?.response?.status === 404;
}

/**
 * Hook to fetch a single IANA Registrar by GurID
 */
export function useIANARegistrar(gurID: number, enabled = true) {
  return useQuery({
    queryKey: ["ianaRegistrar", gurID],
    queryFn: () => getIANARegistrarByGurID(gurID),
    enabled: enabled && gurID > 0,
    staleTime: 10 * 60 * 1000, // 10 minutes
    // An ID IANA does not list is an answer; asking again will not change it.
    retry: (failures, error) => !isNotFound(error) && failures < 3,
  });
}

/**
 * Hook to fetch IANA Registrar count
 */
export function useIANARegistrarCount() {
  return useQuery({
    queryKey: ["ianaRegistrars", "count"],
    queryFn: () => getIANARegistrarCount(),
    staleTime: 5 * 60 * 1000, // 5 minutes
  });
}

/**
 * Hook to refresh the directory of IANA registrars from IANA now. Pass true
 * to replace the stored list with a much shorter one the API refused.
 */
export function useSyncIANARegistrars() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (force: boolean | void) => syncIANARegistrars(force === true),
    onSettled: () => {
      // The directory and its freshness, whether or not anything was stored.
      queryClient.invalidateQueries({ queryKey: ["ianaRegistrars"] });
      // A registrar looked up by its ID is read under a key of its own.
      queryClient.invalidateQueries({ queryKey: ["ianaRegistrar"] });
      queryClient.invalidateQueries({ queryKey: ["reference"] });
    },
  });
}

// =============================================================================
// System Registrar Hooks
// =============================================================================

/**
 * Hook to fetch System Registrars with pagination
 */
export function useRegistrars(params?: RegistrarListParams, options?: { keepPrevious?: boolean }) {
  return useQuery({
    queryKey: ["registrars", params],
    queryFn: () => getRegistrars(params),
    staleTime: 5 * 60 * 1000, // 5 minutes
    // A paged list keeps the page on screen until the next one arrives; a
    // lookup by search term must not, or it would offer the last term's answers.
    placeholderData: options?.keepPrevious ? keepPreviousData : undefined,
  });
}

/**
 * Hook to fetch a single System Registrar by ClID
 */
export function useRegistrar(clid: string, enabled = true) {
  return useQuery({
    queryKey: ["registrar", clid],
    queryFn: () => getRegistrarByClID(clid),
    enabled: enabled && !!clid,
    staleTime: 10 * 60 * 1000, // 10 minutes
  });
}

/**
 * Hook to fetch a single System Registrar by GurID
 */
export function useRegistrarByGurID(gurid: number, enabled = true) {
  return useQuery({
    queryKey: ["registrar", "gurid", gurid],
    queryFn: () => getRegistrarByGurID(gurid),
    enabled: enabled && gurid > 0,
    staleTime: 10 * 60 * 1000, // 10 minutes
  });
}

/**
 * Hook to fetch System Registrar count
 */
export function useRegistrarCount() {
  return useQuery({
    queryKey: ["registrars", "count"],
    queryFn: () => getRegistrarCount(),
    staleTime: 5 * 60 * 1000, // 5 minutes
  });
}

/**
 * Hook to create a new System Registrar
 */
export function useCreateRegistrar() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: Partial<Registrar>) => createRegistrar(data),
    onSuccess: () => {
      // Invalidate registrar queries to refetch fresh data
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: FAMILY_SUGGESTIONS_KEY });
    },
  });
}

/**
 * Hook to update an existing System Registrar
 */
export function useUpdateRegistrar() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ clid, data }: { clid: string; data: Partial<Registrar> }) =>
      updateRegistrar(clid, data),
    onSuccess: (_, variables) => {
      // Invalidate specific registrar and list queries
      queryClient.invalidateQueries({ queryKey: ["registrar", variables.clid] });
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: FAMILY_SUGGESTIONS_KEY });
    },
  });
}

/**
 * Hook to update System Registrar status
 */
export function useUpdateRegistrarStatus() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ clid, status }: { clid: string; status: string }) =>
      updateRegistrarStatus(clid, status),
    onSuccess: (_, variables) => {
      // Invalidate specific registrar and list queries
      queryClient.invalidateQueries({ queryKey: ["registrar", variables.clid] });
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: FAMILY_SUGGESTIONS_KEY });
    },
  });
}

/**
 * Hook to set a registrar's connection state. The registrar's EPP access is
 * refetched too: its status strip says whether the registrar is connected.
 */
export function useSetRegistrarConnection() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ clid, connection }: { clid: string; connection: RegistrarConnection }) =>
      setRegistrarConnection(clid, connection),
    onSuccess: (_, variables) => {
      queryClient.invalidateQueries({ queryKey: ["registrar", variables.clid] });
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: ["epp"] });
    },
  });
}

/**
 * Hook to provision a registrar from the directory of IANA registrars
 */
export function useProvisionRegistrar() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (req: ProvisionRegistrarRequest) => provisionRegistrar(req),
    onSuccess: ({ registrar }) => {
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: ["registrar", "gurid", registrar.GurID] });
      queryClient.invalidateQueries({ queryKey: FAMILY_SUGGESTIONS_KEY });
    },
  });
}

/**
 * Hook to delete a System Registrar
 */
export function useDeleteRegistrar() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (clid: string) => deleteRegistrar(clid),
    onSuccess: (_, clid) => {
      // Invalidate specific registrar and list queries
      queryClient.invalidateQueries({ queryKey: ["registrar", clid] });
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: FAMILY_SUGGESTIONS_KEY });
    },
  });
}

/**
 * Hook to bulk create System Registrars
 */
export function useBulkCreateRegistrars() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (data: Partial<Registrar>[]) => bulkCreateRegistrars(data),
    onSuccess: () => {
      // Invalidate registrar queries to refetch fresh data
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
      queryClient.invalidateQueries({ queryKey: FAMILY_SUGGESTIONS_KEY });
    },
  });
}

// =============================================================================
// Termination cases (ADR 0028, decision 8)
// =============================================================================

/**
 * Hook to fetch the termination cases; open ones only unless all is set.
 */
export function useTerminationCases(all = false) {
  return useQuery({
    queryKey: ["registrarTerminationCases", all],
    queryFn: () => getTerminationCases(all),
    staleTime: 60 * 1000,
  });
}

/**
 * Hook to record where a case's domains are to land. A gaining registrar may
 * have been provisioned by it, so the registrar lists are refreshed too.
 */
export function useSetTerminationDestination() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ caseID, req }: { caseID: number; req: SetTerminationDestinationRequest }) =>
      setTerminationDestination(caseID, req),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["registrarTerminationCases"] });
      queryClient.invalidateQueries({ queryKey: ["registrars"] });
    },
  });
}
