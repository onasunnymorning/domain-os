/**
 * Platform settings API client. Today: the rules for registrars that are
 * not connected (ADR 0028, decision 5), under /unconnected-registrar-rules.
 */

import { apiClient } from './client';
import type {
  UnconnectedRegistrarBounds,
  UnconnectedRegistrarRules,
  UnconnectedRegistrarStanding,
} from '@/lib/types/platform';

const RULES = '/unconnected-registrar-rules';

export async function getUnconnectedRegistrarRules(): Promise<UnconnectedRegistrarRules> {
  const { data } = await apiClient.get(RULES);
  return data;
}

/**
 * Sets the three bounds; the API requires all of them, so a forgotten one is
 * never read as zero. Needs registry:policy:admin. Setting them releases
 * every auto-renew hold.
 */
export async function setUnconnectedRegistrarRules(bounds: UnconnectedRegistrarBounds): Promise<UnconnectedRegistrarRules> {
  const { autoRenewDays, autoRenewLimit, pollQueueWarning } = bounds;
  const { data } = await apiClient.put(RULES, { autoRenewDays, autoRenewLimit, pollQueueWarning });
  return data;
}

/** Where registrars stand. The API sends null for an empty list; callers get []. */
export async function getUnconnectedRegistrarStanding(): Promise<UnconnectedRegistrarStanding> {
  const { data } = await apiClient.get(`${RULES}/standing`);
  return {
    pollQueueWarning: data?.pollQueueWarning ?? 0,
    held: data?.held ?? [],
    pollQueues: data?.pollQueues ?? [],
  };
}
