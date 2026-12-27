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

  it('says the findings are about registrars when all of them are', () => {
    renderGate();
    expect(screen.getByText(/some sponsoring registrars are not ready/i)).toBeInTheDocument();
  });

  it('lists each repaired host name where it is accepted', () => {
    const repaired = {
      rule: 'host_names_repaired',
      message: '2 host name(s) in the deposit had an invisible character in them',
      affectedCount: 2,
      items: [
        { nameInDeposit: 'xn--ns2-uw0a.example.net', stagedAs: 'ns2.example.net', invisibleCharacters: ['U+2060'], links: 3 },
        { nameInDeposit: 'xn--ns3-4m0a.example.net', stagedAs: 'ns3.example.net', invisibleCharacters: ['U+200B'], links: 1, mergedIntoExistingHost: true },
      ],
      itemsNotShown: 7,
    };
    render(<RegistrarReadinessAcknowledgement workflowId="wf-1" findings={[repaired]} provisioned={[]} />);

    // Not a registrar matter, and the screen does not say it is.
    expect(screen.queryByText(/sponsoring registrars are not ready/i)).not.toBeInTheDocument();
    expect(screen.getByText(/findings you have to accept/i)).toBeInTheDocument();

    expect(screen.getByText('xn--ns2-uw0a.example.net')).toBeInTheDocument();
    expect(screen.getByText('ns2.example.net')).toBeInTheDocument();
    expect(screen.getByText('U+2060')).toBeInTheDocument();
    expect(screen.getByText('xn--ns3-4m0a.example.net')).toBeInTheDocument();
    expect(screen.getByText(/the links moved to it/i)).toBeInTheDocument();
    expect(screen.getByText(/7 more are listed in the QA report/i)).toBeInTheDocument();
  });

  it('lists each contact the import filed under another registrar', () => {
    const refiled = {
      rule: 'contacts_refiled_to_sponsor',
      message: '2 contact(s) of 1 registrar(s) that the import could not map are filed under the sponsor',
      affectedCount: 2,
      items: [
        { registrarInDeposit: 'H37493037', registrarName: 'Brandma.co Limited', contact: 'c541506073620192', filedUnder: '1387-1api-gmbh', domains: 1 },
        { registrarInDeposit: 'H37493037', registrarName: 'Brandma.co Limited', contact: 'c181532949045160', filedUnder: '1387-1api-gmbh', domains: 3 },
      ],
      itemsNotShown: 4,
    };
    render(<RegistrarReadinessAcknowledgement workflowId="wf-1" findings={[refiled]} provisioned={[]} />);
    expect(screen.getByText(refiled.message)).toBeInTheDocument();
    expect(screen.getByText('c541506073620192')).toBeInTheDocument();
    expect(screen.getAllByText('Brandma.co Limited')).toHaveLength(2);
    expect(screen.getAllByText('1387-1api-gmbh')).toHaveLength(2);
    expect(screen.getByText('1 domain')).toBeInTheDocument();
    expect(screen.getByText('3 domains')).toBeInTheDocument();
    expect(screen.getByText(/4 more are listed in the QA report/)).toBeInTheDocument();
    expect(screen.getByText(/findings you have to accept/i)).toBeInTheDocument();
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
