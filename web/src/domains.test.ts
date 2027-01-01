import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  bySite,
  fullName,
  isPrivate,
  lineDiff,
  nameState,
  shortName,
  targets,
  type DnsRecord,
} from './domains.ts';

const record = (type: string, name: string, content: string) =>
  ({ id: name, type, name, content }) as DnsRecord;

test('names are completed the way people write them', () => {
  assert.equal(fullName('app', 'example.com'), 'app.example.com');
  assert.equal(fullName('App.example.com', 'example.com'), 'app.example.com');
  assert.equal(fullName('@', 'example.com'), 'example.com');
  assert.equal(fullName('mañana', 'example.com'), 'xn--maana-pta.example.com');
  assert.equal(fullName('app.example.org', ''), 'app.example.org');
  for (const bad of ['a b', 'a/b', '-a', 'a_b', '*', 'a:80'])
    assert.equal(fullName(bad, 'example.com'), '', bad);
  assert.equal(fullName('localhost', ''), '');
  assert.equal(shortName('example.com', 'example.com'), '@');
  assert.ok(isPrivate('192.168.1.4') && isPrivate('172.20.0.1') && isPrivate('::1'));
  assert.ok(!isPrivate('172.40.0.1') && !isPrivate('8.8.8.8') && !isPrivate('100.128.0.1'));
  assert.equal(shortName('a.b.example.com', 'example.com'), 'a.b');
});

test('a name is only created when nothing answers for it', () => {
  const ip = '192.0.2.1';
  const list = [
    record('A', 'example.com', ip),
    record('CNAME', 'www.example.com', 'example.com'),
    record('CNAME', 'blog.example.com', 'hosting.example.net'),
    record('A', 'two.example.com', ip),
    record('A', 'two.example.com', '192.0.2.9'),
    record('A', '*.dev.example.com', ip),
    record('TXT', 'x.dev.example.com', 'v'),
    record('CNAME', 'loop.example.com', 'loop.example.com'),
  ];
  const state = (name: string) => nameState(list, name + '.example.com', ip).state;
  assert.equal(nameState(list, 'example.com', ip).state, 'ready');
  assert.equal(state('www'), 'ready');
  assert.equal(state('blog'), 'elsewhere');
  assert.equal(state('two'), 'elsewhere');
  assert.equal(state('loop'), 'elsewhere');
  assert.equal(state('new'), 'missing');
  assert.equal(state('a.dev'), 'wildcard');
  assert.equal(state('x.dev'), 'missing');
});

test('only TCP ports of running containers are offered', () => {
  const port = (protocol: string, privateStart: number, privateEnd: number, publicStart = 0) => ({
    protocol,
    privateStart,
    privateEnd,
    publicStart,
    publicEnd: publicStart ? publicStart + privateEnd - privateStart : 0,
    addresses: [],
    allInterfaces: false,
  });
  const c = (name: string, state: string, portBindings: ReturnType<typeof port>[]) => ({
    id: name,
    name,
    state,
    image: '',
    status: '',
    ports: [],
    portBindings,
  });
  const list = targets([
    c('web', 'running', [port('tcp', 80, 81, 8080), port('udp', 53, 53, 53), port('tcp', 9, 9)]),
    c('off', 'exited', [port('tcp', 80, 80, 80)]),
  ]);
  assert.deepEqual(
    list.map((t) => t.container + t.port + '>' + t.open),
    ['web80>8080', 'web81>8081', 'web9>'],
  );
});

test('the comparison shows changes with little context', () => {
  const a = ['1', '2', '3', '4', '5', '6', '7'].join('\n') + '\n';
  const lines = lineDiff(a, a.replace('6', 'six'));
  assert.deepEqual(
    lines.map((l) => l.kind + l.text),
    [' 4', ' 5', '-6', '+six', ' 7'],
  );
  assert.equal(lineDiff(a, a).length, 0);
});

test('each site goes under its own domain', () => {
  const sites = [
    'b.example.com',
    'example.com',
    'x.sub.example.com',
    'notexample.com',
    'a.example.org',
  ].map((host) => ({ host }));
  const g = bySite(['example.com', 'sub.example.com', 'example.org'], sites);
  const names = (z: string) => (g.get(z) || []).map((s) => s.host).join(' ');
  assert.equal(names('example.com'), 'b.example.com example.com');
  assert.equal(names('sub.example.com'), 'x.sub.example.com');
  assert.equal(names('example.org'), 'a.example.org');
  assert.equal(names(''), 'notexample.com');
});
