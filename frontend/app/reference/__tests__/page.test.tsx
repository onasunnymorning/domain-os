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

describe('Reference Data page, Public Suffix List', () => {
  const suffixes: ReferenceSourceStatus = {
    source: 'public-suffix-list',
    enabled: true,
    stored: {
      source: 'public-suffix-list',
      generatedAt: hoursAgo(60),
      fetchedAt: hoursAgo(2),
      url: 'https://publicsuffix.org/list/public_suffix_list.dat',
      entries: 6953,
    },
  };

  it('has a row for the source that calls it a community list, with its age and entries', async () => {
    status.mockResolvedValue([gtlds, suffixes]);
    show();

    const row = await screen.findByRole('row', { name: /Public Suffix List \(community list\)/ });
    expect(within(row).getByText(/Kept up by volunteers, not by ICANN or IANA/)).toBeInTheDocument();
    expect(within(row).getByText(/Volunteers at publicsuffix\.org/)).toBeInTheDocument();
    expect(within(row).getByText('public_suffix_list.dat')).toBeInTheDocument();
    expect(within(row).getByText('Fetched at most once a day')).toBeInTheDocument();
    expect(within(row).getByText('3 days ago')).toBeInTheDocument();
    expect(within(row).getByText('about 2 hours ago')).toBeInTheDocument();
    expect(within(row).getByText('6,953')).toBeInTheDocument();
    expect(row.textContent).not.toMatch(/authoritative/i);
  });

  it('shows the source as turned off, or never fetched', async () => {
    status.mockResolvedValue([gtlds, { source: 'public-suffix-list', enabled: false, stored: null }]);
    show();

    const row = await screen.findByRole('row', { name: /Public Suffix List \(community list\)/ });
    expect(within(row).getByText('Turned off')).toBeInTheDocument();
    expect(within(row).getByText('never fetched')).toBeInTheDocument();
  });

  it('says plainly that the list was not asked again when a refresh skips it', async () => {
    status.mockResolvedValue([gtlds, suffixes]);
    refresh.mockResolvedValue({
      startedAt: hoursAgo(0),
      completedAt: hoursAgo(0),
      sources: [
        { source: 'icann-gtlds', outcome: 'unchanged' },
        { source: 'public-suffix-list', outcome: 'skipped', status: suffixes.stored ?? undefined },
      ],
    });
    show();

    await userEvent.click(await screen.findByRole('button', { name: /Fetch now/ }));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        'Nothing newer has been published. The stored data is current. The Public Suffix List (community list) was already asked for today, so it was not asked again.'
      )
    );
  });

  it('names the accredited registrar list, and says it too is asked once a day', async () => {
    const registrars: ReferenceSourceStatus = {
      source: 'icann-registrars',
      enabled: true,
      stored: { source: 'icann-registrars', generatedAt: hoursAgo(3), fetchedAt: hoursAgo(3), url: 'https://www.icann.org/list/csvdownload', entries: 3330 },
    };
    status.mockResolvedValue([gtlds, suffixes, registrars]);
    refresh.mockResolvedValue({
      startedAt: hoursAgo(0),
      completedAt: hoursAgo(0),
      sources: [
        { source: 'icann-gtlds', outcome: 'unchanged' },
        { source: 'public-suffix-list', outcome: 'skipped', status: suffixes.stored ?? undefined },
        { source: 'icann-registrars', outcome: 'skipped', status: registrars.stored ?? undefined },
      ],
    });
    show();

    const row = await screen.findByRole('row', { name: /Accredited registrar list/ });
    expect(within(row).getByText('Fetched at most once a day')).toBeInTheDocument();
    expect(within(row).getByText(/not its abuse contact/)).toBeInTheDocument();
    expect(within(row).getByText('3,330')).toBeInTheDocument();

    await userEvent.click(await screen.findByRole('button', { name: /Fetch now/ }));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        'Nothing newer has been published. The stored data is current. The Public Suffix List (community list) was already asked for today, so it was not asked again. The Accredited registrar list was already asked for today, so it was not asked again.'
      )
    );
  });

  it('says so when the list is left alone because today\'s request failed', async () => {
    status.mockResolvedValue([gtlds, suffixes]);
    refresh.mockResolvedValue({
      startedAt: hoursAgo(0),
      completedAt: hoursAgo(0),
      sources: [
        { source: 'icann-gtlds', outcome: 'unchanged' },
        { source: 'public-suffix-list', outcome: 'skipped', error: 'already asked today, and that request failed' },
      ],
    });
    show();

    await userEvent.click(await screen.findByRole('button', { name: /Fetch now/ }));
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(expect.stringContaining('that request failed; it is asked at most once a day'))
    );
  });

  it('does not count a skipped list among the sources a refresh could update', async () => {
    status.mockResolvedValue([gtlds, suffixes]);
    refresh.mockResolvedValue({
      startedAt: hoursAgo(0),
      completedAt: hoursAgo(0),
      sources: [
        { source: 'icann-gtlds', outcome: 'refreshed' },
        { source: 'public-suffix-list', outcome: 'skipped' },
      ],
    });
    show();

    await userEvent.click(await screen.findByRole('button', { name: /Fetch now/ }));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith(expect.stringMatching(/^1 of 1 source updated\. The Public Suffix List/)));
  });

  it('counts the list when it was fetched', async () => {
    status.mockResolvedValue([gtlds, suffixes]);
    refresh.mockResolvedValue({
      startedAt: hoursAgo(0),
      completedAt: hoursAgo(0),
      sources: [
        { source: 'icann-gtlds', outcome: 'unchanged' },
        { source: 'public-suffix-list', outcome: 'refreshed' },
      ],
    });
    show();

    await userEvent.click(await screen.findByRole('button', { name: /Fetch now/ }));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('1 of 2 sources updated.'));
  });

  it('looks up a zone below a TLD and says whether the list has it', async () => {
    status.mockResolvedValue([gtlds, suffixes]);
    lookupTLD.mockResolvedValue({
      name: 'co.uk',
      gtldContract: null,
      icannGtlds: gtlds.stored,
      publicSuffixList: suffixes.stored,
      publicSuffix: { listed: true, rules: [{ rule: 'co.uk', suffix: 'co.uk', tld: 'uk', kind: 'normal' }], zones: [] },
    });
    show();

    await userEvent.type(await screen.findByRole('textbox', { name: 'TLD name' }), 'co.uk');
    expect(await screen.findByText('Listed')).toBeInTheDocument();
    expect(lookupTLD).toHaveBeenCalledWith('co.uk');
    expect(screen.getByRole('heading', { name: 'Public Suffix List (community list)' })).toBeInTheDocument();
    expect(screen.getByText(/zone below a top-level domain/)).toBeInTheDocument();
    expect(screen.queryByText(/not in ICANN/i)).not.toBeInTheDocument();
    // The cookie warning is for a zone this registry runs; a lookup is of any name.
    expect(screen.queryByText(/isolate cookies/)).not.toBeInTheDocument();
  });
});
