/**
 * What the search box sends. The API takes 2 to 64 characters, or one digit
 * alone as an IANA ID, and drops a leading dot itself. The same rule is kept
 * here only so the page does not ask for what would be refused; the API
 * remains the one that decides.
 */

export const SEARCH_MAX_LENGTH = 64;

/** The text as it is sent: trimmed, nothing else changed. */
export function searchText(typed: string): string {
  return typed.trim();
}

export function isSearchable(typed: string): boolean {
  const text = searchText(typed);
  if (text.length > SEARCH_MAX_LENGTH) return false;
  const bare = text.replace(/^\./, '');
  return bare.length >= 2 || /^\d$/.test(bare);
}

/**
 * Searches offered under the box. They are the pilot case of ADR 0029 (one
 * application, one of its peers, one registrar by IANA ID), written here
 * because the API has no route that lists what is covered.
 */
export const SEARCH_EXAMPLES = ['accounting', 'accountants', '472'] as const;
