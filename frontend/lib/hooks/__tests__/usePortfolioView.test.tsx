import { beforeEach, describe, expect, it, vi } from 'vitest';
import { renderHook } from '@testing-library/react';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { usePortfolioView, viewFromParams, viewQuery } from '../usePortfolioView';

describe('viewQuery and viewFromParams', () => {
  it('the default view has a plain address', () => {
    expect(viewQuery({ tld: null, period: 'mtd', compare: 'previous' })).toBe('');
  });

  it('round-trips a view through the address', () => {
    const view = { tld: 'shop', period: '90d', compare: 'last-year' } as const;
    const query = viewQuery(view);
    expect(query).toBe('?tld=shop&period=90d&compare=last-year');
    expect(viewFromParams(new URLSearchParams(query))).toEqual(view);
  });

  it('falls back to the defaults for anything it does not know', () => {
    expect(viewFromParams(new URLSearchParams('period=forever&compare=nothing'))).toEqual({
      tld: null,
      period: 'mtd',
      compare: 'previous',
    });
  });

  it('normalises the TLD', () => {
    expect(viewFromParams(new URLSearchParams('tld=.SHOP')).tld).toBe('shop');
    expect(viewFromParams(new URLSearchParams('tld=')).tld).toBeNull();
  });
});

describe('usePortfolioView', () => {
  const replace = vi.fn();

  beforeEach(() => {
    replace.mockClear();
    vi.mocked(useRouter).mockReturnValue({ replace } as unknown as ReturnType<typeof useRouter>);
    vi.mocked(usePathname).mockReturnValue('/portfolio');
    vi.mocked(useSearchParams).mockReturnValue(
      new URLSearchParams('period=90d') as unknown as ReturnType<typeof useSearchParams>
    );
  });

  it('reads the view from the address', () => {
    const { result } = renderHook(() => usePortfolioView());
    expect(result.current.view).toEqual({ tld: null, period: '90d', compare: 'previous' });
    expect(result.current.href).toBe('/portfolio?period=90d');
  });

  it('narrowing to a TLD keeps the period', () => {
    const { result } = renderHook(() => usePortfolioView());
    result.current.setView({ tld: 'club' });
    expect(replace).toHaveBeenCalledWith('/portfolio?tld=club&period=90d', { scroll: false });
  });

  it('going back to all TLDs keeps the period too', () => {
    vi.mocked(useSearchParams).mockReturnValue(
      new URLSearchParams('tld=club&period=90d') as unknown as ReturnType<typeof useSearchParams>
    );
    const { result } = renderHook(() => usePortfolioView());
    result.current.setView({ tld: null });
    expect(replace).toHaveBeenCalledWith('/portfolio?period=90d', { scroll: false });
  });

  it('links to other operator views carry the view along', () => {
    const { result } = renderHook(() => usePortfolioView());
    expect(result.current.hrefFor('/portfolio/tlds')).toBe('/portfolio/tlds?period=90d');
    expect(result.current.hrefFor('/portfolio', { tld: 'shop' })).toBe('/portfolio?tld=shop&period=90d');
  });
});
