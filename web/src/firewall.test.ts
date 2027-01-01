import assert from 'node:assert/strict';
import { test } from 'node:test';
import { cloudLets, onlyCloud, twin } from './firewall.ts';
import type { CloudRule, FirewallRule } from './types.ts';

const c = (port: string, proto = 'tcp', from = '', id = ''): CloudRule => ({
  port,
  proto,
  from,
  id,
  v6: false,
});
const r = (port: string, proto = 'tcp', from = ''): FirewallRule => ({
  port,
  proto,
  from,
  action: 'allow',
  v6: false,
  text: '',
  fixed: false,
  comment: '',
});

test('a port is reachable only when the provider lets all of it in', () => {
  assert.ok(cloudLets([c('80')], r('80')));
  assert.ok(cloudLets([c('70:90')], r('80')));
  assert.ok(cloudLets([c('', '')], r('80', 'udp')));
  assert.ok(cloudLets([c('80', 'tcp', '1.2.3.4/32')], r('80', 'tcp', '1.2.3.4')));
  assert.ok(!cloudLets([c('80')], r('80', 'udp')));
  assert.ok(!cloudLets([c('80')], r('80:81')));
  assert.ok(!cloudLets([c('80', 'tcp', '10.0.0.0/8')], r('80')));
  assert.ok(!cloudLets([], r('80')));
});

test('only a rule made by Kumo goes with the one of the server', () => {
  assert.equal(twin([c('80'), c('80', 'tcp', '', 'A')], r('80'))?.id, 'A');
  assert.equal(twin([c('80')], r('80')), undefined);
});

test('what is open only in the provider is listed apart', () => {
  const rules = [c('80'), c('443'), c('', 'other')];
  assert.deepEqual(
    onlyCloud(rules, [r('80')]).map((x) => x.port),
    ['443'],
  );
});
