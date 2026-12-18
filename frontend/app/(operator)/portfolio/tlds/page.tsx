import { Suspense } from 'react';
import { TLDsDirectory } from '@/components/portfolio/TLDsDirectory';

export default function TLDsDirectoryPage() {
  // The filter is read from the address, which is only known in the browser.
  return (
    <Suspense fallback={null}>
      <TLDsDirectory />
    </Suspense>
  );
}
