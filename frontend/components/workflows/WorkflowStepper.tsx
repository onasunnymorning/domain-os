'use client';

import { CheckCircle2, Circle, Loader2, XCircle } from 'lucide-react';
import { cn } from '@/lib/utils';
import type { WorkflowStep, WorkflowStatus } from '@/lib/stores/useWorkflowStore';

interface WorkflowStepperProps {
  steps: WorkflowStep[];
  currentStep?: string;
  completedSteps?: string[];
  failedStep?: string;
  status: WorkflowStatus;
}

type StepState = 'completed' | 'current' | 'pending' | 'failed';

function getStepState(
  stepKey: string,
  currentStep: string | undefined,
  completedSteps: string[] | undefined,
  failedStep: string | undefined,
  status: WorkflowStatus
): StepState {
  // If the overall workflow is completed, all steps are completed
  if (status === 'COMPLETED') return 'completed';

  // Explicit step-level state from history parsing
  if (failedStep === stepKey) return 'failed';
  if (completedSteps?.includes(stepKey)) return 'completed';
  if (currentStep === stepKey) return 'current';

  return 'pending';
}

const stepIcons: Record<StepState, React.ReactNode> = {
  completed: <CheckCircle2 className="size-4 text-success" />,
  current: <Loader2 className="size-4 animate-spin text-info" />,
  pending: <Circle className="text-muted-foreground/40 size-4" />,
  failed: <XCircle className="size-4 text-destructive" />,
};

const stepTextStyles: Record<StepState, string> = {
  completed: 'text-success',
  current: 'text-info font-medium',
  pending: 'text-muted-foreground',
  failed: 'text-destructive font-medium',
};

export function WorkflowStepper({ steps, currentStep, completedSteps, failedStep, status }: WorkflowStepperProps) {
  if (!steps.length) return null;

  return (
    <div className="flex flex-col gap-0">
      {steps.map((step, index) => {
        const state = getStepState(step.key, currentStep, completedSteps, failedStep, status);
        const isLast = index === steps.length - 1;

        return (
          <div key={step.key} className="flex items-stretch gap-3">
            {/* Icon column with connecting line */}
            <div className="flex flex-col items-center">
              <div className="flex size-6 shrink-0 items-center justify-center">
                {stepIcons[state]}
              </div>
              {!isLast && (
                <div
                  className={cn(
                    'w-px flex-1 min-h-3',
                    state === 'completed'
                      ? 'bg-success/40 dark:bg-success'
                      : 'bg-border'
                  )}
                />
              )}
            </div>

            {/* Label */}
            <div className={cn('pb-3 pt-0.5 text-sm', stepTextStyles[state])}>
              {step.label}
            </div>
          </div>
        );
      })}
    </div>
  );
}

