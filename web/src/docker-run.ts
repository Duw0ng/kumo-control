export interface ServiceSpec {
  image: string;
  name?: string;
  ports: string[];
  volumes: string[];
  env: string[];
  restart?: string;
  network?: string;
  user?: string;
  command: string[];
  privileged?: boolean;
  ignored: string[]; // options that were left out
}

// Splits a command as a shell would, without running or expanding anything.
export function words(text: string): string[] {
  const out: string[] = [];
  let word = '';
  let open = false;
  let quote = '';
  const s = text.replace(/\\\r?\n|\^\r?\n|`\r?\n/g, ' ');
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (quote) {
      if (c === quote) quote = '';
      else if (c === '\\' && quote === '"' && '"\\$`'.includes(s[i + 1] || ' ')) word += s[++i];
      else word += c;
    } else if (c === '"' || c === "'") {
      quote = c;
      open = true;
    } else if (c === '\\' && i + 1 < s.length) {
      word += s[++i];
      open = true;
    } else if (/\s/.test(c)) {
      if (open || word) out.push(word);
      word = '';
      open = false;
    } else word += c;
  }
  if (quote) throw new Error('quote');
  if (open || word) out.push(word);
  return out;
}

const withValue: Record<string, keyof ServiceSpec | ''> = {
  '-p': 'ports',
  '--publish': 'ports',
  '-v': 'volumes',
  '--volume': 'volumes',
  '-e': 'env',
  '--env': 'env',
  '--name': 'name',
  '--restart': 'restart',
  '--network': 'network',
  '--net': 'network',
  '-u': 'user',
  '--user': 'user',
};
const alone = [
  '-d',
  '-i',
  '-t',
  '--detach',
  '--interactive',
  '--tty',
  '--rm',
  '--init',
  '--privileged',
  '--read-only',
  '-P',
  '--publish-all',
];

export function parseDockerRun(text: string): ServiceSpec {
  const list = words(text.trim());
  if (list[0] === 'sudo') list.shift();
  if (list.shift() !== 'docker') throw new Error('command');
  if (list[0] === 'container') list.shift();
  if (!['run', 'create'].includes(list.shift() || '')) throw new Error('command');
  const spec: ServiceSpec = {
    image: '',
    ports: [],
    volumes: [],
    env: [],
    command: [],
    ignored: [],
  };
  while (list.length) {
    let option = list.shift()!;
    if (!option.startsWith('-')) {
      spec.image = option;
      spec.command = list.splice(0);
      break;
    }
    let value: string | undefined;
    const equal = option.indexOf('=');
    if (option.startsWith('--') && equal > 0) {
      value = option.slice(equal + 1);
      option = option.slice(0, equal);
    } else if (/^-[pveu].+/.test(option)) {
      value = option.slice(2);
      option = option.slice(0, 2);
    }
    if (alone.includes(option) || /^-[dit]+$/.test(option)) {
      if (option === '--privileged') spec.privileged = value !== 'false';
      else if (['--init', '--read-only', '-P', '--publish-all'].includes(option))
        spec.ignored.push(option);
      continue;
    }
    value ??= list.shift();
    if (value === undefined) throw new Error('command');
    const key = withValue[option];
    if (!key) spec.ignored.push(option + ' ' + value);
    else if (key === 'ports' || key === 'volumes' || key === 'env') spec[key].push(value);
    else (spec as unknown as Record<string, string>)[key] = value;
  }
  if (!spec.image) throw new Error('image');
  return spec;
}

const q = (s: string) => JSON.stringify(s);

// $ starts a variable in Compose files, so values taken literally double it.
export function composeFor(spec: ServiceSpec, service = 'app'): string {
  const fixed = (s: string) => q(s.replaceAll('$', '$$$$'));
  const lines = ['services:', '  ' + service + ':', '    image: ' + fixed(spec.image)];
  if (spec.name) lines.push('    container_name: ' + fixed(spec.name));
  lines.push('    restart: ' + q(spec.restart || 'unless-stopped'));
  if (spec.privileged) lines.push('    privileged: true');
  if (spec.user) lines.push('    user: ' + fixed(spec.user));
  const shared = ['host', 'none', 'bridge'].includes(spec.network || '');
  if (spec.network && shared) lines.push('    network_mode: ' + spec.network);
  const block = (name: string, list: string[]) => {
    if (list.length) lines.push('    ' + name + ':', ...list.map((x) => '      - ' + fixed(x)));
  };
  block('ports', spec.ports);
  block('environment', spec.env);
  block('volumes', spec.volumes);
  block('command', spec.command);
  if (spec.network && !shared) lines.push('    networks: [' + q(spec.network) + ']');
  const named = [
    ...new Set(
      spec.volumes
        .filter((v) => v.includes(':'))
        .map((v) => v.split(':')[0])
        .filter((v) => /^[A-Za-z0-9][\w.-]*$/.test(v) && v.length > 1),
    ),
  ];
  if (named.length) lines.push('volumes:', ...named.map((v) => '  ' + v + ':'));
  if (spec.network && !shared)
    lines.push('networks:', '  ' + spec.network + ':', '    external: true');
  return lines.join('\n') + '\n';
}

export function projectName(source: string): string {
  const base = source
    .trim()
    .replace(/[?#].*$/, '')
    .replace(/\/+$/, '')
    .split(/[/\\]/)
    .pop()!
    .replace(/\.(git|zip|tar|tgz|tar\.gz|gz)$/i, '')
    .replace(/\.tar$/i, '')
    .replace(/[:@].*$/, '');
  return base
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/^[^a-z0-9]+|-+$/g, '')
    .slice(0, 63);
}

// Where the repository's site lets its owner add a deploy key.
export function deployKeyPage(address: string): string {
  const m =
    /^(?:https:\/\/|git@|ssh:\/\/git@)(github\.com|gitlab\.com)[/:]([\w.~/-]+?)(?:\.git)?\/?$/.exec(
      address.trim(),
    );
  if (!m) return '';
  return (
    'https://' +
    m[1] +
    '/' +
    m[2] +
    (m[1] === 'github.com' ? '/settings/keys/new' : '/-/settings/repository')
  );
}
export const gitAddress = (s: string) =>
  /^https:\/\/\S+$|^git@[\w.-]+:\S+$|^ssh:\/\/\S+$/.test(s.trim());
