import assert from 'node:assert/strict';
import { test } from 'node:test';
import { clock, describe, firstWhen, fromCron, toCron } from './schedule.ts';

test('what the form writes is read back the same', () => {
  for (const text of [
    '*/5 * * * *',
    '0 * * * *',
    '30 */6 * * *',
    '0 3 * * *',
    '15 22 * * 0',
    '5 4 28 * *',
  ]) {
    const w = fromCron(text);
    assert.notEqual(w.every, 'custom', text);
    assert.equal(toCron(w), text);
  }
});

test('other schedules are kept as they are', () => {
  for (const text of ['*/7 * * * *', '0 3 31 * *', '0 3 1 * 1', '0 9-17 * * 1-5', '0 3 1 6 *'])
    assert.deepEqual([fromCron(text).every, toCron(fromCron(text))], ['custom', text]);
});

test('the time of the server and the one of the reader', () => {
  const at = new Date('2027-01-01T03:00:00Z');
  const said = clock(at, 'Etc/UTC', 'en', 'America/Argentina/Buenos_Aires');
  assert.match(said, /1 Jan 2027, 03:00 \(1 Jan 2027, 00:00 for you\)/);
  assert.doesNotMatch(clock(at, 'Etc/UTC', 'en', 'UTC'), /for you/);
  assert.match(clock(at, 'Nowhere/None', 'en', 'UTC'), /03:00/);
});

test('schedules in words', () => {
  assert.equal(toCron(firstWhen), '0 3 * * *');
  assert.equal(describe('0 3 * * *', 'es'), 'Todos los días a las 03:00');
  assert.equal(describe('0 9 * * 0', 'es'), 'Cada domingo a las 09:00');
  assert.equal(describe('0 9 * * 1', 'en'), 'Every Monday at 09:00');
  assert.equal(describe('0 9-17 * * *', 'es'), '0 9-17 * * *');
  assert.equal(describe('0 9 * * 1', 'ja'), '毎週月曜日 09:00');
  assert.equal(describe('30 */6 * * *', 'ja'), '6 時間ごと (30 分)');
});
