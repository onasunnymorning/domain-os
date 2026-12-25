import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Tabs } from '@/components/ui/tabs';
import { usePinsStore } from '@/lib/stores/usePinsStore';
import {
  DataRefusal,
  Delta,
  EditorialTable,
  FilterBar,
  InlineSearch,
  InlineSelect,
  MetricStat,
  MoverRow,
  NotBuiltYet,
  PageBar,
  Pinned,
  PinnedRegion,
  PinViewButton,
  SegmentedTabsList,
  SegmentedTabsTrigger,
  toneOf,
  type EditorialColumn,
} from '..';

describe('Delta', () => {
  it('reads growth as good and decline as bad', () => {
    render(<Delta value={120} fraction={0.021} />);
    const up = screen.getByText('+120 (+2.1%)');
    expect(up).toHaveClass('text-success');

    render(<Delta value={-35} fraction={-0.013} />);
    expect(screen.getByText('−35 (−1.3%)')).toHaveClass('text-destructive');
  });

  it('reads growth as bad where more is the problem', () => {
    render(<Delta fraction={0.113} moreIs="bad" />);
    expect(screen.getByText('+11.3%')).toHaveClass('text-destructive');
    expect(toneOf(-5, 'bad')).toBe('good');
    expect(toneOf(0)).toBe('neutral');
  });

  it('shows nothing when there is no change to show', () => {
    const { container } = render(<Delta fraction={null} />);
    expect(container).toBeEmptyDOMElement();
  });
});

describe('MetricStat', () => {
  it('is plain text without a definition to open', () => {
    render(<MetricStat label="Net adds" value="+29" />);
    expect(screen.getByText('+29')).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('is a toggle when it has one', async () => {
    const onSelect = vi.fn();
    render(<MetricStat label="Net adds" value="+29" onSelect={onSelect} selected />);
    const button = screen.getByRole('button', { name: 'Net adds: what this counts' });
    expect(button).toHaveAttribute('aria-pressed', 'true');
    await userEvent.click(button);
    expect(onSelect).toHaveBeenCalledOnce();
  });

  it('can hold a control of its own in the figure', () => {
    render(<MetricStat label="Renewal rate" value={<NotBuiltYet id="renewal-rate" />} onSelect={() => {}} />);
    const label = screen.getByRole('button', { name: 'Renewal rate: what this counts' });
    const placeholder = screen.getByRole('button', { name: 'Renewal rate: not built yet' });
    expect(label).not.toContainElement(placeholder);
  });

  it('holds the figure back while loading', () => {
    render(<MetricStat label="Net adds" value="+29" delta={<span>delta</span>} loading />);
    expect(screen.queryByText('+29')).not.toBeInTheDocument();
    expect(screen.queryByText('delta')).not.toBeInTheDocument();
  });
});

describe('MoverRow', () => {
  it('shows holdings, share and movement, and links when it can', () => {
    render(<MoverRow name=".club" count={635} share={0.452} net={-62} netFraction={-0.089} href="/portfolio?tld=club" />);
    const link = screen.getByRole('link');
    expect(link).toHaveAttribute('href', '/portfolio?tld=club');
    expect(link).toHaveTextContent('.club');
    expect(link).toHaveTextContent('635 · 45%');
    expect(screen.getByText('−62 (−8.9%)')).toHaveClass('text-destructive');
  });

  it('draws a share of nothing as no share', () => {
    render(<MoverRow name=".new" count={0} share={0 / 0} net={0} />);
    expect(screen.getByText('0 · 0%')).toBeInTheDocument();
  });

  it('is not a link without an address', () => {
    render(<MoverRow name="9002-lakeshore" count={150} share={0.2} net={-53} />);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });
});

describe('EditorialTable', () => {
  type Row = { name: string; domains: number };
  const columns: EditorialColumn<Row>[] = [
    { id: 'name', header: 'Name', cell: (r) => r.name },
    { id: 'domains', header: 'Domains', cell: (r) => r.domains, numeric: true },
  ];

  it('lists rows under its headers', () => {
    render(<EditorialTable caption="TLDs" columns={columns} rows={[{ name: '.shop', domains: 760 }]} rowKey={(r) => r.name} />);
    expect(screen.getByRole('table', { name: 'TLDs' })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'Domains' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: '760' })).toHaveClass('tabular-nums');
  });

  it('says so when there is nothing to list', () => {
    render(<EditorialTable caption="TLDs" columns={columns} rows={[]} rowKey={(r) => r.name} empty="No TLDs match." />);
    expect(screen.getByRole('status')).toHaveTextContent('No TLDs match.');
  });

  it('does not call an empty table empty while it is still loading', () => {
    render(<EditorialTable caption="TLDs" columns={columns} rows={[]} rowKey={(r) => r.name} loading />);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('opens a row on click', async () => {
    const onRowClick = vi.fn();
    render(<EditorialTable caption="TLDs" columns={columns} rows={[{ name: '.shop', domains: 760 }]} rowKey={(r) => r.name} onRowClick={onRowClick} />);
    await userEvent.click(screen.getByRole('cell', { name: '.shop' }));
    expect(onRowClick).toHaveBeenCalledWith({ name: '.shop', domains: 760 });
  });
});

describe('InlineSelect', () => {
  const options = [
    { value: 'mtd', label: 'Month to date' },
    { value: '90d', label: 'Last 90 days', hint: '90' },
  ];

  it('scrolls a long list instead of running off the screen', async () => {
    const many = Array.from({ length: 80 }, (_, i) => ({ value: `tld${i}`, label: `.tld${i}` }));
    render(<InlineSelect label="TLD" value="tld0" options={many} onChange={() => {}} />);
    await userEvent.click(screen.getByRole('button', { name: 'TLD: .tld0' }));
    const list = screen.getByRole('listbox', { name: 'TLD' });
    expect(list.className).toMatch(/max-h-/);
    expect(list).toHaveClass('overflow-y-auto');
  });

  it('shows the current choice and changes it', async () => {
    const onChange = vi.fn();
    render(<InlineSelect label="Reporting period" value="mtd" options={options} onChange={onChange} />);
    await userEvent.click(screen.getByRole('button', { name: 'Reporting period: Month to date' }));
    expect(screen.getByRole('option', { name: /Month to date/ })).toHaveAttribute('aria-selected', 'true');
    await userEvent.click(screen.getByRole('option', { name: /Last 90 days/ }));
    expect(onChange).toHaveBeenCalledWith('90d');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });
});

describe('InlineSearch', () => {
  it('reports what is typed and clears', async () => {
    const onChange = vi.fn();
    const { rerender } = render(<InlineSearch value="" onChange={onChange} label="TLDs" />);
    await userEvent.type(screen.getByRole('searchbox', { name: 'Search TLDs' }), 's');
    expect(onChange).toHaveBeenCalledWith('s');

    rerender(<InlineSearch value="shop" onChange={onChange} label="TLDs" />);
    await userEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(onChange).toHaveBeenLastCalledWith('');
  });
});

describe('NotBuiltYet', () => {
  it('names what is missing', () => {
    render(<NotBuiltYet id="renewal-rate" />);
    expect(screen.getByRole('button', { name: 'Renewal rate: not built yet' })).toBeInTheDocument();
  });
});

describe('NotBuiltYet in a clickable row', () => {
  it('does not open the row when pressed', async () => {
    const onRowClick = vi.fn();
    render(
      <EditorialTable
        caption="TLDs"
        columns={[{ id: 'renewal', header: 'Renewal', cell: () => <NotBuiltYet id="renewal-rate" /> }]}
        rows={[{ name: '.shop' }]}
        rowKey={(r) => r.name}
        onRowClick={onRowClick}
      />
    );
    await userEvent.click(screen.getByRole('button', { name: 'Renewal rate: not built yet' }));
    expect(onRowClick).not.toHaveBeenCalled();
  });
});

describe('DataRefusal', () => {
  it('says what is missing and why, and offers another try', async () => {
    const onRetry = vi.fn();
    render(<DataRefusal what="The portfolio figures" reason="this needs the registry:platform:admin permission" onRetry={onRetry} />);
    expect(screen.getByRole('alert')).toHaveTextContent('The portfolio figures could not be shown.');
    expect(screen.getByRole('alert')).toHaveTextContent('registry:platform:admin');
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });
});

describe('PinViewButton', () => {
  beforeEach(() => usePinsStore.setState({ pins: [] }));

  it('pins the view and offers to unpin it', async () => {
    render(<PinViewButton href="/portfolio?tld=club&period=90d" label=".club · Last 90 days" />);
    await userEvent.click(screen.getByRole('button', { name: 'Pin view' }));
    expect(usePinsStore.getState().pins).toEqual([
      { href: '/portfolio?tld=club&period=90d', label: '.club · Last 90 days' },
    ]);
    const unpin = screen.getByRole('button', { name: 'Unpin view' });
    expect(unpin).toHaveAttribute('aria-pressed', 'true');
    await userEvent.click(unpin);
    expect(usePinsStore.getState().pins).toEqual([]);
  });
});

describe('FilterBar', () => {
  it('groups its controls under what they filter', () => {
    render(
      <FilterBar label="Filter registrars">
        <InlineSearch label="registrars" value="" onChange={() => {}} inset />
      </FilterBar>
    );
    const bar = screen.getByRole('group', { name: 'Filter registrars' });
    expect(bar).toHaveClass('glass');
    expect(bar).toContainElement(screen.getByRole('searchbox', { name: 'Search registrars' }));
  });
});

describe('SegmentedTabs', () => {
  it('marks the list shown and changes it on a click', async () => {
    const onChange = vi.fn();
    render(
      <Tabs value="system" onValueChange={onChange}>
        <SegmentedTabsList aria-label="Registrar lists">
          <SegmentedTabsTrigger value="system">System</SegmentedTabsTrigger>
          <SegmentedTabsTrigger value="iana">IANA directory</SegmentedTabsTrigger>
        </SegmentedTabsList>
      </Tabs>
    );
    expect(screen.getByRole('tablist', { name: 'Registrar lists' })).toHaveClass('glass');
    expect(screen.getByRole('tab', { name: 'System' })).toHaveAttribute('aria-selected', 'true');
    await userEvent.click(screen.getByRole('tab', { name: 'IANA directory' }));
    expect(onChange).toHaveBeenCalledWith('iana');
  });
});

describe('PageBar', () => {
  it("names the page's lists on the title line, before its actions", () => {
    render(
      <Tabs value="system">
        <PageBar
          title="Registrars"
          tabs={
            <SegmentedTabsList aria-label="Registrar lists">
              <SegmentedTabsTrigger value="system">System</SegmentedTabsTrigger>
            </SegmentedTabsList>
          }
          actions={<a href="/registrars/create">Create registrar</a>}
        />
      </Tabs>
    );
    const title = screen.getByRole('heading', { level: 1, name: 'Registrars' });
    const lists = screen.getByRole('tablist', { name: 'Registrar lists' });
    const action = screen.getByRole('link', { name: 'Create registrar' });
    expect(screen.getByRole('banner')).toContainElement(lists);
    // The same line as the title: the title's own row holds the lists.
    expect(title.parentElement).toContainElement(lists);
    expect(title.parentElement).not.toContainElement(action);
    expect(title.compareDocumentPosition(lists) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

describe('Pinned', () => {
  const heightOf = (el: HTMLElement) => Number(el.dataset.height ?? 0);

  beforeEach(() => {
    // jsdom lays nothing out: a line's height is read from the test's markup.
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (this: HTMLElement) {
      return heightOf(this.firstElementChild as HTMLElement);
    });
  });

  it('stops each line under the ones before it and tells the region their height', () => {
    render(
      <PinnedRegion className="region">
        <Pinned order={0}>
          <div data-height="60">Lists</div>
        </Pinned>
        <Pinned order={1}>
          <div data-height="50">Filters</div>
        </Pinned>
      </PinnedRegion>
    );
    expect(screen.getByText('Lists').parentElement).toHaveStyle({ top: '0px' });
    expect(screen.getByText('Filters').parentElement).toHaveStyle({ top: '60px' });
    const region = document.querySelector('.region') as HTMLElement;
    expect(region.style.getPropertyValue('--pinned-height')).toBe('110px');
  });

  it('is an ordinary block outside a region', () => {
    render(
      <Pinned order={1}>
        <div>Filters</div>
      </Pinned>
    );
    expect(screen.getByText('Filters').parentElement).not.toHaveClass('sticky');
  });
});

describe('EditorialTable pinnedHeader', () => {
  it('pins its headers under the region and keeps them as column headers', () => {
    const columns: EditorialColumn<{ id: string }>[] = [{ id: 'id', header: 'Name', cell: (r) => r.id }];
    render(<EditorialTable caption="Things" columns={columns} rows={[{ id: 'a' }]} rowKey={(r) => r.id} pinnedHeader />);
    expect(screen.getByRole('columnheader', { name: 'Name' })).toHaveClass('xl:sticky');
  });
});
