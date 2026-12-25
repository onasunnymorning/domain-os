import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, within } from '@testing-library/react';
import { FamiliesTab } from '../FamiliesTab';
import * as eppHooks from '@/lib/hooks/useEPP';
import type { RegistrarFamily } from '@/lib/types/epp';

const push = vi.fn();
vi.mock('next/navigation', () => ({ useRouter: () => ({ push }) }));
vi.mock('../FamilyReportCard', () => ({ FamilyReportCard: () => null }));
vi.mock('../FamilySuggestionsCard', () => ({ FamilySuggestionsCard: () => <div>the suggestions</div> }));
vi.mock('@/lib/hooks/useEPP', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useEPP')>();
  return { ...actual, useRegistrarFamilies: vi.fn(), useRegistrarFamilySuggestions: vi.fn() };
});

const family = (name: string, extra: Partial<RegistrarFamily> = {}): RegistrarFamily => ({
  name,
  members: [],
  updated_at: '2026-12-01T00:00:00Z',
  ...extra,
});

const acme = family('acme', { display_name: 'Acme Group', description: 'Acme and its resellers', epp_policy: 'high-volume', members: ['146-acme', '147-acme2', '148-acme3', '149-acme4'] });
const solo = family('solo', { members: ['900-solo'] });

describe('FamiliesTab', () => {
  const families = (data: unknown, extra: object = {}) =>
    vi.mocked(eppHooks.useRegistrarFamilies).mockReturnValue({ data, isLoading: false, error: null, refetch: vi.fn(), ...extra } as any);
  const suggestions = (data: unknown) => vi.mocked(eppHooks.useRegistrarFamilySuggestions).mockReturnValue({ data } as any);
  const row = (name: string) => screen.getByRole('link', { name }).closest('tr') as HTMLElement;

  beforeEach(() => {
    vi.clearAllMocks();
    suggestions(undefined);
  });

  it('lists each family with its policy and members, and opens one from its row', () => {
    families([acme, solo]);
    render(<FamiliesTab />);

    expect(screen.getByRole('link', { name: 'acme' })).toHaveAttribute('href', '/registrar-families/acme');
    expect(within(row('acme')).getByText('Acme Group')).toBeInTheDocument();
    expect(within(row('acme')).getByText('high-volume')).toBeInTheDocument();
    expect(within(row('acme')).getByText('4 registrars')).toBeInTheDocument();
    expect(within(row('acme')).getByText('146-acme, 147-acme2, 148-acme3, …')).toBeInTheDocument();
    expect(within(row('solo')).getByText('None')).toBeInTheDocument();
    expect(within(row('solo')).getByText('1 registrar')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'New family' })).toHaveAttribute('href', '/new-registrar-family');

    fireEvent.click(within(row('solo')).getByText('1 registrar'));
    expect(push).toHaveBeenCalledWith('/registrar-families/solo');
  });

  it('narrows the list by a search and by EPP policy', () => {
    families([acme, solo]);
    render(<FamiliesTab />);

    // A member's client ID finds its family.
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search families' }), { target: { value: '900-SOLO' } });
    expect(screen.queryByRole('link', { name: 'acme' })).toBeNull();
    expect(screen.getByRole('link', { name: 'solo' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'EPP policy: Any' }));
    fireEvent.click(screen.getByRole('option', { name: 'high-volume' }));
    expect(screen.getByRole('status')).toHaveTextContent('No families match these filters');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    fireEvent.click(screen.getByRole('button', { name: 'EPP policy: Any' }));
    fireEvent.click(screen.getByRole('option', { name: 'None' }));
    expect(screen.queryByRole('link', { name: 'acme' })).toBeNull();
    expect(screen.getByRole('link', { name: 'solo' })).toBeInTheDocument();
  });

  it('says so when there are no families, and when they cannot be read', () => {
    families([]);
    const { unmount } = render(<FamiliesTab />);
    expect(screen.getByRole('status')).toHaveTextContent('No families yet.');
    unmount();

    families(undefined, { error: { response: { status: 500, data: { error: 'db down' } } } });
    render(<FamiliesTab />);
    expect(screen.getByRole('alert')).toHaveTextContent(/The families could not be shown.*db down/);
  });

  it('keeps the catalogue suggestions one control away, and only when there are any', () => {
    families([acme]);
    const { unmount } = render(<FamiliesTab />);
    expect(screen.queryByRole('button', { name: /suggested|dismissed/ })).toBeNull();
    unmount();

    suggestions({ suggestions: [{ id: 'a' }, { id: 'b' }], dismissed: 1 });
    render(<FamiliesTab />);
    const toggle = screen.getByRole('button', { name: '2 suggested' });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('the suggestions')).toBeNull();
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('the suggestions')).toBeInTheDocument();
  });

  it('offers the dismissed suggestions when none are waiting', () => {
    families([acme]);
    suggestions({ suggestions: [], dismissed: 3 });
    render(<FamiliesTab />);
    expect(screen.getByRole('button', { name: '3 dismissed' })).toBeInTheDocument();
  });
});
