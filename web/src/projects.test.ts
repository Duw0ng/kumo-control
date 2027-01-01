import { test } from 'node:test';
import assert from 'node:assert/strict';
import { adviceFor, groupByProject, inBatches, needsAttention } from './projects.ts';
import { createDemo, demoDetails } from './demo.ts';
import type { Container, ContainerDetails } from './types.ts';

const c = (name: string, project?: string) => ({ name, project }) as Container;

test('groups Compose projects and keeps standalone containers last', () => {
  const groups = groupByProject([c('solo'), c('b1', 'b'), c('a1', 'a'), c('b2', 'b')]);
  assert.deepEqual(
    groups.map((g) => [g.project, g.containers.map((x) => x.name)]),
    [
      ['a', ['a1']],
      ['b', ['b1', 'b2']],
      ['', ['solo']],
    ],
  );
});
test('advice reflects configuration only', () => {
  const base: ContainerDetails = {
    name: 'x',
    image: 'x',
    protected: false,
    createdAt: '',
    status: 'running',
    restartPolicy: 'always',
    stopTimeout: 60,
    privileged: false,
    dockerSocket: false,
    mounts: [{ type: 'bind', source: '/a', destination: '/a', readOnly: false, anonymous: false }],
    networks: [],
    composeFiles: [],
  };
  const ids = (d: ContainerDetails) => adviceFor(d).map((a) => a.id);
  assert.deepEqual(adviceFor(base), []);
  assert.deepEqual(ids({ ...base, stopTimeout: null }), ['noStopTimeout']);
  const readOnly = base.mounts.map((m) => ({ ...m, readOnly: true }));
  assert.deepEqual(adviceFor({ ...base, stopTimeout: null, mounts: readOnly }), []);
  assert.deepEqual(ids({ ...base, mounts: [], restartPolicy: 'no' }), ['noRestart', 'noMounts']);
});
test('demo details are simulated for every container', () => {
  const demo = createDemo();
  for (const item of demo.snapshots['demo-1'].containers)
    assert.equal(demoDetails(item).name, item.name);
});
test('advice tone depends on the kind of container', () => {
  const details = demoDetails(createDemo().snapshots['demo-1'].containers[0]);
  const none = { ...details, stopTimeout: null, restartPolicy: 'always' };
  const stop = (kind?: ContainerDetails['kind']) =>
    adviceFor({ ...none, kind }).find((a) => a.id.startsWith('noStop'));
  assert.deepEqual(stop('database'), { id: 'noStopDatabase', level: 'high' });
  assert.deepEqual(stop('game'), { id: 'noStopGame', level: 'high' });
  assert.deepEqual(stop('proxy'), { id: 'noStopProxy', level: 'low' });
  assert.equal(needsAttention(adviceFor({ ...none, kind: 'proxy' })), false);
  assert.equal(needsAttention(adviceFor({ ...none, kind: 'database' })), true);
  const levels = adviceFor({ ...none, mounts: [], dockerSocket: true, restartPolicy: 'no' });
  assert.deepEqual(
    levels.map((a) => a.level),
    ['high', 'normal', 'low', 'low'],
  );
});
test('batches run every item within the limit', async () => {
  let active = 0,
    peak = 0;
  const seen: number[] = [];
  await inBatches([1, 2, 3, 4, 5], 2, async (n) => {
    peak = Math.max(peak, ++active);
    await new Promise((r) => setTimeout(r, 1));
    active--;
    seen.push(n);
  });
  assert.deepEqual([seen.sort(), peak], [[1, 2, 3, 4, 5], 2]);
});
