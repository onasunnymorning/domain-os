import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { signalWorkflow } from '@/lib/api/workflows';
import { RegistrarReadinessAcknowledgement } from '../RegistrarReadinessAcknowledgement';

vi.mock('@/lib/api/workflows', () => ({ signalWorkflow: vi.fn() }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const signal = vi.mocked(signalWorkflow);

const findings = [
  { rule: 'registrars_provisioned_by_import', message: 'The import provisioned 1 registrar(s) from the directory', affectedCount: 1 },
  { rule: 'sponsors_not_connected', message: '1 of 2 sponsoring registrar(s) are not connected', affectedCount: 1 },
];
const provisioned = [{ escrowId: 'E1', name: 'New Registrar', gurid: 1234, clid: '1234-new', domainCount: 2500 }];

function renderGate() {
  render(<RegistrarReadinessAcknowledgement workflowId="wf-1" findings={findings} provisioned={provisioned} />);
}

describe('RegistrarReadinessAcknowledgement', () => {
  beforeEach(() => {
    signal.mockReset();
    signal.mockResolvedValue(undefined as never);
  });

  it('shows what has to be accepted and the registrars the import provisioned', () => {
    renderGate();
    expect(screen.getByText(findings[0].message)).toBeInTheDocument();
    expect(screen.getByText(findings[1].message)).toBeInTheDocument();
    expect(screen.getByText('1234-new')).toBeInTheDocument();
    expect(screen.getByText('New Registrar')).toBeInTheDocument();
    expect(screen.getByText('2,500')).toBeInTheDocument();
  });

  it('accepting sends the acknowledgement and cannot be sent twice', async () => {
    renderGate();
    await userEvent.click(screen.getByRole('button', { name: /accept and continue/i }));
    await waitFor(() => expect(signal).toHaveBeenCalledWith('wf-1', 'AcknowledgeRegistrarReadiness', true));
    await waitFor(() => expect(screen.getByRole('button', { name: /accept and continue/i })).toBeDisabled());
    expect(screen.getByRole('button', { name: /decline import/i })).toBeDisabled();
  });

  it('declining sends false', async () => {
    renderGate();
    await userEvent.click(screen.getByRole('button', { name: /decline import/i }));
    await waitFor(() => expect(signal).toHaveBeenCalledWith('wf-1', 'AcknowledgeRegistrarReadiness', false));
  });

  it('a failed signal leaves the decision open', async () => {
    signal.mockRejectedValueOnce(new Error('temporal down'));
    renderGate();
    await userEvent.click(screen.getByRole('button', { name: /accept and continue/i }));
    await waitFor(() => expect(signal).toHaveBeenCalled());
    await waitFor(() => expect(screen.getByRole('button', { name: /accept and continue/i })).toBeEnabled());
  });
});
