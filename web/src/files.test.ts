import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  crumbs,
  formatSize,
  fromEditor,
  joinPath,
  lineEnding,
  parentPath,
  toEditor,
  validName,
} from './files.ts';
import { nearest, niceMax, segments } from './chart.ts';

test('paths', () => {
  assert.deepEqual([joinPath('/', 'a'), joinPath('/a', 'b')], ['/a', '/a/b']);
  assert.deepEqual([parentPath('/a/b'), parentPath('/a')], ['/a', '/']);
  assert.deepEqual(
    crumbs('/home/ñ').map((c) => c.path),
    ['/', '/home', '/home/ñ'],
  );
  assert.deepEqual(['a', '', '..', 'a/b', '.env'].map(validName), [
    true,
    false,
    false,
    false,
    true,
  ]);
  assert.deepEqual(
    [formatSize(10), formatSize(2048), formatSize(5 * 1024 ** 3)],
    ['10 B', '2.0 KiB', '5.0 GiB'],
  );
});
test('saving keeps the line endings of the file', () => {
  for (const text of ['a\nb\n', 'a\r\nb\r\n', 'one line', ''])
    assert.equal(fromEditor(toEditor(text), lineEnding(text)), text);
  assert.equal(lineEnding('a\r\nb\n'), 'mixed');
  assert.equal(lineEnding('a\rb'), 'mixed');
});
test('a chart never joins points across missing data', () => {
  const at = (minute: number, value: number | null) => ({ at: minute * 60000, value });
  const lines = segments([at(0, 1), at(1, 2), at(2, null), at(3, 4), at(9, 5), at(10, 6)], 60);
  assert.deepEqual(
    lines.map((l) => l.map((p) => p.value)),
    [[1, 2], [4], [5, 6]],
  );
  assert.equal(nearest([at(0, 1), at(5, 1), at(9, 1)], 6 * 60000), 1);
  assert.deepEqual(
    [niceMax([]), niceMax([3.2]), niceMax([73]), niceMax([300], 2)],
    [1, 4, 80, 512],
  );
});
