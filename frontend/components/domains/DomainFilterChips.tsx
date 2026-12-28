'use client';

/**
 * The filters of the domains list that are not at hand in the bar: a menu
 * that adds one, and a chip for each one set. A chip reads as a phrase, opens
 * its own editor when pressed, and is removed by its cross.
 */

import { useState, type ReactNode } from 'react';
import { ArrowLeft, Check, Plus, X } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { textAction } from '@/components/editorial/listParts';
import {
  FILTER_CHIPS,
  LIFECYCLE_OPTIONS,
  TRANSFERRED_OPTIONS,
  chipIsSet,
  chipPhrase,
  clearChip,
  type DomainFilters,
  type FilterChip,
} from '@/lib/domains/listFilters';
import { cn } from '@/lib/utils';

type SetFilters = (patch: Partial<DomainFilters>) => void;

export interface FamilyChoice {
  value: string;
  label: string;
}

const DNSSEC_OPTIONS = [
  { value: 'signed', label: 'Signed' },
  { value: 'unsigned', label: 'Unsigned' },
];

const field =
  'w-full rounded-sm border border-border bg-transparent px-2 py-1.5 font-mono text-mono-md text-foreground outline-none placeholder:font-sans placeholder:text-sm placeholder:text-muted-foreground/70 focus:border-primary';
const row =
  'flex w-full items-center justify-between gap-6 rounded-sm px-2.5 py-1.5 text-left text-sm hover:bg-accent focus-visible:bg-accent focus-visible:outline-none';

/** What a typed filter takes, said under its field. */
const HINTS: Record<string, string> = {
  contact: 'A contact ID, in any role.',
  nameserver: 'A host name the domain is delegated to, or one host’s RoID.',
  phase: 'The name of the phase the domain was registered in.',
};

function Labeled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1 text-xs text-muted-foreground">
      {label}
      {children}
    </label>
  );
}

function Choices({
  label,
  value,
  options,
  onPick,
}: {
  label: string;
  value: string;
  options: { value: string; label: string; hint?: string }[];
  onPick: (value: string) => void;
}) {
  return (
    <div role="listbox" aria-label={label} className="flex max-h-72 flex-col overflow-y-auto">
      {options.map((o) => {
        const selected = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            role="option"
            aria-selected={selected}
            title={o.hint}
            onClick={() => onPick(o.value)}
            className={cn(row, 'justify-start gap-2', selected && 'text-primary')}
          >
            <Check aria-hidden="true" className={cn('size-3.5', selected ? 'opacity-100' : 'opacity-0')} />
            {o.label}
          </button>
        );
      })}
      {options.length === 0 && <span className="px-2.5 py-1.5 text-sm text-muted-foreground">Nothing to choose from</span>}
    </div>
  );
}

/** The controls that set one chip's filter. `done` closes what holds them. */
function FilterEditor({
  chip,
  f,
  set,
  families,
  done,
}: {
  chip: FilterChip;
  f: DomainFilters;
  set: SetFilters;
  families: FamilyChoice[];
  done: () => void;
}) {
  const onEnter = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') done();
  };
  const pick = (key: keyof DomainFilters) => (value: string) => {
    set({ [key]: value } as Partial<DomainFilters>);
    done();
  };

  switch (chip.id) {
    case 'created':
    case 'expires': {
      const [from, to] = chip.keys as [keyof DomainFilters, keyof DomainFilters];
      return (
        <div className="flex flex-col gap-2 p-2">
          <Labeled label={`${chip.label} from`}>
            <input
              type="date"
              autoFocus
              value={f[from] as string}
              onChange={(e) => set({ [from]: e.target.value } as Partial<DomainFilters>)}
              onKeyDown={onEnter}
              className={field}
            />
          </Labeled>
          <Labeled label={`${chip.label} until`}>
            <input
              type="date"
              value={f[to] as string}
              onChange={(e) => set({ [to]: e.target.value } as Partial<DomainFilters>)}
              onKeyDown={onEnter}
              className={field}
            />
          </Labeled>
        </div>
      );
    }
    case 'roid':
      return (
        <div className="flex flex-col gap-2 p-2">
          <Labeled label="RoID above">
            <input type="text" autoFocus value={f.roidMin} onChange={(e) => set({ roidMin: e.target.value })} onKeyDown={onEnter} className={field} />
          </Labeled>
          <Labeled label="RoID below">
            <input type="text" value={f.roidMax} onChange={(e) => set({ roidMax: e.target.value })} onKeyDown={onEnter} className={field} />
          </Labeled>
        </div>
      );
    case 'contact':
    case 'nameserver':
    case 'phase': {
      const key = chip.keys[0];
      return (
        <div className="flex flex-col gap-1.5 p-2">
          <Labeled label={chip.label}>
            <input
              type="text"
              autoFocus
              value={f[key] as string}
              onChange={(e) =>
                // A domain cannot both have this nameserver and have none.
                set({ [key]: e.target.value, ...(key === 'nameserver' ? { noNameservers: false } : {}) } as Partial<DomainFilters>)
              }
              onKeyDown={onEnter}
              className={field}
            />
          </Labeled>
          <span className="text-xs text-muted-foreground">{HINTS[chip.id]}</span>
        </div>
      );
    }
    case 'transferred':
      return <Choices label="Transferred" value={f.transferred} options={TRANSFERRED_OPTIONS} onPick={pick('transferred')} />;
    case 'lifecycle':
      return <Choices label="Lifecycle" value={f.lifecycle} options={LIFECYCLE_OPTIONS} onPick={pick('lifecycle')} />;
    case 'dnssec':
      return <Choices label="DNSSEC" value={f.dnssec} options={DNSSEC_OPTIONS} onPick={pick('dnssec')} />;
    case 'family':
      return <Choices label="Registrar family" value={f.family} options={families} onPick={pick('family')} />;
    default:
      return null;
  }
}

/** The change that turns a toggle chip on. */
function toggleOn(chip: FilterChip): Partial<DomainFilters> {
  // A domain cannot both have a given nameserver and have none.
  if (chip.id === 'noNameservers') return { noNameservers: true, nameserver: '' };
  return { [chip.keys[0]]: true } as Partial<DomainFilters>;
}

/** "Filter": the menu of every filter not in the bar, then the one picked. */
export function AddFilterMenu({ f, set, families }: { f: DomainFilters; set: SetFilters; families: FamilyChoice[] }) {
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<FilterChip | null>(null);
  const onOpenChange = (next: boolean) => {
    setOpen(next);
    if (!next) setEditing(null);
  };
  const groups = [...new Set(FILTER_CHIPS.map((c) => c.group))];

  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>
        <button type="button" className={cn(textAction, 'gap-1.5 text-muted-foreground data-[state=open]:text-primary')}>
          <Plus aria-hidden="true" className="size-3.5" />
          Filter
        </button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-64 p-1">
        {editing ? (
          <>
            <button type="button" onClick={() => setEditing(null)} className={cn(row, 'justify-start gap-2 text-muted-foreground')}>
              <ArrowLeft aria-hidden="true" className="size-3.5" />
              {editing.label}
            </button>
            <FilterEditor chip={editing} f={f} set={set} families={families} done={() => onOpenChange(false)} />
          </>
        ) : (
          groups.map((group) => (
            <div key={group} role="group" aria-label={group} className="flex flex-col">
              <span className="px-2.5 pb-1 pt-2 text-xs text-muted-foreground/70">{group}</span>
              {FILTER_CHIPS.filter((c) => c.group === group).map((chip) => {
                const on = chipIsSet(chip, f);
                return (
                  <button
                    key={chip.id}
                    type="button"
                    aria-pressed={chip.toggle ? on : undefined}
                    onClick={() => {
                      if (!chip.toggle) return setEditing(chip);
                      set(on ? clearChip(chip) : toggleOn(chip));
                      onOpenChange(false);
                    }}
                    className={cn(row, on && 'text-primary')}
                  >
                    {chip.label}
                    {on && <Check aria-hidden="true" className="size-3.5" />}
                  </button>
                );
              })}
            </div>
          ))
        )}
      </PopoverContent>
    </Popover>
  );
}

/** One set filter: its phrase opens the editor, its cross removes it. */
function Chip({
  chip,
  f,
  set,
  families,
  open,
  setOpen,
}: {
  chip: FilterChip;
  f: DomainFilters;
  set: SetFilters;
  families: FamilyChoice[];
  open: boolean;
  setOpen: (open: boolean) => void;
}) {
  // A chip whose field has just been emptied still has its editor open.
  const phrase = chipIsSet(chip, f) ? chipPhrase(chip, f, (name) => families.find((o) => o.value === name)?.label ?? name) : chip.label;
  const shell = 'inline-flex items-center rounded-full bg-primary/10 text-primary';
  const remove = (
    <button
      type="button"
      aria-label={`Remove filter: ${phrase}`}
      onClick={() => set(clearChip(chip))}
      className="rounded-full p-1 pr-2 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <X aria-hidden="true" className="size-3.5" />
    </button>
  );

  if (chip.toggle) {
    return (
      <span className={shell}>
        <span className="py-1 pl-3 pr-0.5">{phrase}</span>
        {remove}
      </span>
    );
  }
  return (
    <span className={shell}>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <button
            type="button"
            aria-label={`Change filter: ${phrase}`}
            className="rounded-full py-1 pl-3 pr-0.5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {phrase}
          </button>
        </PopoverTrigger>
        <PopoverContent align="start" className="w-64 p-1">
          <FilterEditor chip={chip} f={f} set={set} families={families} done={() => setOpen(false)} />
        </PopoverContent>
      </Popover>
      {remove}
    </span>
  );
}

/** The filters that are set, as a line of phrases. Nothing when none is. */
export function FilterChips({ f, set, families }: { f: DomainFilters; set: SetFilters; families: FamilyChoice[] }) {
  // The chip being edited stays while its field is empty, so clearing a
  // value to type another does not take the editor away.
  const [editing, setEditing] = useState<string | null>(null);
  const chips = FILTER_CHIPS.filter((chip) => chipIsSet(chip, f) || chip.id === editing);
  if (chips.length === 0) return null;
  return (
    <div role="group" aria-label="Filters in use" className="flex basis-full flex-wrap items-center gap-2 pb-1 pl-3.5">
      {chips.map((chip) => (
        <Chip
          key={chip.id}
          chip={chip}
          f={f}
          set={set}
          families={families}
          open={editing === chip.id}
          setOpen={(open) => setEditing(open ? chip.id : null)}
        />
      ))}
    </div>
  );
}
