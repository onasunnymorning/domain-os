import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { WorkflowMeta } from '@/lib/api/workflows';

const params = { current: new URLSearchParams() };

vi.mock('next/navigation', () => ({
  useSearchParams: () => params.current,
}));

vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

// The launch dialogs have their own data needs; the page only decides which workflow they get.
vi.mock('@/components/workflows/WorkflowLaunchForm', () => ({
  WorkflowLaunchForm: ({ workflow }: { workflow: WorkflowMeta | null }) =>
    workflow ? <div data-testid="launch-form">{workflow.key}</div> : null,
}));
vi.mock('@/components/workflows/SerialDriftDialog', () => ({
  SerialDriftDialog: ({ workflow }: { workflow: WorkflowMeta | null }) =>
    workflow ? <div data-testid="drift-dialog">{workflow.key}</div> : null,
}));

const registry: WorkflowMeta[] = [
  {
    key: 'escrow-import',
    name: 'TLD Import',
    description: 'Parse, stage, QA, and ingest escrow deposit data',
    queue: 'heavy-batch',
    category: 'data',
    tags: ['data', 'GO'],
    hasSignal: true,
    scheduled: false,
    steps: [{ key: 'validate', label: 'Validate Escrow Source' }],
    docMarkdown: '# TLD Import',
  },
  {
    key: 'serial-drift',
    name: 'Serial Drift Monitor',
    description: 'Compares SOA serials',
    queue: 'fast-ops',
    category: 'operations',
    tags: ['operations', 'dns', 'GO'],
    hasSignal: false,
    scheduled: false,
    steps: [],
  },
  {
    key: 'refresh-tmch',
    name: 'Refresh TMCH Data',
    description: 'Fetches the Trademark Clearinghouse CA bundle',
    queue: 'scheduled',
    category: 'data',
    tags: ['data', 'launch', 'tmch'],
    hasSignal: false,
    scheduled: true,
    scheduleInfo: 'Every TMCH_REFRESH_INTERVAL (default 6h)',
    scheduleId: 'refresh-tmch',
    steps: [],
  },
];

vi.mock('@/lib/api/workflows', () => ({
  getWorkflowRegistry: vi.fn(async () => ({ items: registry, count: registry.length })),
}));

import WorkflowsPage from '../page';

async function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <WorkflowsPage />
    </QueryClientProvider>
  );
  await screen.findByText('TLD Import');
}

const rowNames = () =>
  screen.getAllByTestId('workflow-row').map((row) => within(row).getAllByRole('button')[0].textContent);

describe('Workflow Launchpad', () => {
  beforeEach(() => {
    params.current = new URLSearchParams();
    Element.prototype.scrollIntoView = vi.fn();
  });

  it('lists on-demand workflows before scheduled ones', async () => {
    await renderPage();

    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);
    expect(headings).toEqual(['On demand2', 'Scheduled1']);
    expect(screen.getAllByTestId('workflow-row')).toHaveLength(3);
    expect(screen.getByRole('button', { name: 'Launch: TLD Import' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Run now: Refresh TMCH Data' })).toBeInTheDocument();
  });

  it('shows the interval in the list, not the setting that holds it', async () => {
    await renderPage();

    expect(screen.getByText('Every 6 hours')).toBeInTheDocument();
    expect(screen.queryByText(/TMCH_REFRESH_INTERVAL/)).not.toBeInTheDocument();
  });

  it('narrows the list as you type and says how many are left', async () => {
    await renderPage();

    fireEvent.change(screen.getByRole('searchbox', { name: 'Search workflows' }), {
      target: { value: 'tmch' },
    });

    expect(screen.getAllByTestId('workflow-row')).toHaveLength(1);
    expect(rowNames()[0]).toContain('Refresh TMCH Data');
    expect(screen.getByRole('status')).toHaveTextContent('1 of 3 workflows');
    expect(screen.queryByRole('heading', { name: /On demand/ })).not.toBeInTheDocument();
  });

  it('combines the kind and area filters', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'On demand' }));
    expect(screen.getAllByTestId('workflow-row')).toHaveLength(2);

    const areas = screen.getByRole('group', { name: 'Area' });
    fireEvent.click(within(areas).getByRole('button', { name: /dns/ }));
    expect(screen.getAllByTestId('workflow-row')).toHaveLength(1);

    fireEvent.click(within(areas).getByRole('button', { name: /launch/ }));
    expect(screen.queryAllByTestId('workflow-row')).toHaveLength(0);

    fireEvent.click(screen.getByRole('button', { name: 'Clear search and filters' }));
    expect(screen.getAllByTestId('workflow-row')).toHaveLength(3);
  });

  it('opens a row to show what the list leaves out', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: /Refresh TMCH Data.*Every 6 hours/ }));

    expect(screen.getByText('TMCH_REFRESH_INTERVAL')).toBeInTheDocument();
    expect(screen.getByText('scheduled')).toBeInTheDocument();
  });

  it('launches the first match on Enter, and nothing when the search is empty', async () => {
    await renderPage();
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });

    fireEvent.keyDown(search, { key: 'Enter' });
    expect(screen.queryByTestId('launch-form')).not.toBeInTheDocument();

    fireEvent.change(search, { target: { value: 'import' } });
    fireEvent.keyDown(search, { key: 'Enter' });
    expect(screen.getByTestId('launch-form')).toHaveTextContent('escrow-import');
  });

  it('ignores Enter from a held key or an IME confirming its text', async () => {
    await renderPage();
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    fireEvent.change(search, { target: { value: 'import' } });

    fireEvent.keyDown(search, { key: 'Enter', repeat: true });
    fireEvent.keyDown(search, { key: 'Enter', isComposing: true });

    expect(screen.queryByTestId('launch-form')).not.toBeInTheDocument();
  });

  it('says a workflow with a confirmation step pauses, not that it changes nothing first', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: /^TLD Import/ }));

    expect(screen.getByText('Pauses part-way and waits for your confirmation')).toBeInTheDocument();
  });

  it('sends the serial drift workflow to its own dialog', async () => {
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Launch: Serial Drift Monitor' }));

    expect(screen.getByTestId('drift-dialog')).toHaveTextContent('serial-drift');
    expect(screen.queryByTestId('launch-form')).not.toBeInTheDocument();
  });

  it('focuses the search box on "/"', async () => {
    await renderPage();

    fireEvent.keyDown(document.body, { key: '/' });

    expect(screen.getByRole('searchbox', { name: 'Search workflows' })).toHaveFocus();
  });

  it('opens and scrolls to the workflow a global search result names', async () => {
    params.current = new URLSearchParams('highlight=refresh-tmch');
    await renderPage();

    expect(screen.getByRole('button', { name: /Refresh TMCH Data.*Every 6 hours/ })).toHaveAttribute(
      'aria-expanded',
      'true'
    );
    await vi.waitFor(() => expect(Element.prototype.scrollIntoView).toHaveBeenCalled());
  });
});
