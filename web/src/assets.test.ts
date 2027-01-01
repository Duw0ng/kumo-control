import assert from 'node:assert/strict';
import { test } from 'node:test';
import { daysLeft, monthly } from './assets.ts';

test('days are counted by calendar', () => {
  const now = new Date(2026, 11, 31, 23, 50);
  assert.equal(daysLeft('2027-01-01', now), 1);
  assert.equal(daysLeft('2026-12-31T10:00:00Z', now), 0);
  assert.equal(daysLeft('2026-12-01', now), -30);
  assert.equal(daysLeft('', now), null);
});
test('monthly cost by currency', () => {
  assert.deepEqual(
    monthly([
      { cost: 12, currency: 'USD', months: 12 },
      { cost: 5, currency: 'USD', months: 1 },
      { cost: 9, currency: 'EUR', months: 3 },
      { cost: 100, currency: 'EUR', months: 0 },
    ]),
    [
      ['EUR', 3],
      ['USD', 6],
    ],
  );
});
