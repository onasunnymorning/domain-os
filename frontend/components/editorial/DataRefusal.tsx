import { CircleAlert } from 'lucide-react';

interface DataRefusalProps {
  /** What could not be shown: "The portfolio figures". */
  what: string;
  /** Why, in the API's words when it gave any. */
  reason: string;
  onRetry?: () => void;
}

/**
 * Stands where figures would be when they could not be read: what is
 * missing, why, and a way to try again. Never an empty page — a refusal such
 * as a missing permission has to be readable where the numbers were expected.
 */
export function DataRefusal({ what, reason, onRetry }: DataRefusalProps) {
  return (
    <div role="alert" className="flex max-w-xl items-start gap-3 py-6">
      <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-warning" />
      <div className="flex flex-col gap-1 text-sm">
        <p className="font-semibold text-foreground">{what} could not be shown.</p>
        <p className="text-muted-foreground">{reason}</p>
        {onRetry && (
          <button
            type="button"
            onClick={onRetry}
            className="mt-1 self-start rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            Try again
          </button>
        )}
      </div>
    </div>
  );
}
