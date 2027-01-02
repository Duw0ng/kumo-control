import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { VERSION } from './version.ts';
import { copy } from './i18n.ts';
import assert from 'node:assert/strict';
import { canAction, jobActive, mergeJobs, jobForced } from './job-state.ts';
import type { Job } from './types.ts';
const at = new Date().toISOString();
const job: Job = {
  id: 'a',
  serverId: 'one',
  containerId: 'fixture',
  action: 'stop',
  status: 'queued',
  createdAt: at,
  updatedAt: at,
};
test('allowed Docker actions in different states', () => {
  assert.equal(canAction('stop', 'restarting'), true);
  assert.equal(canAction('unpause', 'paused'), true);
  assert.equal(canAction('stop', 'paused'), false);
  assert.equal(canAction('restart', 'restarting'), false);
  assert.equal(canAction('start', 'exited'), true);
});
test('stale poll cannot erase a newly accepted job', () => {
  assert.equal(mergeJobs([job], []).length, 1);
  const finished: Job = { ...job, status: 'succeeded', observedState: 'exited' };
  const result = mergeJobs([job], [finished]);
  assert.equal(result.length, 1);
  assert.equal(jobActive(result[0]), false);
});

test('release number matches package.json', () => {
  const pkg = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));
  assert.equal(VERSION, pkg.version);
});
test('a killed container is never shown as a clean stop', () => {
  const job = { status: 'succeeded', detail: 'stopped_forced' } as Parameters<typeof jobForced>[0];
  assert.equal(jobForced(job), true);
  assert.equal(jobForced({ ...job, detail: 'confirmed' }), false);
});
test('every language defines the same texts', () => {
  const keys = Object.keys(copy.en).sort();
  assert.deepEqual(Object.keys(copy.es).sort(), keys);
  assert.deepEqual(Object.keys(copy.ja).sort(), keys);
  for (const [key, text] of Object.entries(copy.ja)) assert.ok(text.trim(), key);
});
