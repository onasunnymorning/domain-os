import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import OnboardRegistrarPage from '../page';
import type { RegistrarSuggestion } from '@/lib/api/reference';

const push = vi.fn();
vi.mock('next/navigation', () => ({
  useParams: () => ({ gurid: '81' }),
  useRouter: () => ({ push }),
}));
vi.mock('next/link', () => ({ default: ({ children }: { children: React.ReactNode }) => <>{children}</> }));
vi.mock('@/components/layout/DashboardLayout', () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), info: vi.fn(), error: vi.fn() } }));

const provision = vi.fn();
vi.mock('@/lib/hooks/useRegistrars', () => ({
  useIANARegistrar: () => ({ data: { GurID: 81, Name: 'Gandi SAS', Status: 'Accredited' }, isLoading: false, error: null }),
  useProvisionRegistrar: () => ({ mutateAsync: provision, isPending: false }),
}));

const state: {
  suggestion: RegistrarSuggestion | undefined; failed: boolean; permission: string; pollMs: number | false;
  run: { status: string; result?: { outcome?: string } } | undefined; runAsked: string | null;
} = { suggestion: undefined, failed: false, permission: 'granted', pollMs: false, run: undefined, runAsked: null };
const requestLookup = vi.fn();
vi.mock('@/lib/hooks/useReference', () => ({
  useRegistrarSuggestion: (_gurID: number, _enabled: boolean, pollMs: number | false) => {
    state.pollMs = pollMs;
    return { data: state.suggestion, isError: state.failed };
  },
  useRequestRegistrarLookup: () => ({ mutateAsync: requestLookup, isPending: false }),
  useRegistrarLookupRun: (workflowId: string | null) => {
    state.runAsked = workflowId;
    return { data: workflowId ? state.run : undefined };
  },
}));
vi.mock('@/lib/hooks/usePermission', () => ({ usePermission: () => state.permission }));

const at = '2026-12-24T09:00:00Z';
function suggestion(lookedUpAt: string | null): RegistrarSuggestion {
  const looked = lookedUpAt !== null;
  return {
    known: true,
    lookupAllowedAt: null,
    reference: {
      gurId: 81,
      accreditedRegistrar: { gurId: 81, name: 'Gandi SAS' },
      icannRegistrars: { source: 'icann-registrars', generatedAt: at, fetchedAt: at, url: 'https://www.icann.org/list', entries: 3330 },
      lookup: looked ? { gurId: 81, domain: 'gandi.net', lookedUpAt: lookedUpAt!, answers: [{ source: 'registrar-rdap', outcome: 'answered', verified: true }] } : null,
    },
    suggestion: {
      gurId: 81,
      postalInfoType: 'int',
      fields: [
        {
          field: 'email',
          proposed: looked ? { value: 'abuse@gandi.net', source: 'registrar-rdap', verified: true, asOf: at } : null,
          others: [{ value: 'icann@gandi.net', source: 'icann-registrars', verified: true, asOf: at, caveat: 'not-abuse-contact' }],
        },
        { field: 'city', proposed: looked ? { value: 'Paris', source: 'registry-whois', verified: false, asOf: at } : null, others: [] },
        { field: 'countryCode', proposed: { value: 'FR', source: 'icann-registrars', verified: true, asOf: at }, others: [] },
        { field: 'url', proposed: { value: 'https://www.gandi.net', source: 'icann-registrars', verified: true, asOf: at }, others: [] },
      ],
    },
  };
}

const input = (label: string) => screen.getByLabelText(label) as HTMLInputElement;

describe('the onboarding page', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, { suggestion: undefined, failed: false, permission: 'granted', pollMs: false, run: undefined, runAsked: null });
  });

  it('fills in what the sources propose, leaves an unverified abuse contact empty, and sends what is confirmed', async () => {
    state.suggestion = suggestion('2026-12-24T08:00:00Z');
    provision.mockResolvedValue({ registrar: { Name: 'Gandi SAS', ClID: '81-gandi-sas' }, created: true });
    render(<OnboardRegistrarPage />);

    expect(input('Abuse contact email *').value).toBe('abuse@gandi.net');
    expect(input('City *').value).toBe('Paris');
    expect(input('Country code *').value).toBe('FR');
    expect(input('Website').value).toBe('https://www.gandi.net');
    expect(input('Abuse contact phone').value).toBe('');
    expect(screen.getByText(/From the registrar's own RDAP service · names this IANA ID/)).toBeInTheDocument();
    expect(screen.getByText(/From a registry WHOIS record, found by name · not verified/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Confirm and onboard' }));
    await waitFor(() => expect(provision).toHaveBeenCalledTimes(1));
    expect(provision).toHaveBeenCalledWith({
      GurID: 81,
      Email: 'abuse@gandi.net',
      PostalInfo: [{ Type: 'int', Address: { City: 'Paris', CC: 'FR' } }, null],
      Connection: 'onboarding',
      URL: 'https://www.gandi.net',
    });
    await waitFor(() => expect(push).toHaveBeenCalledWith('/registrars/81-gandi-sas?tab=epp'));
  });

  it('before a lookup: the abuse email is empty, ICANN\'s contact is one click away, and nothing is sent without it', () => {
    state.suggestion = suggestion(null);
    render(<OnboardRegistrarPage />);
    expect(input('Abuse contact email *').value).toBe('');
    fireEvent.click(screen.getByRole('button', { name: 'Confirm and onboard' }));
    expect(provision).not.toHaveBeenCalled();
    expect(screen.getByText('An abuse contact email is required.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /Use icann@gandi.net/ }));
    expect(input('Abuse contact email *').value).toBe('icann@gandi.net');
    expect(screen.getByText(/From ICANN's list of accredited registrars · not listed as an abuse contact/)).toBeInTheDocument();
  });

  it('asks for a lookup only on a click, then fills what was not touched when it is stored', async () => {
    state.suggestion = suggestion(null);
    requestLookup.mockResolvedValue({ gurId: 81, outcome: 'started', run: { workflowId: 'lookup-registrar-81', runId: 'r1' } });
    state.run = { status: 'RUNNING' };
    const { rerender } = render(<OnboardRegistrarPage />);
    expect(requestLookup).not.toHaveBeenCalled();
    expect(state.pollMs).toBe(false);
    expect(state.runAsked).toBeNull();

    fireEvent.change(input('City *'), { target: { value: 'Luxembourg' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Look up this registrar' }));
    });
    expect(requestLookup).toHaveBeenCalledWith(false);
    expect(screen.getByRole('button', { name: 'Looking up…' })).toBeDisabled();
    expect(state.pollMs).toBe(2000);
    expect(state.runAsked).toBe('lookup-registrar-81');

    state.run = { status: 'COMPLETED', result: { outcome: 'refreshed' } };
    state.suggestion = suggestion('2026-12-24T09:30:00Z');
    rerender(<OnboardRegistrarPage />);
    await waitFor(() => expect(screen.getByRole('button', { name: 'Look up again' })).toBeEnabled());
    expect(input('Abuse contact email *').value).toBe('abuse@gandi.net');
    expect(input('City *').value).toBe('Luxembourg');
    await waitFor(() => expect(state.pollMs).toBe(false));
    expect(state.runAsked).toBeNull();
  });

  it('stops waiting and says why when the lookup ends without storing anything', async () => {
    state.suggestion = suggestion(null);
    requestLookup.mockResolvedValue({ gurId: 81, outcome: 'started', run: { workflowId: 'lookup-registrar-81', runId: 'r1' } });
    state.run = { status: 'RUNNING' };
    const { rerender } = render(<OnboardRegistrarPage />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Look up this registrar' }));
    });
    expect(screen.getByRole('button', { name: 'Looking up…' })).toBeDisabled();

    state.run = { status: 'COMPLETED', result: { outcome: 'disabled' } };
    rerender(<OnboardRegistrarPage />);
    await waitFor(() => expect(screen.getByRole('button', { name: 'Look up this registrar' })).toBeEnabled());
    expect(screen.getByText(/asks no public service about registrars/)).toBeInTheDocument();
    expect(state.pollMs).toBe(false);
  });

  it('works by hand when the suggestions cannot be read, and offers no lookup to someone who may not ask', () => {
    state.failed = true;
    state.permission = 'missing';
    render(<OnboardRegistrarPage />);
    expect(screen.getByText(/could not be read/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Look up/ })).not.toBeInTheDocument();
    fireEvent.change(input('Abuse contact email *'), { target: { value: 'abuse@registrar.example' } });
    expect(input('Abuse contact email *').value).toBe('abuse@registrar.example');
  });
});
