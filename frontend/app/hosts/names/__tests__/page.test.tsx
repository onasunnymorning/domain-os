import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import HostNamesPage from '../page';
import * as hostHooks from '@/lib/hooks/useHosts';

vi.mock('@/lib/hooks/useHosts');
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const mockReplace = vi.fn();
const mockPush = vi.fn();
let search = '';
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: mockReplace, push: mockPush }),
  usePathname: () => '/hosts/names',
  useSearchParams: () => new URLSearchParams(search),
}));

const counted = { StartedAt: '2026-06-01T07:00:00Z', CompletedAt: '2026-06-01T07:04:00Z', Names: 812345, Changed: 10, Removed: 2 };
const rows = [
  { Name: 'ns1.big.example', Hosts: 40, Domains: 1250000, CountedAt: '2026-06-01T07:00:00Z' },
  { Name: 'ns1.idle.example', Hosts: 1, Domains: 0, CountedAt: '2026-06-01T07:00:00Z' },
];

describe('HostNamesPage', () => {
  let lastParams: any;

  beforeEach(() => {
    vi.clearAllMocks();
    search = '';
    vi.mocked(hostHooks.useHostNames).mockImplementation((params?: any) => {
      lastParams = params;
      return { data: { Data: rows, Meta: {}, Counted: counted }, isLoading: false, error: null, refetch: vi.fn() } as any;
    });
  });

  it('ranks names by the domains that use them, across registrars', () => {
    render(<HostNamesPage />);
    expect(lastParams).toEqual({ pagesize: 50, cursor: undefined, sort_by: 'domains' });
    expect(screen.getByRole('link', { name: 'ns1.big.example' })).toHaveAttribute('href', '/hosts?name=ns1.big.example&sort=oldest');
    expect(screen.getByRole('link', { name: '1,250,000' })).toHaveAttribute('href', '/domains?ns=ns1.big.example');
    expect(screen.getByText('40')).toBeInTheDocument();
    expect(screen.getByText(/^Counted /)).toBeInTheDocument();
    expect(screen.getByText(/of 812,345/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Hosts' })).toHaveAttribute('href', '/hosts');
  });

  it('reads its filters from the address', () => {
    search = 'q=cloud&held=shared&usage=unused&sort=registrars';
    render(<HostNamesPage />);
    expect(lastParams).toMatchObject({ q: 'cloud', shared: true, usage: 'unused', sort_by: 'hosts' });
  });

  it('says so when nothing has been counted yet', () => {
    vi.mocked(hostHooks.useHostNames).mockReturnValue({ data: { Data: [], Meta: {} }, isLoading: false, error: null, refetch: vi.fn() } as any);
    render(<HostNamesPage />);
    expect(screen.getByText('Host names have not been counted yet')).toBeInTheDocument();
  });
});
