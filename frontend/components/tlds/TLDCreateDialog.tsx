'use client';

import { useReducer, useRef, useEffect, useState, useCallback } from 'react';
import { useRouter } from 'next/navigation';
import { useAllTLDNames, useCreateTLD } from '@/lib/hooks/useTLDs';
import { useAllRegistryOperators, useRegistryOperator } from '@/lib/hooks/useRegistryOperators';
import { useDebounce } from '@/lib/hooks/useDebounce';
import { useTLDReference } from '@/lib/hooks/useReference';
import type { ReferenceTLDType } from '@/lib/api/reference';
import { canLookUpReference, guessTLDType, tldTypeLabel } from '@/lib/utils/reference';
import { PublicSuffixZoneOffers } from '@/components/reference/PublicSuffixFacts';
import { TLDReferenceHint } from '@/components/reference/TLDReferenceHint';
import { TLDOperatorStep } from './TLDOperatorStep';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge } from '@/components/ui/badge';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { cn } from '@/lib/utils';
import {
  Globe,
  Building2,
  CheckCircle2,
  ArrowRight,
  Loader2,
  Sparkles,
  Layers,
  Import,
  AlertTriangle,
  RotateCcw,
  Settings2,
} from 'lucide-react';

// ---------------------------------------------------------------------------
// State machine
// ---------------------------------------------------------------------------

// The name comes first: it is what ICANN's list is looked up by, and the
// answer lets the operator step propose an operator instead of asking cold.
type Step = 'name' | 'operator' | 'defaults' | 'confirm' | 'submitting' | 'done';

interface WizardState {
  step: Step;
  ryid: string;
  ryidLabel: string; // "ACME - Acme Registry Inc." for display
  operatorName: string; // compared with the operator ICANN names
  name: string;
  createOperatorRegistrars: boolean;
  allowEscrowImport: boolean;
  error: string | null;
  createdName: string | null;
}

type WizardAction =
  | { type: 'SET_NAME'; name: string }
  | { type: 'SET_OPERATOR'; ryid: string; label: string; operatorName: string }
  | { type: 'SET_DEFAULTS'; createOperatorRegistrars: boolean; allowEscrowImport: boolean }
  | { type: 'SUBMIT' }
  | { type: 'SUBMIT_SUCCESS'; name: string }
  | { type: 'SUBMIT_ERROR'; error: string }
  | { type: 'RESET' };

const initialState: WizardState = {
  step: 'name',
  ryid: '',
  ryidLabel: '',
  operatorName: '',
  name: '',
  createOperatorRegistrars: true,
  allowEscrowImport: true,
  error: null,
  createdName: null,
};

function reducer(state: WizardState, action: WizardAction): WizardState {
  switch (action.type) {
    case 'SET_NAME':
      return { ...state, step: 'operator', name: action.name, error: null };
    case 'SET_OPERATOR':
      return {
        ...state,
        step: 'defaults',
        ryid: action.ryid,
        ryidLabel: action.label,
        operatorName: action.operatorName,
        error: null,
      };
    case 'SET_DEFAULTS':
      return {
        ...state,
        step: 'confirm',
        createOperatorRegistrars: action.createOperatorRegistrars,
        allowEscrowImport: action.allowEscrowImport,
        error: null,
      };
    case 'SUBMIT':
      return { ...state, step: 'submitting', error: null };
    case 'SUBMIT_SUCCESS':
      return { ...state, step: 'done', createdName: action.name, error: null };
    case 'SUBMIT_ERROR':
      return { ...state, step: 'confirm', error: action.error };
    case 'RESET':
      return { ...initialState };
    default:
      return state;
  }
}

// ---------------------------------------------------------------------------
// TLD type
// ---------------------------------------------------------------------------

/** The types a name of one label can have; a name with a dot is a second-level zone and nothing else. */
const TOP_LEVEL_TYPES: ReferenceTLDType[] = ['generic', 'country-code'];

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------

function validateName(name: string): string | null {
  const trimmed = name.trim().toLowerCase();
  if (!trimmed) return 'TLD name is required';
  if (trimmed.length > 63) return 'TLD name must not exceed 63 characters';
  if (!/^[a-z0-9]([a-z0-9.-]{0,61}[a-z0-9])?$/i.test(trimmed)) return 'Invalid TLD name format';
  if (trimmed.startsWith('-') || trimmed.endsWith('-')) return 'TLD name cannot start or end with hyphen';
  return null;
}

// ---------------------------------------------------------------------------
// Chat bubble components (shared pattern with ROCreateDialog)
// ---------------------------------------------------------------------------

function SystemBubble({ children, icon: Icon, className }: {
  children: React.ReactNode;
  icon?: React.ComponentType<{ className?: string }>;
  className?: string;
}) {
  return (
    <div className={cn(
      'flex gap-3 items-start animate-in fade-in slide-in-from-bottom-2 duration-300',
      className,
    )}>
      <div className="shrink-0 mt-0.5 flex h-7 w-7 items-center justify-center rounded-full bg-primary/10 text-primary">
        {Icon ? <Icon className="h-3.5 w-3.5" /> : <Sparkles className="h-3.5 w-3.5" />}
      </div>
      <div className="min-w-0 flex-1 text-sm text-foreground/80">
        {children}
      </div>
    </div>
  );
}

function UserBubble({ children, className }: {
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn(
      'flex justify-end animate-in fade-in slide-in-from-bottom-2 duration-200',
      className,
    )}>
      <div className="rounded-2xl rounded-br-sm bg-primary/10 border border-primary/20 px-4 py-2 text-sm font-medium text-foreground max-w-[80%]">
        {children}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Main component
// ---------------------------------------------------------------------------

interface TLDCreateDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The operator the TLD is for (e.g., from the RO create dialog). The operator step is skipped. */
  defaultRyId?: string;
  /** Pre-fill the TLD name (e.g., a gTLD ICANN lists for the operator); the user still confirms it */
  defaultName?: string;
}

export function TLDCreateDialog({ open, onOpenChange, defaultRyId, defaultName }: TLDCreateDialogProps) {
  const [state, dispatch] = useReducer(reducer, initialState);
  const { mutate } = useCreateTLD();
  const router = useRouter();

  // An operator given by the caller is not asked for again. Its name is read
  // for the label and for comparing with ICANN's; the wizard does not wait for
  // it. Only an operator the API says does not exist (deleted since the caller
  // learned of it) is not taken on trust: the wizard then asks, as it would
  // with no operator given.
  const {
    data: presetOperator,
    error: presetError,
    failureReason: presetFailure,
  } = useRegistryOperator(defaultRyId ?? '');
  const presetStatus = ((presetError ?? presetFailure) as { response?: { status?: number } } | null)?.response?.status;
  const presetMissing = !!defaultRyId && !presetOperator && presetStatus === 404;
  const presetRyId = defaultRyId && !presetMissing ? defaultRyId : undefined;
  const presetName = (presetOperator?.RyID === presetRyId ? presetOperator?.Name : undefined) ?? '';
  const presetLabel = presetRyId ? (presetName ? `${presetRyId} — ${presetName}` : presetRyId) : '';

  // The registry's own operators, for the operator step: all of them, so the
  // step never says ICANN's operator is missing when it is only on a later page.
  const {
    data: operatorsData,
    isLoading: isLoadingOperators,
    isError: operatorsFailed,
    refetch: refetchOperators,
  } = useAllRegistryOperators(open && !presetRyId);
  const operators = operatorsData?.operators ?? [];

  // Per-step local input
  const [nameInput, setNameInput] = useState('');
  const [nameError, setNameError] = useState<string | null>(null);

  // Defaults toggle state
  const [createRegistrars, setCreateRegistrars] = useState(true);
  const [allowEscrow, setAllowEscrow] = useState(true);

  // What ICANN knows about the name (ADR 0027): looked up as it is typed,
  // shown beside the form, never applied.
  const typedName = useDebounce(nameInput.trim().toLowerCase(), 300);
  const referenceName = state.step === 'name' ? typedName : state.name;
  const chosenOperatorName = state.operatorName || presetName || undefined;

  // The type: what the administrator picked, else what the sources point to
  // (an IDN ccTLD is not two letters long), else what the name alone says.
  // It is worked out again at every step, so a name entered before the
  // lookup answered still gets the suggested type. The choice is shown with
  // the name and again beside the button that creates the TLD: a suggestion
  // that arrives late is seen, and can be overruled, before it is used.
  const [typeChoice, setTypeChoice] = useState<ReferenceTLDType | null>(null);
  const currentName = state.step === 'name' ? nameInput.trim().toLowerCase() : state.name;
  const { data: reference } = useTLDReference(referenceName, canLookUpReference(referenceName));

  // Once a TLD is created, the second-level zones the Public Suffix List (a
  // community list) knows under it are offered, each through this wizard
  // again. The registry's own TLD names say which of them it already has.
  const createdReference =
    state.step === 'done' && reference && reference.name === state.createdName ? reference : null;
  const createdZones = createdReference?.publicSuffix?.zones ?? [];
  const { data: registryTlds, isError: registryTldsFailed } = useAllTLDNames(open && createdZones.length > 0);
  const suggestedType =
    reference && reference.name === currentName && !currentName.includes('.') ? reference.suggestedType ?? null : null;
  const effectiveType: ReferenceTLDType | null = currentName.includes('.')
    ? 'second-level'
    : typeChoice ?? suggestedType ?? guessTLDType(currentName);
  const typeChooser = effectiveType && effectiveType !== 'second-level' && (
    <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <span id="tld-type-label">Type</span>
                  <div role="group" aria-labelledby="tld-type-label" className="flex gap-1">
                    {TOP_LEVEL_TYPES.map((t) => (
                      <Button
                        key={t}
                        type="button"
                        size="sm"
                        variant={effectiveType === t ? 'secondary' : 'ghost'}
                        aria-pressed={effectiveType === t}
                        onClick={() => setTypeChoice(t)}
                        className="h-6 px-2 text-[11px]"
                      >
                        {tldTypeLabel(t)}
                      </Button>
                    ))}
                  </div>
                  <span className="text-[11px]">
                    {typeChoice
                      ? 'Your choice.'
                      : suggestedType
                        ? 'Suggested from what ICANN and IANA publish. Change it if it is wrong.'
                        : 'Guessed from the name. Change it if it is wrong.'}
                  </span>
                </div>
  );

  // Scroll container ref
  const scrollRef = useRef<HTMLDivElement>(null);

  const scrollToBottom = useCallback(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, []);

  // Auto-scroll on step change
  useEffect(() => {
    scrollToBottom();
  }, [state.step, nameError, scrollToBottom]);

  // Reset when dialog opens
  useEffect(() => {
    if (open) {
      dispatch({ type: 'RESET' });
      setNameInput(defaultName ?? '');
      setNameError(null);
      setTypeChoice(null);
      setCreateRegistrars(true);
      setAllowEscrow(true);
    }
  }, [open, defaultRyId, defaultName]);

  const handleNameSubmit = useCallback(() => {
    const name = nameInput.trim().toLowerCase();
    const err = validateName(name);
    if (err) { setNameError(err); return; }
    dispatch({ type: 'SET_NAME', name });
    if (presetRyId) {
      dispatch({ type: 'SET_OPERATOR', ryid: presetRyId, label: presetLabel, operatorName: presetName });
    }
  }, [nameInput, presetRyId, presetLabel, presetName]);

  // Starts over with a name filled in. Nothing is created: the name is still
  // confirmed, the operator still chosen and the defaults still accepted.
  const startOver = useCallback((name: string = '') => {
    dispatch({ type: 'RESET' });
    setNameInput(name);
    setNameError(null);
    setTypeChoice(null);
    setCreateRegistrars(true);
    setAllowEscrow(true);
  }, []);

  const handleOperatorChosen = useCallback(({ ryid, name }: { ryid: string; name: string }) => {
    dispatch({ type: 'SET_OPERATOR', ryid, label: `${ryid} — ${name}`, operatorName: name });
  }, []);

  const handleDefaultsConfirm = useCallback(() => {
    dispatch({ type: 'SET_DEFAULTS', createOperatorRegistrars: createRegistrars, allowEscrowImport: allowEscrow });
  }, [createRegistrars, allowEscrow]);

  const handleSubmit = useCallback(() => {
    dispatch({ type: 'SUBMIT' });

    mutate(
      {
        Name: state.name,
        RyID: state.ryid,
        ...(effectiveType && { Type: effectiveType }),
        CreateOperatorRegistrars: state.createOperatorRegistrars,
        AllowEscrowImport: state.allowEscrowImport,
      },
      {
        onSuccess: () => {
          dispatch({ type: 'SUBMIT_SUCCESS', name: state.name });
        },
        onError: (error: any) => {
          const message = error.response?.data?.error || error.message || 'Failed to create TLD';
          dispatch({ type: 'SUBMIT_ERROR', error: message });
        },
      },
    );
  }, [state, effectiveType, mutate]);

  // Immediately submit after defaults are confirmed
  useEffect(() => {
    if (state.step === 'confirm' && !state.error) {
      handleSubmit();
    }
  }, [state.step, state.error, handleSubmit]);

  const stepOrder: Step[] = ['name', 'operator', 'defaults', 'confirm', 'submitting', 'done'];
  const progressSteps: Step[] = presetRyId ? ['name', 'defaults'] : ['name', 'operator', 'defaults'];
  const currentIndex = stepOrder.indexOf(state.step);
  const pastStep = (s: Step) => stepOrder.indexOf(s) < currentIndex;

  const nameRef = useRef<HTMLInputElement>(null);

  // Auto-focus name input when step changes to 'name'
  useEffect(() => {
    if (state.step === 'name') {
      const timer = setTimeout(() => nameRef.current?.focus(), 150);
      return () => clearTimeout(timer);
    }
  }, [state.step]);

  return (
    <Dialog open={open} onOpenChange={(v) => {
      if (state.step === 'submitting') return;
      onOpenChange(v);
    }}>
      <DialogContent className="sm:max-w-md p-0 gap-0 overflow-hidden" showCloseButton={state.step !== 'submitting'}>
        {/* Header */}
        <DialogHeader className="px-6 pt-6 pb-4 border-b border-border/50">
          <DialogTitle className="flex items-center gap-2 text-base">
            <Globe className="h-4 w-4 text-primary" />
            New TLD
          </DialogTitle>
          <DialogDescription className="sr-only">
            Create a new top-level domain through a guided conversation
          </DialogDescription>
        </DialogHeader>

        {/* Chat area */}
        <div
          ref={scrollRef}
          className="px-6 py-5 space-y-4 max-h-[420px] overflow-y-auto scroll-smooth"
        >
          {/* The operator the caller chose, when there is one */}
          {presetRyId && (
            <SystemBubble icon={Building2}>
              Adding a TLD for <span className="font-medium text-foreground">{presetLabel}</span>.
            </SystemBubble>
          )}
          {presetMissing && (
            <SystemBubble icon={AlertTriangle}>
              Registry operator <span className="font-mono">{defaultRyId}</span> no longer exists. You can pick
              another after the name.
            </SystemBubble>
          )}

          {/* Step 1: TLD Name */}
          <SystemBubble icon={Globe}>
            What&apos;s the TLD name?
            <p className="text-xs text-muted-foreground mt-1">
              e.g., best, radio, co.uk — without the leading dot
            </p>
          </SystemBubble>

          {pastStep('name') && (
            <UserBubble>
              <span className="font-mono">.{state.name}</span>
              {effectiveType && (
                <Badge variant="outline" className="ml-2 text-[10px]">
                  {tldTypeLabel(effectiveType)}
                </Badge>
              )}
            </UserBubble>
          )}

          {state.step === 'name' && (
            <div className="animate-in fade-in slide-in-from-bottom-2 duration-300 space-y-2">
              <div className="flex gap-2">
                <Input
                  ref={nameRef}
                  value={nameInput}
                  onChange={(e) => { setNameInput(e.target.value); setNameError(null); setTypeChoice(null); }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') { e.preventDefault(); handleNameSubmit(); }
                  }}
                  placeholder="best"
                  className="flex-1 font-mono"
                />
                <Button
                  size="icon"
                  onClick={handleNameSubmit}
                  aria-label="Next step"
                >
                  <ArrowRight className="h-4 w-4" />
                </Button>
              </div>
              {nameError && (
                <p className="text-xs text-destructive animate-in fade-in duration-200">{nameError}</p>
              )}
              {effectiveType === 'second-level' && (
                <p className="text-xs text-muted-foreground">
                  Detected: <Badge variant="outline" className="text-[10px] ml-1">{tldTypeLabel(effectiveType)}</Badge>
                </p>
              )}
              {typeChooser}
            </div>
          )}

          {state.step === 'name' && referenceName && (
            <TLDReferenceHint name={referenceName} operatorName={chosenOperatorName} />
          )}

          {/* Step 2: Registry Operator, proposed from what ICANN says about the name */}
          {!presetRyId && (pastStep('operator') || state.step === 'operator') && (
            <SystemBubble icon={Building2}>
              Which registry operator will manage <span className="font-mono">.{state.name}</span>?
            </SystemBubble>
          )}

          {!presetRyId && pastStep('operator') && (
            <UserBubble>{state.ryidLabel}</UserBubble>
          )}

          {state.step === 'operator' && (
            <TLDOperatorStep
              tldName={state.name}
              operators={operators}
              operatorsComplete={operatorsData?.complete ?? true}
              isLoadingOperators={isLoadingOperators}
              operatorsFailed={operatorsFailed}
              onRetryOperators={refetchOperators}
              onChosen={handleOperatorChosen}
              onLayoutChange={scrollToBottom}
            />
          )}

          {/* Step 3: Defaults */}
          {(pastStep('defaults') || state.step === 'defaults') && (
            <SystemBubble icon={Settings2}>
              <div className="space-y-3">
                <p>These defaults will be applied. Change if needed:</p>
                <div className="rounded-lg border border-border/60 bg-muted/30 p-3 space-y-3">
                  <div className="flex items-start gap-3">
                    <Checkbox
                      id="tld-registrars"
                      checked={state.step === 'defaults' ? createRegistrars : state.createOperatorRegistrars}
                      onCheckedChange={(v) => state.step === 'defaults' && setCreateRegistrars(!!v)}
                      disabled={state.step !== 'defaults'}
                    />
                    <div className="space-y-0.5">
                      <Label htmlFor="tld-registrars" className="text-xs font-medium cursor-pointer">
                        Create operator registrar accounts
                      </Label>
                      <p className="text-[11px] text-muted-foreground">
                        ICANN-reserved 9998/9999 accounts for registry-as-registrar transactions
                      </p>
                    </div>
                  </div>
                  <div className="flex items-start gap-3">
                    <Checkbox
                      id="tld-escrow"
                      checked={state.step === 'defaults' ? allowEscrow : state.allowEscrowImport}
                      onCheckedChange={(v) => state.step === 'defaults' && setAllowEscrow(!!v)}
                      disabled={state.step !== 'defaults'}
                    />
                    <div className="space-y-0.5">
                      <Label htmlFor="tld-escrow" className="text-xs font-medium cursor-pointer">
                        Allow escrow import
                      </Label>
                      <p className="text-[11px] text-muted-foreground">
                        Permit bulk domain data imports from escrow deposits
                      </p>
                    </div>
                  </div>
                </div>
              </div>
            </SystemBubble>
          )}

          {/* Directly above the button that creates the TLD, and the last thing
              but that button, so scrolling to the bottom shows a warning from
              ICANN's data together with the button it is about. The wizard does
              that scrolling: left to itself the card would stop with its own
              edge in view and the button below it. */}
          {state.step === 'defaults' && referenceName && (
            <TLDReferenceHint name={referenceName} operatorName={chosenOperatorName} onWarning={scrollToBottom} />
          )}

          {state.step === 'defaults' && typeChooser}

          {state.step === 'defaults' && (
            <div className="flex gap-2 animate-in fade-in slide-in-from-bottom-2 duration-300">
              <Button
                size="sm"
                onClick={handleDefaultsConfirm}
                className="gap-1.5"
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                Looks good, create .{state.name}
              </Button>
            </div>
          )}

          {/* Submitting */}
          {state.step === 'submitting' && (
            <div className="flex items-center gap-2 text-sm text-muted-foreground animate-in fade-in duration-200">
              <Loader2 className="h-4 w-4 animate-spin text-primary" />
              Creating .{state.name}…
            </div>
          )}

          {/* Error on confirm (retry) */}
          {state.step === 'confirm' && state.error && (
            <>
              <div className="animate-in fade-in duration-200 rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs text-destructive">
                {state.error}
              </div>
              <div className="flex gap-2">
                <Button size="sm" onClick={handleSubmit} className="gap-1.5">
                  <RotateCcw className="h-3.5 w-3.5" />
                  Retry
                </Button>
              </div>
            </>
          )}

          {/* Step 6: Done */}
          {state.step === 'done' && (
            <div className="animate-in fade-in slide-in-from-bottom-2 duration-300 space-y-4">
              <div className="flex items-center gap-2 text-sm font-medium text-success">
                <CheckCircle2 className="h-4 w-4" />
                Created{' '}
                <Badge variant="secondary" className="font-mono text-xs">
                  .{state.createdName}
                </Badge>
              </div>

              <SystemBubble icon={Sparkles}>
                What&apos;s next?
              </SystemBubble>

              <div className="space-y-3 animate-in fade-in slide-in-from-bottom-2 duration-300 delay-150">
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      onOpenChange(false);
                      router.push(`/tlds/${state.createdName}`);
                    }}
                    className="gap-1.5"
                  >
                    <Layers className="h-3.5 w-3.5" />
                    Add phases for .{state.createdName}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      onOpenChange(false);
                      router.push(`/tlds/${state.createdName}`);
                    }}
                    className="gap-1.5"
                  >
                    <Import className="h-3.5 w-3.5" />
                    Import data
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => startOver()}
                    className="gap-1.5"
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                    Create another TLD
                  </Button>
                </div>

                {createdReference && (
                  <PublicSuffixZoneOffers
                    reference={createdReference}
                    registryTlds={registryTlds}
                    registryTldsFailed={registryTldsFailed}
                    onCreate={startOver}
                  />
                )}

                {/* Warning about import vs phases */}
                <div className="flex gap-2 items-start rounded-lg border border-warning/30 bg-warning/5 px-3 py-2">
                  <AlertTriangle className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
                  <p className="text-[11px] text-foreground/70">
                    To import escrow data, the TLD must have <span className="font-medium text-warning">no active phases</span>.
                    Add phases only after the import is complete.
                  </p>
                </div>

                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => onOpenChange(false)}
                  className="text-muted-foreground"
                >
                  Done
                </Button>
              </div>
            </div>
          )}
        </div>

        {/* Progress indicator */}
        <div className="px-6 py-3 border-t border-border/50 bg-muted/20">
          <div className="flex gap-1.5">
            {progressSteps.map((s) => (
              <div
                key={s}
                className={cn(
                  'h-1 flex-1 rounded-full transition-colors duration-300',
                  stepOrder.indexOf(s) < currentIndex
                    ? 'bg-primary'
                    : stepOrder.indexOf(s) === currentIndex
                      ? 'bg-primary/50'
                      : 'bg-muted',
                )}
              />
            ))}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
