import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { toast } from 'sonner';
import { FamilyEditorPage } from '../FamilyEditorPage';
import type { FamilyFormValues } from '../FamilyForm';
import * as hooks from '@/lib/hooks/useEPP';

// What the (mocked) form submits.
const form = vi.hoisted(() => ({ values: null as unknown }));

vi.mock('@/lib/hooks/useEPP', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useEPP')>();
  return {
    ...actual,
    useRegistrarFamily: vi.fn(),
    useSaveRegistrarFamily: vi.fn(),
    useAssignRegistrarFamilyEPPPolicy: vi.fn(),
    useDeleteRegistrarFamily: vi.fn(),
  };
});
vi.mock('@/components/layout/DashboardLayout', () => ({ DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div> }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('../FamilyMembersCard', () => ({ FamilyMembersCard: () => null }));
vi.mock('../FamilyForm', () => ({
  FamilyForm: ({ onSave, nameLocked }: { onSave: (v: FamilyFormValues) => Promise<void>; nameLocked?: boolean }) => (
    <button data-name-locked={nameLocked ? 'yes' : 'no'} onClick={() => onSave(form.values as FamilyFormValues)}>submit</button>
  ),
}));

const values = (over: Partial<FamilyFormValues> = {}): FamilyFormValues => ({
  name: 'acme',
  displayName: 'Acme Group',
  description: '',
  policy: '',
  members: ['rar-a'],
  ...over,
});

describe('FamilyEditorPage', () => {
  const save = vi.fn();
  const assign = vi.fn();
  beforeEach(() => {
    vi.clearAllMocks();
    save.mockResolvedValue({ name: 'acme', members: ['rar-a'], updated_at: '2026-12-12T10:00:00Z' });
    assign.mockResolvedValue({});
    vi.mocked(hooks.useRegistrarFamily).mockReturnValue({ data: undefined, dataUpdatedAt: 0, isFetching: false } as any);
    vi.mocked(hooks.useSaveRegistrarFamily).mockReturnValue({ mutateAsync: save, isPending: false } as any);
    vi.mocked(hooks.useAssignRegistrarFamilyEPPPolicy).mockReturnValue({ mutateAsync: assign, isPending: false } as any);
    vi.mocked(hooks.useDeleteRegistrarFamily).mockReturnValue({ mutateAsync: vi.fn(), isPending: false } as any);
  });

  it('creates a family that only groups: the family is saved and no policy is assigned', async () => {
    form.values = values();
    render(<FamilyEditorPage creating />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Family acme created.'));
    expect(save).toHaveBeenCalledWith({
      name: 'acme',
      body: { display_name: 'Acme Group', description: '', members: ['rar-a'] },
      createOnly: true,
      ifUnchangedSince: undefined,
    });
    expect(assign).not.toHaveBeenCalled();
  });

  it('assigns the policy after the family, when one was chosen', async () => {
    form.values = values({ policy: 'gold' });
    render(<FamilyEditorPage creating />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(assign).toHaveBeenCalledWith({ name: 'acme', policy: 'gold' }));
    expect(save.mock.invocationCallOrder[0]).toBeLessThan(assign.mock.invocationCallOrder[0]);
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
  });

  it('says the family was saved when only the policy change is refused', async () => {
    assign.mockRejectedValue({ response: { status: 403, data: { error: 'this action requires the epp:policy:admin permission' } } });
    form.values = values({ policy: 'gold' });
    render(<FamilyEditorPage creating />);
    expect(screen.getByText('submit')).toHaveAttribute('data-name-locked', 'no');
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());
    expect(vi.mocked(toast.error).mock.calls[0][0]).toMatch(/Family acme was saved, but its EPP policy was not changed: .*epp:policy:admin/);
    expect(toast.success).not.toHaveBeenCalled();
    // The family exists under that name now: the retry must be of the same
    // family, so its name can no longer be changed.
    expect(screen.getByText('submit')).toHaveAttribute('data-name-locked', 'yes');

    // Saving again retries the policy on the family just made: the form is
    // kept, and the second save replaces that version instead of creating.
    assign.mockResolvedValue({});
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Family acme created.'));
    expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ createOnly: false, ifUnchangedSince: '2026-12-12T10:00:00Z' }));
    expect(assign).toHaveBeenCalledTimes(2);
  });

  it('names the family to open when the retry of a create finds it changed by someone else', async () => {
    assign.mockRejectedValueOnce({ response: { status: 403, data: { error: 'no' } } });
    form.values = values({ policy: 'gold' });
    render(<FamilyEditorPage creating />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());

    save.mockRejectedValueOnce({ response: { status: 412, data: { error: 'changed' } } });
    fireEvent.click(screen.getByText('submit'));
    const notice = await screen.findByRole('alert');
    expect(notice).toHaveTextContent(/Family acme was created, and then changed by someone else/);
    expect(screen.getByRole('link', { name: 'Open the family' })).toHaveAttribute('href', '/registrar-families/acme');
    expect(assign).toHaveBeenCalledTimes(1);
  });

  it('changes the policy alone without saving the family, which needs another permission', async () => {
    const query = { data: { name: 'acme', display_name: 'Acme Group', epp_policy: 'gold', members: ['rar-b', 'rar-a'], updated_at: '2026-12-12T09:00:00Z' }, dataUpdatedAt: Date.now() + 1000, isFetching: false };
    vi.mocked(hooks.useRegistrarFamily).mockReturnValue(query as any);
    form.values = values({ policy: '', members: ['rar-a', 'rar-b'] });
    render(<FamilyEditorPage name="acme" />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Family acme saved.'));
    expect(save).not.toHaveBeenCalled();
    expect(assign).toHaveBeenCalledWith({ name: 'acme', policy: '' });

    // Refused, it says only the policy was at stake.
    assign.mockRejectedValueOnce({ response: { status: 403, data: { error: 'this action requires the epp:policy:admin permission' } } });
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());
    expect(vi.mocked(toast.error).mock.calls[0][0]).toMatch(/^The EPP policy of family acme was not changed: /);
    expect(save).not.toHaveBeenCalled();
  });

  it('saves the family again when an edit is taken back after its policy change failed', async () => {
    const query = { data: { name: 'acme', display_name: 'Acme Group', epp_policy: 'gold', members: ['rar-a'], updated_at: '2026-12-12T09:00:00Z' }, dataUpdatedAt: Date.now() + 1000, isFetching: false };
    vi.mocked(hooks.useRegistrarFamily).mockReturnValue(query as any);
    // The description is edited and saved; the policy change is refused.
    assign.mockRejectedValueOnce({ response: { status: 403, data: { error: 'no' } } });
    form.values = values({ policy: '', description: 'edited' });
    render(<FamilyEditorPage name="acme" />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());
    expect(save).toHaveBeenCalledTimes(1);

    // Taken back, the form equals what was loaded but not what is stored:
    // the family is saved again, on the version the first save returned.
    form.values = values({ policy: '', description: '' });
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Family acme saved.'));
    expect(save).toHaveBeenCalledTimes(2);
    expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ body: expect.objectContaining({ description: '' }), ifUnchangedSince: '2026-12-12T10:00:00Z' }));
    expect(assign).toHaveBeenCalledTimes(2);
  });

  it('leaves the policy alone when the form did not change it, whatever it has become meanwhile', async () => {
    // The form loaded the family with gold; someone removed the policy since, and the query refetched.
    const loadedAt = Date.now() + 1000;
    const query = { data: { name: 'acme', epp_policy: 'gold', members: ['rar-a'], updated_at: '2026-12-12T09:00:00Z' }, dataUpdatedAt: loadedAt, isFetching: false };
    vi.mocked(hooks.useRegistrarFamily).mockReturnValue(query as any);
    form.values = values({ policy: 'gold', description: 'edited' });
    const { rerender } = render(<FamilyEditorPage name="acme" />);
    vi.mocked(hooks.useRegistrarFamily).mockReturnValue({ ...query, data: { ...query.data, epp_policy: undefined }, dataUpdatedAt: loadedAt + 5 } as any);
    rerender(<FamilyEditorPage name="acme" />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Family acme saved.'));
    expect(assign).not.toHaveBeenCalled();
  });

  it('assigns nothing when the family is not saved', async () => {
    save.mockRejectedValue({ response: { status: 409, data: { error: 'the registrar is in another family: rar-a is in other' } } });
    form.values = values({ policy: 'gold' });
    render(<FamilyEditorPage creating />);
    fireEvent.click(screen.getByText('submit'));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());
    expect(assign).not.toHaveBeenCalled();
  });
});
