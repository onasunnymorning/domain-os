import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { referenceApi, type ReferenceSetStatus, type TLDReference } from '@/lib/api/reference';
import { registryOperatorsApi } from '@/lib/api/registry-operators';
import { tldsApi } from '@/lib/api/tlds';
import type { RegistryOperator } from '@/lib/api/types';
import { TLDCreateDialog } from '../TLDCreateDialog';

vi.mock('@/lib/api/reference', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  referenceApi: { status: vi.fn(), lookupTLD: vi.fn(), searchOperators: vi.fn(), refresh: vi.fn() },
}));
vi.mock('@/lib/api/registry-operators', () => ({
  registryOperatorsApi: { list: vi.fn(), getById: vi.fn(), create: vi.fn() },
}));
vi.mock('@/lib/api/tlds', async (orig) => ({
  ...(await (orig() as Promise<Record<string, unknown>>)),
  tldsApi: { create: vi.fn() },
}));

const lookupTLD = vi.mocked(referenceApi.lookupTLD);
const listOperators = vi.mocked(registryOperatorsApi.list);
const getOperator = vi.mocked(registryOperatorsApi.getById);
const createOperator = vi.mocked(registryOperatorsApi.create);
const createTLD = vi.mocked(tldsApi.create);

const fetched: ReferenceSetStatus = {
  source: 'icann-gtlds',
  generatedAt: new Date(Date.now() - 5 * 3600_000).toISOString(),
  fetchedAt: new Date(Date.now() - 3600_000).toISOString(),
  url: 'https://www.icann.org/resources/registries/gtlds/v2/gtlds.json',
  entries: 1276,
};

/** ICANN lists .amsterdam under "Gemeente Amsterdam"; `over` changes what the lookup answers. */
const icannSays = (over: Partial<TLDReference> = {}) =>
  lookupTLD.mockResolvedValue({
    name: 'amsterdam',
    gtldContract: {
      name: 'amsterdam',
      registryOperator: 'Gemeente Amsterdam',
      delegatedOn: '2014-12-25T00:00:00Z',
      contractTerminated: false,
    },
    icannGtlds: fetched,
    ...over,
  });

const op = (RyID: string, Name: string): RegistryOperator => ({ RyID, Name, Email: 'ops@example.com' });
const ACME = op('ACME', 'Acme Registry Inc.');
const GLOBEX = op('GLOBEX', 'Globex Names Ltd');

const registryHas = (...operators: RegistryOperator[]) =>
  listOperators.mockResolvedValue({ Data: operators, Meta: {} } as Awaited<ReturnType<typeof registryOperatorsApi.list>>);

const open = (props: { defaultRyId?: string; defaultName?: string } = {}) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <TLDCreateDialog open onOpenChange={() => {}} {...props} />
    </QueryClientProvider>,
  );

/** Answers the first question. The operator question must not be on screen before it. */
async function nameIt(user: ReturnType<typeof userEvent.setup>, name: string) {
  expect(screen.queryByText(/Which registry operator/)).not.toBeInTheDocument();
  await user.type(await screen.findByPlaceholderText('best'), `${name}{Enter}`);
}

/** Picks an operator from the full list. */
async function pickFromList(ryid: string) {
  fireEvent.click(await screen.findByRole('combobox', { name: 'Registry operator' }));
  fireEvent.click(await screen.findByRole('option', { name: new RegExp(`^${ryid} —`) }));
}

const createdWith = (name: string, ryid: string) =>
  waitFor(() =>
    expect(createTLD).toHaveBeenCalledWith({ Name: name, RyID: ryid, CreateOperatorRegistrars: true, AllowEscrowImport: true }),
  );

beforeEach(() => {
  vi.clearAllMocks();
  Element.prototype.scrollIntoView = vi.fn();
  Element.prototype.hasPointerCapture = vi.fn(() => false);
  createTLD.mockResolvedValue({});
});

describe('TLDCreateDialog', () => {
  it('asks for the name first, then pre-selects the operator ICANN names when the registry has it', async () => {
    const user = userEvent.setup();
    icannSays();
    registryHas(ACME, op('GEM-AMS', 'gemeente amsterdam'));
    open();

    await nameIt(user, 'amsterdam');

    expect(await screen.findByText(/that is your operator/)).toHaveTextContent(
      'ICANN names Gemeente Amsterdam as the operator of .amsterdam; that is your operator GEM-AMS — gemeente amsterdam.',
    );
    expect(screen.getByRole('combobox', { name: 'Registry operator' })).toHaveTextContent('GEM-AMS — gemeente amsterdam');
    // Proposed, not applied: nothing moves on until the click.
    expect(screen.queryByText(/These defaults will be applied/)).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Next step' }));

    expect(await screen.findByText(/These defaults will be applied/)).toBeInTheDocument();
    expect(screen.queryByText(/Check the operator before you continue/)).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Looks good, create \.amsterdam/ }));
    await createdWith('amsterdam', 'GEM-AMS');
    expect(createOperator).not.toHaveBeenCalled();
  });

  it('keeps the full list when it proposes, and warns when another operator is picked', async () => {
    const user = userEvent.setup();
    icannSays();
    registryHas(ACME, op('GEM-AMS', 'Gemeente Amsterdam'));
    open();

    await nameIt(user, 'amsterdam');
    await screen.findByText(/that is your operator/);
    await pickFromList('ACME');
    await user.click(screen.getByRole('button', { name: 'Next step' }));

    expect(await screen.findByText(/Check the operator before you continue/)).toHaveTextContent(
      'ICANN names Gemeente Amsterdam as the operator, not Acme Registry Inc.',
    );
    await user.click(screen.getByRole('button', { name: /Looks good, create/ }));
    await createdWith('amsterdam', 'ACME');
  });

  it('offers close matches without selecting one, beside creating the operator', async () => {
    const user = userEvent.setup();
    icannSays();
    registryHas(ACME, op('AMS-BV', 'Gemeente Amsterdam B.V.'), GLOBEX);
    open();

    await nameIt(user, 'amsterdam');

    expect(await screen.findByText(/No operator in this registry has that name/)).toBeInTheDocument();
    const close = screen.getByRole('button', { name: /AMS-BV — Gemeente Amsterdam B\.V\./ });
    expect(close).toHaveTextContent('close match');
    expect(screen.queryByRole('button', { name: /Use ACME/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Create Gemeente Amsterdam as a new operator' })).toBeInTheDocument();
    // A close match is a guess: the list has nothing selected and cannot move on.
    expect(screen.getByRole('combobox', { name: 'Registry operator' })).toHaveTextContent('Select operator');
    expect(screen.getByRole('button', { name: 'Next step' })).toBeDisabled();

    await user.click(close);

    expect(await screen.findByText(/These defaults will be applied/)).toBeInTheDocument();
    // Close is not the same: the difference from ICANN's name is still pointed out.
    expect(screen.getByText(/Check the operator before you continue/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Looks good, create/ }));
    await createdWith('amsterdam', 'AMS-BV');
  });

  it('creates the operator ICANN names on the spot when the registry has none like it', async () => {
    const user = userEvent.setup();
    icannSays();
    registryHas(ACME, GLOBEX);
    createOperator.mockResolvedValue(op('GEM-AMS', 'Gemeente Amsterdam'));
    open();

    await nameIt(user, 'amsterdam');

    await screen.findByText(/No operator in this registry has that name/);
    expect(screen.queryByText('close match')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Create Gemeente Amsterdam as a new operator' }));

    // The RyID is proposed from the name; the email has to be given.
    expect(screen.getByLabelText('RyID')).toHaveValue('GEM-AMS');
    await user.click(screen.getByRole('button', { name: 'Create operator and continue' }));
    expect(await screen.findByText('Email is required')).toBeInTheDocument();
    expect(createOperator).not.toHaveBeenCalled();

    await user.clear(screen.getByLabelText('RyID'));
    await user.type(screen.getByLabelText('RyID'), 'AMSTERDAM');
    await user.type(screen.getByLabelText('Contact email'), 'registry@amsterdam.example');
    await user.click(screen.getByRole('button', { name: 'Create operator and continue' }));

    await waitFor(() =>
      expect(createOperator).toHaveBeenCalledWith({
        RyID: 'AMSTERDAM',
        Name: 'Gemeente Amsterdam',
        Email: 'registry@amsterdam.example',
      }),
    );
    expect(await screen.findByText('AMSTERDAM — Gemeente Amsterdam')).toBeInTheDocument();
    expect(screen.queryByText(/Check the operator before you continue/)).not.toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: /Looks good, create/ }));
    await createdWith('amsterdam', 'AMSTERDAM');
  });

  it('stays on the form when the operator cannot be created', async () => {
    const user = userEvent.setup();
    icannSays();
    registryHas(ACME);
    createOperator.mockRejectedValue({ response: { data: { error: 'registry operator already exists' } } });
    open();

    await nameIt(user, 'amsterdam');
    await user.click(await screen.findByRole('button', { name: 'Create Gemeente Amsterdam as a new operator' }));
    await user.type(screen.getByLabelText('Contact email'), 'registry@amsterdam.example');
    await user.click(screen.getByRole('button', { name: 'Create operator and continue' }));

    expect(await screen.findByText('registry operator already exists')).toBeInTheDocument();
    expect(screen.queryByText(/These defaults will be applied/)).not.toBeInTheDocument();

    // Backing out returns to the proposals and the list.
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('combobox', { name: 'Registry operator' })).toBeInTheDocument();
  });

  it.each([
    ['ICANN does not list the name', () => icannSays({ gtldContract: null })],
    ['the list was never fetched', () => icannSays({ gtldContract: null, icannGtlds: null })],
    ['the lookup failed', () => lookupTLD.mockRejectedValue(new Error('boom'))],
    ['the agreement was terminated and names no operator', () =>
      icannSays({ gtldContract: { name: 'amsterdam', registryOperator: '', contractTerminated: true } })],
  ])('shows the plain operator list when %s', async (_why, arrange) => {
    const user = userEvent.setup();
    arrange();
    registryHas(ACME, GLOBEX);
    open();

    await nameIt(user, 'amsterdam');

    const list = await screen.findByRole('combobox', { name: 'Registry operator' });
    expect(list).toHaveTextContent('Select operator');
    expect(screen.queryByText(/ICANN names/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /as a new operator/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next step' })).toBeDisabled();

    await pickFromList('GLOBEX');
    await user.click(screen.getByRole('button', { name: 'Next step' }));
    await user.click(await screen.findByRole('button', { name: /Looks good, create/ }));
    await createdWith('amsterdam', 'GLOBEX');
  });

  it('finds the operator ICANN names on a later page of the registry\'s operators', async () => {
    const user = userEvent.setup();
    icannSays();
    const page = (Data: RegistryOperator[], PageCursor?: string) =>
      ({ Data, Meta: { PageCursor } }) as Awaited<ReturnType<typeof registryOperatorsApi.list>>;
    listOperators.mockImplementation(async (params) =>
      params?.cursor === 'next' ? page([op('GEM-AMS', 'Gemeente Amsterdam')]) : page([ACME, GLOBEX], 'next'),
    );
    open();

    await nameIt(user, 'amsterdam');

    expect(await screen.findByText(/that is your operator/)).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Registry operator' })).toHaveTextContent('GEM-AMS — Gemeente Amsterdam');
    expect(screen.queryByRole('button', { name: /as a new operator/ })).not.toBeInTheDocument();
    expect(listOperators).toHaveBeenCalledWith({ pagesize: 1000, cursor: 'next' });
  });

  it('does not offer to create the operator when not every operator could be loaded', async () => {
    const user = userEvent.setup();
    icannSays();
    // A registry whose list never ends: every page names a next one.
    listOperators.mockResolvedValue(
      { Data: [ACME], Meta: { PageCursor: 'more' } } as Awaited<ReturnType<typeof registryOperatorsApi.list>>,
    );
    open();

    await nameIt(user, 'amsterdam');

    expect(await screen.findByText(/there are more than could be loaded/)).toBeInTheDocument();
    expect(screen.queryByText(/No operator in this registry has that name/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /as a new operator/ })).not.toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Registry operator' })).toBeInTheDocument();
  });

  it('says nothing about the registry when its operators cannot be loaded, and offers to try again', async () => {
    const user = userEvent.setup();
    icannSays();
    listOperators.mockRejectedValueOnce(new Error('boom'));
    open();

    await nameIt(user, 'amsterdam');

    expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument();
    expect(screen.queryByText(/No operator in this registry/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /as a new operator/ })).not.toBeInTheDocument();

    registryHas(op('GEM-AMS', 'Gemeente Amsterdam'));
    await user.click(screen.getByRole('button', { name: 'Try again' }));

    expect(await screen.findByText(/that is your operator/)).toBeInTheDocument();
  });

  it('does not make the operator list wait for ICANN, and adds the proposal when the answer comes', async () => {
    const user = userEvent.setup();
    let answer: (ref: TLDReference) => void = () => {};
    lookupTLD.mockReturnValue(new Promise<TLDReference>((resolve) => { answer = resolve; }));
    registryHas(ACME, op('GEM-AMS', 'Gemeente Amsterdam'));
    open();

    await nameIt(user, 'amsterdam');

    // The lookup has not answered: the list is there to pick from all the same.
    const list = await screen.findByRole('combobox', { name: 'Registry operator' });
    expect(list).toHaveTextContent('Select operator');
    expect(screen.getByText(/You can pick one meanwhile/)).toBeInTheDocument();

    answer({
      name: 'amsterdam',
      gtldContract: { name: 'amsterdam', registryOperator: 'Gemeente Amsterdam', contractTerminated: false },
      icannGtlds: fetched,
    });

    expect(await screen.findByText(/that is your operator/)).toBeInTheDocument();
    expect(list).toHaveTextContent('GEM-AMS — Gemeente Amsterdam');
    expect(screen.queryByText(/You can pick one meanwhile/)).not.toBeInTheDocument();
  });

  it('keeps a pick made before ICANN answered', async () => {
    const user = userEvent.setup();
    let answer: (ref: TLDReference) => void = () => {};
    lookupTLD.mockReturnValue(new Promise<TLDReference>((resolve) => { answer = resolve; }));
    registryHas(ACME, op('GEM-AMS', 'Gemeente Amsterdam'));
    open();

    await nameIt(user, 'amsterdam');
    await pickFromList('ACME');
    answer({
      name: 'amsterdam',
      gtldContract: { name: 'amsterdam', registryOperator: 'Gemeente Amsterdam', contractTerminated: false },
      icannGtlds: fetched,
    });

    await screen.findByText(/that is your operator/);
    expect(screen.getByRole('combobox', { name: 'Registry operator' })).toHaveTextContent('ACME — Acme Registry Inc.');
  });

  it('asks for the operator after all when the one the caller gave no longer exists', async () => {
    const user = userEvent.setup();
    icannSays({ gtldContract: null });
    registryHas(ACME, GLOBEX);
    getOperator.mockRejectedValue({ response: { status: 404, data: { error: 'not found' } } });
    open({ defaultRyId: 'GONE' });

    expect(await screen.findByText(/no longer exists/)).toHaveTextContent('Registry operator GONE no longer exists');
    await user.type(await screen.findByPlaceholderText('best'), 'amsterdam{Enter}');

    expect(await screen.findByText(/Which registry operator/)).toBeInTheDocument();
    await pickFromList('GLOBEX');
    await user.click(screen.getByRole('button', { name: 'Next step' }));
    await user.click(await screen.findByRole('button', { name: /Looks good, create/ }));
    await createdWith('amsterdam', 'GLOBEX');
  });

  it('still trusts the caller\'s operator when its name cannot be read for another reason', async () => {
    const user = userEvent.setup();
    icannSays({ gtldContract: null });
    getOperator.mockRejectedValue({ response: { status: 500 } });
    open({ defaultRyId: 'ACME' });

    await user.type(await screen.findByPlaceholderText('best'), 'amsterdam{Enter}');

    await user.click(await screen.findByRole('button', { name: /Looks good, create/ }));
    await createdWith('amsterdam', 'ACME');
    expect(listOperators).not.toHaveBeenCalled();
  });

  it('does not look up a name that cannot be a gTLD', async () => {
    const user = userEvent.setup();
    registryHas(ACME);
    open();

    await nameIt(user, 'co.uk');

    expect(await screen.findByRole('combobox', { name: 'Registry operator' })).toBeInTheDocument();
    expect(lookupTLD).not.toHaveBeenCalled();
  });

  it('skips the operator step when the caller gives the operator, and still compares it with ICANN', async () => {
    const user = userEvent.setup();
    icannSays();
    registryHas(ACME, GLOBEX);
    getOperator.mockResolvedValue(ACME);
    open({ defaultRyId: 'ACME', defaultName: 'amsterdam' });

    expect(await screen.findByText('ACME — Acme Registry Inc.')).toBeInTheDocument();
    expect(await screen.findByDisplayValue('amsterdam')).toBeInTheDocument();
    expect(await screen.findByText(/Check the operator before you continue/)).toBeInTheDocument();

    await user.type(screen.getByDisplayValue('amsterdam'), '{Enter}');

    expect(await screen.findByText(/These defaults will be applied/)).toBeInTheDocument();
    expect(screen.queryByText(/Which registry operator/)).not.toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Registry operator' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Looks good, create \.amsterdam/ }));
    await createdWith('amsterdam', 'ACME');
  });
});
