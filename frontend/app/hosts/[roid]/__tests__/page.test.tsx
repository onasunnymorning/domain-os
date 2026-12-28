import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, render, screen } from '@testing-library/react';
import { Suspense } from 'react';
import HostDetailPage from '../page';
import * as hostHooks from '@/lib/hooks/useHosts';
import * as domainHooks from '@/lib/hooks/useDomains';
import * as registrarHooks from '@/lib/hooks/useRegistrars';

vi.mock('@/lib/hooks/useHosts');
vi.mock('@/lib/hooks/useDomains');
vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useEPP', () => ({ useRegistrarFamilyOf: () => ({ data: null }) }));
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const host = {
  RoID: '9300000001_HOST-APEX',
  Name: 'ns1.big.example',
  Addresses: ['192.0.2.1'],
  ClID: 'REG1',
  CrRr: 'REG0',
  CrDate: '2026-01-01T10:00:00Z',
  UpRr: 'REG1',
  UpDate: '2026-02-01T10:00:00Z',
  Status: { OK: true, Linked: true, ServerDeleteProhibited: true },
};
const usage = { RoID: host.RoID, Name: host.Name, ClID: 'REG1', Domains: 3, OtherRegistrarDomains: 0, Capped: false, OpenApplications: 0, SameName: 40 };

async function show(roid = host.RoID) {
  // The route's params are a promise the page reads with use().
  await act(async () => {
    render(
      <Suspense fallback={null}>
        <HostDetailPage params={Promise.resolve({ roid })} />
      </Suspense>,
    );
  });
  await screen.findByRole('heading', { level: 1 });
}

describe('HostDetailPage', () => {
  let domainParams: any;
  let domainOptions: any;

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(registrarHooks.isNotFound).mockImplementation((e: any) => e?.response?.status === 404);
    vi.mocked(registrarHooks.useRegistrar).mockReturnValue({ data: { ClID: 'REG1', Name: 'Example Registrar' } } as any);
    vi.mocked(hostHooks.useHost).mockReturnValue({ data: host, isLoading: false, error: null } as any);
    vi.mocked(hostHooks.useHostUsage).mockReturnValue({ data: usage, isLoading: false, error: null, refetch: vi.fn() } as any);
    vi.mocked(hostHooks.useHostName).mockReturnValue({
      data: { Name: host.Name, Hosts: 40, Domains: 1250000, CountedAt: '2026-06-01T07:00:00Z' },
      isLoading: false,
      error: null,
    } as any);
    vi.mocked(domainHooks.useDomains).mockImplementation((params?: any, options?: any) => {
      domainParams = params;
      domainOptions = options;
      return { data: { Data: [{ Name: 'one.test', ClID: 'REG1', ExpiryDate: '2027-01-01T00:00:00Z' }] }, isLoading: false } as any;
    });
  });

  it('says whose the host is and how much uses it', async () => {
    await show();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('ns1.big.example');
    expect(screen.getByText('Example Registrar')).toBeInTheDocument();
    expect(domainParams).toEqual({ nameserver: '9300000001_HOST-APEX', pagesize: 10 });
    expect(domainOptions).toEqual({ enabled: true });
    expect(screen.getByRole('link', { name: 'one.test' })).toHaveAttribute('href', '/domains/one.test');
    expect(screen.getByRole('link', { name: 'See all 3 domains' })).toHaveAttribute('href', '/domains?ns=9300000001_HOST-APEX');
    // The stored Linked flag is not shown: usage is worked out on read.
    expect(screen.queryByText('Linked')).not.toBeInTheDocument();
    expect(screen.getByText('Server delete prohibited')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '192.0.2.1' })).toHaveAttribute('href', '/hosts?q=192.0.2.1');
  });

  it('lists the domains of the host whoever sponsors them', async () => {
    vi.mocked(hostHooks.useHostUsage).mockReturnValue({
      data: { ...usage, Domains: 1, OtherRegistrarDomains: 1 },
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    } as any);
    await show();
    expect(screen.getByText(/1 of these domains is sponsored by a registrar other than REG1/)).toBeInTheDocument();
    // Asked by RoID and not by the host's registrar, or these would be left out.
    expect(domainParams).toEqual({ nameserver: '9300000001_HOST-APEX', pagesize: 10 });
    expect(screen.getByRole('link', { name: 'one.test' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open in the domain list' })).toHaveAttribute('href', '/domains?ns=9300000001_HOST-APEX');
  });

  it('says what is known of the name across registrars', async () => {
    await show();
    expect(screen.getByRole('link', { name: 'See all 40 hosts' })).toHaveAttribute('href', '/hosts?name=ns1.big.example&sort=oldest');
    expect(screen.getByRole('link', { name: '1,250,000' })).toHaveAttribute('href', '/domains?ns=ns1.big.example');
  });

  it('says an unused host is unused and asks for no domains', async () => {
    vi.mocked(hostHooks.useHostUsage).mockReturnValue({
      data: { ...usage, Domains: 0, SameName: 1 },
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    } as any);
    vi.mocked(hostHooks.useHostName).mockReturnValue({ data: undefined, isLoading: false, error: { response: { status: 404 } } } as any);
    await show();
    expect(screen.getByText(/Unused: no domain and no open launch application/)).toBeInTheDocument();
    expect(domainOptions).toEqual({ enabled: false });
    expect(screen.getByText('No other registrar has a host of this name.')).toBeInTheDocument();
    expect(screen.getByText('Not counted yet')).toBeInTheDocument();
  });

  it('says so when no host has the RoID', async () => {
    vi.mocked(hostHooks.useHost).mockReturnValue({ data: undefined, isLoading: false, error: { message: 'x', response: { status: 404 } } } as any);
    await show('nope');
    expect(screen.getByText(/No host has this RoID/)).toBeInTheDocument();
  });
});
