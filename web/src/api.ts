import type {
  Upload,
  UploadedVersion,
  DatabaseStatus,
  Destination,
  Cloud,
  LinuxChange,
  LinuxUser,
  NewDatabase,
  SiteCertificate,
  MovePlan,
  HomePlan,
  HomeStatus,
  UpdateStatus,
  TaskChange,
  Tasks,
  Firewall,
  ProjectCopy,
  ServiceAction,
  ServiceDetail,
  GitStatus,
  Asset,
  Level,
  Me,
  Session,
  User,
  ResourceChange,
  Action,
  Audit,
  ContainerDetails,
  ContainerState,
  Job,
  Registration,
  Server,
  Snapshot,
  Inventory,
  ProjectAction,
  ProjectPlan,
  Alert,
  FileList,
  FileText,
  History,
  WebCheck,
  BackupList,
  SystemInfo,
  ComposePlan,
  Imported,
  ComposeVersion,
  VersionFile,
  Folder,
} from './types';
import type { DnsRecord, DnsZone, ProxyInfo, SiteCheck, SiteResult } from './domains';
import type { MarketData } from './market';
import { ApiError, expiresSession } from './api-errors.ts';

interface UserChange {
  name: string;
  admin: boolean;
  disabled: boolean;
  grants: Record<string, Level>;
}

let sessionGeneration = 0;
const expiryListeners = new Set<() => void>();
export function onSessionExpired(listener: () => void): () => void {
  expiryListeners.add(listener);
  return () => {
    expiryListeners.delete(listener);
  };
}
async function request<T>(
  path: string,
  method = 'GET',
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const generation = sessionGeneration;
  let response: Response;
  try {
    response = await fetch('/api/v1' + path, {
      method,
      credentials: 'same-origin',
      cache: 'no-store',
      signal,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    if (signal?.aborted) throw e;
    throw new ApiError(0, 'network_error', '');
  }
  if (response.ok && response.headers.get('Content-Type') === 'application/octet-stream')
    return (await response.blob()) as T;
  const data = await response.json().catch(() => null);
  if (!response.ok) {
    if (expiresSession(path, response.status) && generation === sessionGeneration) {
      sessionGeneration++;
      for (const listener of expiryListeners) listener();
    }
    const retry = Number(response.headers.get('Retry-After'));
    throw new ApiError(
      response.status,
      data?.code || (response.status === 401 ? 'session_expired' : 'internal_error'),
      data?.error || '',
      retry > 0 ? retry : null,
    );
  }
  return data as T;
}
// fetch cannot report how much was sent, so uploads use the older interface.
function uploadFile(
  id: string,
  path: string,
  file: File,
  replace: boolean,
  onProgress: (ratio: number) => void,
): { done: Promise<void>; cancel: () => void } {
  const x = new XMLHttpRequest();
  const done = new Promise<void>((resolve, reject) => {
    x.upload.onprogress = (e) => e.total && onProgress(e.loaded / e.total);
    x.onabort = () => reject(new ApiError(0, 'upload_cancelled', ''));
    x.onerror = () => reject(new ApiError(0, 'network_error', ''));
    x.onload = () => {
      if (x.status === 200) return resolve();
      let answer: { code?: string; error?: string } = {};
      try {
        answer = JSON.parse(x.responseText);
      } catch {}
      reject(new ApiError(x.status, answer.code || 'internal_error', answer.error || ''));
    };
    x.open(
      'POST',
      '/api/v1/servers/' +
        id +
        '/files/upload?path=' +
        encodeURIComponent(path) +
        (replace ? '&replace=1' : ''),
    );
    x.setRequestHeader('Content-Type', 'application/octet-stream');
    x.send(file);
  });
  return { done, cancel: () => x.abort() };
}
const sendArchive = <T>(path: string, file: File, onProgress: (ratio: number) => void) =>
  new Promise<T>((resolve, reject) => {
    const x = new XMLHttpRequest();
    x.open('PUT', '/api/v1' + path);
    x.setRequestHeader('Content-Type', 'application/octet-stream');
    x.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    x.onerror = () => reject(new ApiError(0, 'network_error', ''));
    x.onload = () => {
      let data;
      try {
        data = JSON.parse(x.responseText || 'null');
      } catch {
        data = null; // a proxy answered
      }
      if (x.status === 200) resolve(data);
      else reject(new ApiError(x.status, data?.code || 'internal_error', data?.error || ''));
    };
    x.send(file);
  });

export const api = {
  session: (signal?: AbortSignal) => request<Me>('/session', 'GET', undefined, signal),
  users: () => request<User[]>('/users'),
  addUser: (u: UserChange, password: string) =>
    request<{ temporary: string }>('/users', 'POST', { ...u, password }),
  updateUser: (id: string, u: UserChange, password: string) =>
    request('/users/' + id, 'PUT', { ...u, password }),
  resetUser: (id: string, what: 'password' | 'totp', password: string) =>
    request<{ temporary?: string }>('/users/' + id + '/reset', 'POST', { what, password }),
  deleteUser: (id: string, password: string) => request('/users/' + id, 'DELETE', { password }),
  changePassword: (password: string, next: string) =>
    request('/account/password', 'POST', { password, new: next }),
  startTotp: (password: string) =>
    request<{ secret: string; address: string }>('/account/totp', 'POST', { password }),
  confirmTotp: (code: string) =>
    request<{ codes: string[] }>('/account/totp/confirm', 'POST', { code }),
  stopTotp: (password: string, code: string) =>
    request('/account/totp', 'DELETE', { password, code }),
  sessions: () => request<Session[]>('/account/sessions'),
  endSession: (id: string) => request('/account/sessions/' + id, 'DELETE', {}),
  login: async (username: string, password: string, code: string, remember: boolean) => {
    const r = await request<Me>('/login', 'POST', { username, password, code, remember });
    sessionGeneration++;
    return r;
  },
  logout: async () => {
    const r = await request('/logout', 'POST', {});
    sessionGeneration++;
    return r;
  },
  servers: () => request<Server[]>('/servers'),
  register: (body: Registration) => request<Server>('/servers', 'POST', body),
  snapshot: (id: string, signal?: AbortSignal) =>
    request<Snapshot>('/servers/' + id + '/snapshot', 'GET', undefined, signal),
  inspect: (id: string, cid: string) =>
    request<ContainerState>('/servers/' + id + '/containers/' + cid + '/inspect'),
  details: (id: string, cid: string) =>
    request<ContainerDetails>('/servers/' + id + '/containers/' + cid + '/details'),
  action: (
    id: string,
    cid: string,
    action: Action,
    defaultTimeoutAcknowledged = false,
    confirmName = '',
  ) =>
    request<Job>('/servers/' + id + '/containers/' + cid + '/action', 'POST', {
      action,
      confirm: true,
      defaultTimeoutAcknowledged,
      confirmName,
    }),
  projectPlan: (id: string, project: string, action: ProjectAction) =>
    request<ProjectPlan>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/plan?action=' + action,
    ),
  projectAction: (
    id: string,
    project: string,
    action: ProjectAction,
    containers: string[],
    defaultTimeoutAcknowledged: boolean,
    confirmName: string,
  ) =>
    request<Job[]>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/action',
      'POST',
      { action, confirm: true, containers, defaultTimeoutAcknowledged, confirmName },
    ),
  cancelBatch: (batch: string) =>
    request('/batches/' + batch + '/cancel', 'POST', { confirm: true }),
  setVariables: (
    id: string,
    project: string,
    file: string,
    values: Record<string, string>,
    profiles: string[] | null,
  ) =>
    request('/servers/' + id + '/projects/' + encodeURIComponent(project) + '/variables', 'PUT', {
      file,
      values,
      profiles,
      confirm: true,
    }),
  databaseStatus: (id: string, cid: string) =>
    request<DatabaseStatus>('/servers/' + id + '/containers/' + cid + '/database'),
  composePlan: (id: string, project: string, file = '') =>
    request<ComposePlan>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/compose',
    ),
  compose: (
    id: string,
    project: string,
    body: {
      action: 'apply' | 'pull' | 'rebuild' | 'update' | 'release' | 'down';
      branch?: string;
      commit?: string;
      from?: string;
      upload?: string;
      back?: string;
      name?: string;
      file?: string;
      revision: string;
      confirmName: string;
      defaultTimeoutAcknowledged: boolean;
    },
  ) =>
    request<Job>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/compose',
      'POST',
      {
        ...body,
        confirm: true,
      },
    ),
  gitStatus: (id: string, project: string) =>
    request<GitStatus>('/servers/' + id + '/projects/' + encodeURIComponent(project) + '/git'),
  gitAuto: (id: string, project: string, enabled: boolean, confirmName: string) =>
    request('/servers/' + id + '/projects/' + encodeURIComponent(project) + '/git/auto', 'PUT', {
      enabled,
      confirmName,
    }),
  gitHook: (id: string, project: string, enabled: boolean) =>
    request<{ path?: string; secret?: string }>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/git/hook',
      'PUT',
      { enabled },
    ),
  copyProject: (id: string, project: string, name: string, branch: string) =>
    request<ProjectCopy>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/copy',
      'POST',
      { name, branch, confirm: true },
    ),
  enableFirewall: (id: string, ports: { port: string; proto: string }[]) =>
    request<Firewall>('/servers/' + id + '/firewall/enable', 'POST', { ports, confirm: true }),
  linuxUsers: (id: string) => request<LinuxUser[]>('/servers/' + id + '/users'),
  changeLinuxUser: (id: string, change: LinuxChange) =>
    request<LinuxUser[]>('/servers/' + id + '/users', 'POST', { ...change, confirm: true }),
  update: () => request<UpdateStatus>('/update'),
  checkUpdate: () => request<UpdateStatus>('/update/check', 'POST', {}),
  setUpdate: (mode: string) => request<UpdateStatus>('/update', 'PUT', { mode }),
  applyUpdate: (version: string, fingerprint: string) =>
    request<UpdateStatus>('/update/apply', 'POST', { version, fingerprint, confirm: true }),
  home: () => request<HomeStatus>('/home'),
  openHome: () => request<{ address: string }>('/home/open', 'POST', {}),
  returnHome: (password: string, without: boolean) =>
    request('/home/return', 'POST', { password, without, confirm: true }),
  homePlan: (id: string) => request<HomePlan>('/servers/' + id + '/home'),
  installHome: (id: string, body: { mode: string; host: string; password: string }) =>
    request<Job>('/servers/' + id + '/home', 'POST', { ...body, confirm: true }),
  certificates: (id: string) => request<SiteCertificate[]>('/servers/' + id + '/certificates'),
  makeDatabase: (id: string, container: string, database: string, user: string) =>
    request<NewDatabase>('/servers/' + id + '/containers/' + container + '/database', 'POST', {
      database,
      user,
      confirm: true,
    }),
  dropDatabase: (
    id: string,
    container: string,
    target: { database?: string; user?: string; host?: string },
    confirmName: string,
  ) =>
    request('/servers/' + id + '/containers/' + container + '/database/drop', 'POST', {
      ...target,
      confirmName,
    }),
  tasks: (id: string) => request<Tasks>('/servers/' + id + '/tasks'),
  taskOutput: (id: string, task: string) =>
    request<{ text: string }>('/servers/' + id + '/tasks/' + task),
  changeTask: (id: string, change: TaskChange) =>
    request<Tasks>('/servers/' + id + '/tasks', 'POST', { ...change, confirm: true }),
  movePlan: (id: string, project: string, to: string) =>
    request<MovePlan>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/move?to=' + to,
    ),
  moveProject: (
    id: string,
    project: string,
    body: { to: string; keep: boolean; confirmName: string },
  ) =>
    request<Job>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/move',
      'POST',
      body,
    ),
  cloud: (id: string) => request<Cloud>('/servers/' + id + '/cloud'),
  changeCloud: (
    id: string,
    change: { open: { port: string; proto: string; from: string } } | { close: string },
  ) => request<Cloud>('/servers/' + id + '/cloud', 'POST', { ...change, confirm: true }),
  setOracle: (config: string, key = '', password = '') =>
    request('/cloud/oracle', 'PUT', { config, key, password, confirm: true }),
  firewall: (id: string) => request<Firewall>('/servers/' + id + '/firewall'),
  changeFirewall: (
    id: string,
    change:
      { open: { port: string; proto: string; from: string } } | { close: string; v6: boolean },
  ) => request<Firewall>('/servers/' + id + '/firewall', 'POST', { ...change, confirm: true }),
  gitKey: (id: string, name: string) =>
    request<{ key: string }>('/servers/' + id + '/git-key', 'POST', { name }),
  versions: (id: string, project: string) =>
    request<ComposeVersion[]>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/versions',
    ),
  version: (id: string, project: string, version: string) =>
    request<VersionFile[]>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/versions/' + version,
    ),
  restoreVersion: (id: string, project: string, version: string) =>
    request(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/versions/' + version,
      'POST',
      { confirm: true },
    ),
  proxy: (id: string) => request<ProxyInfo>('/servers/' + id + '/proxy'),
  installProxy: (id: string) =>
    request<Imported>('/servers/' + id + '/proxy', 'POST', { confirm: true }),
  publish: (
    id: string,
    site: { host: string; container: string; port: number; tls: boolean; redirect?: string },
  ) => request<SiteResult>('/servers/' + id + '/sites', 'POST', { ...site, confirm: true }),
  joinProxy: (id: string, container: string) =>
    request<{ project: string }>('/servers/' + id + '/sites/join', 'POST', {
      container,
      confirm: true,
    }),
  unpublish: (id: string, host: string) =>
    request('/servers/' + id + '/sites/' + host, 'DELETE', { confirm: true }),
  checkSite: (host: string) => request<SiteCheck>('/site-check?host=' + encodeURIComponent(host)),
  dnsAccounts: () => request<{ id: string; name: string }[]>('/dns'),
  addDns: (token: string, password: string) =>
    request('/dns', 'POST', { name: '', token: token.trim(), password }),
  removeDns: (account: string) => request('/dns/' + account, 'DELETE', {}),
  dnsZones: (account: string) => request<DnsZone[]>('/dns/' + account + '/zones'),
  dnsRecords: (account: string, zone: string) =>
    request<DnsRecord[]>('/dns/' + account + '/zones/' + zone + '/records'),
  dnsExport: (account: string, zone: string) =>
    request<{ text: string }>('/dns/' + account + '/zones/' + zone + '/export'),
  createRecord: (account: string, zone: string, record: Partial<DnsRecord>) =>
    request<DnsRecord>('/dns/' + account + '/zones/' + zone + '/records', 'POST', {
      record,
      confirm: true,
    }),
  updateRecord: (account: string, zone: string, record: Partial<DnsRecord>) =>
    request<DnsRecord>('/dns/' + account + '/zones/' + zone + '/records/' + record.id, 'PUT', {
      record,
      revision: record.revision,
      confirm: true,
    }),
  deleteRecord: (account: string, zone: string, record: DnsRecord) =>
    request('/dns/' + account + '/zones/' + zone + '/records/' + record.id, 'DELETE', {
      record,
      revision: record.revision,
      confirm: true,
    }),
  jobOutput: (id: string) => request<{ text: string }>('/jobs/' + id + '/output'),
  market: () => request<MarketData>('/market'),
  refreshMarket: () => request<MarketData>('/market/refresh', 'POST', {}),
  marketNotes: () => request<object>('/market/plans'),
  saveMarketNotes: (notes: object) => request('/market/plans', 'PUT', notes),
  lookupDomains: (name: string, tlds: string[]) =>
    request<{ domain: string; state: string; expires?: string }[]>(
      '/market/domains?name=' +
        encodeURIComponent(name) +
        '&tlds=' +
        encodeURIComponent(tlds.join()),
    ),
  imports: (id: string) => request<string[]>('/servers/' + id + '/imports'),
  inspectImport: (id: string, name: string) =>
    request<Imported>('/servers/' + id + '/imports/' + encodeURIComponent(name)),
  importCompose: (id: string, name: string, compose: string, env: string) =>
    request<Imported>('/servers/' + id + '/imports', 'POST', { name, compose, env, confirm: true }),
  importGit: (id: string, name: string, url: string, branch: string, secret: boolean) =>
    request<Job>('/servers/' + id + '/imports', 'POST', {
      name,
      url,
      branch,
      private: secret,
      confirm: true,
    }),
  importArchive: (id: string, name: string, file: File, onProgress: (ratio: number) => void) =>
    sendArchive<Imported>(
      '/servers/' + id + '/imports/archive?name=' + encodeURIComponent(name),
      file,
      onProgress,
    ),
  uploads: (id: string, project: string) =>
    request<UploadedVersion[]>(
      '/servers/' + id + '/projects/' + encodeURIComponent(project) + '/uploads',
    ),
  stageUpload: (
    id: string,
    project: string,
    compose: string,
    file: File,
    onProgress: (ratio: number) => void,
  ) =>
    sendArchive<Upload>(
      '/servers/' +
        id +
        '/projects/' +
        encodeURIComponent(project) +
        '/uploads/archive?file=' +
        encodeURIComponent(compose),
      file,
      onProgress,
    ),
  system: (id: string) => request<SystemInfo>('/servers/' + id + '/system'),
  service: (id: string, name: string) =>
    request<ServiceDetail>('/servers/' + id + '/services/' + encodeURIComponent(name)),
  serviceAction: (id: string, name: string, action: ServiceAction) =>
    request<ServiceDetail>('/servers/' + id + '/services/' + encodeURIComponent(name), 'POST', {
      action,
      confirm: true,
    }),
  setDestination: (d: Destination | null, password = '') =>
    request('/backups/destination', 'PUT', { ...(d || { kind: '' }), password, confirm: true }),
  backups: () => request<BackupList>('/backups'),
  testBackup: (id: string) => request('/backups/' + id + '/test', 'POST', { confirm: true }),
  backupTests: (weekly: boolean) => request('/backups/tests', 'PUT', { weekly }),
  backupPermission: (id: string, enabled: boolean, password = '') =>
    request('/servers/' + id + '/backup', 'PATCH', { enabled, confirm: true, password }),
  startBackup: (id: string, container: string, paths: string[] = []) =>
    request('/servers/' + id + '/backups', 'POST', { container, paths, confirm: true }),
  folders: (id: string, cid: string) =>
    request<Folder[]>('/servers/' + id + '/containers/' + cid + '/folders'),
  cancelBackup: () => request('/backups/cancel', 'POST', { confirm: true }),
  restoreBackup: (id: string, replace: boolean, confirmName: string, password: string) =>
    request('/backups/' + id + '/restore', 'POST', {
      replace,
      confirmName,
      password,
      confirm: true,
    }),
  backupPlan: (id: string, container: string, keep: number, paths?: string[]) =>
    request('/servers/' + id + '/backup-plan', 'PUT', {
      container,
      keep,
      files: !!paths,
      paths: paths || [],
    }),
  deleteBackup: (id: string) => request('/backups/' + id, 'DELETE', { confirm: true }),
  backupUrl: (id: string) => '/api/v1/backups/' + id + '/download',
  exportConfig: async (password: string, passphrase: string) => {
    const file = await request<Blob>('/config/export', 'POST', { password, passphrase });
    const link = document.createElement('a');
    link.href = URL.createObjectURL(file);
    link.download = 'kumo-config_' + new Date().toISOString().slice(0, 10) + '.kumocfg';
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60000);
  },
  importConfig: async (file: File, password: string, passphrase: string) => {
    if (file.size > 3e6) throw new ApiError(400, 'wrong_passphrase', '');
    const bytes = new Uint8Array(await file.arrayBuffer());
    let text = '';
    for (const byte of bytes) text += String.fromCharCode(byte);
    return request<{ added: number; skipped: number }>('/config/import', 'POST', {
      password,
      passphrase,
      file: btoa(text),
    });
  },
  changeResource: (id: string, change: ResourceChange, confirmName = '') =>
    request<{ name: string }>('/servers/' + id + '/resources', 'POST', {
      ...change,
      confirm: true,
      confirmName,
    }),
  inventory: (id: string) => request<Inventory>('/servers/' + id + '/inventory'),
  monitor: (id: string, enabled: boolean) =>
    request('/servers/' + id + '/monitor', 'PATCH', { enabled, confirm: true }),
  history: (id: string, range: string, container: string) =>
    request<History>(
      '/servers/' + id + '/history?range=' + range + '&container=' + encodeURIComponent(container),
    ),
  alerts: (signal?: AbortSignal) => request<Alert[]>('/alerts', 'GET', undefined, signal),
  checks: () => request<WebCheck[]>('/checks'),
  addCheck: (url: string) => request<WebCheck>('/checks', 'POST', { url }),
  deleteCheck: (id: string) => request('/checks/' + id, 'DELETE', {}),
  assets: () =>
    request<{ assets: Asset[]; certificates: { url: string; expires: string }[] }>('/assets'),
  assetHints: () => request<Asset[]>('/assets/hints'),
  saveAsset: ({ id, ...a }: Asset) =>
    request<Asset>('/assets' + (id ? '/' + id : ''), id ? 'PUT' : 'POST', a),
  deleteAsset: (id: string) => request('/assets/' + id, 'DELETE', {}),
  renewAsset: (id: string) => request<Asset>('/assets/' + id + '/renew', 'POST', {}),
  checkAsset: (id: string) => request<Asset>('/assets/' + id + '/check', 'POST', {}),
  silence: (hours: number) =>
    request<{ silentUntil: string | null }>('/notifications/silence', 'PUT', { hours }),
  notifications: () =>
    request<{ discord: boolean; telegram: string; mail: string; silentUntil?: string | null }>(
      '/notifications',
    ),
  setNotifications: (discord: string, lang: string) =>
    request<{ discord: boolean }>('/notifications', 'PUT', { discord, lang }),
  testNotification: (channel = '') =>
    request('/notifications/test' + (channel && '?channel=' + channel), 'POST', {}),
  telegramChats: (token: string) =>
    request<{ id: string; name: string }[]>('/notifications/telegram/chats', 'POST', { token }),
  setMail: (
    account: {
      host: string;
      port: number;
      user: string;
      password: string;
      from: string;
      to: string[];
    },
    lang: string,
  ) => request<{ mail: string }>('/notifications/mail', 'PUT', { ...account, lang }),
  setTelegram: (token: string, chat: string, name: string, lang: string) =>
    request<{ telegram: string }>('/notifications/telegram', 'PUT', { token, chat, name, lang }),
  files: (id: string, path: string) =>
    request<FileList>('/servers/' + id + '/files?path=' + encodeURIComponent(path)),
  fileText: (id: string, path: string, sensitive: boolean) =>
    request<FileText>(
      '/servers/' +
        id +
        '/files/text?path=' +
        encodeURIComponent(path) +
        (sensitive ? '&sensitive=1' : ''),
    ),
  saveFile: (id: string, path: string, text: string, revision: string) =>
    request<FileText>('/servers/' + id + '/files/text', 'PUT', { path, text, revision }),
  changeFile: (id: string, action: 'mkdir' | 'rename' | 'delete', path: string, to = '') =>
    request('/servers/' + id + '/files/change', 'POST', { action, path, to, confirm: true }),
  downloadUrl: (id: string, path: string, sensitive: boolean) =>
    '/api/v1/servers/' +
    id +
    '/files/download?path=' +
    encodeURIComponent(path) +
    (sensitive ? '&sensitive=1' : ''),
  upload: uploadFile,
  protect: (id: string, cid: string, value: boolean, confirmName = '') =>
    request('/servers/' + id + '/containers/' + cid + '/protection', 'PATCH', {
      protected: value,
      confirm: true,
      confirmName,
    }),
  control: (id: string, control: boolean) =>
    request('/servers/' + id + '/control', 'PATCH', { control, confirm: true }),
  terminal: (id: string, enabled: boolean, password = '') =>
    request('/servers/' + id + '/terminal', 'PATCH', { enabled, confirm: true, password }),
  remove: (id: string) => request('/servers/' + id, 'DELETE', { confirm: true }),
  jobs: (signal?: AbortSignal) => request<Job[]>('/jobs', 'GET', undefined, signal),
  job: (id: string) => request<Job>('/jobs/' + id),
  audit: (before = 0) => request<Audit[]>('/audit' + (before ? '?before=' + before : '')),
};
