import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { toast } from 'sonner';
import { FamilySuggestionsCard, describeSuggestion } from '../FamilySuggestionsCard';
import * as hooks from '@/lib/hooks/useEPP';
import type { RegistrarFamilySuggestion } from '@/lib/types/epp';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn(), info: vi.fn() } }));
vi.mock('@/lib/hooks/useEPP', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useEPP')>();
  return {
    ...actual,
    useRegistrarFamilySuggestions: vi.fn(),
    useApplyRegistrarFamilySuggestions: vi.fn(),
    useDismissRegistrarFamilySuggestions: vi.fn(),
    useRestoreRegistrarFamilySuggestions: vi.fn(),
  };
});

const create: RegistrarFamilySuggestion = {
  id: 'create_family:acme',
  kind: 'create_family',
  family: 'acme',
  display_name: 'Acme Group',
  registrars: [
    { clid: 'rar-a', name: 'A', iana_id: 10 },
    { clid: 'rar-b', name: 'B', iana_id: 11 },
  ],
};
const move: RegistrarFamilySuggestion = {
  id: 'move_member:acme:mine:rar-c',
  kind: 'move_member',
  family: 'acme',
  display_name: 'Acme Group',
  from_family: 'mine',
  registrars: [{ clid: 'rar-c', name: 'C', iana_id: 12 }],
  changes_epp_limits: true,
};

describe('FamilySuggestionsCard', () => {
  const apply = vi.fn();
  const dismiss = vi.fn();
  const restore = vi.fn();
  const suggestions = (data: unknown) => vi.mocked(hooks.useRegistrarFamilySuggestions).mockReturnValue({ data } as any);

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(hooks.useApplyRegistrarFamilySuggestions).mockReturnValue({ mutate: apply, isPending: false } as any);
    vi.mocked(hooks.useDismissRegistrarFamilySuggestions).mockReturnValue({ mutate: dismiss, isPending: false } as any);
    vi.mocked(hooks.useRestoreRegistrarFamilySuggestions).mockReturnValue({ mutate: restore, isPending: false } as any);
  });

  it('says what each kind of suggestion would do', () => {
    expect(describeSuggestion(create)).toBe('Create the family Acme Group with 2 registrars');
    expect(describeSuggestion(move)).toBe('Move rar-c from mine to Acme Group');
    expect(describeSuggestion({ ...move, kind: 'add_member', from_family: undefined })).toBe('Add rar-c to Acme Group');
    expect(describeSuggestion({ ...move, kind: 'remove_member', display_name: undefined })).toBe(
      'Remove rar-c from acme: the catalogue no longer lists it',
    );
  });

  it('shows nothing when there is nothing to accept or restore, or the suggestions cannot be read', () => {
    suggestions({ catalogue_as_of: '2026-12-12', suggestions: [], dismissed: 0 });
    const { container, rerender } = render(<FamilySuggestionsCard />);
    expect(container).toBeEmptyDOMElement();

    // 403 for someone who may not manage families: no data.
    suggestions(undefined);
    rerender(<FamilySuggestionsCard />);
    expect(container).toBeEmptyDOMElement();
  });

  it('lists the suggestions, and accepts one, all, or dismisses one', () => {
    suggestions({ catalogue_as_of: '2026-12-12', suggestions: [create, move], dismissed: 0 });
    render(<FamilySuggestionsCard />);

    expect(screen.getByText('2 suggestions')).toBeInTheDocument();
    expect(screen.getByText(/reviewed 2026-12-12/)).toBeInTheDocument();
    expect(screen.getByText('rar-a, rar-b')).toBeInTheDocument();
    expect(screen.getByText('C, IANA ID 12')).toBeInTheDocument();
    expect(screen.getByText('changes EPP limits')).toBeInTheDocument();
    expect(screen.queryByText(/dismissed/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Accept: Move rar-c from mine to Acme Group' }));
    expect(apply.mock.calls[0][0]).toEqual({ ids: ['move_member:acme:mine:rar-c'] });

    fireEvent.click(screen.getByRole('button', { name: 'Accept all' }));
    expect(apply.mock.calls[1][0]).toEqual({ all: true });

    fireEvent.click(screen.getByRole('button', { name: 'Dismiss: Create the family Acme Group with 2 registrars' }));
    expect(dismiss.mock.calls[0][0]).toEqual(['create_family:acme']);
  });

  it('reports what was accepted and what was skipped, with the reason', () => {
    suggestions({ catalogue_as_of: '2026-12-12', suggestions: [create, move], dismissed: 0 });
    render(<FamilySuggestionsCard />);
    fireEvent.click(screen.getByRole('button', { name: 'Accept all' }));

    apply.mock.calls[0][1].onSuccess({ applied: [create], skipped: [{ id: move.id, reason: 'it needs the permission to change EPP limits' }] });
    expect(toast.success).toHaveBeenCalledWith('1 suggestion accepted.');
    expect(toast.warning).toHaveBeenCalledWith('1 suggestion was not applied: it needs the permission to change EPP limits.');

    apply.mock.calls[0][1].onError({ response: { status: 403, data: { error: 'this action requires the registrar:families:admin permission' } } });
    expect(vi.mocked(toast.error).mock.calls[0][0]).toMatch(/registrar:families:admin/);
  });

  it('offers to restore when only dismissed suggestions are left', () => {
    suggestions({ catalogue_as_of: '2026-12-12', suggestions: [], dismissed: 3 });
    render(<FamilySuggestionsCard />);

    expect(screen.queryByRole('button', { name: 'Accept all' })).not.toBeInTheDocument();
    expect(screen.getByText(/3 dismissed suggestions/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Restore' }));
    expect(restore).toHaveBeenCalled();
  });

  it('lists the first 25 until asked for all', () => {
    const many = Array.from({ length: 30 }, (_, i) => ({
      ...move,
      id: `add_member:acme:rar-${i}`,
      kind: 'add_member' as const,
      from_family: undefined,
      registrars: [{ clid: `rar-${i}`, name: `R${i}`, iana_id: 100 + i }],
    }));
    suggestions({ catalogue_as_of: '2026-12-12', suggestions: many, dismissed: 0 });
    render(<FamilySuggestionsCard />);

    expect(screen.getAllByRole('button', { name: /^Accept: / })).toHaveLength(25);
    fireEvent.click(screen.getByRole('button', { name: 'Show all 30' }));
    expect(screen.getAllByRole('button', { name: /^Accept: / })).toHaveLength(30);
  });
});

describe('retryUnlessForbidden', () => {
  it('retries twice, but never a refusal', async () => {
    const { retryUnlessForbidden } = await vi.importActual<typeof import('@/lib/hooks/useEPP')>('@/lib/hooks/useEPP');
    const unauthorised = { response: { status: 401 } };
    expect(retryUnlessForbidden(0, unauthorised)).toBe(true);
    expect(retryUnlessForbidden(1, unauthorised)).toBe(true);
    expect(retryUnlessForbidden(2, unauthorised)).toBe(false);
    expect(retryUnlessForbidden(0, { response: { status: 403 } })).toBe(false);
    expect(retryUnlessForbidden(0, new Error('network'))).toBe(true);
  });
});
