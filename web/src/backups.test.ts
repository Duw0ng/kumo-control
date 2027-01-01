import assert from 'node:assert/strict';
import { test } from 'node:test';
import { backupFile, folderPath, newest, restoreCommand, suggestedFolders } from './backups.ts';
import type { Backup } from './types.ts';

const b = (x: Partial<Backup>): Backup => ({
  id: '1',
  serverId: 's',
  serverName: 'VM',
  container: 'shop-db',
  engine: 'postgres',
  scheduled: false,
  status: 'ok',
  size: 1,
  dumpSize: 1,
  startedAt: '2026-12-31T23:05:09Z',
  finishedAt: null,
  ...x,
});

test('the restore command names the downloaded file and the same container', () => {
  assert.equal(backupFile(b({})), 'shop-db_2026-12-31_2305.sql.gz');
  assert.match(restoreCommand(b({})), /^gunzip -c shop-db_\S+ \| docker exec -i shop-db sh -c '/);
  assert.match(restoreCommand(b({ engine: 'mysql' })), /-uroot'$/);
});

test('the newest good copy ignores failures and other containers', () => {
  const list = [
    b({ id: 'x', status: 'failed' }),
    b({ id: 'y', container: 'other' }),
    b({ id: 'z' }),
    b({ id: 'old' }),
  ];
  assert.equal(newest(list, 's', 'shop-db')?.id, 'z');
  assert.equal(newest(list, 't', 'shop-db'), undefined);
});

test('folder copies are told apart from the database of the same container', () => {
  const files = b({ id: 'f', engine: 'files' });
  assert.equal(backupFile(files), 'shop-db_2026-12-31_2305.tar.gz');
  assert.equal(newest([files, b({ id: 'q' })], 's', 'shop-db')?.id, 'q');
  assert.equal(newest([files, b({ id: 'q' })], 's', 'shop-db', true)?.id, 'f');
});

test('Crafty starts with its own copies; other programs with everything', () => {
  const all = ['/crafty/backups', '/crafty/servers', '/crafty/app/config'].map((path) => ({
    path,
  }));
  const crafty = 'registry.gitlab.com/crafty-controller/crafty-4:latest';
  assert.deepEqual(suggestedFolders(crafty, all), ['/crafty/backups', '/crafty/app/config']);
  assert.deepEqual(suggestedFolders(crafty, [{ path: '/crafty/servers' }]), ['/crafty/servers']);
  assert.equal(suggestedFolders('minecraft', all).length, 3);
  assert.equal(folderPath(' /data/ '), '/data');
  for (const bad of ['', '/', 'data', '/a/../b', '/proc/1']) assert.equal(folderPath(bad), '', bad);
});

test('Redis is put back through a temporary server that also writes its append-only file', () => {
  const r = b({ engine: 'redis', container: 'cache' });
  assert.equal(backupFile(r), 'cache_2026-12-31_2305.rdb.gz');
  const command = restoreCommand(r);
  assert.match(command, /docker stop cache && .*[\s\S]*docker start cache$/);
  assert.equal(command.split("'").length, 5); // the script itself has no quotes to break it
});
