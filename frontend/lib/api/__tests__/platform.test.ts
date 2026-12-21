import { beforeEach, describe, expect, it, vi } from 'vitest';
import { apiClient } from '../client';
import { getUnconnectedRegistrarRules, getUnconnectedRegistrarStanding, setUnconnectedRegistrarRules } from '../platform';
import { areDefaultUnconnectedRegistrarRules } from '@/lib/types/platform';

vi.mock('../client', () => ({
  apiClient: {
    get: vi.fn(),
    put: vi.fn(),
  },
}));

const get = vi.mocked(apiClient.get);
const put = vi.mocked(apiClient.put);

describe('platform settings API: rules for registrars that are not connected', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('reads the rules', async () => {
    const rules = { autoRenewDays: 90, autoRenewLimit: 500, pollQueueWarning: 1000, updatedAt: '0001-01-01T00:00:00Z' };
    get.mockResolvedValue({ data: rules });
    await expect(getUnconnectedRegistrarRules()).resolves.toEqual(rules);
    expect(get).toHaveBeenCalledWith('/unconnected-registrar-rules');
  });

  it('sends all three bounds and nothing else when setting them', async () => {
    const saved = { autoRenewDays: 0, autoRenewLimit: 250, pollQueueWarning: 5000, updatedAt: '2026-12-21T10:00:00Z' };
    put.mockResolvedValue({ data: saved });
    // What was read carries updatedAt; it must not be sent back.
    const read = { autoRenewDays: 0, autoRenewLimit: 250, pollQueueWarning: 5000, updatedAt: '2026-01-01T00:00:00Z' };
    await expect(setUnconnectedRegistrarRules(read)).resolves.toEqual(saved);
    expect(put).toHaveBeenCalledWith('/unconnected-registrar-rules', { autoRenewDays: 0, autoRenewLimit: 250, pollQueueWarning: 5000 });
  });

  it('passes a refusal through, so the caller can show the API message', async () => {
    const refused = { response: { status: 400, data: { error: 'invalid rules for registrars that are not connected: autoRenewDays must be between 0 and 730' } } };
    put.mockRejectedValue(refused);
    await expect(setUnconnectedRegistrarRules({ autoRenewDays: 731, autoRenewLimit: 1, pollQueueWarning: 1 })).rejects.toBe(refused);
  });

  it('reads where registrars stand', async () => {
    const standing = {
      pollQueueWarning: 1000,
      held: [{ clid: 'acme', heldAt: '2026-12-20T03:00:00Z', reason: 'registrar acme is provisioned and has had 500 auto-renewals, the limit', autoRenewals: 500 }],
      pollQueues: [{ clid: 'acme', connection: 'provisioned', depth: 1200 }],
    };
    get.mockResolvedValue({ data: standing });
    await expect(getUnconnectedRegistrarStanding()).resolves.toEqual(standing);
    expect(get).toHaveBeenCalledWith('/unconnected-registrar-rules/standing');
  });

  it('never returns a missing list: the API sends null for an empty one', async () => {
    get.mockResolvedValue({ data: { pollQueueWarning: 1000, held: null, pollQueues: null } });
    await expect(getUnconnectedRegistrarStanding()).resolves.toEqual({ pollQueueWarning: 1000, held: [], pollQueues: [] });
  });
});

describe('areDefaultUnconnectedRegistrarRules', () => {
  it('reads the zero time as "never set"', () => {
    expect(areDefaultUnconnectedRegistrarRules({ updatedAt: '0001-01-01T00:00:00Z' })).toBe(true);
    expect(areDefaultUnconnectedRegistrarRules({ updatedAt: '' })).toBe(true);
    expect(areDefaultUnconnectedRegistrarRules({ updatedAt: '2026-12-21T10:00:00Z' })).toBe(false);
  });
});
