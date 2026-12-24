import axios from 'axios';
import { getApiUrl, getApiToken } from '@/lib/env';

// baseURL and the fallback token are resolved per request, not at module load:
// this module is imported before window.__ENV exists on the client.
export const apiClient = axios.create({
  headers: {
    'Content-Type': 'application/json',
  },
});

let dynamicToken: string | null = null;

/**
 * Sets the authentication token to be used for all subsequent API requests.
 * This is used to dynamically update the token when it's refreshed by Auth0.
 */
export const setAuthToken = (token: string | null) => {
  dynamicToken = token;
};

/**
 * Resolves the bearer token for a request.
 * Priority: 1. Dynamically set token, 2. localStorage, 3. Environment variable.
 *
 * Exported so non-axios callers (SSE via fetch) authenticate identically.
 */
export const resolveAuthToken = (): string =>
  dynamicToken || (typeof window !== 'undefined' ? localStorage.getItem('auth_token') : null) || getApiToken();

// Request interceptor for auth
apiClient.interceptors.request.use(
  (config) => {
    config.baseURL = getApiUrl();

    const token = resolveAuthToken();
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  },
  (error) => Promise.reject(error)
);

/**
 * One line describing a failed request: method, URL, status and the API's own
 * message when it sent one.
 *
 * It is a string, and logged as a warning, on purpose. The Next.js dev overlay
 * raises every console.error as an issue and prints an object argument as
 * `{}`, so an object logged as an error interrupted the page for each failed
 * request and said nothing about it. Response headers are left out: nothing
 * here needs them.
 */
export const describeApiError = (error: unknown): string => {
  const err = (error ?? {}) as {
    message?: string;
    config?: { method?: string; url?: string };
    request?: unknown;
    response?: { status?: number; statusText?: string; data?: unknown };
  };
  const request = [err.config?.method?.toUpperCase(), err.config?.url].filter(Boolean).join(' ');
  const prefix = request ? `API ${request}` : 'API request';

  if (err.response) {
    const data = err.response.data as { error?: unknown; message?: unknown } | undefined;
    const detail = [data?.message, data?.error].find((v) => typeof v === 'string' && v !== '');
    const status = [err.response.status, err.response.statusText].filter(Boolean).join(' ');
    return `${prefix} failed: ${status || 'error response'}${detail ? ` (${detail})` : ''}`;
  }
  if (err.request) {
    return `${prefix} failed: no response received from server`;
  }
  return `${prefix} failed: ${err.message || 'request could not be sent'}`;
};

// Response interceptor for errors. It only reports: the caller still gets the
// rejection and decides what to show. A 401 is handled by ProtectedRoute.
apiClient.interceptors.response.use(
  (response) => response,
  (error) => {
    console.warn(describeApiError(error));
    return Promise.reject(error);
  }
);
