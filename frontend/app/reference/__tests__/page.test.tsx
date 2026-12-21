import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { toast } from 'sonner';
import ReferenceDataPage from '../page';
import { referenceApi, type ReferenceSourceStatus } from '@/lib/api/reference';

vi.mock('@/lib/api/reference', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  referenceApi: {
    status: vi.fn(),
    lookupTLD: vi.fn(),
    searchOperators: vi.fn(),
    refresh: vi.fn(),
    uploadGTLDApplications: vi.fn(),
  },
}));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const status = vi.mocked(referenceApi.status);
const upload = vi.mocked(referenceApi.uploadGTLDApplications);
const refresh = vi.mocked(referenceApi.refresh);
const lookupTLD = vi.mocked(referenceApi.lookupTLD);

const hoursAgo = (h: number) => new Date(Date.now() - h * 3600_000).toISOString();

const gtlds: ReferenceSourceStatus = {
  source: 'icann-gtlds',
  enabled: true,
  stored: { source: 'icann-gtlds', generatedAt: hoursAgo(20), fetchedAt: hoursAgo(1), url: 'https://www.icann.org/gtlds.json', entries: 1276 },
};
const neverUploaded: ReferenceSourceStatus = { source: 'icann-gtld-applications', enabled: true, uploaded: true, stored: null };
const uploaded: ReferenceSourceStatus = {
  ...neverUploaded,
  stored: {
    source: 'icann-gtld-applications',
    generatedAt: hoursAgo(3),
    fetchedAt: hoursAgo(3),
    url: 'upload:gtld-applications-2026-12-20T22-30-36-991Z.csv',
    entries: 2783,
  },
};

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <ReferenceDataPage />
    </QueryClientProvider>
  );

const csv = (name = 'gtld-applications-2026-12-21.csv', size?: number) => {
  const file = new File(['Priority,Primary String\r\n'], name, { type: 'text/csv' });
  if (size !== undefined) Object.defineProperty(file, 'size', { value: size });
  return file;
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('Reference Data page, 2026 round applications', () => {
  it('lists the source as uploaded, with the upload time as its age', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    show();

    const row = await screen.findByRole('row', { name: /2026 round applications/ });
    expect(within(row).getByText('Uploaded by an administrator')).toBeInTheDocument();
    expect(within(row).getByText('uploaded about 3 hours ago')).toBeInTheDocument();
    expect(within(row).getByText('2,783')).toBeInTheDocument();
    expect(within(row).queryByText('Fetched on schedule')).not.toBeInTheDocument();

    const fetchedRow = screen.getByText('Contracted gTLDs').closest('tr')!;
    expect(within(fetchedRow).getByText('Fetched on schedule')).toBeInTheDocument();
  });

  it('shows what is stored, where to get the file and why it is an upload', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    show();

    expect(await screen.findByText(/2,783 applications stored, uploaded about 3 hours ago/)).toHaveTextContent(
      'from gtld-applications-2026-12-20T22-30-36-991Z.csv'
    );
    expect(screen.getByRole('link', { name: /ICANN's applications page/ })).toHaveAttribute(
      'href',
      'https://newgtldprogram-aps.icann.org/applications'
    );
    expect(screen.getByText(/does not allow programs to fetch them, so an administrator downloads the file and uploads it here/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Upload CSV/ })).toBeEnabled();
  });

  it('says so when nothing was uploaded yet', async () => {
    status.mockResolvedValue([gtlds, neverUploaded]);
    show();

    expect(await screen.findByText(/Not uploaded yet/)).toBeInTheDocument();
    const row = screen.getByRole('row', { name: /2026 round applications/ });
    expect(within(row).getByText('never uploaded')).toBeInTheDocument();
  });

  it('uploads the chosen file and reports what was stored', async () => {
    status.mockResolvedValue([gtlds, neverUploaded]);
    upload.mockResolvedValue({ source: 'icann-gtld-applications', stored: 2783, rejected: 0, problems: [], status: uploaded.stored });
    show();

    const file = csv();
    await userEvent.upload(await screen.findByLabelText('Applications CSV file'), file);

    await waitFor(() => expect(upload).toHaveBeenCalledTimes(1));
    expect(upload.mock.calls[0][0]).toBe(file);
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('2,783 applications stored.'));
    // What the page shows comes from the API again after the upload.
    await waitFor(() => expect(status).toHaveBeenCalledTimes(2));
    expect(screen.queryByText(/left out as invalid/)).not.toBeInTheDocument();
  });

  it('shows the rows an upload left out', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    upload.mockResolvedValue({
      source: 'icann-gtld-applications',
      stored: 2781,
      rejected: 2,
      problems: ['line 40: application X1: no applicant', 'line 97: 3 fields, the header has 34'],
      status: uploaded.stored,
    });
    show();

    await userEvent.upload(await screen.findByLabelText('Applications CSV file'), csv());

    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('2,781 applications stored. 2 rows were left out as invalid.'));
    expect(await screen.findByText(/2 rows of the last upload were left out as invalid/)).toBeInTheDocument();
    expect(screen.getByText('line 40: application X1: no applicant')).toBeInTheDocument();
    expect(screen.getByText('line 97: 3 fields, the header has 34')).toBeInTheDocument();
  });

  it('says when only the first rejected rows are described', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    upload.mockResolvedValue({
      source: 'icann-gtld-applications',
      stored: 2726,
      rejected: 57,
      problems: ['line 40: application X1: no applicant', 'line 41: application X2: no applicant'],
      status: uploaded.stored,
    });
    show();

    await userEvent.upload(await screen.findByLabelText('Applications CSV file'), csv());
    expect(await screen.findByText(/57 rows of the last upload were left out as invalid\. The first 2:/)).toBeInTheDocument();
  });

  it('gives the API\'s reason when a file is refused, and says nothing was replaced', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    upload.mockRejectedValueOnce({ response: { status: 400, data: { error: 'the uploaded reference data file has no header row' } } });
    upload.mockRejectedValueOnce({ response: { status: 403, data: { error: 'insufficient scope' } } });
    upload.mockRejectedValueOnce(new Error('Network Error'));
    show();
    const input = await screen.findByLabelText('Applications CSV file');

    await userEvent.upload(input, csv('wrong.csv'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('the uploaded reference data file has no header row'));

    await userEvent.upload(input, csv('again.csv'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('Not allowed: insufficient scope'));

    await userEvent.upload(input, csv('offline.csv'));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('The file could not be uploaded. What was stored is unchanged.')
    );
    expect(screen.getByText(/2,783 applications stored/)).toBeInTheDocument();
  });

  it('does not send a file over the limit', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    show();

    await userEvent.upload(await screen.findByLabelText('Applications CSV file'), csv('huge.csv', 8 * 1024 * 1024 + 1));

    await waitFor(() => expect(toast.error).toHaveBeenCalledWith(expect.stringMatching(/larger than 8 MB/)));
    expect(upload).not.toHaveBeenCalled();
  });

  it('has no upload control when the API knows no such source', async () => {
    status.mockResolvedValue([gtlds]);
    show();

    expect(await screen.findByText('Contracted gTLDs')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Upload CSV/ })).not.toBeInTheDocument();
  });

  it('does not count the uploaded source among those a refresh could update', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    refresh.mockResolvedValue({
      startedAt: hoursAgo(0),
      completedAt: hoursAgo(0),
      sources: [
        { source: 'icann-gtlds', outcome: 'refreshed' },
        { source: 'icann-gtld-applications', outcome: 'uploaded' },
      ],
    });
    show();

    await userEvent.click(await screen.findByRole('button', { name: /Fetch now/ }));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('1 of 1 source updated.'));
  });

  it('shows the applications for a looked-up string', async () => {
    status.mockResolvedValue([gtlds, uploaded]);
    lookupTLD.mockResolvedValue({
      name: 'abion',
      gtldContract: null,
      icannGtlds: gtlds.stored,
      icannGtldApplications: uploaded.stored,
      gtldApplications: [
        {
          applicationId: 'AA2634T-T39423',
          name: 'abion',
          variants: [],
          brand: true,
          community: false,
          geoSelfDesignated: false,
          geoConfirmed: false,
          idn: false,
          applicant: 'Abion AB',
          type: 'New gTLD',
          status: 'Active',
          labels: [],
        },
      ],
    });
    show();

    await userEvent.type(await screen.findByLabelText('TLD name'), 'abion');
    expect(await screen.findByText('Abion AB')).toBeInTheDocument();
    expect(screen.getByText(/1 application, 1 still active\./)).toBeInTheDocument();
    expect(screen.getByText('New gTLD · Brand')).toBeInTheDocument();
  });
});
