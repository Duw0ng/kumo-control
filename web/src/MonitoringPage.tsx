import { useEffect, useState } from 'react';
import type { Alert, History, Server, WebCheck } from './types';
import { api } from './api';
import { describeCode, formatApiError } from './api-errors';
import { LineChart } from './LineChart';
import { niceMax } from './chart';
import { degrees, formatBytes, formatCpu, formatRate } from './usage';
import { demoHistory } from './demo';
import { MailPanel } from './MailPanel';
import { TelegramPanel } from './TelegramPanel';
import { copy, localeOf, type Language } from './i18n';

type Range = '1h' | '24h' | '7d';
const spans: Record<Range, number> = { '1h': 3600e3, '24h': 86400e3, '7d': 604800e3 };

export function MonitoringPage({
  servers,
  selected,
  onSelect,
  onServer,
  alerts,
  onAlerts,
  demo,
  admin,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  onServer: (id: string, monitor: boolean) => void;
  alerts: Alert[];
  onAlerts: () => void;
  demo: boolean;
  admin: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const server = servers.find((s) => s.id === selected);
  const [range, setRange] = useState<Range>('24h');
  const [container, setContainer] = useState('');
  const [data, setData] = useState<{ key: string; at: number; value: History } | null>(null);
  const [stale, setStale] = useState(false);
  const [table, setTable] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const key = [selected, range, container].join();
  useEffect(() => setContainer(''), [selected]);
  useEffect(() => {
    if (!selected) return;
    if (demo) return setData({ key, at: Date.now(), value: demoHistory(spans[range], container) });
    let active = true;
    const load = () => {
      if (document.hidden) return;
      setStale(true);
      api
        .history(selected, range, container)
        .then((value) => {
          if (!active) return;
          setData({ key, at: Date.now(), value });
          setError('');
        })
        .catch((e) => active && setError(formatApiError(e, lang)))
        .finally(() => active && setStale(false));
    };
    load();
    const timer = setInterval(load, 60000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [key, demo]);

  const toggle = async () => {
    if (!server) return;
    setBusy(true);
    try {
      await api.monitor(server.id, !server.monitor);
      onServer(server.id, !server.monitor);
      onAlerts();
      setError('');
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  // Keep the previous drawing while the next one loads.
  const history = data?.value;
  const to = data?.at || Date.now();
  const from = to - spans[range];
  const locale = localeOf(lang);
  const time = (at: number) =>
    new Date(at).toLocaleString(
      locale,
      range === '7d'
        ? { day: 'numeric', month: 'short', hour: '2-digit', hour12: false }
        : { hour: '2-digit', minute: '2-digit', hour12: false },
    );
  const points = history?.points || [];
  const series = (pick: (p: History['points'][number]) => number | null | undefined) =>
    points.map((p) => ({ at: Date.parse(p.at), value: pick(p) ?? null }));
  const values = (pick: (p: History['points'][number]) => number | null | undefined) =>
    points.flatMap((p) => pick(p) ?? []);
  const last = points.at(-1);
  const hot = !container && points.some((p) => p.temperature != null);
  // One scale for both directions, so that they can be compared.
  const traffic = niceMax([1024, ...values((p) => p.received), ...values((p) => p.sent)], 2);
  const common = { from, to, interval: history?.interval || 60, time, empty: t.monNoData };
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.monitoring}</h1>
          <p>{t.monSub}</p>
        </div>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <AlertList alerts={alerts} servers={servers} lang={lang} />
      <section className="panel monitor-panel">
        <div className="panel-head">
          <div className="filters">
            <select
              aria-label={t.servers}
              value={selected}
              onChange={(e) => onSelect(e.target.value)}
            >
              {servers.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
            <div className="tabs" role="group" aria-label={t.monRange}>
              {(['1h', '24h', '7d'] as const).map((r) => (
                <button
                  key={r}
                  aria-pressed={range === r}
                  className={'small ' + (range === r ? 'active' : '')}
                  onClick={() => setRange(r)}
                >
                  {r === '1h' ? t.mon1h : r === '24h' ? t.mon24h : t.mon7d}
                </button>
              ))}
            </div>
            <select
              aria-label={t.monWhat}
              value={container}
              onChange={(e) => setContainer(e.target.value)}
            >
              <option value="">{t.monWhole}</option>
              {[
                ...new Set([...(history?.containers || []), ...(container ? [container] : [])]),
              ].map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
            <button className="small" aria-pressed={table} onClick={() => setTable(!table)}>
              {table ? t.monCharts : t.monTable}
            </button>
          </div>
          {server && admin && !demo && (
            <button
              className={server.monitor ? 'secondary' : 'primary'}
              disabled={busy}
              onClick={toggle}
            >
              {server.monitor ? t.monDisable : t.monEnable}
            </button>
          )}
        </div>
        <p className="muted tiny monitor-note">
          {demo ? (
            t.demoNotice
          ) : server?.monitor ? (
            <>
              <span className="live-dot" />
              {t.monOn}
            </>
          ) : (
            t.monOff
          )}
        </p>
        {table ? (
          <div className="table-scroll monitor-table" tabIndex={0}>
            <table>
              <thead>
                <tr>
                  <th>{t.monTime}</th>
                  <th>{t.monCpuAvg}</th>
                  <th>{t.monCpuMax}</th>
                  <th>{t.memory}</th>
                  {!container && <th>{t.disk}</th>}
                  {!container && <th>{t.monReceived}</th>}
                  {!container && <th>{t.monSent}</th>}
                  {hot && <th>{t.monHeatMax}</th>}
                </tr>
              </thead>
              <tbody>
                {[...points].reverse().map((p) => (
                  <tr key={p.at}>
                    <td>{new Date(p.at).toLocaleString(locale)}</td>
                    <td>{p.cpu === null ? '—' : formatCpu(p.cpu)}</td>
                    <td>{p.cpuMax === null ? '—' : formatCpu(p.cpuMax)}</td>
                    <td>{p.memory === null ? '—' : formatBytes(p.memory)}</td>
                    {!container && <td>{p.disk == null ? '—' : formatBytes(p.disk)}</td>}
                    {!container && <td>{p.received == null ? '—' : formatRate(p.received)}</td>}
                    {!container && <td>{p.sent == null ? '—' : formatRate(p.sent)}</td>}
                    {hot && <td>{p.temperature == null ? '—' : degrees(p.temperature)}</td>}
                  </tr>
                ))}
              </tbody>
            </table>
            {!points.length && <p className="muted jobs-empty">{t.monNoData}</p>}
          </div>
        ) : (
          <div className={'charts' + (stale && data?.key !== key ? ' stale' : '')}>
            <LineChart
              {...common}
              title={t.monCpu}
              points={series((p) => p.cpu)}
              max={container ? Math.min(100, niceMax(values((p) => p.cpu))) : 100}
              format={(n) => (n >= 10 || n === 0 ? n.toFixed(0) : n.toFixed(1)) + '%'}
            />
            <LineChart
              {...common}
              title={
                t.memory +
                (last?.total && !container ? ' · ' + t.monOf + ' ' + formatBytes(last.total) : '')
              }
              points={series((p) => p.memory)}
              max={
                (!container && last?.total) ||
                niceMax(
                  values((p) => p.memory),
                  2,
                )
              }
              format={formatBytes}
            />
            {!container && (
              <LineChart
                {...common}
                title={
                  t.disk +
                  (last?.diskTotal ? ' · ' + t.monOf + ' ' + formatBytes(last.diskTotal) : '')
                }
                points={series((p) => p.disk)}
                max={
                  last?.diskTotal ||
                  niceMax(
                    values((p) => p.disk),
                    2,
                  )
                }
                format={formatBytes}
              />
            )}
            {!container && (
              <LineChart
                {...common}
                title={t.monReceived}
                points={series((p) => p.received)}
                max={traffic}
                format={formatRate}
              />
            )}
            {!container && (
              <LineChart
                {...common}
                title={t.monSent}
                points={series((p) => p.sent)}
                max={traffic}
                format={formatRate}
              />
            )}
            {hot && (
              <LineChart
                {...common}
                title={t.monHeat}
                points={series((p) => p.temperature)}
                max={100}
                format={degrees}
              />
            )}
          </div>
        )}
      </section>
      {admin && !demo && <WebChecks lang={lang} onAlerts={onAlerts} />}
      {admin && !demo && <Notifications lang={lang} />}
    </>
  );
}

function AlertList({
  alerts,
  servers,
  lang,
}: {
  alerts: Alert[];
  servers: Server[];
  lang: Language;
}) {
  const t = copy[lang];
  const [all, setAll] = useState(false);
  const open = alerts.filter((a) => !a.closedAt);
  const closed = alerts.filter((a) => a.closedAt);
  const names: Record<string, string> = {
    server_unreachable: t.alUnreachable,
    disk_high: t.alDisk,
    memory_high: t.alMemory,
    cpu_high: t.alCpu,
    container_down: t.alDown,
    container_unhealthy: t.alUnhealthy,
    container_restarting: t.alRestarting,
    web_down: t.alWeb,
    certificate_expiring: t.alCertificate,
    backup_failed: t.alBackup,
    deploy_failed: t.alDeploy,
    task_failed: t.alTask,
    backup_test: t.alRestoreTest,
    renewal_due: t.alRenewal,
    temperature_high: t.alHot,
    backup_offsite: t.alOffsite,
  };
  const cause = (v = '') =>
    ({
      dns: t.webDns,
      certificate: t.webCertificate,
      timeout: t.webTimeout,
      connection: t.webConnection,
    })[v] || (/^(ssh|docker|remote|backup)_/.test(v) ? describeCode(v, lang) : v);
  const when = (v: string) =>
    new Date(v).toLocaleString(localeOf(lang), {
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    });
  const row = (a: Alert) => (
    <li key={a.id} className={a.closedAt ? 'closed' : 'open'}>
      <b>{a.closedAt ? '✓ ' + t.alSolved : '⚠ ' + t.alOpen}</b>
      <span>
        {names[a.kind] || a.kind}
        {a.target && <strong> {a.target}</strong>}
        <small>
          {[servers.find((s) => s.id === a.serverId)?.name, cause(a.value)]
            .filter(Boolean)
            .join(' · ')}
        </small>
      </span>
      <time>
        {when(a.openedAt)}
        {a.closedAt && ' → ' + when(a.closedAt)}
      </time>
    </li>
  );
  return (
    <section className="panel" aria-label={t.alerts}>
      <div className="panel-head">
        <h2>
          {t.alerts} <span className="count">{open.length}</span>
        </h2>
        {closed.length > 0 && (
          <button className="small" aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? t.alHide : t.alHistory + ' (' + closed.length + ')'}
          </button>
        )}
      </div>
      <ul className="alerts" aria-live="polite">
        {open.map(row)}
        {!open.length && <li className="muted">{t.alNone}</li>}
        {all && closed.map(row)}
      </ul>
    </section>
  );
}

function WebChecks({ lang, onAlerts }: { lang: Language; onAlerts: () => void }) {
  const t = copy[lang];
  const [list, setList] = useState<WebCheck[] | null>(null);
  const [url, setUrl] = useState('https://');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const load = () =>
    api
      .checks()
      .then(setList)
      .catch((e) => setError(formatApiError(e, lang)));
  useEffect(() => {
    void load();
    const timer = setInterval(() => !document.hidden && void load(), 15000);
    return () => clearInterval(timer);
  }, []);
  const act = async (work: () => Promise<unknown>) => {
    setBusy(true);
    setError('');
    try {
      await work();
      await load();
      onAlerts();
      return true;
    } catch (e) {
      setError(formatApiError(e, lang));
      return false;
    } finally {
      setBusy(false);
    }
  };
  const failure: Record<string, string> = {
    dns: t.webDns,
    certificate: t.webCertificate,
    timeout: t.webTimeout,
    connection: t.webConnection,
  };
  const days = (v: string) => Math.floor((Date.parse(v) - Date.now()) / 86400e3);
  return (
    <section className="panel" aria-label={t.webChecks}>
      <div className="panel-head">
        <div>
          <h2>{t.webChecks}</h2>
          <p className="muted tiny">{t.webHelp}</p>
        </div>
        <form
          className="filters"
          onSubmit={async (e) => {
            e.preventDefault();
            if (await act(() => api.addCheck(url.trim()))) setUrl('https://');
          }}
        >
          <input
            type="url"
            required
            aria-label={t.webAddress}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <button className="secondary" disabled={busy || url.length < 10}>
            {t.webAdd}
          </button>
        </form>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <div className="table-scroll">
        <table>
          <tbody>
            {list?.map((c) => (
              <tr key={c.id}>
                <td>
                  <strong>{c.url}</strong>
                </td>
                <td>
                  {!c.checkedAt ? (
                    <span className="pill neutral">{t.webPending}</span>
                  ) : c.ok ? (
                    <span className="pill green">✓ {t.webOk}</span>
                  ) : (
                    <span className="pill job-warning">
                      ⚠ {failure[c.error || ''] || 'HTTP ' + c.status}
                    </span>
                  )}
                </td>
                <td className="muted">{c.checkedAt && c.millis ? c.millis + ' ms' : ''}</td>
                <td className="muted">
                  {c.certExpires && t.webCertDays + ' ' + days(c.certExpires) + ' ' + t.webDays}
                </td>
                <td>
                  <button
                    className="small"
                    disabled={busy}
                    aria-label={t.webDelete + ' ' + c.url}
                    onClick={() => act(() => api.deleteCheck(c.id))}
                  >
                    {t.webDelete}
                  </button>
                </td>
              </tr>
            ))}
            {list?.length === 0 && (
              <tr>
                <td className="muted">{t.webNone}</td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function Notifications({ lang }: { lang: Language }) {
  const t = copy[lang];
  const [on, setOn] = useState<boolean | null>(null);
  const [bot, setBot] = useState('');
  const [mail, setMail] = useState('');
  const [until, setUntil] = useState<string | null>(null);
  const [url, setUrl] = useState('');
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api
      .notifications()
      .then((r) => {
        setOn(r.discord);
        setBot(r.telegram);
        setMail(r.mail);
        setUntil(r.silentUntil || null);
      })
      .catch((e) => setError(formatApiError(e, lang)));
  }, []);
  const act = async (work: () => Promise<string>) => {
    setBusy(true);
    setError('');
    setMessage('');
    try {
      setMessage(await work());
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const save = (value: string) =>
    act(async () => {
      setOn((await api.setNotifications(value, lang)).discord);
      setUrl('');
      return value ? t.disSaved : t.disRemoved;
    });
  return (
    <section className="panel" aria-label={t.disTitle}>
      <div className="panel-head">
        <div>
          <h2>
            {t.disTitle}{' '}
            {on !== null && (
              <span className={'pill ' + (on ? 'green' : 'neutral')}>
                {on ? t.disOn : t.disOff}
              </span>
            )}
          </h2>
          <p className="muted tiny">{t.disHelp}</p>
        </div>
        <form
          className="filters"
          onSubmit={(e) => {
            e.preventDefault();
            void save(url.trim());
          }}
        >
          <input
            type="password"
            autoComplete="off"
            required
            aria-label={t.disAddress}
            placeholder={t.disAddress}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <button className="secondary" disabled={busy || !url}>
            {t.disSave}
          </button>
          {on && (
            <>
              <button
                type="button"
                className="secondary"
                disabled={busy}
                onClick={() =>
                  act(async () => {
                    await api.testNotification();
                    return t.disSent;
                  })
                }
              >
                {t.disTest}
              </button>
              <button type="button" className="secondary" disabled={busy} onClick={() => save('')}>
                {t.disRemove}
              </button>
            </>
          )}
        </form>
      </div>
      {on !== null && <TelegramPanel name={bot} lang={lang} onChange={setBot} />}
      {on !== null && <MailPanel to={mail} lang={lang} onChange={setMail} />}
      {(on || bot || mail) && (
        <div className="monitor-note">
          <b>{t.siTitle}</b> <span className="muted tiny">{t.siHelp}</span>
          <div className="action-row">
            {until && Date.parse(until) > Date.now() ? (
              <>
                <span className="pill job-warning">
                  {t.siUntil} {new Date(until).toLocaleString(lang)}
                </span>
                <button
                  className="secondary small"
                  disabled={busy}
                  onClick={() =>
                    act(async () => {
                      setUntil((await api.silence(0)).silentUntil);
                      return t.rsDone;
                    })
                  }
                >
                  {t.siEnd}
                </button>
              </>
            ) : (
              [1, 8, 24].map((h) => (
                <button
                  key={h}
                  className="secondary small"
                  disabled={busy}
                  onClick={() =>
                    act(async () => {
                      setUntil((await api.silence(h)).silentUntil);
                      return t.rsDone;
                    })
                  }
                >
                  {h} {t.siHours}
                </button>
              ))
            )}
          </div>
        </div>
      )}
      {message && (
        <p className="muted tiny monitor-note" role="status">
          {message}
        </p>
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
    </section>
  );
}
