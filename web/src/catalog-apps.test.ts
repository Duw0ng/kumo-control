import assert from 'node:assert/strict';
import { test } from 'node:test';
import { apps, findApps, groups, inLanguage, render, secret, validParam } from './catalog-apps.ts';

test('every application is complete and safe by default', () => {
  assert.equal(new Set(apps.map((a) => a.id)).size, apps.length);
  for (const app of apps) {
    assert.match(app.id, /^[a-z0-9][a-z0-9_-]{0,62}$/);
    const values = Object.fromEntries((app.params || []).map((p) => [p.id, p.value]));
    for (const p of app.params || []) assert.ok(validParam(p, p.value), app.id + ' ' + p.id);
    const { compose, env } = render(app, app.port!.value, false, values);
    assert.match(
      compose,
      new RegExp(`"127\\.0\\.0\\.1:${app.port!.value}:${app.port!.inside}(/udp)?"`),
    );
    assert.ok(!/privileged|docker\.sock|network_mode|cap_add/.test(compose), app.id);
    assert.ok(!compose.includes('{port}'), app.id);
    // Every variable has a value or a default, and no password is written in the file.
    for (const [, name, fallback] of compose.matchAll(/(?<!\$)\$\{(\w+)(:-[^}]*)?\}/g))
      assert.ok(fallback !== undefined || env.includes(name + '='), app.id + ' ' + name);
    for (const s of app.secrets || [])
      assert.match(env, new RegExp('^' + s + '=[A-Za-z0-9]{32}$', 'm'));
    for (const t of [app.about, app.first]) assert.ok(t[0] && t[1] && t[0] !== t[1], app.id);
  }
});
test('parameters cannot add lines or other settings', () => {
  for (const app of apps)
    for (const p of app.params || [])
      for (const bad of ['a\nB=1', '$(id)', '"x"', 'a b;c']) assert.ok(!validParam(p, bad), p.id);
});
test('generated passwords do not repeat', () => {
  const made = Array.from({ length: 200 }, () => secret());
  assert.equal(new Set(made).size, 200);
});
test('two applications do not propose the same port', () => {
  assert.equal(new Set(apps.map((a) => a.port!.value)).size, apps.length);
});
test('applications are found by name, use and group', () => {
  for (const [id] of groups) assert.ok(findApps('', id).length, id);
  assert.ok(findApps('musica', '').some((a) => a.id === 'navidrome'));
  assert.ok(findApps('base datos', 'data').some((a) => a.id === 'postgres'));
  assert.equal(findApps('nothing like this', '').length, 0);
});

test('every text of the catalogue exists in Japanese', () => {
  const texts = [
    ...groups.map((g) => g[1]),
    ...apps.flatMap((a) => [
      a.about,
      a.first,
      ...(a.params || []).map((p) => p.label),
      ...(a.accept ? [a.accept.text] : []),
    ]),
  ];
  for (const text of texts) assert.ok(/[ぁ-んァ-ヶ一-龠]/.test(inLanguage(text, 'ja')), text[0]);
  assert.ok(findApps('音楽', '').some((a) => a.id === 'navidrome'));
});
