import { describe, it, expect } from 'vitest';
import { describeApiError } from '../client';

describe('describeApiError', () => {
  it('names the request, the status and the API error', () => {
    expect(
      describeApiError({
        config: { method: 'get', url: '/workflows/wf-1/result' },
        request: {},
        response: { status: 404, statusText: 'Not Found', data: { error: 'workflow not found' } },
      })
    ).toBe('API GET /workflows/wf-1/result failed: 404 Not Found (workflow not found)');
  });

  it('prefers message over error and ignores a non-string body', () => {
    expect(
      describeApiError({
        config: { method: 'post', url: '/tlds' },
        response: { status: 400, statusText: '', data: { message: 'invalid name', error: 'bad' } },
      })
    ).toBe('API POST /tlds failed: 400 (invalid name)');
    expect(
      describeApiError({
        config: { method: 'get', url: '/x' },
        response: { status: 502, statusText: 'Bad Gateway', data: '<html>' },
      })
    ).toBe('API GET /x failed: 502 Bad Gateway');
  });

  it('says when no response came back', () => {
    expect(describeApiError({ config: { method: 'get', url: '/x' }, request: {} })).toBe(
      'API GET /x failed: no response received from server'
    );
  });

  it('falls back to the error message, and survives a non-error', () => {
    expect(describeApiError(new Error('boom'))).toBe('API request failed: boom');
    expect(describeApiError(undefined)).toBe('API request failed: request could not be sent');
  });

  it('never includes response headers', () => {
    const line = describeApiError({
      config: { method: 'get', url: '/x' },
      response: { status: 500, statusText: '', data: {}, headers: { 'set-cookie': 'secret' } },
    });
    expect(line).not.toContain('secret');
  });
});
