import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { referenceApi } from '@/lib/api/reference';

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
