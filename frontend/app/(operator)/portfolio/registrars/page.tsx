import { Suspense } from 'react';
import { RegistrarsDirectory } from '@/components/portfolio/RegistrarsDirectory';

export default function RegistrarsDirectoryPage() {
  // The filter is read from the address, which is only known in the browser.
  return (
    <Suspense fallback={null}>
      <RegistrarsDirectory />
    </Suspense>
  );
}
