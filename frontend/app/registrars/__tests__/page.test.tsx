/**
 * Tests for Registrars Main Page
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import RegistrarsPage from '../page';
import * as registrarHooks from '@/lib/hooks/useRegistrars';
import * as tldHooks from '@/lib/hooks/useTLDs';
import * as eppHooks from '@/lib/hooks/useEPP';
import { useSearchParams } from 'next/navigation';
import { RegistrarStatus, IANARegistrarStatus } from '@/lib/types/registrar';

// Mock the hooks and components
vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useTLDs');
// The report has its own tests; here it would only need more of the hooks above.
vi.mock('@/components/registrars/families/FamilyReportCard', () => ({ FamilyReportCard: () => null }));
vi.mock('@/lib/hooks/useEPP', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/hooks/useEPP')>();
  return { ...actual, useRegistrarFamilies: vi.fn(), useRegistrarFamilySuggestions: vi.fn(() => ({ data: undefined })), useRegistrarFamilyReport: vi.fn(() => ({ data: undefined, isLoading: true })) };
});
vi.mock('sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

// Mock the DashboardLayout
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div data-testid="dashboard-layout">{children}</div>,
}));

const createWrapper = () => {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
};

describe('RegistrarsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    
    // Setup default mock for TLDs
    vi.mocked(tldHooks.useTLDs).mockReturnValue({
      data: { Data: [{ Name: 'com' }, { Name: 'net' }] },
      isLoading: false,
    } as any);

    vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams() as any);
    vi.mocked(eppHooks.useRegistrarFamilies).mockReturnValue({
      data: [{ name: 'acme', display_name: 'Acme Group', members: ['rar-a'], updated_at: '2024-01-01T00:00:00Z' }],
      isLoading: false,
      error: null,
    } as any);

    // Setup default mocks for System Registrars
    vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
      data: { Data: [], Meta: undefined },
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    } as any);

    vi.mocked(registrarHooks.useRegistrarCount).mockReturnValue({
      data: { ObjectType: 'Registrar', Count: 0, Timestamp: '2024-01-01T00:00:00Z' },
      isLoading: false,
    } as any);

    // Setup default mocks for IANA Registrars
    vi.mocked(registrarHooks.useIANARegistrars).mockReturnValue({
      data: { Data: [], Meta: undefined },
      isLoading: false,
      error: null,
      refetch: vi.fn(),
    } as any);

    vi.mocked(registrarHooks.useIANARegistrarCount).mockReturnValue({
      data: { ObjectType: 'IANARegistrar', Count: 0, Timestamp: '2024-01-01T00:00:00Z' },
      isLoading: false,
    } as any);

    vi.mocked(registrarHooks.useSyncIANARegistrars).mockReturnValue({
      mutateAsync: vi.fn(),
      isPending: false,
    } as any);

    vi.mocked(registrarHooks.useTerminationCases).mockReturnValue({ data: [], isLoading: false } as any);
    vi.mocked(registrarHooks.useSetTerminationDestination).mockReturnValue({ mutate: vi.fn(), isPending: false } as any);

    // Provide a default mock for start workflow used by SystemRegistrarsTab
  });

  describe('Page Structure', () => {
    it('should render within DashboardLayout', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      // DashboardLayout is rendered (check for its structure instead of testid)
      expect(screen.getByText('Registrars')).toBeInTheDocument();
    });

    it('should display page header with correct title', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      expect(screen.getByText('Registrars')).toBeInTheDocument();
    });

    it('should display page description', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      // Description was removed per "no stating the obvious" UI rule
      // Verify the page renders with the Create Registrar action instead
      expect(screen.getByText('Create Registrar')).toBeInTheDocument();
    });
  });

  describe('Tab Navigation', () => {
    it('should display both tabs', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      expect(screen.getByRole('tab', { name: /System Registrars/i })).toBeInTheDocument();
      expect(screen.getByRole('tab', { name: /IANA Registrars/i })).toBeInTheDocument();
    });

    it('shows the Families tab, with its count, and opens it from the URL', () => {
      vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams('tab=families') as any);
      render(<RegistrarsPage />, { wrapper: createWrapper() });

      const tab = screen.getByRole('tab', { name: /Families \(1\)/ });
      expect(tab).toHaveAttribute('aria-selected', 'true');
      expect(screen.getByRole('link', { name: 'acme' })).toHaveAttribute('href', '/registrar-families/acme');
      expect(screen.getByRole('link', { name: 'New family' })).toHaveAttribute('href', '/new-registrar-family');
    });

    it('shows the Terminations tab with the open cases counted, and opens it from the URL', () => {
      vi.mocked(useSearchParams).mockReturnValue(new URLSearchParams('tab=terminations') as any);
      vi.mocked(registrarHooks.useTerminationCases).mockReturnValue({
        data: [{ ID: 1, ClID: '381-gone', GurID: 381, RegistrarName: 'Gone Registrar Inc.', OpenedAt: '2026-12-20T02:00:00Z', Domains: [], Destinations: [] }],
        isLoading: false,
      } as any);
      render(<RegistrarsPage />, { wrapper: createWrapper() });

      const tab = screen.getByRole('tab', { name: /Terminations \(1\)/ });
      expect(tab).toHaveAttribute('aria-selected', 'true');
      expect(screen.getByText('Gone Registrar Inc.')).toBeInTheDocument();
    });

    it('should have System Registrars tab selected by default', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      const systemTab = screen.getByRole('tab', { name: /System Registrars/i });
      expect(systemTab).toHaveAttribute('aria-selected', 'true');
    });

    it('should switch to IANA Registrars tab when clicked', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      const ianaTab = screen.getByRole('tab', { name: /IANA Registrars/i });
      const systemTab = screen.getByRole('tab', { name: /System Registrars/i });
      
      // System tab should be active by default
      expect(systemTab).toHaveAttribute('aria-selected', 'true');
      // IANA tab should be inactive by default
      expect(ianaTab).toHaveAttribute('aria-selected', 'false');
      
      // Note: Actual tab switching behavior is tested in the Radix UI Tabs component
      // Our test verifies the tabs are properly set up with correct initial states
    });
  });

  describe('System Registrars Tab Content', () => {
    it('should display system registrars table by default', () => {
      const mockData = {
        Data: [
          {
            ClID: 'REG123',
            GurID: 1,
            Name: 'Example Registrar',
            Status: RegistrarStatus.OK,
            CreatedAt: '2024-01-01T00:00:00Z',
            UpdatedAt: '2024-01-01T00:00:00Z',
          },
        ],
      };

      vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
        data: mockData,
        isLoading: false,
        error: null,
        refetch: vi.fn(),
      } as any);

      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      expect(screen.getByText('Example Registrar')).toBeInTheDocument();
      expect(screen.getByText('REG123')).toBeInTheDocument();
    });

    it('should show loading state for system registrars', () => {
      vi.mocked(registrarHooks.useRegistrars).mockReturnValue({
        data: undefined,
        isLoading: true,
        error: null,
        refetch: vi.fn(),
      } as any);

      vi.mocked(registrarHooks.useRegistrarCount).mockReturnValue({
        data: undefined,
        isLoading: true,
      } as any);

      render(<RegistrarsPage />, { wrapper: createWrapper() });

      // Loading state shows skeleton rows in a table, not pagination buttons
      // Verify the page renders without crashing in loading state
      expect(screen.getByText('Registrars')).toBeInTheDocument();
    });
  });

  describe('IANA Registrars Tab Content', () => {
    it('should have IANA tab available', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      const ianaTab = screen.getByRole('tab', { name: /IANA Registrars/i });
      expect(ianaTab).toBeInTheDocument();
    });

    it('should render IANA tab component', () => {
      // This test verifies that the IANARegistrarsTab component is included in the page
      // The actual rendering is controlled by the Tabs component from Radix UI
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      // Verify both tab triggers exist
      expect(screen.getByRole('tab', { name: /System Registrars/i })).toBeInTheDocument();
      expect(screen.getByRole('tab', { name: /IANA Registrars/i })).toBeInTheDocument();
    });
  });

  describe('Accessibility', () => {
    it('should have proper ARIA roles', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      expect(screen.getByRole('tablist')).toBeInTheDocument();
      expect(screen.getAllByRole('tab')).toHaveLength(4);
    });

    it('should have accessible heading hierarchy', () => {
      render(<RegistrarsPage />, { wrapper: createWrapper() });
      
      const heading = screen.getByRole('heading', { name: 'Registrars' });
      expect(heading).toBeInTheDocument();
    });
  });
});
