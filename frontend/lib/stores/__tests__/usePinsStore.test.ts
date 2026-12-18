import { beforeEach, describe, expect, it } from 'vitest';
import { MAX_PINS, usePinsStore } from '../usePinsStore';

const club = { href: '/portfolio?tld=club&period=90d', label: '.club · Last 90 days' };
const all = { href: '/portfolio', label: 'All TLDs · Month to date' };

describe('usePinsStore', () => {
  beforeEach(() => {
    localStorage.clear();
    usePinsStore.setState({ pins: [] });
  });

  it('pins a view once', () => {
    usePinsStore.getState().pin(club);
    usePinsStore.getState().pin(club);
    expect(usePinsStore.getState().pins).toEqual([club]);
    expect(usePinsStore.getState().isPinned(club.href)).toBe(true);
  });

  it('toggles a pin off again', () => {
    usePinsStore.getState().toggle(club);
    usePinsStore.getState().toggle(all);
    usePinsStore.getState().toggle(club);
    expect(usePinsStore.getState().pins).toEqual([all]);
  });

  it('keeps the newest pins when the list is full', () => {
    for (let i = 0; i < MAX_PINS + 2; i++) {
      usePinsStore.getState().pin({ href: `/portfolio?tld=t${i}`, label: `t${i}` });
    }
    const pins = usePinsStore.getState().pins;
    expect(pins).toHaveLength(MAX_PINS);
    expect(pins[0].label).toBe('t2');
    expect(pins.at(-1)!.label).toBe(`t${MAX_PINS + 1}`);
  });

  it('survives a reload: what was saved is restored', async () => {
    usePinsStore.getState().pin(club);
    const saved = localStorage.getItem('pins-store');
    expect(saved).toContain('tld=club');

    usePinsStore.setState({ pins: [] });
    localStorage.setItem('pins-store', saved!);
    await usePinsStore.persist.rehydrate();
    expect(usePinsStore.getState().pins).toEqual([club]);
  });
});
