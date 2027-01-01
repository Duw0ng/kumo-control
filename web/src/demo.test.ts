import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createDemo, applyDemoAction, demoControl, removeDemo, addDemo, demoLogs } from './demo.ts';
test('actions stay in isolated demo state', () => {
  const a = createDemo(),
    id = a.servers[0].id,
    c = a.snapshots[id].containers[0];
  const b = applyDemoAction(a, id, c.id, 'stop');
  assert.equal(b.snapshots[id].containers[0].state, 'exited');
  assert.equal(a.snapshots[id].containers[0].state, 'running');
  assert.equal(createDemo().snapshots[id].containers[0].state, 'running');
  assert.equal(b.audits[0].action, 'container.stop');
  assert.match(demoLogs(c), /DEMO/);
});
test('demo enforces permission; actions and unlink work', () => {
  let a = createDemo(),
    id = a.servers[1].id,
    c = a.snapshots[id].containers[0];
  assert.throws(() => applyDemoAction(a, id, c.id, 'restart'));
  a = demoControl(a, id, true);
  a = applyDemoAction(a, id, c.id, 'restart');
  assert.equal(a.snapshots[id].containers[0].state, 'running');
  a = removeDemo(a, id);
  assert.equal(a.servers.length, 1);
  assert.equal(addDemo(a).servers.length, 2);
});
test('restarting container can be stopped and paused container resumed, with jobs', () => {
  let a = createDemo(),
    id = a.servers[0].id;
  const restarting = a.snapshots[id].containers.find((x) => x.state === 'restarting')!;
  const paused = a.snapshots[id].containers.find((x) => x.state === 'paused')!;
  a = applyDemoAction(a, id, restarting.id, 'stop');
  assert.equal(a.snapshots[id].containers.find((c) => c.id === restarting.id)?.state, 'exited');
  a = applyDemoAction(a, id, paused.id, 'unpause');
  assert.equal(a.snapshots[id].containers.find((c) => c.id === paused.id)?.state, 'running');
  assert.equal(a.jobs[0].action, 'unpause');
  assert.equal(a.jobs[0].status, 'succeeded');
  assert.throws(() => applyDemoAction(a, id, paused.id, 'unpause'));
});
