import React, { useCallback, useEffect, useRef, useState, Fragment, lazy, Suspense } from 'react';
import { createRoot } from 'react-dom/client';
import { api, onSessionExpired } from './api';
import { ApiError, describeCode, formatApiError } from './api-errors';
import { PortList } from './PortList';
import { VERSION } from './version';
import { DetailsDialog, type DetailView } from './DetailsDialog';
import { groupByProject } from './projects';
import { TerminalDialog, TerminalPermissionDialog, type TerminalTarget } from './TerminalDialog';
import { TerminalPage } from './TerminalPage';
import { parseTerminalHash } from './terminal';
import { ComposeDialog } from './ComposeDialog';
import { ProjectDialog, type ProjectView } from './ProjectDialog';
import { InventoryPage } from './InventoryPage';
import { ProjectActionDialog, type ProjectActionTarget } from './ProjectActionDialog';
import { MonitoringPage } from './MonitoringPage';
import { BackupsPage } from './BackupsPage';
import { HomePage, openHome } from './HomePage';
import { ImportPage } from './ImportPage';
import { UpdatePanel } from './UpdatePanel';
import { PasswordForm } from './PasswordForm';
import { DomainsPage } from './DomainsPage';
import { SystemPage } from './SystemPage';
import { FilesPage } from './FilesPage';
import { useDialogFocus } from './useDialogFocus';
import { usePreference } from './preferences';
import { LogsDialog, type LogTarget } from './LogsDialog';
import { useUsage } from './useUsage';
import {
  degrees,
  formatBytes,
  formatCpu,
  formatRate,
  isHigh,
  runningKey,
  totalUsage,
  type Usage as Load,
} from './usage';
import { useJobs } from './useJobs';
import { canAction, jobActive } from './job-state';
import { JobPanel } from './JobPanel';
import { auditCsv, filterAudit } from './audit';
import { saveText } from './save';
import {
  addDemo,
  applyDemoAction,
  createDemo,
  demoControl,
  demoLogs,
  demoPlan,
  demoUsage,
  demoProtect,
  removeDemo,
  demoDetails,
} from './demo';
import { copy, languages, preferred, localeOf, type Language } from './i18n';
import type {
  Alert,
  Action,
  Audit,
  Container,
  Registration,
  Server,
  Snapshot,
  Usage,
  HomeStatus,
  UpdateStatus,
  Me,
} from './types';
import './style.css';

const AUDIT_PAGE = 100; // server page size
// The public demo is this same panel without a server behind it.
const showcase = import.meta.env.VITE_DEMO === '1';
const repository = 'https://github.com/Duw0ng/kumo-control';
const demoPages = ['dashboard', 'servers', 'inventory', 'monitoring', 'market', 'audit'];
type Mode = 'checking' | 'login' | 'demo' | 'live';
// Its catalogue is large and most visits do not need it.
const MarketPage = lazy(() => import('./MarketPage'));
const AssetsPage = lazy(() => import('./AssetsPage'));
const UsersPage = lazy(() => import('./UsersPage'));
const AccountPanel = lazy(() => import('./AccountPanel'));
type Page =
  | 'dashboard'
  | 'servers'
  | 'inventory'
  | 'files'
  | 'monitoring'
  | 'backups'
  | 'system'
  | 'imports'
  | 'domains'
  | 'market'
  | 'users'
  | 'assets'
  | 'audit'
  | 'home'
  | 'settings';
type Confirmation = {
  title: string;
  target: string;
  message: string;
  warning?: string;
  typeName?: string; // the action stays blocked until this is typed
  run: () => Promise<void>;
};
const blank: Registration = {
  name: '',
  host: '',
  port: 22,
  username: '',
  fingerprint: '',
  privateKey: '',
  control: false,
};
const date = (s: string, lang: Language) =>
  new Date(s).toLocaleString(localeOf(lang, 'en'), {
    dateStyle: 'short',
    timeStyle: 'short',
  });
const gib = (n: number) => (n / 1024 ** 3).toFixed(1) + ' GiB';
const percent = (u: Usage | null | undefined) =>
  u && u.total > 0 ? Math.round((u.used / u.total) * 100) : null;
function ProjectLoad({ load }: { load: Load | null }) {
  return (
    load && (
      <>
        {' '}
        · {formatCpu(load.cpu)} CPU · {formatBytes(load.memory)}
      </>
    )
  );
}
function Logo() {
  return (
    <div className="brand">
      <span className="logo-mark">
        <span>☁</span>
      </span>
      <div>
        <strong>
          kumo<span>.</span>
        </strong>
        <small>CONTROL</small>
      </div>
    </div>
  );
}
function Metric({
  label,
  value,
  sub,
  progress,
}: {
  label: string;
  value: string;
  sub: string;
  progress?: number | null;
}) {
  return (
    <article className="metric">
      <div className="metric-label">{label}</div>
      <div className="metric-value">{value}</div>
      <div className="metric-sub">{sub}</div>
      {progress != null && <progress max={100} value={progress} aria-label={label} />}
    </article>
  );
}
function App() {
  const [lang, setLang] = usePreference<Language>('kumo-lang', languages, preferred());
  const [theme, setTheme] = usePreference<'dark' | 'light'>(
    'kumo-theme',
    ['dark', 'light'],
    'dark',
  );
  const t = copy[lang];
  const errorText = (e: unknown) => formatApiError(e, lang);
  const [mode, setMode] = useState<Mode>('checking');
  const [sessionNotice, setSessionNotice] = useState(false);
  const sessionEpoch = useRef(0);
  const [page, setPage] = useState<Page>('dashboard');
  const [password, setPassword] = useState('');
  const [username, setUsername] = useState('');
  const [remember, setRemember] = useState(false);
  const [code, setCode] = useState<string | null>(null); // asked for a second factor
  const [me, setMe] = useState<Me | null>(null);
  const [loginBusy, setLoginBusy] = useState(false);
  const [demo, setDemo] = useState(createDemo);
  const [liveServers, setLiveServers] = useState<Server[]>([]);
  const [selected, setSelected] = useState('');
  const [snap, setSnap] = useState<{ id: string; data: Snapshot } | null>(null);
  const [snapshotError, setSnapshotError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [stateFilter, setStateFilter] = useState('all');
  const [reg, setReg] = useState<Registration | null>(null);
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
  const [terminal, setTerminal] = useState<TerminalTarget | null>(null);
  const [grantFor, setGrantFor] = useState<Server | null>(null);
  const [typedName, setTypedName] = useState('');
  const [compose, setCompose] = useState<{ server: string; project: string; file?: string } | null>(
    null,
  );
  const [folder, setFolder] = useState('');
  const [projectAction, setProjectAction] = useState<ProjectActionTarget | null>(null);
  const [review, setReview] = useState<ProjectView | null>(null);
  const [detail, setDetail] = useState<DetailView | null>(null);
  const [logView, setLogView] = useState<LogTarget | null>(null);
  const [audit, setAudit] = useState<Audit[]>([]);
  const [auditLoading, setAuditLoading] = useState(false);
  const [auditMore, setAuditMore] = useState(false);
  const [menu, setMenu] = useState(false);
  const servers = mode === 'demo' ? demo.servers : liveServers;
  const current = servers.find((s) => s.id === selected);
  // A temporary password opens nothing until it is replaced.
  const ready = mode === 'live' && !!me && !me.mustChange;
  const admin = mode === 'demo' || me?.role === 'admin';
  const manages = admin || servers.some((s) => s.level === 'manage');
  const [home, setHome] = useState<HomeStatus | null>(null);
  const loadHome = useCallback(() => {
    api
      .home()
      .then(setHome)
      .catch(() => {}); // the page says it when it matters
  }, []);
  useEffect(() => {
    if (ready && admin) loadHome();
    else setHome(null);
  }, [ready, admin, loadHome]);
  const [update, setUpdate] = useState<UpdateStatus | null>(null);
  useEffect(() => {
    if (!ready || !admin) return setUpdate(null);
    const look = () =>
      api
        .update()
        .then(setUpdate)
        .catch(() => {});
    void look();
    const timer = window.setInterval(look, 10 * 60_000);
    return () => window.clearInterval(timer);
  }, [ready, admin]);
  const askTerminal = (s: Server) => {
    if (admin) return setGrantFor(s);
    setCompose(null);
    setError(t.alAskAdmin);
  };
  const snapshot =
    mode === 'demo' ? demo.snapshots[selected] : snap?.id === selected ? snap.data : undefined;
  const auditList = mode === 'demo' ? demo.audits : audit;
  const serverName = (id: string) => servers.find((s) => s.id === id)?.name || id.slice(0, 12);
  const [auditText, setAuditText] = useState('');
  const auditShown = filterAudit(auditList, auditText, serverName);
  const liveJobState = useJobs(ready, lang);
  const jobs = mode === 'demo' ? demo.jobs : liveJobState.jobs;
  const serverBusy = jobs.some((j) => j.serverId === selected && jobActive(j));
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [alertRound, setAlertRound] = useState(0);
  const openAlerts = alerts.filter((a) => !a.closedAt).length;
  useEffect(() => {
    setAlerts((old) => (mode === 'live' ? old : []));
    if (!ready) return;
    const ctrl = new AbortController();
    // A failed round keeps the last answer; the next one replaces it.
    const load = () =>
      !document.hidden &&
      api.alerts(ctrl.signal).then(
        (list) => !ctrl.signal.aborted && setAlerts(list),
        () => {},
      );
    load();
    const timer = setInterval(load, 30000);
    return () => {
      ctrl.abort();
      clearInterval(timer);
    };
  }, [mode, ready, alertRound]);
  const [liveUsage, setLiveUsage] = usePreference<'on' | 'off'>('kumo-live', ['on', 'off'], 'on');
  const watching = page === 'dashboard' || page === 'servers';
  const live = useUsage(
    selected,
    mode === 'live' && liveUsage === 'on' && watching && !!snapshot,
    lang,
  );
  const usage = mode === 'demo' ? demoUsage(snapshot?.containers || []) : live.usage;
  // A container started or stopped outside this page: reload the list once.
  const seenRunning = useRef('');
  useEffect(() => {
    const ids = Object.keys(live.usage);
    if (mode !== 'live' || !ids.length || !snapshot || loading || serverBusy) return;
    const key = runningKey(ids);
    const listed = snapshot.containers
      .filter((c) => ['running', 'paused', 'restarting'].includes(c.state))
      .map((c) => c.id);
    if (key === runningKey(listed) || key === seenRunning.current) return;
    seenRunning.current = key;
    setRefresh((n) => n + 1);
  }, [live.usage]);
  const previousJobs = useRef(new Map<string, boolean>());
  useEffect(() => {
    if (mode !== 'live') {
      previousJobs.current.clear();
      return;
    }
    const prior = previousJobs.current;
    if (jobs.some((j) => j.serverId === selected && prior.get(j.id) === true && !jobActive(j)))
      setRefresh((n) => n + 1);
    previousJobs.current = new Map(jobs.map((j) => [j.id, jobActive(j)]));
  }, [mode, jobs, selected]);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = lang;
  }, [theme, lang]);
  // Restore the server-owned session on F5; demo remains an explicit choice.
  useEffect(() => {
    if (showcase) return enterDemo();
    let active = true;
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 4000);
    api
      .session(ctrl.signal)
      .then((who) => {
        if (!active) return;
        setMe(who);
        setMode('live');
      })
      .catch((e) => {
        if (!active) return;
        setMode('login');
        if (!(e instanceof ApiError && e.status === 401))
          setError(ctrl.signal.aborted ? describeCode('network_error', lang) : errorText(e));
      })
      .finally(() => clearTimeout(timer));
    return () => {
      active = false;
      clearTimeout(timer);
      ctrl.abort();
    };
  }, []);
  function resetSession(expired: boolean) {
    sessionEpoch.current++;
    setMode('login');
    setLiveServers([]);
    setSnap(null);
    setSelected('');
    setError('');
    setNotice('');
    setLogView(null);
    setDetail(null);
    setReview(null);
    setProjectAction(null);
    setCompose(null);
    setTerminal(null);
    setGrantFor(null);
    setReg(null);
    setConfirmation(null);
    setAudit([]);
    setLoading(false);
    setBusy(false);
    setPassword('');
    setSessionNotice(expired);
    setCode(null);
    setMe(null);
  }
  useEffect(() => {
    if (mode !== 'live') return;
    return onSessionExpired(() => resetSession(true));
  }, [mode]);
  useEffect(() => {
    if (!ready) return;
    let active = true;
    api
      .servers()
      .then((list) => {
        if (active) {
          setLiveServers(list);
          setSelected((old) => (list.some((s) => s.id === old) ? old : list[0]?.id || ''));
        }
      })
      .catch((e) => {
        if (active) setError(errorText(e));
      });
    return () => {
      active = false;
    };
  }, [ready, me?.id]);
  useEffect(() => {
    if (mode !== 'live' || !selected) return;
    const ctrl = new AbortController();
    setLoading(true);
    setSnapshotError('');
    api
      .snapshot(selected, ctrl.signal)
      .then((data) => {
        if (!ctrl.signal.aborted) setSnap({ id: selected, data });
      })
      .catch((e) => {
        if (!ctrl.signal.aborted) {
          setSnap(null);
          setSnapshotError(errorText(e));
        }
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => ctrl.abort();
  }, [mode, selected, refresh]);
  useEffect(() => {
    if (!servers.some((s) => s.id === selected)) {
      setSelected(servers[0]?.id || '');
    }
  }, [servers, selected]);
  useEffect(() => {
    if (mode === 'live' && page === 'audit') void fetchAudit();
  }, [mode, page]);
  useEffect(() => {
    setSearch('');
    setStateFilter('all');
    setSnapshotError('');
  }, [selected]);
  // Which dialog is open. The keyboard focus must follow when one replaces another.
  const modal = reg
    ? 'register'
    : confirmation
      ? 'confirmation'
      : logView
        ? 'logs'
        : detail
          ? 'details'
          : terminal
            ? 'terminal'
            : grantFor
              ? 'grant'
              : projectAction
                ? 'project-action'
                : compose
                  ? 'compose'
                  : review
                    ? 'review'
                    : '';
  useEffect(() => setTypedName(''), [confirmation]);
  useDialogFocus(modal);
  const fetchAudit = async (before = 0) => {
    setAuditLoading(true);
    try {
      const page = await api.audit(before);
      setAudit((old) => (before ? [...old, ...page] : page));
      setAuditMore(page.length === AUDIT_PAGE);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setAuditLoading(false);
    }
  };
  const notify = (message: string) => {
    setNotice(message);
    setError('');
  };
  async function login(e: React.FormEvent) {
    e.preventDefault();
    setLoginBusy(true);
    setError('');
    try {
      setMe(await api.login(username, password, code || '', remember));
      setPassword('');
      setCode(null);
      setSessionNotice(false);
      setMode('live');
      setPage('dashboard');
    } catch (e) {
      if (e instanceof ApiError && e.code === 'second_factor_required') setCode('');
      else setError(errorText(e));
    } finally {
      setLoginBusy(false);
    }
  }
  function enterDemo() {
    sessionEpoch.current++;
    setSessionNotice(false);
    setDemo(createDemo());
    setSelected('demo-1');
    setMode('demo');
    setPage('dashboard');
    setError('');
    setNotice('');
    setPassword('');
  }
  async function exit() {
    if (mode === 'live') {
      try {
        await api.logout();
      } catch (e) {
        setError(errorText(e));
        return;
      }
    }
    resetSession(false);
  }
  const unsaved = useRef(false); // an edited file or an upload in the files page
  function choose(page: Page) {
    setFolder('');
    if (unsaved.current) {
      setConfirmation({
        title: t.fDiscard,
        target: t.files,
        message: t.fDiscardHelp,
        run: async () => {
          unsaved.current = false;
          choose(page);
        },
      });
      return;
    }
    setPage(page);
    setMenu(false);
    setError('');
    setNotice('');
  }
  function refreshData() {
    if (mode === 'demo') {
      setDemo((d) => ({
        ...d,
        snapshots: {
          ...d.snapshots,
          [selected]: {
            ...d.snapshots[selected],
            metrics: { ...d.snapshots[selected].metrics, sampledAt: new Date().toISOString() },
          },
        },
      }));
      return;
    }
    setRefresh((n) => n + 1);
  }
  async function register(e: React.FormEvent) {
    e.preventDefault();
    if (!reg || mode !== 'live') return;
    setBusy(true);
    setError('');
    try {
      const s = await api.register(reg);
      setLiveServers((old) => [s, ...old]);
      setSelected(s.id);
      setReg(null);
      setPage('servers');
      notify(t.success);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  function add() {
    if (mode === 'demo') {
      const d = addDemo(demo);
      setDemo(d);
      setSelected(d.servers.at(-1)!.id);
      setPage('servers');
      notify(t.success);
    } else {
      setError('');
      setReg({ ...blank });
    }
  }
  async function askAction(c: Container, action: Action) {
    if (!current || busy) return;
    const id = current.id,
      serverName = current.name,
      epoch = sessionEpoch.current;
    let timeout: number | null | undefined;
    let containerName = c.name;
    let kind = c.kind;
    let guarded = !!c.protected && ['stop', 'restart', 'pause'].includes(action);
    if (action === 'stop' || action === 'restart') {
      if (mode === 'demo') timeout = c.stopTimeout ?? null;
      else {
        setBusy(true);
        setError('');
        try {
          const state = await api.inspect(id, c.id);
          timeout = state.stopTimeout;
          containerName = state.name || c.name;
          kind = state.kind;
          guarded = state.protected;
        } catch (e) {
          if (epoch === sessionEpoch.current) setError(errorText(e));
          return;
        } finally {
          if (epoch === sessionEpoch.current) setBusy(false);
        }
        if (epoch !== sessionEpoch.current) return;
      }
    }
    const defaultWarning = (action === 'stop' || action === 'restart') && timeout == null;
    const configured =
      timeout != null
        ? ' ' +
          t.configuredTimeout +
          ': ' +
          (timeout === -1 ? t.timeoutInfinite : timeout + ' s') +
          '.'
        : '';
    setConfirmation({
      title: t.confirmAction,
      target: serverName + ' / ' + containerName + ' · ' + t[action],
      message:
        t.confirmWarning +
        ' ' +
        t.jobSafeWarning +
        configured +
        (jobs.find((j) => j.serverId === id && j.containerId === c.id)?.status === 'unknown'
          ? ' ' + t.jobUncertain
          : ''),
      warning: !defaultWarning
        ? undefined
        : kind === 'proxy'
          ? t.advStopProxy
          : t.defaultTimeoutWarn,
      typeName: guarded ? containerName : undefined,
      run: async () => {
        if (mode === 'demo') setDemo((d) => applyDemoAction(d, id, c.id, action));
        else {
          const job = await api.action(
            id,
            c.id,
            action,
            defaultWarning,
            guarded ? containerName : '',
          );
          if (epoch !== sessionEpoch.current) return;
          liveJobState.rememberJob({ ...job, containerName: job.containerName || containerName });
          notify(t.jobAccepted);
          return;
        }
        notify(t.success);
      },
    });
  }
  function askProtection(s: Server, c: { id: string; name: string }, value: boolean) {
    setDetail(null);
    setConfirmation({
      title: value ? t.protect : t.unprotect,
      target: s.name + ' / ' + c.name,
      message: value ? t.protectHelp : t.unprotectHelp,
      typeName: value ? undefined : c.name,
      run: async () => {
        if (mode === 'demo') setDemo((d) => demoProtect(d, s.id, c.id, value));
        else {
          await api.protect(s.id, c.id, value, value ? '' : c.name);
          setRefresh((n) => n + 1);
        }
        notify(t.success);
      },
    });
  }
  function askControl(s: Server) {
    setConfirmation({
      title: t.confirmControl,
      target: s.name + ' · ' + (s.control ? t.disable : t.enable),
      message: t.controlWarning,
      run: async () => {
        if (mode === 'demo') setDemo((d) => demoControl(d, s.id, !s.control));
        else {
          await api.control(s.id, !s.control);
          setLiveServers((list) =>
            list.map((x) => (x.id === s.id ? { ...x, control: !s.control } : x)),
          );
        }
        notify(t.success);
      },
    });
  }
  const patchTerminal = (id: string, enabled: boolean) =>
    setLiveServers((list) => list.map((x) => (x.id === id ? { ...x, terminal: enabled } : x)));
  async function grantTerminal(s: Server, password: string) {
    try {
      await api.terminal(s.id, true, password);
      patchTerminal(s.id, true);
      setGrantFor(null);
      notify(t.success);
      return '';
    } catch (e) {
      return errorText(e);
    }
  }
  // Revoking is immediate: it only removes access.
  async function revokeTerminal(s: Server) {
    try {
      await api.terminal(s.id, false);
      patchTerminal(s.id, false);
      notify(t.success);
    } catch (e) {
      setError(errorText(e));
    }
  }
  function askRemove(s: Server) {
    setConfirmation({
      title: t.unlink,
      target: s.name,
      message: t.confirmUnlink,
      run: async () => {
        if (mode === 'demo') setDemo((d) => removeDemo(d, s.id));
        else {
          await api.remove(s.id);
          setLiveServers((list) => list.filter((x) => x.id !== s.id));
        }
        setSnap(null);
        notify(t.success);
      },
    });
  }
  async function confirm() {
    if (!confirmation) return;
    if (confirmation.typeName && typedName !== confirmation.typeName) return;
    setBusy(true);
    setError('');
    try {
      await confirmation.run();
      setConfirmation(null);
    } catch (e) {
      setError(errorText(e));
      setConfirmation(null);
    } finally {
      setBusy(false);
    }
  }
  const openDetails = async (s: Server, c: Container) => {
    const view = { server: s.id, id: c.id, name: c.name, data: null, error: '' };
    // Ignore a slow answer if the dialog was closed or moved to another container.
    const settle = (patch: Partial<DetailView>) =>
      setDetail((v) => (v?.id === c.id && v.server === s.id ? { ...v, ...patch } : v));
    if (mode === 'demo') return setDetail({ ...view, data: demoDetails(c) });
    setDetail(view);
    try {
      settle({ data: await api.details(s.id, c.id) });
    } catch (e) {
      settle({ error: errorText(e) });
    }
  };
  const headerControls = (
    <div className="header-controls">
      <label className="sr-only" htmlFor="language">
        {t.language}
      </label>
      <select
        id="language"
        className="compact"
        value={lang}
        onChange={(e) => setLang(e.target.value as Language)}
      >
        <option value="en">EN</option>
        <option value="es">ES</option>
        <option value="ja">日本語</option>
      </select>
      <button
        className="icon-button"
        title={t.theme}
        aria-label={t.theme}
        onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
      >
        {theme === 'dark' ? '☀' : '☾'}
      </button>
    </div>
  );
  if (mode === 'live' && me?.mustChange)
    return (
      <div className="login-screen">
        <header className="login-header">
          <Logo />
          {headerControls}
        </header>
        <main className="login-grid">
          <section className="login-card">
            <h2>{t.acFirst}</h2>
            <p className="muted">{t.acFirstHelp}</p>
            <PasswordForm lang={lang} onDone={() => setMe({ ...me, mustChange: false })} />
            <button className="text-button" onClick={exit}>
              ← {t.acBack}
            </button>
          </section>
        </main>
      </div>
    );
  if (mode === 'login' || mode === 'checking')
    return (
      <div className="login-screen">
        <header className="login-header">
          <Logo />
          {headerControls}
        </header>
        <main className="login-grid">
          <section className="login-intro">
            <div className="eyebrow">
              <span className="dot" /> OPEN SOURCE · SELF-HOSTED
            </div>
            <h1>{t.loginTitle}</h1>
            <p>{t.loginText}</p>
            <div className="network-visual" aria-hidden="true">
              <div className="visual-node central">
                <b>☁</b>
                <span>Kumo Control</span>
              </div>
              <div className="visual-connector" />
              <div className="visual-row">
                <div className="visual-node">
                  <b>▤</b>
                  <span>Linux</span>
                </div>
                <div className="visual-node">
                  <b>▦</b>
                  <span>Docker</span>
                </div>
                <div className="visual-node">
                  <b>⌁</b>
                  <span>SSH</span>
                </div>
              </div>
            </div>
          </section>
          <section className="login-card">
            <div className="eyebrow">KUMO CONTROL / v{VERSION}</div>
            <h2>{t.login}</h2>
            {mode === 'checking' && <p className="muted tiny">{t.sessionChecking}</p>}
            {sessionNotice && (
              <div className="alert" role="status">
                {t.sessionExpired}
              </div>
            )}
            <form onSubmit={login}>
              {code === null ? (
                <>
                  <label>
                    {t.acUser}
                    <input
                      id="username"
                      value={username}
                      onChange={(e) => setUsername(e.target.value)}
                      autoComplete="username"
                      autoCapitalize="none"
                      spellCheck={false}
                      placeholder="admin"
                    />
                  </label>
                  <label>
                    {t.password}
                    <input
                      type="password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      autoComplete="current-password"
                      required
                    />
                  </label>
                  <label className="checkbox-row">
                    <input
                      type="checkbox"
                      checked={remember}
                      onChange={(e) => setRemember(e.target.checked)}
                    />
                    <span>{t.acRemember}</span>
                  </label>
                </>
              ) : (
                <>
                  <label>
                    {t.ac2faAny}
                    <input
                      id="code"
                      autoFocus
                      required
                      autoComplete="one-time-code"
                      spellCheck={false}
                      value={code}
                      onChange={(e) => setCode(e.target.value)}
                    />
                  </label>
                  <button
                    type="button"
                    className="text-button"
                    onClick={() => {
                      setCode(null);
                      setPassword('');
                      setError('');
                    }}
                  >
                    ← {t.acBack}
                  </button>
                </>
              )}
              {error && (
                <div role="alert" className="alert">
                  {error}
                </div>
              )}
              <button className="primary wide" disabled={loginBusy || mode === 'checking'}>
                {loginBusy ? t.loading : t.login} <span>→</span>
              </button>
            </form>
            <div className="or" />
            <button
              className="secondary wide"
              onClick={enterDemo}
              disabled={loginBusy || mode === 'checking'}
            >
              {t.enterDemo} <span>↗</span>
            </button>
            <p className="muted tiny">{t.demoText}</p>
          </section>
        </main>
        <footer>© 2026 Duw0ng · Apache-2.0</footer>
      </div>
    );
  const metrics = (mode === 'live' && live.metrics) || snapshot?.metrics,
    containers = snapshot?.containers || [],
    running = containers.filter((c) => c.state === 'running').length;
  const rows = containers.filter(
    (c) =>
      (stateFilter === 'all' ||
        (stateFilter === 'running' ? c.state === 'running' : c.state !== 'running')) &&
      [c.name, c.image, c.state, c.project, c.service]
        .join(' ')
        .toLowerCase()
        .includes(search.toLowerCase()),
  );
  const showContainerTable = () => (
    <section className="panel containers">
      <div className="panel-head">
        <div>
          <h2>
            {t.docker}{' '}
            <span className="count">{snapshot?.dockerAvailable ? containers.length : '—'}</span>
          </h2>
          <p className="muted tiny">{snapshot?.dockerVersion || t.autoRefresh}</p>
          {mode === 'live' && snapshot?.dockerAvailable && (
            <p className="muted tiny live-line">
              <span role="status">
                {liveUsage === 'on' && live.status === 'live' && <span className="live-dot" />}
                {liveUsage === 'off'
                  ? t.liveOff
                  : live.status === 'live'
                    ? t.liveOn
                    : live.status === 'connecting'
                      ? t.terminalConnecting
                      : live.detail + (live.status === 'retrying' ? ' ' + t.liveRetrying : '')}
              </span>
              <button
                className="small"
                onClick={() => setLiveUsage(liveUsage === 'on' ? 'off' : 'on')}
              >
                {liveUsage === 'on' ? t.livePause : t.liveStart}
              </button>
            </p>
          )}
        </div>
        <div className="table-tools">
          <input
            aria-label={t.filter}
            placeholder={t.filter}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <select
            aria-label={t.state}
            value={stateFilter}
            onChange={(e) => setStateFilter(e.target.value)}
          >
            <option value="all">{t.all}</option>
            <option value="running">{t.running}</option>
            <option value="other">{t.stopped}</option>
          </select>
        </div>
      </div>
      {!snapshot ? (
        <div className="empty">{loading ? t.checking : t.noSample}</div>
      ) : !snapshot.dockerAvailable ? (
        <div className="empty">
          <strong>{t.dockerUnavailable}</strong>
          <p>
            {snapshot.dockerErrorCode
              ? describeCode(snapshot.dockerErrorCode, lang, snapshot.dockerError)
              : snapshot.dockerError}
          </p>
        </div>
      ) : (
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>{t.name}</th>
                <th>{t.image}</th>
                <th>{t.state}</th>
                <th title={t.usageHelp}>{t.usage}</th>
                <th>{t.ports}</th>
                <th>{t.actions}</th>
              </tr>
            </thead>
            <tbody>
              {groupByProject(rows).map((g) => (
                <Fragment key={g.project || '-'}>
                  <tr className="project-row">
                    <th scope="colgroup" colSpan={6}>
                      {g.project || t.standalone}
                      <span>
                        {g.containers.filter((c) => c.state === 'running').length}/
                        {g.containers.length} {t.projectRunning}
                        <ProjectLoad load={totalUsage(g.containers, usage)} />
                      </span>
                      <button
                        className="small accent-text"
                        disabled={!current}
                        onClick={() =>
                          current &&
                          setReview({
                            server: current.id,
                            project: g.project,
                            // All of the project, also what the filter hides.
                            containers: containers.filter((c) => (c.project || '') === g.project),
                          })
                        }
                      >
                        {t.review}
                      </button>
                      {g.project && mode === 'live' && (
                        <button
                          className="small accent-text"
                          disabled={!current}
                          onClick={() =>
                            current && setCompose({ server: current.id, project: g.project })
                          }
                        >
                          {t.cmButton}
                        </button>
                      )}
                      {g.project &&
                        (['restart', 'stop', 'start'] as const).map((action) => (
                          <button
                            key={action}
                            className="small"
                            aria-label={t[action] + ' · ' + t.project + ' ' + g.project}
                            disabled={
                              busy ||
                              serverBusy ||
                              !current?.control ||
                              !containers.some(
                                (c) => c.project === g.project && canAction(action, c.state),
                              )
                            }
                            onClick={() =>
                              current &&
                              setProjectAction({
                                server: current.id,
                                serverName: current.name,
                                project: g.project,
                                action,
                              })
                            }
                          >
                            {t[action]}
                          </button>
                        ))}
                    </th>
                  </tr>
                  {g.containers.map((c) => (
                    <tr key={c.id}>
                      <td>
                        <div className="resource-name">
                          <span className="resource-icon">▦</span>
                          <div>
                            <strong>
                              {c.name}
                              {c.protected && (
                                <span role="img" aria-label={t.protected} title={t.protectedYes}>
                                  {' '}
                                  🔒
                                </span>
                              )}
                            </strong>
                            <small>{c.id.slice(0, 12)}</small>
                          </div>
                        </div>
                      </td>
                      <td className="muted">{c.image}</td>
                      <td>
                        <span className={'pill ' + (c.state === 'running' ? 'green' : 'neutral')}>
                          <span className="dot" />
                          {c.state === 'running'
                            ? t.stateRunning
                            : c.state === 'exited'
                              ? t.stateExited
                              : c.state}
                        </span>
                        <small>{c.status}</small>
                      </td>
                      <td className="usage">
                        {usage[c.id] ? (
                          <div className={isHigh(usage[c.id]) ? 'high' : ''}>
                            {formatCpu(usage[c.id].cpu)}
                            <small>{formatBytes(usage[c.id].memory)}</small>
                          </div>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                      <td className="ports">
                        <PortList container={c} lang={lang} />
                      </td>
                      <td>
                        <div className="action-row">
                          <button
                            className="small"
                            disabled={
                              busy ||
                              serverBusy ||
                              !current?.control ||
                              !canAction('start', c.state)
                            }
                            onClick={() => askAction(c, 'start')}
                          >
                            {t.start}
                          </button>
                          <button
                            className="small"
                            disabled={
                              busy || serverBusy || !current?.control || !canAction('stop', c.state)
                            }
                            onClick={() => askAction(c, 'stop')}
                          >
                            {t.stop}
                          </button>
                          <button
                            className="small"
                            disabled={
                              busy ||
                              serverBusy ||
                              !current?.control ||
                              !canAction('restart', c.state)
                            }
                            onClick={() => askAction(c, 'restart')}
                          >
                            {t.restart}
                          </button>
                          {c.state === 'paused' && (
                            <button
                              className="small"
                              disabled={busy || serverBusy || !current?.control}
                              onClick={() => askAction(c, 'unpause')}
                            >
                              {t.unpause}
                            </button>
                          )}
                          <button
                            className="small accent-text"
                            disabled={!current || busy}
                            onClick={() =>
                              current &&
                              setLogView({
                                server: current.id,
                                id: c.id,
                                name: c.name,
                                demo: mode === 'demo' ? demoLogs(c) : undefined,
                              })
                            }
                          >
                            {t.logs}
                          </button>
                          <button
                            className="small accent-text"
                            disabled={!current || busy}
                            onClick={() => current && openDetails(current, c)}
                          >
                            {t.details}
                          </button>
                          {mode === 'live' && current?.terminal && c.state === 'running' && (
                            <button
                              className="small accent-text"
                              onClick={() =>
                                setTerminal({
                                  server: current.id,
                                  serverName: current.name,
                                  container: c.id,
                                  containerName: c.name,
                                })
                              }
                            >
                              {t.terminal}
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
          {rows.length === 0 && <div className="empty">{t.noContainers}</div>}
        </div>
      )}
    </section>
  );
  return (
    <div className="app-shell">
      <aside className={'sidebar ' + (menu ? 'open' : '')}>
        <Logo />
        <div className="workspace">
          <div className="workspace-icon">K</div>
          <div>
            <strong>Kumo Control</strong>
            <small>{mode === 'demo' ? t.demo : t.live}</small>
          </div>
        </div>
        <nav>
          <div className="nav-label">{t.infra}</div>
          {(
            [
              ['dashboard', '◫', t.dashboard],
              ['servers', '▤', t.servers],
              ['imports', '⇪', t.imports],
              ['domains', '⇄', t.domains],
              ['inventory', '▦', t.inventory],
              ['files', '▥', t.files],
              ['monitoring', '∿', t.monitoring],
              ['backups', '⛁', t.backups],
              ['assets', '◷', t.assets],
              ['market', '◎', t.market],
              ['system', '⌘', t.sysTitle],
              ['audit', '≡', t.audit],
              ['users', '◍', t.users],
            ] as const
          )
            .filter(
              ([p]) =>
                (admin || !['domains', 'market', 'audit', 'users', 'assets'].includes(p)) &&
                (manages || !['imports', 'files', 'backups'].includes(p)) &&
                (mode === 'live' || demoPages.includes(p)),
            )
            .map(([p, icon, label]) => (
              <button
                key={p}
                className={'nav-item ' + (page === p ? 'active' : '')}
                onClick={() => choose(p)}
              >
                <span>{icon}</span>
                {label}
                {p === 'monitoring' && openAlerts > 0 && (
                  <b className="nav-badge" aria-label={openAlerts + ' ' + t.alerts}>
                    {openAlerts}
                  </b>
                )}
              </button>
            ))}
          <div className="nav-label">{t.system}</div>
          {mode === 'live' && admin && (home?.available || home?.home) && (
            <button
              className={'nav-item ' + (page === 'home' ? 'active' : '')}
              onClick={() => choose('home')}
            >
              <span>⌂</span>
              {t.home}
            </button>
          )}
          <button
            className={'nav-item ' + (page === 'settings' ? 'active' : '')}
            onClick={() => choose('settings')}
          >
            <span>⚙</span>
            {t.settings}
          </button>
        </nav>
        <div className="sidebar-bottom">
          <div className="version">
            <span className="dot" /> v{VERSION} · Server & Docker
          </div>
          {!showcase && (
            <button className="nav-item" disabled={busy} onClick={exit}>
              <span>↪</span>
              {mode === 'demo' ? t.exitDemo : t.logout}
            </button>
          )}
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <button
            className="icon-button mobile-menu"
            aria-label="Menu"
            onClick={() => setMenu((v) => !v)}
          >
            ☰
          </button>
          <div className="breadcrumbs">
            Kumo Control <span>/</span> {page === 'system' ? t.sysTitle : t[page]}
          </div>
          {headerControls}
          <div className="avatar" title={me?.name}>
            {(me?.name || 'demo')[0].toUpperCase()}
          </div>
        </header>
        <main className="main-content">
          {mode === 'demo' && (
            <div className="demo-banner">
              <div>
                <b>{t.demo}</b> — {t.demoText}
              </div>
              {showcase ? (
                <a className="text-button" href={repository}>
                  GitHub ↗
                </a>
              ) : (
                <button className="text-button" onClick={exit}>
                  {t.exitDemo} ↗
                </button>
              )}
            </div>
          )}
          {error && (
            <div className="alert" role="alert">
              {error}
              <button className="text-button" onClick={() => setError('')}>
                ×
              </button>
            </div>
          )}
          {notice && (
            <div className="success" role="status">
              {notice}
              <button className="text-button" onClick={() => setNotice('')}>
                ×
              </button>
            </div>
          )}
          {mode === 'live' && home?.home?.away && page !== 'home' && (
            <div className="demo-banner">
              <div>
                <b>
                  {t.hoBanner} {home.home.name}.
                </b>{' '}
                {t.hoBannerHelp}
              </div>
              <button className="text-button" onClick={() => openHome(lang, setError)}>
                {t.hoOpen} ↗
              </button>
            </div>
          )}
          {mode === 'live' && update?.available && page !== 'settings' && (
            <div className="demo-banner">
              <div>
                <b>
                  {t.upFound} v{update.available.version}
                </b>
              </div>
              <button className="text-button" onClick={() => choose('settings')}>
                {t.upApply} →
              </button>
            </div>
          )}
          {page === 'home' && mode === 'live' && admin && (
            <HomePage
              servers={servers}
              status={home}
              lang={lang}
              onStatus={loadHome}
              onJob={liveJobState.rememberJob}
              onReturn={() => window.location.reload()}
              onEnable={askTerminal}
            />
          )}
          {(page === 'dashboard' || page === 'servers') && (
            <>
              <div className="page-head">
                <div>
                  <div className="eyebrow">{t.infra}</div>
                  <h1>{page === 'dashboard' ? t.overview : t.servers}</h1>
                  <p>{t.subtitle}</p>
                </div>
                {admin && (
                  <button className="primary" disabled={busy} onClick={add}>
                    ＋ {mode === 'demo' ? t.addDemo : t.connect}
                  </button>
                )}
              </div>
              <div className="summary-grid">
                <div className="summary-card">
                  <span className="summary-icon">▤</span>
                  <div className="muted">{t.fleet}</div>
                  <strong>{servers.length}</strong>
                  <small>{t.registered}</small>
                </div>
                <div className="summary-card">
                  <span className="summary-icon">▦</span>
                  <div className="muted">{t.containers}</div>
                  <strong>{snapshot?.dockerAvailable ? containers.length : '—'}</strong>
                  <small>{current?.name || t.selectServer}</small>
                </div>
                <div className="summary-card">
                  <span className="summary-icon positive">◉</span>
                  <div className="muted">{t.running}</div>
                  <strong>{snapshot?.dockerAvailable ? running : '—'}</strong>
                  <small>{current?.name || '—'}</small>
                </div>
                <div className="summary-card">
                  <span className="summary-icon">◌</span>
                  <div className="muted">{t.stopped}</div>
                  <strong>{snapshot?.dockerAvailable ? containers.length - running : '—'}</strong>
                  <small>{current?.name || '—'}</small>
                </div>
              </div>
              <div className="section-heading">
                <h2>{t.servers}</h2>
                <span className="muted tiny">{t.selectServer}</span>
              </div>
              <div className="server-grid">
                {servers.map((s) => (
                  <button
                    className={'server-card ' + (selected === s.id ? 'selected' : '')}
                    key={s.id}
                    onClick={() => setSelected(s.id)}
                  >
                    <div className="server-top">
                      <span className="resource-icon server-icon">▤</span>
                      <span className={'pill ' + (s.control ? 'green' : 'neutral')}>
                        {s.control ? t.enabled : t.readonly}
                      </span>
                    </div>
                    <strong>{s.name}</strong>
                    <span className="mono muted">
                      {s.host}:{s.port}
                    </span>
                    <div className="server-footer">
                      <span>
                        {jobs.some((j) => j.serverId === s.id && jobActive(j))
                          ? t.jobServerBusy
                          : s.username + ' · SSH'}
                      </span>
                      <span>{selected === s.id ? '●' : '›'}</span>
                    </div>
                  </button>
                ))}
              </div>
              <JobPanel
                onCancel={async (batch) => {
                  try {
                    await api.cancelBatch(batch);
                    notify(t.batchCancelSent);
                  } catch (e) {
                    setError(errorText(e));
                  }
                }}
                jobs={jobs}
                servers={servers}
                lang={lang}
                error={mode === 'live' ? liveJobState.error : ''}
              />
              {!current ? (
                <section className="panel empty">
                  <h2>{t.noServers}</h2>
                  <p>{admin ? t.empty : t.usNoServers}</p>
                  {admin && (
                    <button className="primary" onClick={add}>
                      {mode === 'demo' ? t.addDemo : t.connect}
                    </button>
                  )}
                </section>
              ) : (
                <>
                  <section className="panel server-detail">
                    <div className="detail-head">
                      <div>
                        <div className="eyebrow">{t.selected}</div>
                        <h2>
                          {current.name}{' '}
                          <span className={'pill ' + (snapshot ? 'green' : 'neutral')}>
                            <span className="dot" />
                            {snapshot ? t.online : loading ? t.checking : t.offline}
                          </span>
                        </h2>
                        <p className="muted">
                          {metrics?.os || 'Linux'} · {current.host} ·{' '}
                          {metrics?.cores ? metrics.cores + ' CPU' : 'SSH'}
                        </p>
                      </div>
                      <div className="detail-actions">
                        <button
                          className="secondary"
                          disabled={busy || loading}
                          onClick={refreshData}
                        >
                          ↻ {loading ? t.loading : t.refresh}
                        </button>
                        {admin && (
                          <button
                            className="secondary"
                            disabled={busy || serverBusy}
                            onClick={() => askControl(current)}
                          >
                            {current.control ? t.disable : t.enable}
                          </button>
                        )}
                        {mode === 'live' && current.terminal && (
                          <button
                            className="secondary"
                            onClick={() =>
                              setTerminal({ server: current.id, serverName: current.name })
                            }
                          >
                            &gt;_ {t.terminal}
                          </button>
                        )}
                        {mode === 'live' && admin && (
                          <button
                            className="secondary"
                            disabled={busy}
                            onClick={() =>
                              current.terminal ? revokeTerminal(current) : setGrantFor(current)
                            }
                          >
                            {current.terminal ? t.terminalDisable : t.terminalEnable}
                          </button>
                        )}
                        {admin && (
                          <button
                            className="danger-outline"
                            disabled={busy || serverBusy}
                            onClick={() => askRemove(current)}
                          >
                            {t.unlink}
                          </button>
                        )}
                      </div>
                    </div>
                    {snapshotError && <div className="alert">{snapshotError}</div>}
                    <div className="metrics-grid">
                      <Metric
                        label={t.cpu}
                        value={metrics?.cpu != null ? metrics.cpu.toFixed(1) + '%' : '—'}
                        sub={
                          (metrics?.cores ? metrics.cores + ' CPU' : t.unknown) +
                          (metrics?.temperature ? ' · ' + degrees(metrics.temperature) : '')
                        }
                        progress={metrics?.cpu}
                      />
                      <Metric
                        label={t.memory}
                        value={
                          percent(metrics?.memory) === null ? '—' : percent(metrics?.memory) + '%'
                        }
                        sub={
                          metrics?.memory
                            ? gib(metrics.memory.used) + ' / ' + gib(metrics.memory.total)
                            : t.unknown
                        }
                        progress={percent(metrics?.memory)}
                      />
                      <Metric
                        label={t.disk}
                        value={percent(metrics?.disk) === null ? '—' : percent(metrics?.disk) + '%'}
                        sub={
                          metrics?.disk
                            ? gib(metrics.disk.used) + ' / ' + gib(metrics.disk.total)
                            : t.unknown
                        }
                        progress={percent(metrics?.disk)}
                      />
                      <Metric
                        label={t.uptime}
                        value={
                          metrics?.uptime != null
                            ? Math.floor(metrics.uptime / 86400) +
                              'd ' +
                              Math.floor((metrics.uptime % 86400) / 3600) +
                              'h'
                            : '—'
                        }
                        sub={metrics?.hostname || t.noSample}
                      />
                    </div>
                    <div className="detail-footer">
                      <span>
                        {t.sample}: {metrics ? date(metrics.sampledAt, lang) : t.noSample}
                      </span>
                      {metrics?.network && (
                        <span>
                          {t.netNow}: ↓ {formatRate(metrics.network.received)} · ↑{' '}
                          {formatRate(metrics.network.sent)}
                        </span>
                      )}
                      <span>{mode === 'live' && live.metrics ? t.liveOn : t.autoRefresh}</span>
                    </div>
                    {page === 'servers' && (
                      <div className="server-info">
                        <div>
                          <b>{t.fingerprint}</b>
                          <code>{current.fingerprint}</code>
                        </div>
                        <div>
                          <b>{t.key}</b>
                          <span>{t.noKey}</span>
                        </div>
                      </div>
                    )}
                  </section>
                  {showContainerTable()}
                </>
              )}
            </>
          )}
          {page === 'files' && (
            <FilesPage
              key={mode}
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              onEnable={askTerminal}
              start={folder}
              onUnsaved={(value) => {
                unsaved.current = value;
              }}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'monitoring' && (
            <MonitoringPage
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              onServer={(id, monitor) =>
                setLiveServers((list) => list.map((s) => (s.id === id ? { ...s, monitor } : s)))
              }
              alerts={alerts}
              onAlerts={() => setAlertRound((n) => n + 1)}
              admin={admin}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'market' && (
            <Suspense fallback={<div className="empty">{t.loading}</div>}>
              <MarketPage demo={mode === 'demo'} lang={lang} />
            </Suspense>
          )}
          {page === 'imports' && (
            <ImportPage
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              onEnable={askTerminal}
              onJob={liveJobState.rememberJob}
              onRun={(server, project, file) => setCompose({ server, project, file })}
              round={compose ? 1 : 0}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'domains' && (
            <DomainsPage
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              onEnable={askTerminal}
              onRun={(server, project) => setCompose({ server, project })}
              round={compose ? 1 : 0}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'backups' && (
            <BackupsPage
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              onServer={(id, backup) =>
                setLiveServers((list) => list.map((s) => (s.id === id ? { ...s, backup } : s)))
              }
              onImported={() => void api.servers().then(setLiveServers)}
              admin={admin}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'system' && (
            <SystemPage
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              admin={admin}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'inventory' && (
            <InventoryPage
              servers={servers}
              selected={selected}
              onSelect={setSelected}
              control={!!current?.control}
              containers={snapshot?.containers || []}
              busy={busy || serverBusy}
              onAction={askAction}
              onChanged={() => setRefresh((n) => n + 1)}
              demo={mode === 'demo'}
              lang={lang}
            />
          )}
          {page === 'audit' && (
            <>
              <div className="page-head">
                <div>
                  <h1>{t.auditTitle}</h1>
                  <p>{t.auditSub}</p>
                </div>
                <input
                  type="search"
                  placeholder={t.auFilter}
                  aria-label={t.auFilter}
                  value={auditText}
                  onChange={(e) => setAuditText(e.target.value)}
                />
                <button
                  className="secondary"
                  disabled={!auditShown.length}
                  onClick={() => saveText('kumo-auditoria.csv', auditCsv(auditShown, serverName))}
                >
                  {t.auExport}
                </button>
                {mode === 'live' && (
                  <button
                    className="secondary"
                    disabled={auditLoading}
                    onClick={() => fetchAudit()}
                  >
                    ↻ {t.refreshAudit}
                  </button>
                )}
              </div>
              <section className="panel table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>{t.time}</th>
                      <th>{t.actor}</th>
                      <th>{t.sourceIp}</th>
                      <th>{t.operation}</th>
                      <th>{t.target}</th>
                      <th>{t.result}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {auditShown.map((a, i) => (
                      <tr key={a.id + '-' + i}>
                        <td>{date(a.at, lang)}</td>
                        <td>{a.actor}</td>
                        <td className="mono">{a.sourceIp || '—'}</td>
                        <td>
                          <code>{a.action}</code>
                        </td>
                        <td className="mono">
                          {servers.find((s) => s.id === a.serverId)?.name ||
                            a.serverId.slice(0, 12)}{' '}
                          {a.target.slice(0, 16)}
                        </td>
                        <td>
                          <span
                            className={
                              'pill ' +
                              (a.result === 'ok'
                                ? 'green'
                                : a.result === 'forced'
                                  ? 'job-warning'
                                  : 'neutral')
                            }
                          >
                            {a.result}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {auditList.length === 0 && (
                  <div className="empty">{auditLoading ? t.loading : t.noAudit}</div>
                )}
                {mode === 'live' && auditMore && auditList.length > 0 && (
                  <div className="empty">
                    <button
                      className="secondary"
                      disabled={auditLoading}
                      onClick={() => fetchAudit(auditList[auditList.length - 1].id)}
                    >
                      {t.auditOlder}
                    </button>
                  </div>
                )}
              </section>
            </>
          )}
          {page === 'assets' && mode === 'live' && (
            <Suspense fallback={<div className="empty">{t.loading}</div>}>
              <AssetsPage servers={servers} lang={lang} />
            </Suspense>
          )}
          {page === 'users' && mode === 'live' && me && (
            <Suspense fallback={<div className="empty">{t.loading}</div>}>
              <UsersPage me={me} servers={servers} lang={lang} />
            </Suspense>
          )}
          {page === 'settings' && (
            <>
              <div className="page-head">
                <div>
                  <h1>{t.settings}</h1>
                  <p>Kumo Control · v{VERSION}</p>
                </div>
              </div>
              <section className="panel preferences">
                <label>
                  {t.language}
                  <select value={lang} onChange={(e) => setLang(e.target.value as Language)}>
                    <option value="en">{t.english}</option>
                    <option value="es">{t.spanish}</option>
                    <option value="ja">{t.japanese}</option>
                  </select>
                </label>
                {lang === 'ja' && <p className="muted tiny">{t.languageDraft}</p>}
                <label>
                  {t.theme}
                  <select
                    value={theme}
                    onChange={(e) => setTheme(e.target.value as 'dark' | 'light')}
                  >
                    <option value="dark">{t.dark}</option>
                    <option value="light">{t.light}</option>
                  </select>
                </label>
                <div>
                  {t.mode}
                  <span className="pill neutral">{mode === 'demo' ? t.demo : t.live}</span>
                </div>
              </section>
              {mode === 'live' && admin && update && (
                <UpdatePanel status={update} lang={lang} onStatus={setUpdate} />
              )}
              {mode === 'live' && me && (
                <Suspense fallback={<div className="empty">{t.loading}</div>}>
                  <AccountPanel
                    me={me}
                    lang={lang}
                    onChange={() =>
                      api
                        .session()
                        .then(setMe)
                        .catch((e) => setError(errorText(e)))
                    }
                  />
                </Suspense>
              )}
            </>
          )}
          <footer className="main-footer">
            <span>Kumo Control · v{VERSION}</span>
            <span>{mode === 'demo' ? t.stopNotice : 'Self-hosted · Apache-2.0'}</span>
          </footer>
        </main>
      </div>
      {reg && (
        <div className="overlay" role="presentation">
          <section
            className="modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="registration-title"
          >
            <div className="modal-title">
              <h2 id="registration-title">{t.connect}</h2>
              <button
                className="icon-button"
                disabled={busy}
                onClick={() => {
                  setReg(null);
                  setError('');
                }}
                aria-label={t.close}
              >
                ×
              </button>
            </div>
            <form onSubmit={register}>
              <div className="form-grid">
                <label>
                  {t.name}
                  <input
                    autoFocus
                    required
                    maxLength={80}
                    value={reg.name}
                    onChange={(e) => setReg({ ...reg, name: e.target.value })}
                  />
                </label>
                <label>
                  {t.host}
                  <input
                    required
                    value={reg.host}
                    onChange={(e) => setReg({ ...reg, host: e.target.value })}
                    placeholder="server.example.com"
                  />
                </label>
                <label>
                  {t.port}
                  <input
                    type="number"
                    min={1}
                    max={65535}
                    required
                    value={reg.port}
                    onChange={(e) => setReg({ ...reg, port: Number(e.target.value) })}
                  />
                </label>
                <label>
                  {t.user}
                  <input
                    required
                    value={reg.username}
                    onChange={(e) => setReg({ ...reg, username: e.target.value })}
                    placeholder="kumo"
                  />
                </label>
              </div>
              <label>
                {t.fingerprint}
                <input
                  required
                  value={reg.fingerprint}
                  onChange={(e) => setReg({ ...reg, fingerprint: e.target.value })}
                  placeholder="SHA256:…"
                  spellCheck={false}
                />
              </label>
              <label>
                {t.key}
                <textarea
                  required
                  rows={5}
                  maxLength={32768}
                  value={reg.privateKey}
                  onChange={(e) => setReg({ ...reg, privateKey: e.target.value })}
                  spellCheck={false}
                  autoComplete="off"
                />
              </label>
              <p className="muted tiny">{t.keyHelp}</p>
              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={reg.control}
                  onChange={(e) => setReg({ ...reg, control: e.target.checked })}
                />
                {t.allow}
              </label>
              {error && (
                <div className="alert" role="alert">
                  {error}
                </div>
              )}
              <div className="modal-footer">
                <button
                  type="button"
                  className="secondary"
                  disabled={busy}
                  onClick={() => {
                    setReg(null);
                    setError('');
                  }}
                >
                  {t.cancel}
                </button>
                <button className="primary" disabled={busy}>
                  {busy ? t.checking : t.register}
                </button>
              </div>
            </form>
          </section>
        </div>
      )}
      {confirmation && (
        <div className="overlay">
          <section
            className="modal narrow"
            role="dialog"
            aria-modal="true"
            aria-labelledby="confirm-title"
          >
            <h2 id="confirm-title">{confirmation.title}</h2>
            <p className="confirm-target">{confirmation.target}</p>
            <p className="muted">{confirmation.message}</p>
            {confirmation.warning && (
              <div className="alert timeout-warning" role="alert">
                {confirmation.warning}
              </div>
            )}
            {confirmation.typeName && (
              <label className="permission-field">
                {t.typeName} <strong className="mono">{confirmation.typeName}</strong>
                <input
                  autoFocus
                  autoComplete="off"
                  spellCheck={false}
                  value={typedName}
                  onChange={(e) => setTypedName(e.target.value)}
                />
              </label>
            )}
            <div className="modal-footer">
              <button className="secondary" disabled={busy} onClick={() => setConfirmation(null)}>
                {t.cancel}
              </button>
              <button
                className="primary"
                disabled={busy || (!!confirmation.typeName && typedName !== confirmation.typeName)}
                onClick={confirm}
              >
                {busy ? t.loading : confirmation.warning ? t.confirmRisk : t.confirm}
              </button>
            </div>
          </section>
        </div>
      )}
      {terminal && (
        <TerminalDialog target={terminal} lang={lang} onClose={() => setTerminal(null)} />
      )}
      {grantFor && (
        <TerminalPermissionDialog
          serverName={grantFor.name}
          lang={lang}
          onGrant={(password) => grantTerminal(grantFor, password)}
          onClose={() => setGrantFor(null)}
        />
      )}
      {compose && !grantFor && servers.some((s) => s.id === compose.server) && (
        <ComposeDialog
          key={compose.server + compose.project}
          server={servers.find((s) => s.id === compose.server)!}
          servers={servers}
          project={compose.project}
          file={compose.file}
          busy={liveJobState.jobs.some((j) => j.serverId === compose.server && jobActive(j))}
          lang={lang}
          onJob={liveJobState.rememberJob}
          onGrant={() => askTerminal(servers.find((s) => s.id === compose.server)!)}
          onFolder={(path) => {
            setSelected(compose.server);
            choose('files');
            setFolder(path);
            setCompose(null);
          }}
          onClose={() => setCompose(null)}
        />
      )}
      {projectAction && (
        <ProjectActionDialog
          target={projectAction}
          lang={lang}
          load={async () => {
            const { server, project, action } = projectAction;
            if (mode === 'demo') return { plan: demoPlan(demo, server, project, action) };
            try {
              return { plan: await api.projectPlan(server, project, action) };
            } catch (e) {
              return { error: errorText(e) };
            }
          }}
          run={async (ids, accepted, name) => {
            const { server, project, action } = projectAction;
            try {
              if (mode === 'demo')
                setDemo((d) => ids.reduce((s, id) => applyDemoAction(s, server, id, action), d));
              else {
                const list = await api.projectAction(server, project, action, ids, accepted, name);
                list.forEach(liveJobState.rememberJob);
              }
            } catch (e) {
              return errorText(e);
            }
            setProjectAction(null);
            notify(t.jobAccepted);
            return '';
          }}
          onClose={() => setProjectAction(null)}
        />
      )}
      {review && !detail && !confirmation && (
        <ProjectDialog
          view={review}
          lang={lang}
          load={async (c) => {
            if (mode === 'demo') return { data: demoDetails(c) };
            try {
              return { data: await api.details(review.server, c.id) };
            } catch (e) {
              return { error: errorText(e) };
            }
          }}
          onDetails={(c) => {
            const s = servers.find((x) => x.id === review.server);
            setReview(null);
            if (s) void openDetails(s, c);
          }}
          onClose={() => setReview(null)}
        />
      )}
      {detail && (
        <DetailsDialog
          view={detail}
          lang={lang}
          onProtect={(value) => {
            const s = servers.find((x) => x.id === detail.server);
            if (s)
              askProtection(s, { id: detail.id, name: detail.data?.name || detail.name }, value);
          }}
          onClose={() => setDetail(null)}
        />
      )}
      {logView && (
        <LogsDialog
          key={logView.server + logView.id}
          target={logView}
          lang={lang}
          onClose={() => setLogView(null)}
        />
      )}
    </div>
  );
}
const tab = parseTerminalHash(location.hash);
createRoot(document.getElementById('root')!).render(tab ? <TerminalPage {...tab} /> : <App />);
