'use client';

import { useEffect, useState } from 'react';
import { Hourglass } from 'lucide-react';
import { DataRefusal } from '@/components/editorial';
import { isExploreApiError } from '@/lib/api/explore';

interface ExploreFailureProps {
  /** What could not be shown: "The search results". */
  what: string;
  error: unknown;
  onRetry: () => void;
}

/**
 * Stands where an answer would be when the Explore API gave none, and says
 * which kind of none it was: asked to wait (429), refused with a reason (a
 * 400, in the API's words), not set up here, or no answer at all. Each reads
 * differently, so a visitor is never left guessing between "nothing matched"
 * and "it did not work".
 */
export function ExploreFailure({ what, error, onRetry }: ExploreFailureProps) {
  if (isExploreApiError(error)) {
    if (error.code === 'rate_limited') {
      return <RateLimited refusal={error} seconds={error.retryAfterSeconds} onRetry={onRetry} />;
    }
    if (error.code === 'not_configured') {
      return <DataRefusal what={what} reason="Explore is not set up for this installation." />;
    }
    if (error.status >= 400 && error.status < 500) {
      // The API's own sentence: it names what was wrong with the request.
      return <DataRefusal what={what} reason={sentence(error.message)} />;
    }
    if (error.code === 'unreachable') {
      return <DataRefusal what={what} reason="The Explore service did not answer." onRetry={onRetry} />;
    }
  }
  return <DataRefusal what={what} reason="The Explore service could not answer this just now." onRetry={onRetry} />;
}

function sentence(text: string): string {
  const s = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(s) ? s : `${s}.`;
}

/**
 * The API's 429: too many requests from this network. It says how long to
 * wait in Retry-After; the wait is counted down and the way to try again
 * opens when it is over. When the browser was not shown the header, the
 * notice says "a moment" and the visitor may try at once.
 */
function RateLimited({ refusal, seconds, onRetry }: { refusal: unknown; seconds?: number; onRetry: () => void }) {
  const [left, setLeft] = useState(seconds ?? 0);

  // Each refusal starts its own wait, also when it names the same number of
  // seconds as the one before it.
  useEffect(() => {
    setLeft(seconds ?? 0);
  }, [refusal, seconds]);

  useEffect(() => {
    if (left <= 0) return;
    const timer = setTimeout(() => setLeft((n) => n - 1), 1000);
    return () => clearTimeout(timer);
  }, [left]);

  return (
    <div role="alert" className="flex max-w-xl items-start gap-3 py-6">
      <Hourglass aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-warning" />
      <div className="flex flex-col gap-1 text-sm">
        <p className="font-semibold text-foreground">Too many requests from your network.</p>
        <p className="text-muted-foreground">
          {left > 0
            ? `Explore limits how often it is asked. Try again in ${left} ${left === 1 ? 'second' : 'seconds'}.`
            : seconds
              ? 'Explore limits how often it is asked. You can try again now.'
              : 'Explore limits how often it is asked. Try again in a moment.'}
        </p>
        <button
          type="button"
          onClick={onRetry}
          disabled={left > 0}
          className="mt-1 self-start rounded-sm text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:text-muted-foreground disabled:no-underline"
        >
          Try again
        </button>
      </div>
    </div>
  );
}
