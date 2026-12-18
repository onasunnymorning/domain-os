import { Suspense } from 'react';
import { PortfolioOverview } from '@/components/portfolio/PortfolioOverview';

export default function PortfolioOverviewPage() {
  // The view reads its TLD, period and comparison from the address, which is
  // only known in the browser; the boundary lets the rest of the shell render
  // first.
  return (
    <Suspense fallback={null}>
      <PortfolioOverview />
    </Suspense>
  );
}
