import { describe, it, expect, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { FieldSuggestion, LookupCard } from '../OnboardSuggestions';
import type { RegistrarSuggestedField, RegistrarSuggestion } from '@/lib/api/reference';

const email: RegistrarSuggestedField = {
  field: 'email',
  proposed: { value: 'abuse@gandi.net', source: 'registrar-rdap', verified: true },
  others: [{ value: 'icann@gandi.net', source: 'icann-registrars', verified: true, caveat: 'not-abuse-contact' }],
};

function suggestionWith(over: Partial<RegistrarSuggestion['reference']> = {}, lookupAllowedAt: string | null = null): RegistrarSuggestion {
  return {
    known: true,
    lookupAllowedAt,
    suggestion: { gurId: 81, postalInfoType: 'int', fields: [] },
    reference: { gurId: 81, accreditedRegistrar: null, icannRegistrars: null, lookup: null, ...over },
  };
}

describe('FieldSuggestion', () => {
  it('says where the value in the field came from and offers the others', () => {
    const onPick = vi.fn();
    render(<FieldSuggestion field={email} value="abuse@gandi.net" onPick={onPick} />);
    expect(screen.getByText(/From the registrar's own RDAP service · names this IANA ID/)).toBeInTheDocument();
    expect(screen.getByText(/ICANN's list of accredited registrars · not listed as an abuse contact/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Use icann@gandi.net/ }));
    expect(onPick).toHaveBeenCalledWith('icann@gandi.net');
  });

  it('gives a typed value no source, and still offers what the sources have', () => {
    render(<FieldSuggestion field={email} value="abuse@example.net" onPick={() => {}} />);
    expect(screen.queryByText(/^From /)).not.toBeInTheDocument();
    expect(screen.getAllByRole('button')).toHaveLength(2);
  });

  it('renders nothing when nothing is suggested', () => {
    const { container } = render(<FieldSuggestion field={undefined} value="" onPick={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });
});

describe('LookupCard', () => {
  const props = { failed: false, canLookUp: true, waiting: false, onLookUp: () => {} };

  it('before a lookup: says so, and the button asks for a first one', () => {
    const onLookUp = vi.fn();
    render(<LookupCard {...props} suggestion={suggestionWith()} onLookUp={onLookUp} />);
    expect(screen.getByText(/not made yet/)).toBeInTheDocument();
    expect(screen.getByText(/not fetched yet/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Look up this registrar' }));
    expect(onLookUp).toHaveBeenCalledWith(false);
  });

  it('after a lookup: each service with what it is worth, and the button forces another', () => {
    const onLookUp = vi.fn();
    const lookup = {
      gurId: 81, domain: 'gandi.net', lookedUpAt: new Date(Date.now() - 3 * 3600 * 1000).toISOString(),
      answers: [
        { source: 'registry-rdap', outcome: 'answered', verified: true },
        { source: 'registrar-rdap', outcome: 'failed', verified: false, detail: 'the service did not answer in time' },
        { source: 'registry-whois', outcome: 'answered', verified: false, kept: true },
      ],
    };
    render(<LookupCard {...props} suggestion={suggestionWith({ lookup })} onLookUp={onLookUp} />);
    expect(screen.getByText('gandi.net')).toBeInTheDocument();
    expect(screen.getByText('names this IANA ID')).toBeInTheDocument();
    expect(screen.getByText('the service did not answer in time')).toBeInTheDocument();
    expect(screen.getByText('not verified · kept from an earlier lookup')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Look up again' }));
    expect(onLookUp).toHaveBeenCalledWith(true);
  });

  it('within the hour the button is off and says when it comes back', () => {
    const soon = new Date(Date.now() + 20 * 60 * 1000).toISOString();
    const lookup = { gurId: 81, lookedUpAt: new Date().toISOString(), answers: [] };
    render(<LookupCard {...props} suggestion={suggestionWith({ lookup }, soon)} />);
    expect(screen.getByRole('button', { name: 'Look up again' })).toBeDisabled();
    expect(screen.getByText(/once an hour at most/)).toBeInTheDocument();
  });

  it('shows no button to someone who may not ask, and waits visibly while a lookup runs', () => {
    const { rerender } = render(<LookupCard {...props} canLookUp={false} suggestion={suggestionWith()} />);
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    rerender(<LookupCard {...props} waiting suggestion={suggestionWith()} />);
    expect(screen.getByRole('button', { name: 'Looking up…' })).toBeDisabled();
  });

  it('says so when the suggestions could not be read, and what became of a lookup that stored nothing', () => {
    const { rerender } = render(<LookupCard {...props} failed suggestion={undefined} />);
    expect(screen.getByText(/could not be read/)).toBeInTheDocument();
    rerender(<LookupCard {...props} note="nothing was looked up" suggestion={suggestionWith()} />);
    expect(screen.getByText('nothing was looked up')).toBeInTheDocument();
    rerender(<LookupCard {...props} waiting note="nothing was looked up" suggestion={suggestionWith()} />);
    expect(screen.queryByText('nothing was looked up')).not.toBeInTheDocument();
  });
});
