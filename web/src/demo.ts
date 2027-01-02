import type {
  Action,
  Audit,
  Container,
  ContainerDetails,
  Job,
  PortRange,
  Server,
  Snapshot,
  Inventory,
  ProjectAction,
  ProjectPlan,
  History,
} from './types.ts';
import type { UsageMap } from './usage.ts';
import { canAction } from './job-state.ts';
export interface DemoState {
  servers: Server[];
  snapshots: Record<string, Snapshot>;
  audits: Audit[];
  jobs: Job[];
}
const gb = 1024 ** 3;
function server(id: string, name: string, host: string, control: boolean): Server {
  return {
    id,
    name,
    host,
    port: 22,
    username: 'demo',
    fingerprint: 'SIMULATED',
    control,
    terminal: false,
    backup: false,
    monitor: false,
    createdAt: new Date().toISOString(),
  };
}
function container(
  n: number,
  name: string,
  image: string,
  state = 'running',
  ports: string[] = [],
): Container {
  const portBindings: PortRange[] = ports.map((label) => {
    const parts = label.split(' → '),
      inside = parts.at(-1)!.split('/'),
      inner = Number(inside[0]),
      outer = parts.length === 2 ? Number(parts[0]) : 0;
    return {
      protocol: inside[1],
      privateStart: inner,
      privateEnd: inner,
      publicStart: outer,
      publicEnd: outer,
      addresses: outer ? ['0.0.0.0', '::'] : [],
      allInterfaces: outer > 0,
    };
  });

  return {
    id: n.toString(16).padStart(64, '0'),
    name,
    image,
    state,
    stopTimeout: name === 'postgres' ? 60 : null,
    kind: name === 'postgres' ? 'database' : name === 'gateway' ? 'proxy' : undefined,
    protected: name === 'postgres',
    project: name === 'watcher' ? undefined : name === 'gateway' ? 'edge' : 'shop',
    service: name === 'watcher' ? undefined : name,
    portBindings,
    status:
      state === 'running'
        ? 'Up 3 days'
        : state === 'paused'
          ? 'Paused'
          : state === 'restarting'
            ? 'Restarting'
            : 'Exited (0)',
    ports,
  };
}
function sample(hostname: string, seed: number): Snapshot {
  return {
    metrics: {
      hostname,
      os: 'Ubuntu 24.04 LTS',
      cpu: 18 + seed * 6,
      cores: 4,
      memory: { used: (2.4 + seed * 0.5) * gb, total: 8 * gb },
      disk: { used: (23 + seed * 9) * gb, total: 80 * gb },
      uptime: 3 * 86400 + seed * 3600,
      sampledAt: new Date().toISOString(),
    },
    dockerAvailable: true,
    dockerVersion: '27.5.1 (demo)',
    containers: [
      container(seed * 10 + 1, 'gateway', 'caddy:2-alpine', 'running', [
        '443 → 443/tcp',
        '80 → 80/tcp',
      ]),
      container(seed * 10 + 2, 'postgres', 'postgres:16-alpine', 'running', ['5432/tcp']),
      container(seed * 10 + 3, 'api', 'example/app:latest', 'running', ['8080/tcp']),
      container(seed * 10 + 4, 'worker', 'example/worker:latest', 'exited'),
      container(seed * 10 + 5, 'queue', 'example/queue:latest', 'paused'),
      container(seed * 10 + 6, 'watcher', 'example/watcher:latest', 'restarting'),
    ],
  };
}
// Simulated configuration; nothing here comes from a real host.
export function demoDetails(c: Container): ContainerDetails {
  const stored = c.name === 'postgres' || c.name === 'gateway';
  return {
    name: c.name,
    image: c.image,
    kind: c.kind,
    protected: !!c.protected,
    createdAt: new Date().toISOString(),
    status: c.state,
    restartPolicy: c.project ? 'unless-stopped' : 'no',
    stopTimeout: c.stopTimeout ?? null,
    privileged: false,
    dockerSocket: c.name === 'watcher',
    mounts: stored
      ? [
          {
            type: 'volume',
            name: c.project + '_data',
            source: '/var/lib/docker/volumes/' + c.project + '_data/_data',
            destination: '/data',
            readOnly: false,
            anonymous: false,
          },
        ]
      : [],
    networks: [{ name: (c.project || 'bridge') + '_default' }],
    project: c.project,
    service: c.service,
    composeFiles: c.project ? ['/srv/' + c.project + '/compose.yaml'] : [],
  };
}
export function createDemo(): DemoState {
  const first = server('demo-1', 'Tokyo edge', '192.0.2.10', true),
    second = server('demo-2', 'Osaka services', '192.0.2.21', false);
  return {
    servers: [first, second],
    snapshots: { [first.id]: sample('tokyo-edge', 1), [second.id]: sample('osaka-services', 2) },
    audits: [],
    jobs: [],
  };
}
function event(s: DemoState, action: string, id: string, target: string): Audit[] {
  return [
    {
      id: Date.now(),
      at: new Date().toISOString(),
      actor: 'demo',
      action,
      serverId: id,
      target,
      result: 'ok',
    },
    ...s.audits,
  ].slice(0, 100);
}
export function applyDemoAction(s: DemoState, id: string, cid: string, action: Action): DemoState {
  const srv = s.servers.find((x) => x.id === id);
  if (!srv?.control) throw new Error('Demo control is disabled');
  const snap = s.snapshots[id];
  const target = snap?.containers.find((c) => c.id === cid);
  if (!target) throw new Error('Unknown container');
  if (!canAction(action, target.state)) throw new Error('Action unavailable in container state');
  const after = action === 'stop' ? 'exited' : action === 'pause' ? 'paused' : 'running';
  const containers = snap.containers.map((c) =>
    c.id === cid
      ? {
          ...c,
          state: after,
          status:
            action === 'stop' ? 'Exited (0)' : action === 'pause' ? 'Up (Paused)' : 'Up just now',
        }
      : c,
  );
  const at = new Date().toISOString();
  const job: Job = {
    id: 'demo-job-' + crypto.randomUUID(),
    serverId: id,
    containerId: cid,
    containerName: target.name,
    action,
    status: 'succeeded',
    detail: 'confirmed',
    observedState: after,
    createdAt: at,
    updatedAt: at,
  };
  return {
    ...s,
    snapshots: { ...s.snapshots, [id]: { ...snap, containers } },
    audits: event(s, 'container.' + action, id, cid),
    jobs: [job, ...s.jobs].slice(0, 100),
  };
}
export function demoPlan(
  s: DemoState,
  id: string,
  project: string,
  action: ProjectAction,
): ProjectPlan {
  const list = s.snapshots[id].containers.filter((c) => c.project === project);
  const able = list.filter((c) => canAction(action, c.state));
  if (action === 'stop') able.reverse();
  return {
    project,
    action,
    steps: able.map((c) => ({
      id: c.id,
      name: c.name,
      service: c.service || c.name,
      state: c.state,
      kind: c.kind,
      protected: !!c.protected,
      stopTimeout: c.stopTimeout ?? null,
      waitHealthy: false,
    })),
    skipped: list
      .filter((c) => !able.includes(c))
      .map((c) => ({ name: c.name, state: c.state, reason: 'state' })),
  };
}
export function demoInventory(): Inventory {
  const mb = 1024 ** 2;
  const at = '2026-01-15T00:00:00Z';
  return {
    images: [
      {
        id: 'sha256:demo1',
        tags: ['postgres:16-alpine'],
        size: 270 * mb,
        createdAt: at,
        usedBy: ['postgres'],
      },
      { id: 'sha256:demo2', tags: [], size: 180 * mb, createdAt: at, usedBy: [] },
    ],
    volumes: [
      {
        name: 'demo_postgres',
        driver: 'local',
        project: 'demo',
        anonymous: false,
        createdAt: at,
        usedBy: ['postgres'],
      },
      { name: 'demo_old', driver: 'local', anonymous: false, createdAt: at, usedBy: [] },
    ],
    networks: [
      {
        id: 'demo-n1',
        name: 'bridge',
        driver: 'bridge',
        internal: false,
        builtIn: true,
        usedBy: [],
      },
      {
        id: 'demo-n2',
        name: 'demo_default',
        driver: 'bridge',
        internal: false,
        builtIn: false,
        project: 'demo',
        usedBy: ['postgres'],
      },
    ],
  };
}
export function demoControl(s: DemoState, id: string, control: boolean): DemoState {
  return {
    ...s,
    servers: s.servers.map((x) => (x.id === id ? { ...x, control } : x)),
    audits: event(s, control ? 'server.control.enable' : 'server.control.disable', id, ''),
  };
}
export function demoProtect(s: DemoState, id: string, cid: string, value: boolean): DemoState {
  const snap = s.snapshots[id];
  return {
    ...s,
    snapshots: {
      ...s.snapshots,
      [id]: {
        ...snap,
        containers: snap.containers.map((c) => (c.id === cid ? { ...c, protected: value } : c)),
      },
    },
    audits: event(s, value ? 'container.protect' : 'container.unprotect', id, cid),
  };
}
export function addDemo(s: DemoState): DemoState {
  const id = 'demo-' + crypto.randomUUID(),
    name = 'Lab ' + (s.servers.length + 1);
  return {
    ...s,
    servers: [...s.servers, server(id, name, '192.0.2.99', false)],
    snapshots: { ...s.snapshots, [id]: sample('lab-node', 3) },
    audits: event(s, 'server.register', id, ''),
  };
}
export function removeDemo(s: DemoState, id: string): DemoState {
  const snapshots = { ...s.snapshots };
  delete snapshots[id];
  return {
    ...s,
    servers: s.servers.filter((x) => x.id !== id),
    snapshots,
    audits: event(s, 'server.unlink', id, ''),
  };
}
// Fixed numbers: an animated demo could be mistaken for a real server.
export function demoUsage(containers: Container[]): UsageMap {
  return Object.fromEntries(
    containers
      .filter((c) => c.state === 'running')
      .map((c) => [
        c.id,
        { cpu: (c.name.length * 7) % 12, memory: c.name.length * 42 * 1024 ** 2, limit: 8 * gb },
      ]),
  );
}
export function demoLogs(c: Container): string {
  return [
    '[DEMO] Simulated container logs — no remote server contacted.',
    `[INFO] ${c.name} initialized (image ${c.image})`,
    '[INFO] Configuration loaded',
    '[INFO] Health check completed',
    `[INFO] State: ${c.state}`,
  ].join('\n');
}

// demoHistory draws an invented day: quiet at night, busier in the afternoon.
export function demoHistory(span: number, container: string, now = Date.now()): History {
  const count = 120;
  const whole = !container;
  const points = Array.from({ length: count }, (_, i) => {
    const at = now - span + (span * (i + 1)) / count;
    const busy = 0.5 + 0.5 * Math.sin(((at / 3600e3 - 10) / 24) * 2 * Math.PI);
    const noise = 0.5 + 0.5 * Math.sin(i * 1.7) * Math.cos(i * 0.61);
    const cpu = (whole ? 9 : 1) + busy * (whole ? 24 : 6) + noise * (whole ? 9 : 3);
    const point = {
      at: new Date(at).toISOString(),
      cpu,
      cpuMax: Math.min(100, cpu * 1.6),
      memory: (whole ? 3.1 : 0.3) * gb + busy * (whole ? 0.9 : 0.08) * gb,
    };
    if (!whole) return point;
    return {
      ...point,
      total: 8 * gb,
      disk: 41 * gb + (2 * gb * i) / count,
      diskTotal: 80 * gb,
      received: (40 + busy * 260 + noise * 90) * 1024,
      sent: (90 + busy * 700 + noise * 200) * 1024,
    };
  });
  return { interval: span / count / 1000, points, containers: ['gateway', 'postgres', 'api'] };
}
