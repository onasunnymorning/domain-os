'use client';

import { useQuery } from '@tanstack/react-query';
import { phasesApi } from '@/lib/api/phases';
import { currentPhase } from '@/lib/portfolio/tldFacts';
import type { Phase } from '@/lib/types/phase';

export const currentPhaseKey = (tld: string) => ['phases', 'current', tld] as const;

/**
 * The phase that governs a TLD now, with its prices; null when none is
 * running.
 *
 * Two requests, because the list of active phases says which phase it is but
 * leaves its prices out; only a phase read by name carries them.
 */
export async function fetchCurrentPhase(tld: string): Promise<Phase | null> {
  const active = (await phasesApi.listActiveByTLD(tld)).Data || [];
  const phase = currentPhase(active);
  return phase ? phasesApi.getPhase(tld, phase.name) : null;
}

export function useCurrentPhase(tld: string) {
  return useQuery({
    queryKey: currentPhaseKey(tld),
    queryFn: () => fetchCurrentPhase(tld),
    enabled: !!tld,
    staleTime: 60_000,
  });
}
