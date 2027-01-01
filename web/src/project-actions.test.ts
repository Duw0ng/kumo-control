import { test } from 'node:test';
import assert from 'node:assert/strict';
import { groupJobs, jobActive, mergeJobs } from './job-state.ts';
import { createDemo, demoInventory, demoPlan } from './demo.ts';
import { summarize } from './inventory.ts';
import type { Job, JobStatus } from './types.ts';

const at = new Date().toISOString();
const job = (id: string, status: JobStatus, batch?: string, step?: number): Job => ({
  id,
  serverId: 's',
  containerId: 'c',
  action: 'stop',
  status,
  batch,
  step,
  createdAt: at,
  updatedAt: at,
});
test('steps of a project stay together and in order', () => {
  const list = [job('b3', 'pending', 'b', 3), job('b2', 'running', 'b', 2), job('x', 'succeeded')];
  const merged = mergeJobs([], [...list, job('b1', 'succeeded', 'b', 1)]);
  const units = groupJobs(merged);
  assert.deepEqual(
    units.map((u) => u.map((j) => j.id)),
    [['b1', 'b2', 'b3'], ['x']],
  );
  assert.equal(jobActive(job('p', 'pending')), true);
});
test('finished work is limited but active work never hides', () => {
  const list = [...Array(9)].map((_, i) => job('f' + i, 'succeeded'));
  assert.equal(groupJobs([...list, job('a', 'running')], 3).length, 4);
});
test('demo plan offers only possible steps and inventory adds up', () => {
  const demo = createDemo();
  const [id, snap] = Object.entries(demo.snapshots).find(([, s]) =>
    s.containers.some((c) => c.project),
  )!;
  const project = snap.containers.find((c) => c.project)!.project!;
  const plan = demoPlan(demo, id, project, 'stop');
  assert.ok(plan.steps.every((s) => s.state === 'running'));
  const data = demoInventory();
  const sum = summarize(data, { demo_postgres: 7, unknown: 99 });
  assert.equal(sum.volumeBytes, 7);
  assert.equal(sum.unusedImageBytes, data.images[1].size);
});
