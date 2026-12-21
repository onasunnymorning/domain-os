import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  getUnconnectedRegistrarRules,
  getUnconnectedRegistrarStanding,
  setUnconnectedRegistrarRules,
} from '@/lib/api/platform';
import type { UnconnectedRegistrarBounds } from '@/lib/types/platform';

export const platformKeys = {
  unconnectedRules: ['platform', 'unconnected-registrar-rules'] as const,
  unconnectedStanding: ['platform', 'unconnected-registrar-rules', 'standing'] as const,
};

export function useUnconnectedRegistrarRules() {
  return useQuery({ queryKey: platformKeys.unconnectedRules, queryFn: getUnconnectedRegistrarRules });
}

export function useUnconnectedRegistrarStanding() {
  return useQuery({ queryKey: platformKeys.unconnectedStanding, queryFn: getUnconnectedRegistrarStanding });
}

export function useSetUnconnectedRegistrarRules() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (bounds: UnconnectedRegistrarBounds) => setUnconnectedRegistrarRules(bounds),
    onSuccess: (rules) => {
      qc.setQueryData(platformKeys.unconnectedRules, rules);
      // A save releases every hold and may move the warning threshold; the
      // standing key sits under the rules key, so this refetches it.
      qc.invalidateQueries({ queryKey: platformKeys.unconnectedRules });
    },
  });
}
