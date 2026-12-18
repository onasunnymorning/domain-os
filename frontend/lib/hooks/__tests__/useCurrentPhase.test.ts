import { beforeEach, describe, expect, it, vi } from 'vitest';
import { phasesApi } from '@/lib/api/phases';
import type { Phase } from '@/lib/types/phase';
import { fetchCurrentPhase } from '../useCurrentPhase';

vi.mock('@/lib/api/phases', () => ({
  phasesApi: { listActiveByTLD: vi.fn(), getPhase: vi.fn() },
}));

// The active list sends `prices: null`, whatever the type says.
const phase = (name: string, type: 'GA' | 'Launch', prices: unknown = null) =>
  ({ name, type, prices }) as Phase;

describe('fetchCurrentPhase', () => {
  beforeEach(() => {
    vi.mocked(phasesApi.listActiveByTLD).mockReset();
    vi.mocked(phasesApi.getPhase).mockReset();
  });

  it('reads the phase by name, because the active list leaves prices out', async () => {
    vi.mocked(phasesApi.listActiveByTLD).mockResolvedValue({ Data: [phase('ga', 'GA')] });
    const priced = phase('ga', 'GA', [{ currency: 'USD', registrationAmount: 1200, renewalAmount: 1450 }]);
    vi.mocked(phasesApi.getPhase).mockResolvedValue(priced);

    expect(await fetchCurrentPhase('shop')).toBe(priced);
    expect(phasesApi.getPhase).toHaveBeenCalledWith('shop', 'ga');
  });

  it('prefers a running launch phase to GA', async () => {
    vi.mocked(phasesApi.listActiveByTLD).mockResolvedValue({ Data: [phase('ga', 'GA'), phase('sunrise', 'Launch')] });
    vi.mocked(phasesApi.getPhase).mockResolvedValue(phase('sunrise', 'Launch'));
    await fetchCurrentPhase('shop');
    expect(phasesApi.getPhase).toHaveBeenCalledWith('shop', 'sunrise');
  });

  it('is null when no phase is running, without a second request', async () => {
    vi.mocked(phasesApi.listActiveByTLD).mockResolvedValue({ Data: [] });
    expect(await fetchCurrentPhase('shop')).toBeNull();
    expect(phasesApi.getPhase).not.toHaveBeenCalled();
  });
});
