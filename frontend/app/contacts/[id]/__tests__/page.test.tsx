import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, render, screen, within } from '@testing-library/react';
import { Suspense } from 'react';
import ContactDetailPage from '../page';
import * as contactHooks from '@/lib/hooks/useContacts';
import * as domainHooks from '@/lib/hooks/useDomains';
import * as registrarHooks from '@/lib/hooks/useRegistrars';

vi.mock('@/lib/hooks/useContacts');
vi.mock('@/lib/hooks/useDomains');
vi.mock('@/lib/hooks/useRegistrars');
vi.mock('@/lib/hooks/useEPP', () => ({ useRegistrarFamilyOf: () => ({ data: { name: 'acme', display_name: 'Acme Group' } }) }));
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const contact = {
  ID: 'cs-anna',
  RoID: '9200000001_CONT-APEX',
  Email: 'anna@example.com',
  Voice: '+49.301234567',
  ClID: 'REG1',
  CrRr: 'REG0',
  CrDate: '2026-01-01T10:00:00Z',
  UpRr: 'REG1',
  UpDate: '2026-02-01T10:00:00Z',
  AuthInfo: 's3cret-Code',
  PostalInfo: [{ Type: 'int', Name: 'Anna Müller', Org: 'Müller GmbH', Address: { Street1: 'Hauptstr. 1', City: 'Berlin', PC: '10115', CC: 'DE' } }, null],
  IncompletePostalInfo: [null, { Type: 'loc', Name: 'Anna', Address: { City: 'Berlin' }, Missing: ['country code'] }],
  Status: { OK: false, ServerDeleteProhibited: true, Linked: true },
  Disclose: { Email: true, Voice: false },
};
const usage = { ContactID: 'cs-anna', ClID: 'REG1', Domains: 3, Registrant: 2, Admin: 0, Tech: 1, Billing: 0, OtherRegistrarDomains: 1, Capped: false, OpenApplications: 0 };
const domains = [
  { Name: 'one.test', TLDName: 'test', ClID: 'REG1', RegistrantID: 'cs-anna', ExpiryDate: '2027-01-01T00:00:00Z' },
  { Name: 'three.test', TLDName: 'test', ClID: 'REG2', RegistrantID: 'other', TechID: 'cs-anna', AdminID: 'cs-anna' },
];

async function show(id = 'cs-anna') {
  // The route's params are a promise the page reads with use().
  await act(async () => {
    render(
      <Suspense fallback={null}>
        <ContactDetailPage params={Promise.resolve({ id })} />
      </Suspense>,
    );
  });
  await screen.findByRole('heading', { level: 1 });
}

describe('ContactDetailPage', () => {
  let domainParams: any;
  let domainOptions: any;

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(registrarHooks.isNotFound).mockImplementation((e: any) => e?.response?.status === 404);
    vi.mocked(registrarHooks.useRegistrar).mockReturnValue({ data: { ClID: 'REG1', Name: 'Example Registrar' } } as any);
    vi.mocked(contactHooks.useContact).mockReturnValue({ data: contact, isLoading: false, error: null } as any);
    vi.mocked(contactHooks.useContactUsage).mockReturnValue({ data: usage, isLoading: false, error: null, refetch: vi.fn() } as any);
    vi.mocked(domainHooks.useDomains).mockImplementation((params?: any, options?: any) => {
      domainParams = params;
      domainOptions = options;
      return { data: { Data: domains }, isLoading: false } as any;
    });
  });

  it('says whose the contact is', async () => {
    await show();
    const section = screen.getByRole('region', { name: 'Belongs to' });
    expect(within(section).getByText('Example Registrar')).toBeInTheDocument();
    expect(within(section).getByRole('link', { name: 'REG1' })).toHaveAttribute('href', '/registrars/REG1');
    expect(within(section).getByRole('link', { name: 'Acme Group' })).toHaveAttribute('href', '/registrar-families/acme');
    // Made by another registrar than its sponsor: said. Updated by its sponsor: not repeated.
    expect(within(section).getAllByRole('link', { name: 'REG0' })).toHaveLength(1);
  });

  it('says where the contact is used, by role', async () => {
    await show();
    const section = screen.getByRole('region', { name: 'Used by' });
    expect(within(section).getByText('Domains').nextSibling).toHaveTextContent('3');
    expect(within(section).getByText('As registrant').nextSibling).toHaveTextContent('2');
    expect(within(section).getByText('As tech').nextSibling).toHaveTextContent('1');
    expect(within(section).getByText(/1 of these domains is sponsored by a registrar other than REG1/)).toBeInTheDocument();

    expect(domainParams).toEqual({ contact_id: 'cs-anna', pagesize: 10 });
    expect(domainOptions).toEqual({ enabled: true });
    expect(within(section).getByRole('link', { name: 'three.test' })).toHaveAttribute('href', '/domains/three.test');
    expect(within(section).getByText('Admin, Tech')).toBeInTheDocument();
    expect(within(section).getAllByText('Not the contact\'s registrar')).toHaveLength(1);
    expect(within(section).getByRole('link', { name: 'See all 3 domains' })).toHaveAttribute('href', '/domains?contact=cs-anna');
  });

  it('says a contact is unused, and does not ask for its domains', async () => {
    vi.mocked(contactHooks.useContactUsage).mockReturnValue({
      data: { ...usage, Domains: 0, Registrant: 0, Tech: 0, OtherRegistrarDomains: 0 },
      isLoading: false,
      error: null,
    } as any);
    await show();
    expect(screen.getByText(/Unused: no domain and no open launch application/)).toBeInTheDocument();
    expect(domainOptions).toEqual({ enabled: false });
    expect(screen.queryByRole('link', { name: /See all/ })).not.toBeInTheDocument();
  });

  it('counts a contact only an open launch application names as in use', async () => {
    vi.mocked(contactHooks.useContactUsage).mockReturnValue({
      data: { ...usage, Domains: 0, Registrant: 0, Tech: 0, OtherRegistrarDomains: 0, OpenApplications: 1 },
      isLoading: false,
      error: null,
    } as any);
    await show();
    expect(screen.queryByText(/^Unused/)).not.toBeInTheDocument();
    expect(screen.getByText(/in use by a launch application not yet decided/)).toBeInTheDocument();
  });

  it('marks figures read from only the first domains', async () => {
    vi.mocked(contactHooks.useContactUsage).mockReturnValue({
      data: { ...usage, Domains: 100000, Registrant: 100000, Capped: true },
      isLoading: false,
      error: null,
    } as any);
    await show();
    expect(screen.getByText('Domains').nextSibling).toHaveTextContent('100,000+');
    expect(screen.getByText(/More than 100,000 domains name this contact/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See all 100,000+ domains' })).toBeInTheDocument();
  });

  it('shows what the registry holds, without the authorisation code', async () => {
    await show();
    const section = screen.getByRole('region', { name: 'Details' });
    expect(within(section).getByText('Anna Müller')).toBeInTheDocument();
    expect(within(section).getByText('10115 Berlin')).toBeInTheDocument();
    expect(within(section).getByText('Incomplete: no country code')).toBeInTheDocument();
    expect(within(section).getByText('Server delete prohibited')).toBeInTheDocument();
    // Linked is not a stored fact; usage says it.
    expect(within(section).queryByText(/Linked/)).not.toBeInTheDocument();
    expect(within(section).getByText('Disclosed').nextSibling).toHaveTextContent('Email');
    expect(document.body).not.toHaveTextContent('s3cret-Code');
  });

  it('says so when no contact has the ID', async () => {
    vi.mocked(contactHooks.useContact).mockReturnValue({ data: undefined, isLoading: false, error: { message: 'x', response: { status: 404 } } } as any);
    await show('nobody');
    expect(screen.getByText(/No contact has this ID/)).toBeInTheDocument();
  });

  it('still shows the contact when its usage cannot be read', async () => {
    vi.mocked(contactHooks.useContactUsage).mockReturnValue({ data: undefined, isLoading: false, error: new Error('too slow'), refetch: vi.fn() } as any);
    await show();
    expect(screen.getByText(/too slow/)).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Details' })).toBeInTheDocument();
  });
});
