import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, expiresSession, formatApiError, describeCode, messages } from './api-errors.ts';
import { ja } from './api-errors-ja.ts';
import { api, onSessionExpired } from './api.ts';

test('Spanish error messages and Docker diagnostic', () => {
  assert.match(formatApiError(new ApiError(502, 'ssh_unreachable', 'raw'), 'es'), /puerto SSH/);
  assert.match(formatApiError(new ApiError(429, 'login_rate_limited', '', 4), 'es'), /4 s/);
  assert.match(
    describeCode('docker_conflict', 'es', 'Docker rejected request (HTTP 409): fixture conflict'),
    /fixture conflict/,
  );
  assert.ok(!expiresSession('/login', 401));
  assert.ok(!expiresSession('/session', 401));
  assert.ok(expiresSession('/servers', 401));
});
test('Japanese has every error message', () => {
  assert.deepEqual(Object.keys(ja).sort(), Object.keys(messages).sort());
  assert.match(formatApiError(new ApiError(429, 'login_rate_limited', '', 4), 'ja'), /4 秒後/);
  assert.equal(describeCode('something_new', 'ja'), ja.internal_error);
});
test('session restoration and single expiry signal across concurrent requests', async () => {
  const original = globalThis.fetch;
  let signals = 0,
    alive = true;
  const off = onSessionExpired(() => signals++);
  globalThis.fetch = async (input) => {
    const url = String(input);
    if (url.endsWith('/session') && alive)
      return new Response(JSON.stringify({ role: 'admin' }), { status: 200 });
    if (url.endsWith('/logout')) return new Response(JSON.stringify({ ok: true }), { status: 200 });
    return new Response(
      JSON.stringify({ code: 'session_expired', error: 'Authentication required' }),
      { status: 401 },
    );
  };
  try {
    assert.equal((await api.session()).role, 'admin');
    alive = false;
    await assert.rejects(api.session(), ApiError);
    assert.equal(signals, 0);
    await Promise.allSettled([api.servers(), api.jobs()]);
    assert.equal(signals, 1);
    await api.logout();
  } finally {
    off();
    globalThis.fetch = original;
  }
});
