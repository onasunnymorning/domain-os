import { Suspense } from 'react';
import { ExploreComparison } from '@/components/explore/ExploreComparison';

export default function ExploreComparisonPage() {
  // The selection and the month are read from the address, which is only
  // known in the browser.
  return (
    <Suspense fallback={null}>
      <ExploreComparison />
    </Suspense>
  );
}
