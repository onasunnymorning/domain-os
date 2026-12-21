'use client';

import { useEffect, useState } from 'react';
import { AlertTriangle, ArrowRight, BookOpen, Building2, Loader2, Plus, RotateCcw } from 'lucide-react';
import { useCreateRegistryOperator } from '@/lib/hooks/useRegistryOperators';
import { useTLDReference } from '@/lib/hooks/useReference';
import type { RegistryOperator } from '@/lib/api/types';
import { generateRyId } from '@/lib/utils/generateRyId';
import { isReferenceLookupName, rankByOperatorName, sameOperatorName } from '@/lib/utils/reference';
import { validateOperatorEmail, validateOperatorName, validateRyId } from '@/lib/utils/registryOperatorValidation';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { RootContactSuggestions } from '@/components/reference/RootContactSuggestions';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';

interface TLDOperatorStepProps {
  /** The TLD being set up: lower-case, without a dot. */
  tldName: string;
  /** The registry's own operators: all of them, unless `operatorsComplete` is false. */
  operators: RegistryOperator[];
  /** False when the registry has more operators than were loaded. */
  operatorsComplete?: boolean;
  isLoadingOperators: boolean;
  /** The operators could not be loaded: nothing can be said about which the registry has. */
  operatorsFailed?: boolean;
  onRetryOperators?: () => void;
  /** Called once the administrator has settled on an operator. Never called without a click. */
  onChosen: (operator: { ryid: string; name: string }) => void;
  /** Called when what the step shows changes height, so the wizard can keep it in view. */
  onLayoutChange?: () => void;
}

/**
 * The operator step of the TLD wizard. The name comes first, so ICANN's list
 * (ADR 0027) can say who operates it and the step can propose instead of ask:
 *
 * - ICANN's operator is one of the registry's: it is pre-selected in the
 *   list, with the reason.
 * - It is not, but some are close: those are offered as close matches, next
 *   to creating ICANN's operator on the spot.
 * - ICANN does not list the name, the list was never fetched or the lookup
 *   failed: the plain list, as before there was reference data.
 *
 * Whatever is proposed, the full list stays, and nothing is chosen until the
 * administrator clicks. The list does not wait for ICANN's answer: a proposal
 * is added to it when the answer comes, and a lookup that never answers costs
 * only the proposal. What the step says about the registry ("that is your
 * operator", "no operator has that name") it says only of operators it has
 * loaded: none of it when the list failed, and no "create" when the list is
 * incomplete.
 */
export function TLDOperatorStep({
  tldName,
  operators,
  operatorsComplete = true,
  isLoadingOperators,
  operatorsFailed = false,
  onRetryOperators,
  onChosen,
  onLayoutChange,
}: TLDOperatorStepProps) {
  const lookupable = isReferenceLookupName(tldName);
  const { data, isLoading: isLoadingReference } = useTLDReference(tldName, lookupable);

  // Null whenever the reference has nothing to propose, whatever the reason.
  const icannOperator =
    (data && data.name === tldName && data.icannGtlds ? data.gtldContract?.registryOperator?.trim() : '') || null;

  const match = icannOperator ? operators.find((o) => sameOperatorName(o.Name, icannOperator)) : undefined;
  const closeMatches = icannOperator && !match ? rankByOperatorName(icannOperator, operators, (o) => o.Name) : [];
  const canCreate = !!icannOperator && !match && operatorsComplete && !validateOperatorName(icannOperator);

  // What the list shows: the administrator's own pick, else the operator ICANN names.
  const [picked, setPicked] = useState<string | null>(null);
  const selectedRyId = picked ?? match?.RyID ?? '';

  const [creating, setCreating] = useState(false);
  const [ryid, setRyid] = useState('');
  const [email, setEmail] = useState('');
  const [ryidError, setRyidError] = useState<string | null>(null);
  const [emailError, setEmailError] = useState<string | null>(null);
  const [createError, setCreateError] = useState<string | null>(null);
  const { mutate: createOperator, isPending: isCreating } = useCreateRegistryOperator();

  const proposal = isLoadingOperators
    ? 'loading'
    : operatorsFailed
      ? 'failed'
      : match
        ? 'match'
        : icannOperator
          ? 'no-match'
          : isLoadingReference
            ? 'asking'
            : 'none';
  useEffect(() => {
    onLayoutChange?.();
  }, [onLayoutChange, proposal, creating, ryidError, emailError, createError]);

  const choose = (op: RegistryOperator) => onChosen({ ryid: op.RyID, name: op.Name });

  const handleNext = () => {
    const op = operators.find((o) => o.RyID === selectedRyId);
    if (op) choose(op);
  };

  const startCreating = () => {
    if (!icannOperator) return;
    setRyid(generateRyId(icannOperator));
    setEmail('');
    setRyidError(null);
    setEmailError(null);
    setCreateError(null);
    setCreating(true);
  };

  const handleCreate = () => {
    if (!icannOperator || isCreating) return;
    const badRyid = validateRyId(ryid);
    const badEmail = validateOperatorEmail(email);
    setRyidError(badRyid);
    setEmailError(badEmail);
    if (badRyid || badEmail) return;

    setCreateError(null);
    createOperator(
      { RyID: ryid, Name: icannOperator, Email: email.trim() },
      {
        onSuccess: () => onChosen({ ryid, name: icannOperator }),
        onError: (error: Error & { response?: { data?: { error?: string } } }) => {
          setCreateError(error.response?.data?.error || error.message || 'Failed to create registry operator');
        },
      },
    );
  };

  if (isLoadingOperators) {
    return (
      <div className="flex items-center gap-2 text-xs text-muted-foreground animate-in fade-in duration-200">
        <Loader2 className="h-3.5 w-3.5 animate-spin text-primary" />
        Loading your operators…
      </div>
    );
  }

  if (operatorsFailed) {
    return (
      <div className="animate-in fade-in duration-200 space-y-2">
        <div className="flex gap-2 items-start rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs text-destructive">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0 mt-0.5" />
          <p>Your registry operators could not be loaded, so there is nothing to pick from yet.</p>
        </div>
        {onRetryOperators && (
          <Button size="sm" variant="outline" onClick={onRetryOperators} className="gap-1.5">
            <RotateCcw className="h-3.5 w-3.5" />
            Try again
          </Button>
        )}
      </div>
    );
  }

  return (
    <div className="animate-in fade-in slide-in-from-bottom-2 duration-300 space-y-3">
      {!icannOperator && isLoadingReference && (
        <p className="flex items-center gap-2 text-[11px] text-muted-foreground">
          <Loader2 className="h-3 w-3 animate-spin text-primary" />
          Checking who ICANN names as the operator of .{tldName}. You can pick one meanwhile.
        </p>
      )}
      {icannOperator && (
        <div className="rounded-lg border border-border/60 bg-muted/30 p-3 space-y-2.5">
          <p className="flex gap-2 items-start text-xs text-foreground/80">
            <BookOpen className="h-3.5 w-3.5 text-primary shrink-0 mt-0.5" />
            <span>
              ICANN names <span className="font-medium text-foreground">{icannOperator}</span> as the operator of{' '}
              <span className="font-mono">.{tldName}</span>
              {match ? (
                <>
                  ; that is your operator{' '}
                  <span className="font-medium text-foreground">
                    <span className="font-mono">{match.RyID}</span> — {match.Name}
                  </span>
                  . Continue with it, or pick another.
                </>
              ) : (
                <>
                  .{' '}
                  {operatorsComplete
                    ? 'No operator in this registry has that name.'
                    : `None of the first ${operators.length} operators in this registry has that name; there are more than could be loaded.`}
                </>
              )}
            </span>
          </p>

          {!match && !creating && (
            <div className="space-y-1.5">
              {closeMatches.map((op) => (
                <Button
                  key={op.RyID}
                  variant="outline"
                  size="sm"
                  onClick={() => choose(op)}
                  className="h-auto min-h-8 w-full justify-between gap-2 py-1.5 text-left whitespace-normal"
                >
                  <span className="flex min-w-0 items-start gap-1.5">
                    <Building2 className="h-3.5 w-3.5 shrink-0 mt-0.5" />
                    <span className="min-w-0">
                      Use <span className="font-mono">{op.RyID}</span> — {op.Name}
                    </span>
                  </span>
                  <Badge variant="outline" className="shrink-0 text-[10px]">close match</Badge>
                </Button>
              ))}
              {canCreate && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={startCreating}
                  className="h-auto min-h-8 w-full justify-start gap-1.5 py-1.5 text-left whitespace-normal"
                >
                  <Plus className="h-3.5 w-3.5 shrink-0" />
                  <span className="min-w-0">Create {icannOperator} as a new operator</span>
                </Button>
              )}
            </div>
          )}

          {creating && (
            <form
              className="space-y-2.5"
              noValidate
              onSubmit={(e) => { e.preventDefault(); handleCreate(); }}
            >
              <p className="text-xs text-foreground/80">
                New operator <span className="font-medium text-foreground">{icannOperator}</span>, named as ICANN writes it.
              </p>
              <div className="space-y-1">
                <Label htmlFor="tld-new-operator-ryid" className="text-xs">RyID</Label>
                <Input
                  id="tld-new-operator-ryid"
                  value={ryid}
                  onChange={(e) => { setRyid(e.target.value); setRyidError(null); }}
                  disabled={isCreating}
                  aria-invalid={!!ryidError}
                  className="h-8 font-mono text-xs"
                />
                {ryidError ? (
                  <p className="text-xs text-destructive">{ryidError}</p>
                ) : (
                  <p className="text-[11px] text-muted-foreground">3–16 ASCII characters. Proposed from the name; edit to override.</p>
                )}
              </div>
              <div className="space-y-1">
                <Label htmlFor="tld-new-operator-email" className="text-xs">Contact email</Label>
                <Input
                  id="tld-new-operator-email"
                  type="email"
                  value={email}
                  onChange={(e) => { setEmail(e.target.value); setEmailError(null); }}
                  disabled={isCreating}
                  aria-invalid={!!emailError}
                  placeholder="contact@example.com"
                  autoFocus
                  className="h-8 text-xs"
                />
                {emailError && <p className="text-xs text-destructive">{emailError}</p>}
                <RootContactSuggestions
                  tld={tldName}
                  disabled={isCreating}
                  onPickEmail={(picked) => { setEmail(picked); setEmailError(null); }}
                />
              </div>
              {createError && (
                <div className="rounded-md border border-destructive/30 bg-destructive/5 px-2.5 py-1.5 text-xs text-destructive">
                  {createError}
                </div>
              )}
              <div className="flex gap-2">
                <Button type="submit" size="sm" disabled={isCreating} className="gap-1.5">
                  {isCreating ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Plus className="h-3.5 w-3.5" />}
                  Create operator and continue
                </Button>
                <Button type="button" size="sm" variant="ghost" disabled={isCreating} onClick={() => setCreating(false)}>
                  Cancel
                </Button>
              </div>
            </form>
          )}
        </div>
      )}

      {!creating && (
        <div className="space-y-1.5">
          {icannOperator && !match && (
            <p className="text-[11px] text-muted-foreground">Or pick one of your operators:</p>
          )}
          <div className="flex gap-2">
            <Select value={selectedRyId} onValueChange={setPicked}>
              <SelectTrigger className="flex-1 min-w-0" aria-label="Registry operator">
                <SelectValue placeholder="Select operator" />
              </SelectTrigger>
              <SelectContent>
                {operators.length === 0 ? (
                  <SelectItem value="none" disabled>No operators found</SelectItem>
                ) : (
                  operators.map((op) => (
                    <SelectItem key={op.RyID} value={op.RyID}>
                      {op.RyID} — {op.Name}
                    </SelectItem>
                  ))
                )}
              </SelectContent>
            </Select>
            <Button size="icon" onClick={handleNext} disabled={!selectedRyId} aria-label="Next step">
              <ArrowRight className="h-4 w-4" />
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
