import { beforeEach, describe, expect, it, vi } from 'vitest';

// The page unwraps the Next.js params Promise with `use`; resolve it at once.
vi.mock('react', async (orig) => {
  const actual = await (orig() as Promise<typeof import('react')>);
  return {
    ...actual,
    use: (v: unknown) => (v && typeof (v as Promise<unknown>).then === 'function' ? { ryid: 'ACME' } : v),
  };
});

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { referenceApi } from '@/lib/api/reference';
import { registryOperatorsApi } from '@/lib/api/registry-operators';
import { tldsApi } from '@/lib/api/tlds';
import RegistryOperatorDetailPage from '../[ryid]/page';

vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));
vi.mock('@/lib/api/reference', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  referenceApi: { status: vi.fn(), lookupTLD: vi.fn(), searchOperators: vi.fn(), refresh: vi.fn() },
}));
vi.mock('@/lib/api/registry-operators', () => ({
  registryOperatorsApi: { list: vi.fn(), getById: vi.fn(), create: vi.fn(), delete: vi.fn() },
}));
vi.mock('@/lib/api/tlds', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  tldsApi: { list: vi.fn(), create: vi.fn() },
}));

const ACME = { RyID: 'ACME', Name: 'Acme Registry Inc.', Email: 'ops@acme.example' };
const listTLDs = vi.mocked(tldsApi.list);
const createTLD = vi.mocked(tldsApi.create);

beforeEach(() => {
  vi.clearAllMocks();
  Element.prototype.scrollIntoView = vi.fn();
  vi.mocked(registryOperatorsApi.getById).mockResolvedValue(ACME);
  vi.mocked(registryOperatorsApi.list).mockResolvedValue(
    { Data: [ACME], Meta: {} } as Awaited<ReturnType<typeof registryOperatorsApi.list>>,
  );
  vi.mocked(referenceApi.lookupTLD).mockResolvedValue({ name: 'acme', gtldContract: null, icannGtlds: null });
});

describe('RegistryOperatorDetailPage', () => {
  it('keeps the TLD wizard open after it creates the operator\'s first TLD', async () => {
    const user = userEvent.setup();
    const tlds: { Name: string; Type: string }[] = [];
    listTLDs.mockImplementation(async () => ({ Data: [...tlds], Meta: {} }) as unknown as Awaited<ReturnType<typeof tldsApi.list>>);
    createTLD.mockImplementation(async (tld) => {
      tlds.push({ Name: tld.Name, Type: 'generic' });
      return {};
    });

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <RegistryOperatorDetailPage params={Promise.resolve({ ryid: 'ACME' })} />
      </QueryClientProvider>,
    );

    await user.click(await screen.findByRole('button', { name: 'Create First TLD' }));
    await user.type(await screen.findByPlaceholderText('best'), 'acme{Enter}');
    await user.click(await screen.findByRole('button', { name: /Looks good, create \.acme/ }));

    // The page now lists the TLD, so the empty state that opened the wizard is gone …
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Create First TLD' })).not.toBeInTheDocument());
    // (behind the open dialog, so hidden from the accessibility tree)
    expect(await screen.findByRole('link', { name: /\.acme/, hidden: true })).toBeInTheDocument();
    // … and the wizard is still there with its last step.
    expect(screen.getByRole('button', { name: 'Create another TLD' })).toBeInTheDocument();
    expect(createTLD).toHaveBeenCalledWith({ Name: 'acme', RyID: 'ACME', Type: 'generic', CreateOperatorRegistrars: true, AllowEscrowImport: true });
  });
});
