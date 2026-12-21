'use client';

import { useSessionClaims } from '@/lib/hooks/useSessionClaims';

/**
 * Whether this session's access token carries a permission, as far as the
 * browser can tell:
 *
 * - `granted`: the token carries it, or auth is disabled and the static
 *   token holds every permission (auth_middleware.go).
 * - `missing`: the token was read and does not carry it. The API reads only
 *   the RBAC `permissions` claim (authz.go), so the `scope` claim does not
 *   count here either.
 * - `unknown`: the token has not been read yet, or could not be decoded.
 */
export type PermissionState = 'granted' | 'missing' | 'unknown';

/**
 * A hint for what to offer, never an authorization decision: the token is
 * not verified here (lib/auth/jwt.ts) and the API decides. Use it to show a
 * form read-only to someone whose save would be refused; treat `unknown` as
 * "let them try" so a wrong guess never hides an action from someone who has
 * it.
 */
export function usePermission(permission: string): PermissionState {
  const session = useSessionClaims();
  if (session.mode === 'disabled') return 'granted';
  if (session.mode === 'anonymous') return 'missing';
  // Every decoded access token has an expiry; without one the token has not
  // arrived yet or is not a JWT this page can read.
  if (session.error || session.isLoading || session.expiresAt === null) return 'unknown';
  return session.permissions.includes(permission) ? 'granted' : 'missing';
}
