'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';

/**
 * A directory's filter, kept in the address so a filtered list can be pinned,
 * shared and returned to. `keys` names the parameters; `q` among them is the
 * search text.
 *
 * What is typed into the search is held here and copied to the address, never
 * read back from it while the field has focus: the address changes a moment
 * after each keystroke, and a field fed from it would lose the letters typed
 * meanwhile. The address still wins when it changes from elsewhere (Reset, a
 * pin, the back button). Put `searchRef` on the element around the field.
 */
export function useAddressFilter<K extends string>(keys: readonly K[]) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();

  const fromAddress = useMemo(() => {
    const f = {} as Record<K, string>;
    for (const key of keys) f[key] = params.get(key) ?? '';
    return f;
    // `keys` is a constant list at every call site.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [params]);

  const query = useCallback(
    (f: Record<K, string>) => {
      const next = new URLSearchParams();
      for (const key of keys) if (f[key]) next.set(key, f[key]);
      const text = next.toString();
      return text ? `?${text}` : '';
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    []
  );

  const addressQ = (fromAddress as Record<string, string>).q ?? '';
  const [typed, setTyped] = useState(addressQ);
  const searchRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!searchRef.current?.contains(document.activeElement)) setTyped(addressQ);
  }, [addressQ]);

  const filter = useMemo(
    () => ('q' in fromAddress ? { ...fromAddress, q: typed } : fromAddress),
    [fromAddress, typed]
  );

  const setFilter = useCallback(
    (change: Partial<Record<K, string>>) => {
      if ('q' in change) setTyped((change as Record<string, string>).q ?? '');
      router.replace(`${pathname}${query({ ...filter, ...change })}`, { scroll: false });
    },
    [router, pathname, query, filter]
  );

  const reset = useCallback(() => {
    setTyped('');
    router.replace(pathname, { scroll: false });
  }, [router, pathname]);

  return {
    filter,
    setFilter,
    reset,
    isFiltered: keys.some((key) => Boolean(filter[key])),
    /** The address of the list as filtered now, for a pin. */
    href: `${pathname}${query(filter)}`,
    searchRef,
  };
}
