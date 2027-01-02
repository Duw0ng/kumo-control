import { test } from 'node:test';
import assert from 'node:assert/strict';
import { closeReason, parseTerminalHash, terminalTabHash, terminalUrl } from './terminal.ts';

test('terminal URL follows the page protocol', () => {
  assert.equal(
    terminalUrl('a/b', 80, 24, undefined, 'http://localhost:8080'),
    'ws://localhost:8080/api/v1/servers/a%2Fb/terminal?cols=80&rows=24',
  );
  assert.match(terminalUrl('s', 1, 2, 'abc', 'https://kumo.example'), /^wss:.*container=abc$/);
});
test('close reasons are translated and never raw', () => {
  assert.equal(closeReason('idle_timeout', 'es'), 'Se cerró tras 30 minutos sin escribir.');
  assert.equal(closeReason('something_new', 'en'), 'Connection lost.');
  assert.equal(closeReason('something_new', 'ja'), '接続が切れました。');
});
test('terminal tab address round-trips and rejects anything else', () => {
  const id = 'a'.repeat(64);
  assert.deepEqual(parseTerminalHash(terminalTabHash('s/1', id)), { server: 's/1', container: id });
  assert.deepEqual(parseTerminalHash(terminalTabHash('s')), { server: 's', container: undefined });
  for (const bad of ['', '#terminal/', '#terminal/s/short', '#terminal/%', '#other/s'])
    assert.equal(parseTerminalHash(bad), null);
});
