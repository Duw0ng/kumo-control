import assert from 'node:assert/strict';
import { test } from 'node:test';
import { auditCsv, filterAudit } from './audit.ts';

const list = [
  {
    id: 2,
    at: '2026-12-31T10:00:00Z',
    actor: 'kumo',
    action: 'project.update',
    serverId: 's',
    target: '=1+1',
    result: 'ok',
  },
  {
    id: 1,
    at: '2026-12-30T10:00:00Z',
    actor: 'admin',
    action: 'container.stop',
    serverId: 's',
    target: 'a"b',
    result: 'failed',
  },
];
const name = () => 'VM';

test('audit filter needs every word', () => {
  assert.deepEqual(
    filterAudit(list, 'vm FAILED', name).map((a) => a.id),
    [1],
  );
  assert.equal(filterAudit(list, 'kumo stop', name).length, 0);
  assert.equal(filterAudit(list, ' ', name).length, 2);
});
test('audit csv is safe to open in a spreadsheet', () => {
  const [head, one, two] = auditCsv(list, name).split('\r\n');
  assert.ok(head.startsWith('"at","actor"'));
  assert.ok(one.includes(`"'=1+1"`));
  assert.ok(two.includes('"a""b"'));
});
