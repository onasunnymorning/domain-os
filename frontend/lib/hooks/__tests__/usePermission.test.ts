import { describe, expect, it, vi } from 'vitest';
import { renderHook } from '@testing-library/react';
import { usePermission } from '../usePermission';
import { useSessionClaims, type SessionClaims } from '../useSessionClaims';

vi.mock('../useSessionClaims', () => ({ useSessionClaims: vi.fn() }));

const session = (over: Partial<SessionClaims>): SessionClaims => ({
  mode: 'auth0',
  subject: 'auth0|1',
  permissions: [],
  scopes: [],
  expiresAt: new Date('2027-01-01T00:00:00Z'),
  isLoading: false,
  error: null,
  ...over,
});

const state = (over: Partial<SessionClaims>) => {
  vi.mocked(useSessionClaims).mockReturnValue(session(over));
  return renderHook(() => usePermission('registry:policy:admin')).result.current;
};

describe('usePermission', () => {
  it('is granted when the token carries the permission', () => {
    expect(state({ permissions: ['epp:policy:admin', 'registry:policy:admin'] })).toBe('granted');
  });

  it('is missing when the token was read and does not carry it', () => {
    expect(state({ permissions: ['epp:policy:admin'] })).toBe('missing');
  });

  it('does not count the scope claim: the API reads permissions only', () => {
    expect(state({ scopes: ['registry:policy:admin'] })).toBe('missing');
  });

  it('is granted with auth disabled: the static token holds every permission', () => {
    expect(state({ mode: 'disabled', expiresAt: null })).toBe('granted');
  });

  it('is unknown until the token is read, and when it cannot be', () => {
    expect(state({ isLoading: true, expiresAt: null })).toBe('unknown');
    expect(state({ expiresAt: null })).toBe('unknown');
    expect(state({ error: 'Login required', expiresAt: null })).toBe('unknown');
  });

  it('is missing for a session that is not signed in', () => {
    expect(state({ mode: 'anonymous', subject: null, expiresAt: null })).toBe('missing');
  });
});
