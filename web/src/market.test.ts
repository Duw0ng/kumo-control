import assert from 'node:assert/strict';
import { test } from 'node:test';
import { checkedDomains, checkedPrices, facts } from './catalog-data.ts';
import { copy } from './i18n.ts';
import {
  convert,
  countryName,
  countryOf,
  domainLabel,
  offers,
  providers,
  scenarioCost,
  yearly,
  type Item,
} from './market.ts';

const item = (x: Partial<Item>): Item => ({
  id: '1',
  label: 'x',
  amount: 5,
  renewal: 5,
  every: 'month',
  term: 0,
  currency: 'USD',
  setup: 0,
  quantity: 1,
  ...x,
});
const base = { years: 3, currency: 'USD', growth: 0, tax: 0 };

test('a first price that ends inside a year', () => {
  const cost = yearly(item({ amount: 6, renewal: 12, term: 18 }), base, {})!;
  assert.deepEqual(cost, [72, 108, 144]);
});

test('yearly items, setup, quantity, growth, tax and currency', () => {
  assert.deepEqual(
    yearly(
      item({ every: 'year', amount: 3, renewal: 10, term: 12, setup: 1, quantity: 2 }),
      base,
      {},
    ),
    [8, 20, 20],
  );
  const cost = yearly(
    item({ amount: 100, renewal: 100, currency: 'ARS' }),
    { ...base, years: 2, growth: 50, tax: 21 },
    { ARS: 1000 },
  )!;
  assert.ok(Math.abs(cost[0] - 1.452) < 1e-9 && Math.abs(cost[1] - 2.178) < 1e-9);
});

test('a missing exchange rate is reported, never guessed', () => {
  assert.equal(convert(1, 'XXX', 'USD', {}), null);
  const r = scenarioCost(
    { id: 's', name: 's', items: [item({}), item({ currency: 'XXX' })] },
    base,
    {},
  );
  assert.deepEqual([r.total, r.missing], [180, ['XXX']]);
});

test('the catalogue is consistent', () => {
  const ids = new Set(providers.map((p) => p.id));
  assert.equal(ids.size, providers.length);
  const tags = copy.es as unknown as Record<string, string>;
  for (const p of providers) {
    assert.match(p.country, /^[A-Z]{2}$/, p.id);
    assert.match(p.site, /^[a-z0-9.-]+\.[a-z]+(\/[a-z]*)?$/, p.id);
    assert.ok(p.en && p.es && p.pros.length && p.cons.length, p.id);
    for (const x of [...p.pros, ...p.cons]) assert.ok(tags['mt_' + x], x);
    for (const x of p.services) assert.ok(tags['ms_' + x], x);
  }
  for (const x of [...checkedPrices, ...checkedDomains]) {
    assert.ok(ids.has(x.provider), x.provider);
    assert.match(x.source, /^https:\/\//);
    assert.match(x.at, /^\d{4}-\d\d-\d\d$/);
  }
  for (const f of facts) assert.ok(ids.has(f.about) || /^[A-Z]{2}$/.test(f.about), f.about);
  assert.ok(offers(null).every((o) => !o.live && o.amount >= 0));
});

test('countries and domain names', () => {
  assert.deepEqual(['com.ar', 'uk', 'com', 'xn--p1ai'].map(countryOf), ['AR', 'GB', '', '']);
  assert.equal(countryName('PL', 'es'), 'Polonia');
  assert.equal(domainLabel('https://www.Mi Tienda.com/x'), 'mi-tienda');
  assert.equal(domainLabel('ñandú'), 'xn--and-6ma2c');
  assert.equal(domainLabel(' '), '');
});
