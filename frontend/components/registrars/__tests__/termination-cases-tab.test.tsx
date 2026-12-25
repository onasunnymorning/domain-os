import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, render, screen, fireEvent, within } from '@testing-library/react';
import { toast } from 'sonner';
import { TerminationCasesTab } from '../termination-cases-tab';
import * as hooks from '@/lib/hooks/useRegistrars';
import type { RegistrarTerminationCase } from '@/lib/types/registrar';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('@/lib/hooks/useRegistrars');

const waiting: RegistrarTerminationCase = {
  ID: 4,
  ClID: '381-gone',
  GurID: 381,
  RegistrarName: 'Gone Registrar Inc.',
  OpenedAt: '2026-12-20T02:00:00Z',
  Domains: [
    { TLD: 'example', Domains: 120 },
    { TLD: 'shop', Domains: 3 },
  ],
  Destinations: [],
};
const decided: RegistrarTerminationCase = {
  ...waiting,
  ID: 5,
  ClID: '500-out',
  GurID: 500,
  RegistrarName: 'Out Ltd',
  Destinations: [{ GurID: 146, ClID: '146-gain', RegistrarName: 'Gaining Registrar LLC', TLDs: ['example', 'shop'] }],
  DestinationSetAt: '2026-12-21T12:00:00Z',
  DestinationSetBy: 'operator@registry.example',
};
const closed: RegistrarTerminationCase = { ...waiting, ID: 6, ClID: '600-done', RegistrarName: 'Done Ltd', ClosedAt: '2026-12-01T00:00:00Z' };

describe('TerminationCasesTab', () => {
  const mutate = vi.fn();
  const cases = (data: unknown, extra: object = {}) =>
    vi.mocked(hooks.useTerminationCases).mockReturnValue({ data, isLoading: false, ...extra } as any);

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(hooks.useSetTerminationDestination).mockReturnValue({ mutate, isPending: false } as any);
  });

  it('says there is nothing open, and links to where ICANN names the gaining registrar', () => {
    cases([]);
    render(<TerminationCasesTab />);
    expect(screen.getByText(/No open termination cases/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /ICANN bulk transfers/ })).toHaveAttribute(
      'href',
      'https://www.icann.org/en/contracted-parties/accredited-registrars/resources/bulk-transfers',
    );
    expect(screen.getByText(/does not move the domains/)).toBeInTheDocument();
  });

  it('shows a read failure', () => {
    cases(undefined, { error: { response: { status: 500, data: { error: 'db down' } } } });
    render(<TerminationCasesTab />);
    expect(screen.getByText('db down')).toBeInTheDocument();
  });

  it('lists each case with its domains and what is recorded', () => {
    cases([waiting, decided, closed]);
    render(<TerminationCasesTab />);

    const row = (name: string) => screen.getByText(name).closest('tr') as HTMLElement;
    expect(within(row('Gone Registrar Inc.')).getByText('123')).toBeInTheDocument();
    expect(within(row('Gone Registrar Inc.')).getByText('.example 120 · .shop 3')).toBeInTheDocument();
    expect(within(row('Gone Registrar Inc.')).getByText('Awaiting destination')).toBeInTheDocument();
    expect(within(row('Gone Registrar Inc.')).getByRole('button', { name: 'Record destination' })).toBeInTheDocument();

    expect(within(row('Out Ltd')).getByRole('link', { name: 'Gaining Registrar LLC' })).toHaveAttribute('href', '/registrars/146-gain');
    expect(within(row('Out Ltd')).getByText(/by operator@registry.example · not moved yet/)).toBeInTheDocument();
    expect(within(row('Out Ltd')).getByRole('button', { name: 'Change destination' })).toBeInTheDocument();

    expect(within(row('Done Ltd')).queryByRole('button')).toBeNull();
  });

  it('asks for the closed cases too', () => {
    cases([]);
    render(<TerminationCasesTab />);
    expect(hooks.useTerminationCases).toHaveBeenLastCalledWith(false);
    fireEvent.click(screen.getByRole('button', { name: 'Cases shown: Open cases' }));
    fireEvent.click(screen.getByRole('option', { name: 'All cases' }));
    expect(hooks.useTerminationCases).toHaveBeenLastCalledWith(true);
    expect(screen.getByText('No termination cases.')).toBeInTheDocument();
  });

  it('records one gaining registrar for every TLD', () => {
    cases([waiting]);
    render(<TerminationCasesTab />);
    fireEvent.click(screen.getByRole('button', { name: 'Record destination' }));
    const dialog = screen.getByRole('dialog');

    fireEvent.click(within(dialog).getByRole('button', { name: 'Record destination' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent(/IANA ID/);
    expect(mutate).not.toHaveBeenCalled();

    fireEvent.change(within(dialog).getByLabelText(/Gaining registrar's IANA ID/), { target: { value: '146' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Record destination' }));
    expect(mutate).toHaveBeenCalledWith({ caseID: 4, req: { Destinations: [{ GurID: 146 }] } }, expect.anything());

    act(() => mutate.mock.calls[0][1].onSuccess());
    expect(toast.success).toHaveBeenCalledWith(expect.stringMatching(/No domains have moved/));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('records a different registrar per TLD', () => {
    cases([waiting]);
    render(<TerminationCasesTab />);
    fireEvent.click(screen.getByRole('button', { name: 'Record destination' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.click(within(dialog).getByLabelText(/different registrars for different TLDs/));
    fireEvent.change(within(dialog).getByLabelText(/\.example/), { target: { value: '146' } });
    fireEvent.change(within(dialog).getByLabelText(/\.shop/), { target: { value: '200' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Record destination' }));
    expect(mutate).toHaveBeenCalledWith(
      { caseID: 4, req: { Destinations: [{ GurID: 146, TLDs: ['example'] }, { GurID: 200, TLDs: ['shop'] }] } },
      expect.anything(),
    );
  });

  it('offers to onboard a gaining registrar that is not on the platform, and keeps the dialog open', () => {
    cases([waiting]);
    render(<TerminationCasesTab />);
    fireEvent.click(screen.getByRole('button', { name: 'Record destination' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText(/Gaining registrar's IANA ID/), { target: { value: '999' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Record destination' }));
    const refusal = { response: { status: 409, data: { error: 'gaining registrar is not on the platform: IANA ID 999; onboard it from the directory first' } } };
    act(() => mutate.mock.calls[0][1].onError(refusal));

    expect(within(screen.getByRole('dialog')).getByRole('link', { name: /Onboard IANA 999/ })).toHaveAttribute('href', '/registrars/onboard/999');
    expect(toast.success).not.toHaveBeenCalled();
  });

  it('says so when the permission is missing', () => {
    cases([waiting]);
    render(<TerminationCasesTab />);
    fireEvent.click(screen.getByRole('button', { name: 'Record destination' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText(/Gaining registrar's IANA ID/), { target: { value: '146' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Record destination' }));
    act(() => mutate.mock.calls[0][1].onError({ response: { status: 403, data: { error: 'missing permission registry:platform:admin' } } }));
    expect(within(screen.getByRole('dialog')).getByRole('alert')).toHaveTextContent(/Not allowed/);
  });
});
