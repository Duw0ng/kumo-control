import { test } from 'node:test';
import assert from 'node:assert/strict';
import { canRetry, retryDelay } from './live.ts';
import { filterLines, LogBuffer } from './logs.ts';
import { formatBytes, formatCpu, isHigh, totalUsage } from './usage.ts';
import type { Container } from './types.ts';

const at = (s: number) => '2026-01-01T00:00:0' + s + '.000000000Z';
const texts = (b: LogBuffer) => b.lines.map((l) => l.text);

test('log lines survive arbitrary cuts and lose terminal codes', () => {
  const b = new LogBuffer();
  b.push(at(1) + ' hola');
  assert.deepEqual(b.lines, []);
  b.push(' mundo\n' + at(2) + ' \x1b[31mrojo\x1b[0m\r\nsin hora\n' + at(3) + ' 10%\r90%\n');
  assert.deepEqual(texts(b), ['hola mundo', 'rojo', 'sin hora', '90%']);
  assert.deepEqual([b.lines[0].at, b.lines[2].at], [at(1), '']);
});
test('a restarted source does not repeat lines', () => {
  const b = new LogBuffer();
  b.push(at(1) + ' a\n' + at(2) + ' b\n' + at(3) + ' cut');
  b.restarted();
  b.push(at(1) + ' a\n' + at(2) + ' b\n' + at(3) + ' c\n' + at(3) + ' d\n');
  assert.deepEqual(texts(b), ['a', 'b', 'c', 'd']);
});
test('only the newest lines are kept', () => {
  const b = new LogBuffer(3);
  b.push('1\n2\n3\n4\n5\n');
  assert.deepEqual([texts(b), b.dropped, b.total], [['3', '4', '5'], true, 5]);
  assert.deepEqual(
    filterLines(b.lines, ' 4 ').map((l) => l.id),
    [3],
  );
});
test('usage totals ignore containers without a sample', () => {
  const c = (id: string) => ({ id }) as Container;
  const usage = {
    a: { cpu: 10, memory: 100, limit: 1000 },
    b: { cpu: null, memory: 50, limit: 1000 },
  };
  assert.deepEqual(totalUsage([c('a'), c('b'), c('z')], usage), { cpu: 10, memory: 150, limit: 0 });
  assert.equal(totalUsage([c('z')], usage), null);
  assert.deepEqual([formatCpu(null), formatCpu(0.04), formatCpu(0)], ['…', '<0.1%', '0.0%']);
  assert.deepEqual(
    [formatBytes(5 * 1024 ** 2), formatBytes(1.5 * 1024 ** 3)],
    ['5 MiB', '1.5 GiB'],
  );
  assert.equal(isHigh({ cpu: 1, memory: 95, limit: 100 }), true);
});
test('live views retry network problems but not definite endings', () => {
  assert.equal(canRetry(null), true);
  assert.equal(canRetry({ type: 'closed', reason: 'controller_stopping' }), true);
  assert.equal(canRetry({ type: 'closed', reason: 'session_ended' }), false);
  assert.equal(canRetry({ type: 'error', code: 'ssh_timeout' }), true);
  assert.equal(canRetry({ type: 'error', code: 'ssh_auth_failed' }), false);
  assert.deepEqual([retryDelay(0), retryDelay(3), retryDelay(20)], [2000, 16000, 30000]);
});
