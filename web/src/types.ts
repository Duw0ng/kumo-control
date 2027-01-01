export interface Server {
  id: string;
  name: string;
  host: string;
  port: number;
  username: string;
  fingerprint: string;
  control: boolean;
  terminal: boolean;
  monitor: boolean;
  backup: boolean;
  level?: Level; // of this account
  createdAt: string;
}
export interface Asset {
  id: string;
  kind: 'domain' | 'server' | 'other';
  name: string;
  provider: string;
  cost: number;
  currency: string;
  months: number;
  renewsOn: string;
  auto: boolean;
  notice: number;
  serverId: string;
  url: string;
  note: string;
  checkedAt: string | null;
}
export type Level = 'view' | 'operate' | 'manage';
export interface Me {
  id: string;
  name: string;
  role: 'admin' | 'user';
  owner: boolean;
  mustChange: boolean;
  totp: boolean;
  recovery: number;
}
export interface User {
  id: string;
  name: string;
  admin: boolean;
  disabled: boolean;
  mustChange: boolean;
  totp: boolean;
  grants: Record<string, Level> | null;
  lastLogin: string | null;
}
export interface Session {
  id: string;
  ip: string;
  agent: string;
  remember: boolean;
  current: boolean;
  seenAt: string;
}
export interface Registration {
  name: string;
  host: string;
  port: number;
  username: string;
  fingerprint: string;
  privateKey: string;
  control: boolean;
}
export interface Usage {
  used: number;
  total: number;
}
export interface Metrics {
  hostname: string;
  os: string;
  cpu: number | null;
  cores: number;
  memory: Usage | null;
  disk: Usage | null;
  uptime: number | null;
  temperature?: number | null;
  network?: { received: number; sent: number } | null; // bytes per second
  sampledAt: string;
}
export interface Container {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  ports: string[];
  portBindings?: PortRange[];
  stopTimeout?: number | null;
  kind?: Kind;
  engine?: 'postgres' | 'mysql';
  protected?: boolean;
  project?: string;
  service?: string;
}
export type Kind = 'database' | 'game' | 'proxy';
export interface Mount {
  type: string;
  name?: string;
  source: string;
  destination: string;
  readOnly: boolean;
  anonymous: boolean;
}
export interface ContainerDetails {
  name: string;
  image: string;
  kind?: Kind;
  protected: boolean;
  createdAt: string;
  status: string;
  health?: string;
  restartPolicy: string;
  stopTimeout: number | null;
  privileged: boolean;
  dockerSocket: boolean;
  mounts: Mount[];
  networks: { name: string; ip?: string }[];
  project?: string;
  service?: string;
  composeFiles: string[];
  composeDirectory?: string;
}
export interface Snapshot {
  metrics: Metrics;
  dockerAvailable: boolean;
  dockerVersion?: string;
  dockerError?: string;
  dockerErrorCode?: string;
  containers: Container[];
}
export interface Audit {
  id: number;
  at: string;
  actor: string;
  sourceIp?: string;
  action: string;
  serverId: string;
  target: string;
  result: string;
}
export type Action = 'start' | 'stop' | 'restart' | 'pause' | 'unpause';
export interface History {
  interval: number;
  points: {
    at: string;
    cpu: number | null;
    cpuMax: number | null;
    memory: number | null;
    total?: number;
    disk?: number;
    diskTotal?: number;
    temperature?: number;
    received?: number;
    sent?: number;
  }[];
  containers: string[];
}
export interface Alert {
  id: number;
  serverId?: string;
  checkId?: string;
  kind: string;
  target?: string;
  value?: string;
  openedAt: string;
  closedAt: string | null;
}
export interface WebCheck {
  id: string;
  url: string;
  checkedAt: string | null;
  ok: boolean;
  status?: number;
  millis?: number;
  error?: string;
  certExpires: string | null;
}
export interface FileEntry {
  name: string;
  type: 'file' | 'dir' | 'link' | 'other';
  size: number;
  mode: string;
  changedAt: string;
  target?: string;
  folder?: boolean;
  sensitive?: boolean;
}
export interface FileList {
  path: string;
  entries: FileEntry[];
  truncated: boolean;
}
export interface FileText {
  path: string;
  text: string;
  revision: string;
  size: number;
}
export type ProjectAction = 'start' | 'stop' | 'restart';
export interface ProjectPlan {
  project: string;
  action: ProjectAction;
  steps: {
    id: string;
    name: string;
    service: string;
    state: string;
    kind?: Kind;
    protected: boolean;
    stopTimeout: number | null;
    waitHealthy: boolean;
  }[];
  skipped: { name: string; state: string; reason: string }[];
}
export interface Inventory {
  images: { id: string; tags: string[]; size: number; createdAt: string; usedBy: string[] }[];
  volumes: {
    name: string;
    driver: string;
    project?: string;
    anonymous: boolean;
    createdAt?: string;
    usedBy: string[];
  }[];
  networks: {
    id: string;
    name: string;
    driver: string;
    internal: boolean;
    builtIn: boolean;
    project?: string;
    usedBy: string[];
  }[];
}
export type JobStatus =
  'pending' | 'queued' | 'running' | 'verifying' | 'succeeded' | 'failed' | 'unknown';
export interface Job {
  id: string;
  serverId: string;
  containerId: string;
  containerName?: string;
  defaultTimeoutAcknowledged?: boolean;
  errorCode?: string;
  errorMessage?: string;
  action:
    | Action
    | 'apply'
    | 'pull'
    | 'rebuild'
    | 'update'
    | 'release'
    | 'down'
    | 'clone'
    | 'move'
    | 'home';
  auto?: boolean;
  actor?: string;
  status: JobStatus;
  detail?: string;
  observedState?: string;
  batch?: string;
  project?: string;
  step?: number;
  steps?: number;
  createdAt: string;
  updatedAt: string;
}

export interface ContainerState {
  name: string;
  image: string;
  kind?: Kind;
  protected: boolean;
  stopTimeout: number | null;
  status: string;
  running: boolean;
  paused: boolean;
  restarting: boolean;
  startedAt: string;
}
export interface PortRange {
  protocol: string;
  privateStart: number;
  privateEnd: number;
  publicStart: number;
  publicEnd: number;
  addresses: string[];
  allInterfaces: boolean;
}
export interface Backup {
  id: string;
  serverId: string;
  serverName: string;
  container: string;
  engine: 'postgres' | 'mysql' | 'redis' | 'files';
  offsite?: boolean;
  paths?: string[];
  scheduled: boolean;
  status: 'running' | 'ok' | 'failed';
  error?: string;
  size: number;
  dumpSize: number;
  startedAt: string;
  finishedAt: string | null;
  tested?: {
    at: string;
    error?: string;
    databases?: number;
    tables?: number;
    keys?: number;
    files?: number;
  };
}
export interface Destination {
  kind: 'folder' | 's3';
  folder?: string;
  endpoint?: string;
  region?: string;
  bucket?: string;
  prefix?: string;
  accessKey?: string;
  secretKey?: string; // never comes back
}
export type ServiceAction = 'start' | 'stop' | 'restart' | 'enable' | 'disable';
export interface ServiceDetail {
  name: string;
  description: string;
  state: string;
  detail: string;
  result?: string;
  boot: string;
  log: string[];
  core: boolean; // cannot be stopped from Kumo
  fixed: boolean; // nor restarted
  done: boolean;
  slow?: boolean;
}
export interface BackupList {
  testing: string; // copy being tested
  autoTests: boolean;
  destination: Destination | null;
  sending: { backup?: string; sent: number; error?: string };
  available: boolean;
  folder: string;
  backups: Backup[];
  plans: BackupPlan[];
  restore: {
    backup: string;
    status: 'running' | 'ok' | 'failed';
    aside: string;
    error?: string;
    bytes: number;
  } | null;
}
export interface BackupPlan {
  serverId: string;
  container: string;
  keep: number;
  nextAt: string;
  files: boolean;
  paths?: string[];
}
export interface Folder {
  path: string;
  source: string;
  size: number; // -1: unknown
}
// null means that the server could not tell.
export interface SystemInfo {
  services: { name: string; state: string; detail: string; description: string }[] | null;
  ports:
    | {
        protocol: string;
        port: number;
        scope: 'all' | 'local' | 'specific';
        addresses: string[];
        process?: string;
      }[]
    | null;
  processes:
    | { pid: number; user: string; cpu: number; memory: number; seconds: number; name: string }[]
    | null;
  updates: {
    total: number;
    security: number;
    packages: { name: string; from: string; to: string; security: boolean }[];
    checkedAt: string | null;
    rebootRequired: boolean;
  } | null;
}
export interface ComposePlan {
  project: string;
  source: { dir: string; files: string[]; envFiles: string[] };
  changes: {
    name: string;
    service?: string;
    change: 'create' | 'recreate' | 'start' | 'same' | 'orphan';
    state?: string;
    protected: boolean;
    stopTimeout: number | null;
  }[];
  warnings: string[];
  problem?: string;
  revision: string;
  risks: { service: string; code: string; detail?: string }[] | null;
  reviewed: boolean;
  builds: boolean;
  imported: boolean;
  git: boolean;
  variables: {
    name: string;
    state: 'set' | 'empty' | 'default' | 'missing';
    required: boolean;
    default?: string;
  }[];
  profiles: string[];
  activeProfiles: string[];
}
export interface DatabaseStatus {
  engine: string;
  version: string;
  uptime: number;
  connections: number;
  limit: number;
  memory?: number;
  persistent: boolean;
  databases: { name: string; size?: number; owner?: string; keys?: number }[];
  users: { name: string; host?: string; admin: boolean; login: boolean }[];
}
export interface ResourceChange {
  kind: 'image' | 'volume' | 'network' | 'container';
  action: 'create' | 'remove' | 'connect' | 'disconnect';
  id?: string;
  name?: string;
  container?: string;
  internal?: boolean;
}
export interface GitCommit {
  id: string;
  subject: string;
  at?: string;
}
export interface GitStatus {
  url: string;
  branch: string;
  head: GitCommit;
  latest: string;
  branches: string[];
  edited: string[];
  log: GitCommit[];
  problem?: string;
  private: boolean;
  copyOf?: string;
  copies: { name: string; head: GitCommit }[];
  deployments: {
    id: string;
    from: string;
    to: string;
    subject: string;
    auto: boolean;
    result: string;
    detail: string;
    at: string;
  }[];
  auto: {
    checkedAt: string | null;
    failed?: string;
    error?: string;
    failures: number;
    hooked: boolean;
  } | null;
}
export interface ProjectCopy {
  name: string;
  file: string;
  ports: { service: string; from: number; to: number }[];
}
export interface FirewallRule {
  port: string;
  proto: string;
  from: string;
  action: string;
  v6: boolean;
  text: string;
  fixed: boolean;
  comment: string;
}
export interface LinuxKey {
  type: string;
  comment: string;
  fingerprint: string;
  kumo: boolean;
}
export interface LinuxUser {
  name: string;
  uid: number;
  home: string;
  admin: boolean;
  docker: boolean;
  locked: boolean;
  current: boolean;
  keys: LinuxKey[];
}
export interface LinuxChange {
  action: 'create' | 'delete' | 'lock' | 'unlock' | 'key' | 'unkey';
  name: string;
  key?: string;
  admin?: boolean;
}
export interface NewDatabase {
  database?: string;
  user: string;
  password: string;
}
export interface SiteCertificate {
  host: string;
  issuer?: string;
  expires?: string;
  error?: string;
}
export interface TaskRun {
  at: number;
  seconds: number;
  code: number;
}
export interface Task {
  id: string;
  name: string;
  schedule: string;
  command: string;
  paused: boolean;
  next?: string;
  since?: number;
  runs: TaskRun[];
}
export interface Tasks {
  user: string;
  zone: string;
  now: string;
  active: boolean;
  tasks: Task[];
  others: { schedule: string; command: string; user?: string; where: string; next?: string }[];
  timers: { name: string; next?: number; last?: number }[];
}
export interface TaskChange {
  id: string;
  action: 'save' | 'pause' | 'resume' | 'run' | 'delete';
  name?: string;
  schedule?: string;
  command?: string;
}
export interface MoveNote {
  code: string;
  detail?: string;
}
export interface MovePlan {
  project: string;
  folder: string;
  services: string[];
  running: string[];
  volumes: string[];
  ports: string[];
  bytes: number;
  free: number;
  problems: MoveNote[];
  notes: MoveNote[];
}
export interface Home {
  server: string;
  name: string;
  mode: 'private' | 'domain';
  host?: string;
  port: number;
  version: string;
  at: string;
  away: boolean;
}
export interface UpdateStatus {
  version: string;
  method: 'desktop' | 'server' | 'manual';
  signed: boolean;
  repository: string;
  mode: 'off' | 'notify';
  checkedAt: string | null;
  error: string;
  phase: '' | 'download' | 'install';
  done: number;
  total: number;
  last: { from: string; to: string; ok: boolean; code?: string; at: string } | null;
  trial: boolean;
  available: {
    version: string;
    fingerprint: string;
    at: string;
    notes?: string;
    page: string;
    size: number;
  } | null;
}
export interface HomeStatus {
  available: boolean;
  version: string;
  home: Home | null;
  address?: string;
  copy: string | null;
  homeCopy: string | null;
  copyError: string;
  moving: boolean;
}
export interface HomePlan {
  arch: string;
  installed: Home | null;
  port: number;
  free: number;
  memory: number;
  proxy: boolean;
  problems: MoveNote[];
  notes: MoveNote[];
}
export interface CloudRule {
  id?: string; // made by Kumo
  port: string;
  proto: string;
  from: string;
  v6: boolean;
}
export interface Cloud {
  provider: string; // empty: no account
  rules: CloudRule[];
}
export interface Firewall {
  canEnable: boolean;
  kind: string;
  default: string;
  saved: boolean;
  ssh: number;
  rules: FirewallRule[];
}
export interface ComposeVersion {
  id: string;
  at: string;
  current: boolean;
  changed: string[];
}
export interface VersionFile {
  path: string;
  hidden: boolean;
  then: string;
  now: string;
}
export interface GeneratedFile {
  name: string;
  text: string;
}
export interface Imported {
  name: string;
  dir: string;
  kind: string;
  compose: string[];
  git?: string;
  branch?: string;
  commit?: string;
  env: string[];
  propose: GeneratedFile[];
  notes: string[];
}

export interface UploadList {
  total: number;
  files: string[];
}
// A new version of a project, received but not applied.
export interface Upload {
  id: string;
  same: number;
  added: UploadList;
  changed: UploadList;
  removed: UploadList;
  kept: UploadList;
  edited: UploadList;
}
export interface UploadedVersion {
  id: string;
  at: string;
  name: string;
}
