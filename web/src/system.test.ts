import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ago, publishedBy } from './system.ts';

test('a listening port is matched to the container that publishes it', () => {
  const range = {
    protocol: 'tcp',
    privateStart: 80,
    privateEnd: 82,
    publicStart: 8080,
    publicEnd: 8082,
    addresses: [],
    allInterfaces: true,
  };
  const inner = { ...range, publicStart: 0, publicEnd: 0 };
  const list = [
    { name: 'inner', portBindings: [inner] },
    { name: 'web', portBindings: [range] },
  ];
  assert.equal(publishedBy(list, 'tcp', 8081), 'web');
  assert.equal(publishedBy(list, 'udp', 8081), '');
  assert.equal(publishedBy(list, 'tcp', 80), '');
});

test('age', () => {
  assert.deepEqual([59, 7200, 200000].map(ago), ['0 min', '2 h', '2 d']);
});
