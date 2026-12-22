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

/** Words that mark a recorded body as one that may hold a credential: the list posthog-js scrubs by default. */
const BODY_DENY_LIST = [
  'password',
  'secret',
  'passwd',
  'api_key',
  'apikey',
  'auth',
  'credentials',
  'mysql_pwd',
  'privatekey',
  'private_key',
  'token',
];

const REDACTED = '[redacted]';

function scrubbedBody<T>(body: T): T | string {
  if (typeof body !== 'string') return body;
  return BODY_DENY_LIST.some((word) => body.includes(word)) ? REDACTED : body;
}

/** The parts of a network request session replay may record. */
interface RecordedRequest {
  name?: string;
  requestBody?: unknown;
  responseBody?: unknown;
}

/**
 * What session replay may keep of a network request.
 *
 * posthog-js scrubs recorded bodies itself only while no mask function is
 * set; setting one replaces that scrubbing, so this function does both jobs.
 * A request to the Explore API loses its query and both bodies (the answer to
 * a search says what was searched for). Any other request keeps its address,
 * and a body that may hold a credential is redacted as posthog-js would.
 */
export function maskRecordedRequest<T extends RecordedRequest>(request: T): T {
  if (typeof request.name === 'string' && request.name.includes(`${EXPLORE_API_PREFIX}/`)) {
    request.name = withoutExploreQuery(request.name);
    request.requestBody = undefined;
    request.responseBody = undefined;
    return request;
  }
  request.requestBody = scrubbedBody(request.requestBody);
  request.responseBody = scrubbedBody(request.responseBody);
  return request;
}
