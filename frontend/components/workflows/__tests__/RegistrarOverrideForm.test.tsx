import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { getRegistrarByClID, getRegistrars } from '@/lib/api/registrars';
import { signalWorkflow, terminateWorkflow } from '@/lib/api/workflows';
import { RegistrarOverrideForm, type UnmappedRegistrar } from '../RegistrarOverrideForm';

vi.mock('@/lib/api/workflows', () => ({ signalWorkflow: vi.fn(), terminateWorkflow: vi.fn() }));
vi.mock('@/lib/api/registrars', () => ({
  getRegistrars: vi.fn(),
  getRegistrarByClID: vi.fn(),
  getIANARegistrarByGurID: vi.fn(),
}));
vi.mock('@/lib/api/client', () => ({ apiClient: { post: vi.fn() } }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() } }));

const signal = vi.mocked(signalWorkflow);
const terminate = vi.mocked(terminateWorkflow);
const search = vi.mocked(getRegistrars);
const lookup = vi.mocked(getRegistrarByClID);

const KEY = 'registrarOverrides:wf-1';

const unmapped: UnmappedRegistrar[] = [
  { escrowId: 'H509', name: 'Hello Internet Corp', gurId: 21607, domainCount: 9999, hostCount: 440, contactCount: 11370 },
  { escrowId: 'H521', name: 'CLICK PANDA SAS', gurId: 999999, domainCount: 698, hostCount: 45, contactCount: 709 },
];

function renderForm(workflowId = 'wf-1', registrars = unmapped) {
  return render(
    <RegistrarOverrideForm workflowId={workflowId} unmappedRegistrars={registrars} onSignalSent={() => {}} />
  );
}

const saved = () => JSON.parse(localStorage.getItem(KEY) ?? 'null');

describe('RegistrarOverrideForm saved selections', () => {
  beforeEach(() => {
    localStorage.clear();
    signal.mockReset();
    signal.mockResolvedValue(undefined as never);
    terminate.mockReset();
    terminate.mockResolvedValue(undefined as never);
    lookup.mockReset();
    lookup.mockResolvedValue({} as never);
    search.mockReset();
    search.mockResolvedValue({ Data: [{ ClID: '21607-hello', Name: 'Hello Internet Corp', GurID: 21607 }] } as never);
  });

  it('keeps a selection when the form is left and opened again', async () => {
    const first = renderForm();
    await userEvent.click(screen.getAllByRole('combobox')[0]);
    await userEvent.click(await screen.findByText(/Hello Internet Corp \(21607-hello\)/));
    await waitFor(() => expect(saved()).toEqual({ 'Hello Internet Corp': '21607-hello' }));

    first.unmount();
    renderForm();

    expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('21607-hello');
    expect(screen.getByRole('button', { name: /apply 1 override & continue/i })).toBeEnabled();
  });

  it('forgets a selection that is cleared', async () => {
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello' }));
    renderForm();
    await userEvent.click(screen.getByTitle('Clear override'));
    await waitFor(() => expect(localStorage.getItem(KEY)).toBeNull());
  });

  it('does not show one workflow the selections of another', () => {
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello' }));
    renderForm('wf-2');
    expect(screen.getByRole('button', { name: /apply overrides & continue/i })).toBeDisabled();
  });

  it('sends only selections for registrars that are still unmapped, and keeps the others saved', async () => {
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello', 'Gone Registrar': 'gone' }));
    const first = renderForm('wf-1', []);
    first.unmount();
    expect(saved()).toEqual({ 'Hello Internet Corp': '21607-hello', 'Gone Registrar': 'gone' });

    renderForm();
    await userEvent.click(screen.getByRole('button', { name: /apply 1 override & continue/i }));
    await waitFor(() =>
      expect(signal).toHaveBeenCalledWith('wf-1', 'ProvideRegistrarOverrides', { 'Hello Internet Corp': '21607-hello' })
    );
  });

  it.each([
    ['applying', /apply 1 override & continue/i],
    ['skipping', /skip & continue/i],
    ['stopping', /stop here for now/i],
  ])('forgets the selections after %s', async (_, button) => {
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello' }));
    renderForm();
    await userEvent.click(screen.getByRole('button', { name: button }));
    await waitFor(() => expect(localStorage.getItem(KEY)).toBeNull());
  });

  it('keeps the selections when the signal fails', async () => {
    signal.mockRejectedValueOnce(new Error('temporal down'));
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello' }));
    renderForm();
    await userEvent.click(screen.getByRole('button', { name: /apply 1 override & continue/i }));
    await waitFor(() => expect(signal).toHaveBeenCalled());
    expect(saved()).toEqual({ 'Hello Internet Corp': '21607-hello' });
  });

  it('drops a restored selection whose registrar no longer exists', async () => {
    lookup.mockImplementation(async (clid) => {
      if (clid === 'gone') throw { response: { status: 404 } };
      return {} as never;
    });
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello', 'CLICK PANDA SAS': 'gone' }));
    renderForm();
    await waitFor(() => expect(saved()).toEqual({ 'Hello Internet Corp': '21607-hello' }));
    expect(screen.getByRole('button', { name: /apply 1 override & continue/i })).toBeEnabled();
  });

  it('keeps a restored selection when the registrar cannot be checked', async () => {
    lookup.mockRejectedValue({ response: { status: 503 } });
    localStorage.setItem(KEY, JSON.stringify({ 'Hello Internet Corp': '21607-hello' }));
    renderForm();
    await waitFor(() => expect(lookup).toHaveBeenCalledWith('21607-hello'));
    expect(saved()).toEqual({ 'Hello Internet Corp': '21607-hello' });
    expect(screen.getByRole('button', { name: /apply 1 override & continue/i })).toBeEnabled();
  });

  it('starts empty when what is stored cannot be read', () => {
    localStorage.setItem(KEY, 'not json');
    renderForm();
    expect(screen.getByRole('button', { name: /apply overrides & continue/i })).toBeDisabled();
  });
});
