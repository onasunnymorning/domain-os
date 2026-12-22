import { EXPLORE_API_PREFIX } from '@/lib/api/explore';

/**
 * The address of a request to the Explore API without its query string, and
 * any other address unchanged.
 *
 * A search reaches that API as `q`, and what a visitor searched for is never
 * logged or stored (ADR 0029). Anything in the frontend that records the
 * addresses of network requests passes them through here first;
 * instrumentation-client.ts does so for session replay.
 */
export function withoutExploreQuery(address: string): string {
  return address.includes(`${EXPLORE_API_PREFIX}/`) ? address.split('?')[0].split('#')[0] : address;
}
