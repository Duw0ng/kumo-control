import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  composeFor,
  parseDockerRun,
  projectName,
  words,
  deployKeyPage,
  gitAddress,
} from './docker-run.ts';

test('docker run becomes a Compose file', () => {
  const s = parseDockerRun(
    `docker run -d --name=wiki -p 127.0.0.1:8080:80 -p8443:443 \\\n -v datos:/var/lib/x -v "/srv/mi carpeta:/m" -e 'CLAVE=a$b "c"' --network red --gpus all --restart always ghcr.io/a/b:2 serve --port=80`,
  );
  assert.deepEqual(s.ports, ['127.0.0.1:8080:80', '8443:443']);
  assert.deepEqual(s.command, ['serve', '--port=80']);
  assert.deepEqual(s.ignored, ['--gpus all']);
  const y = composeFor(s);
  assert.match(y, /image: "ghcr\.io\/a\/b:2"/);
  assert.match(y, /- "CLAVE=a\$\$b \\"c\\""/);
  assert.match(y, /\nvolumes:\n {2}datos:\n/);
  assert.doesNotMatch(y, /\n {2}\/srv/);
  assert.match(y, /networks:\n {2}red:\n {4}external: true/);
});

test('text that is not a docker run command is refused', () => {
  for (const bad of ['rm -rf /', 'docker ps', 'docker run', 'docker run -p', 'docker run "x'])
    assert.throws(() => parseDockerRun(bad), undefined, bad);
  assert.deepEqual(words(`a "" 'b c'`), ['a', '', 'b c']);
});

test('project names', () => {
  assert.equal(projectName('https://github.com/Docker/Getting-Started.git/'), 'getting-started');
  assert.equal(projectName('ghcr.io/a/My.App:1.2'), 'my-app');
  assert.equal(projectName('Mi Proyecto.tar.gz'), 'mi-proyecto');
});

test('repository addresses', () => {
  for (const ok of ['https://github.com/a/b', 'git@github.com:a/b.git', 'ssh://git@h:22/a'])
    assert.ok(gitAddress(ok), ok);
  for (const bad of ['http://h/a', 'github.com/a/b', 'git@h', '']) assert.ok(!gitAddress(bad), bad);
  assert.equal(deployKeyPage('git@github.com:a/b.git'), 'https://github.com/a/b/settings/keys/new');
  assert.equal(
    deployKeyPage('https://gitlab.com/g/sub/app'),
    'https://gitlab.com/g/sub/app/-/settings/repository',
  );
  assert.equal(deployKeyPage('git@example.com:a/b'), '');
});
