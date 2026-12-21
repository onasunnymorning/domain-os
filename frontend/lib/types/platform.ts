/**
 * Platform-wide settings: one set for the installation, not per operator.
 *
 * The rules for registrars that are not connected (ADR 0028, decision 5)
 * mirror pkg/domain/entities/unconnected_registrar.go and
 * pkg/domain/queries/unconnected_registrar.go.
 */

import type { RegistrarConnection } from '@/lib/types/registrar';

/** The three bounds, as PUT /unconnected-registrar-rules takes them. */
export interface UnconnectedRegistrarBounds {
  /** Days after a registrar was created during which its domains auto-renew while it is not connected. 0 holds at once. */
  autoRenewDays: number;
  /** Auto-renewals such a registrar gets in all. 0 holds at once. */
  autoRenewLimit: number;
  /** Queued poll messages at which a registrar that is not connected is reported. */
  pollQueueWarning: number;
}

export interface UnconnectedRegistrarRules extends UnconnectedRegistrarBounds {
  /** When the rules were last set (RFC 3339); the zero time while they are the defaults. */
  updatedAt: string;
}

/** A registrar whose domains are neither renewed nor expired: it is not connected and passed a bound. */
export interface HeldRegistrar {
  clid: string;
  /** RFC 3339 */
  heldAt: string;
  /** Which bound it passed, in the API's words. */
  reason: string;
  /** Auto-renewals made for it while it was not connected. */
  autoRenewals: number;
}

export interface RegistrarPollQueueDepth {
  clid: string;
  connection: RegistrarConnection;
  depth: number;
}

export interface UnconnectedRegistrarStanding {
  /** The warning threshold in force. */
  pollQueueWarning: number;
  held: HeldRegistrar[];
  /** Registrars that are not connected and have messages waiting, deepest first. */
  pollQueues: RegistrarPollQueueDepth[];
}

/** The range the API accepts for each bound (entities.MaxUnconnected*). */
export const UNCONNECTED_REGISTRAR_BOUNDS: Record<keyof UnconnectedRegistrarBounds, { min: number; max: number }> = {
  autoRenewDays: { min: 0, max: 730 },
  autoRenewLimit: { min: 0, max: 1_000_000 },
  pollQueueWarning: { min: 1, max: 10_000_000 },
};

/** What an installation that has set no rules runs on (entities.DefaultUnconnectedRegistrarRules). */
export const DEFAULT_UNCONNECTED_REGISTRAR_BOUNDS: UnconnectedRegistrarBounds = {
  autoRenewDays: 90,
  autoRenewLimit: 500,
  pollQueueWarning: 1000,
};

/**
 * Whether the rules have never been set. The API says so with the zero time
 * (Go's 0001-01-01T00:00:00Z) in updatedAt.
 */
export function areDefaultUnconnectedRegistrarRules(rules: Pick<UnconnectedRegistrarRules, 'updatedAt'>): boolean {
  return !rules.updatedAt || rules.updatedAt.startsWith('0001-01-01');
}
