import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { launchWorkflow, type WorkflowMeta } from '@/lib/api/workflows';
import {
  WorkflowLaunchForm,
  registryReportCount,
  registryReportMonths,
  registryReportParams,
  registryReportTLDs,
} from '../WorkflowLaunchForm';

vi.mock('@/lib/api/workflows', () => ({ launchWorkflow: vi.fn() }));
vi.mock('@/lib/api/escrow-runs', () => ({
  listEscrowValidations: vi.fn(),
  startEscrowSanitization: vi.fn(),
  startEscrowValidation: vi.fn(),
}));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('posthog-js', () => ({ default: { capture: vi.fn(), captureException: vi.fn() } }));

const launchMock = vi.mocked(launchWorkflow);

const workflow = {
  key: 'refresh-registry-reports',
  name: 'Refresh Registry Reports',
  description: 'Fetches the monthly reports',
} as WorkflowMeta;

describe('registry reports launch parameters', () => {
  it('reads TLDs separated by commas or spaces, once each, without a leading dot', () => {
    expect(registryReportTLDs(' Accountant, .accountants\naccountant ')).toEqual(['accountant', 'accountants']);
    expect(registryReportTLDs('')).toEqual([]);
    expect(registryReportTLDs(undefined)).toEqual([]);
  });

  it('counts the months of a range, both ends included', () => {
    expect(registryReportMonths('2026-07', undefined)).toBe(1);
    expect(registryReportMonths('2026-07', '2026-08')).toBe(2);
    expect(registryReportMonths('2025-11', '2026-02')).toBe(4);
  });

  it('counts nothing for a range that is missing or ends before it starts', () => {
    expect(registryReportMonths(undefined, '2026-08')).toBe(0);
    expect(registryReportMonths('2026-08', '2026-07')).toBe(0);
    expect(registryReportMonths('202607', undefined)).toBe(0);
  });

  it('sends nothing for what is due, whatever was typed before', () => {
    expect(registryReportParams({})).toEqual({});
    expect(registryReportParams({ mode: 'due', tldsText: 'accountant', from: '2026-07' })).toEqual({});
  });

  it('sends the TLDs and the months of a backfill', () => {
    expect(registryReportParams({ mode: 'backfill', tldsText: 'accountant accountants', from: '2026-07', to: '2026-08' })).toEqual({
      tlds: ['accountant', 'accountants'],
      from: '2026-07',
      to: '2026-08',
    });
    expect(registryReportParams({ mode: 'backfill', tldsText: 'accountant', from: '2026-07' })).toEqual({
      tlds: ['accountant'],
      from: '2026-07',
    });
  });
});

describe('registry report kinds', () => {
  const backfill = { mode: 'backfill', tldsText: 'accountant accountants', from: '2026-07', to: '2026-08' };

  it('asks for both kinds unless one is chosen, and names only a single kind', () => {
    expect(registryReportParams(backfill)).not.toHaveProperty('kinds');
    expect(registryReportParams({ ...backfill, kind: 'both' })).not.toHaveProperty('kinds');
    expect(registryReportParams({ ...backfill, kind: 'activity' }).kinds).toEqual(['activity']);
    expect(registryReportParams({ ...backfill, kind: 'transactions' }).kinds).toEqual(['transactions']);
  });

  it('counts each kind as a report', () => {
    expect(registryReportCount(backfill)).toBe(8);
    expect(registryReportCount({ ...backfill, kind: 'activity' })).toBe(4);
    expect(registryReportCount({ mode: 'backfill', tldsText: '', from: '2026-07' })).toBe(0);
  });
});

describe('WorkflowLaunchForm for refresh-registry-reports', () => {
  beforeEach(() => {
    launchMock.mockReset();
    launchMock.mockResolvedValue({ workflowId: 'wf-1', runId: 'run-1' } as never);
  });

  it('asks what to fetch instead of only confirming', () => {
    render(<WorkflowLaunchForm workflow={workflow} onClose={vi.fn()} onLaunched={vi.fn()} />);
    expect(screen.getByText('What to fetch')).toBeInTheDocument();
    expect(screen.queryByText(/now\?/)).not.toBeInTheDocument();
  });

  it('launches what is due with no parameters', async () => {
    const onLaunched = vi.fn();
    render(<WorkflowLaunchForm workflow={workflow} onClose={vi.fn()} onLaunched={onLaunched} />);
    await userEvent.click(screen.getByRole('button', { name: /launch workflow/i }));
    await waitFor(() => expect(launchMock).toHaveBeenCalledWith('refresh-registry-reports', {}));
    expect(onLaunched).toHaveBeenCalled();
  });

  it('opens as a backfill for the TLDs a link names, and launches nothing by itself', async () => {
    render(
      <WorkflowLaunchForm
        workflow={workflow}
        onClose={vi.fn()}
        onLaunched={vi.fn()}
        initialParams={{ mode: 'backfill', tldsText: 'accountant' }}
      />,
    );
    expect(await screen.findByDisplayValue('accountant')).toBeInTheDocument();
    expect(launchMock).not.toHaveBeenCalled();
  });
});
