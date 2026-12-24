import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { referenceApi } from '@/lib/api/reference';
import { getWorkflowResult } from '@/lib/api/workflows';

// The sources change about once a day, so a lookup stays good for a while and
// typing a name does not ask the API again for what it just answered.
const REFERENCE_STALE_MS = 5 * 60 * 1000;

/** Every reference source and its freshness. */
export function useReferenceStatus() {
  return useQuery({
    queryKey: ['reference', 'status'],
    queryFn: () => referenceApi.status(),
  });
}

/**
 * What the reference sources say about a TLD. A failed lookup is not retried:
 * the answer only feeds a suggestion, and the form works without it.
 */
export function useTLDReference(name: string, enabled: boolean = true) {
  return useQuery({
    queryKey: ['reference', 'tld', name],
    queryFn: () => referenceApi.lookupTLD(name),
    enabled: enabled && !!name,
    staleTime: REFERENCE_STALE_MS,
    retry: false,
  });
}

/** Operators ICANN lists whose name contains `search`. */
export function useReferenceOperators(search: string, pagesize: number = 6, enabled: boolean = true) {
  return useQuery({
    queryKey: ['reference', 'operators', search, pagesize],
    queryFn: () => referenceApi.searchOperators({ search, pagesize }),
    enabled,
    staleTime: REFERENCE_STALE_MS,
    retry: false,
    placeholderData: keepPreviousData,
  });
}

/** Fetch the sources now; everything read from them is refetched afterwards. */
export function useRefreshReference() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => referenceApi.refresh(),
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: ['reference'] });
    },
  });
}

/**
 * Upload ICANN's export of the 2026 round applications. Everything read from
 * the reference data is refetched afterwards, whether or not it was stored.
 */
export function useUploadGTLDApplications() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => referenceApi.uploadGTLDApplications(file),
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: ['reference'] });
    },
  });
}

/**
 * What to fill in when a registrar is onboarded. `pollMs` reads it again at
 * that interval, for while a lookup is under way. A failed read is not
 * retried: the form works without a suggestion.
 */
export function useRegistrarSuggestion(gurID: number, enabled: boolean = true, pollMs: number | false = false) {
  return useQuery({
    queryKey: ['reference', 'registrar-suggestion', gurID],
    queryFn: () => referenceApi.suggestRegistrar(gurID),
    enabled: enabled && gurID > 0,
    refetchInterval: pollMs,
    retry: false,
  });
}

/** Have the worker look a registrar up; the suggestion is read again afterwards. */
export function useRequestRegistrarLookup(gurID: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (force: boolean) => referenceApi.requestRegistrarLookup(gurID, force),
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: ['reference', 'registrar-suggestion', gurID] });
    },
  });
}

/**
 * How the workflow run that looks a registrar up is doing, read every
 * `pollMs` while `workflowId` is given: RUNNING, or how it ended and with
 * what outcome. A read that fails is not retried and not an error to show:
 * the page then only waits for the stored lookup to change.
 */
export function useRegistrarLookupRun(workflowId: string | null, pollMs: number) {
  return useQuery({
    queryKey: ['reference', 'registrar-lookup-run', workflowId],
    queryFn: () => getWorkflowResult(workflowId as string),
    enabled: !!workflowId,
    refetchInterval: pollMs,
    retry: false,
    gcTime: 0,
  });
}
