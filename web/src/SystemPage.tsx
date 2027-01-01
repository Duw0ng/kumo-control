import { useEffect, useState } from 'react';
import type { Container, Server, SystemInfo } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';
import { FirewallPanel } from './FirewallPanel';
import { LinuxUsersPanel } from './LinuxUsersPanel';
import { TasksPanel } from './TasksPanel';
import { ServiceDialog } from './ServiceDialog';
import { ago, publishedBy } from './system';

type Tab = 'services' | 'ports' | 'processes' | 'updates' | 'tasks' | 'users' | 'firewall';

export function SystemPage({
  servers,
  selected,
  onSelect,
  demo,
  admin,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  demo: boolean;
  admin: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const [data, setData] = useState<{ system: SystemInfo; containers: Container[] } | null>(null);
  const [error, setError] = useState('');
  const [tab, setTab] = useState<Tab>('services');
  const [filter, setFilter] = useState('');
  const [round, setRound] = useState(0);
  useEffect(() => {
    let active = true;
    setData(null);
    setError('');
    if (demo || !selected) return;
    Promise.all([
      api.system(selected),
      // Only to name the container behind a port, so it may fail.
      api
        .snapshot(selected)
        .then((s) => s.containers)
        .catch(() => []),
    ])
      .then(([system, containers]) => active && setData({ system, containers }))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [selected, demo, round, lang]);
  const [service, setService] = useState('');
  const server = servers.find((x) => x.id === selected);
  // The log can hold private data, so it takes the same level as the files.
  const manage = !!server && (!server.level || server.level === 'manage');
  const s = data?.system;
  const unknown = <p className="muted jobs-empty">{t.sysUnknown}</p>;
  const match = (...values: string[]) =>
    values.join(' ').toLowerCase().includes(filter.trim().toLowerCase());
  const failed = s?.services?.filter((x) => x.state === 'failed').length || 0;
  const open = s?.ports?.filter((p) => p.scope === 'all').length;
  const rows = (cells: React.ReactNode[][], heads: string[]) => (
    <div className="table-scroll">
      <table>
        <thead>
          <tr>
            {heads.map((h) => (
              <th key={h}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {cells.map((row, i) => (
            <tr key={i}>
              {row.map((c, j) => (
                <td key={j}>{c}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {!cells.length && <p className="muted jobs-empty">{t.sysNone}</p>}
    </div>
  );
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.sysTitle}</h1>
          <p>{t.sysSub}</p>
        </div>
        {!demo && (
          <div className="action-row">
            <select
              aria-label={t.servers}
              value={selected}
              onChange={(e) => onSelect(e.target.value)}
            >
              {servers.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </select>
            <button
              className="secondary"
              disabled={!selected || (!data && !error)}
              onClick={() => setRound((n) => n + 1)}
            >
              ↻ {t.refresh}
            </button>
          </div>
        )}
      </div>
      {demo && <div className="empty">{t.notInDemo}</div>}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!demo && !error && !s && <div className="empty">{t.loading}</div>}
      {s && (
        <>
          <div className="summary-grid">
            <div className="summary-card">
              <div className="muted">{t.sysFailed}</div>
              <strong>{s.services ? failed : '—'}</strong>
            </div>
            <div className="summary-card">
              <div className="muted">{t.sysOpen}</div>
              <strong>{open ?? '—'}</strong>
            </div>
            <div className="summary-card">
              <div className="muted">{t.sysSecurity}</div>
              <strong>{s.updates ? s.updates.security : '—'}</strong>
            </div>
            <div className="summary-card">
              <div className="muted">{t.sysReboot}</div>
              <strong>{s.updates ? (s.updates.rebootRequired ? t.sysYes : t.sysNo) : '—'}</strong>
            </div>
          </div>
          <section className="panel">
            <div className="panel-head">
              <div className="tabs" role="group" aria-label={t.sysTitle}>
                {(
                  [
                    ['services', t.sysServices],
                    ['ports', t.ports],
                    ['processes', t.sysProcesses],
                    ['updates', t.sysUpdates],
                    ...(manage
                      ? ([
                          ['tasks', t.tkTitle],
                          ['users', t.luTitle],
                          ['firewall', t.fwTitle],
                        ] as const)
                      : []),
                  ] as const
                ).map(([id, label]) => (
                  <button
                    key={id}
                    aria-pressed={tab === id}
                    className={'small ' + (tab === id ? 'active' : '')}
                    onClick={() => {
                      setTab(id);
                      setFilter('');
                    }}
                  >
                    {label}
                  </button>
                ))}
              </div>
              {!['firewall', 'tasks', 'users'].includes(tab) && (
                <input
                  type="search"
                  aria-label={t.sysFilter}
                  placeholder={t.sysFilter}
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                />
              )}
            </div>
            {tab === 'tasks' && server && (
              <TasksPanel key={server.id + round} server={server} lang={lang} />
            )}
            {tab === 'users' && server && (
              <LinuxUsersPanel key={server.id + round} server={server} lang={lang} />
            )}
            {tab === 'firewall' && server && (
              <FirewallPanel
                key={server.id + round}
                server={server}
                ports={s.ports}
                admin={admin}
                lang={lang}
              />
            )}
            {tab === 'services' &&
              (s.services
                ? rows(
                    s.services
                      .filter((x) => match(x.name, x.description))
                      .map((x) => [
                        <>
                          <b>{x.name}</b>
                          <small className="muted block">{x.description}</small>
                        </>,
                        <span
                          className={
                            'pill ' +
                            (x.state === 'failed' ? 'bad' : x.state === 'active' ? 'ok' : 'neutral')
                          }
                        >
                          {{ failed: t.sysStFailed, active: t.sysStActive, inactive: t.sysStOff }[
                            x.state
                          ] || x.state}{' '}
                          · {x.detail}
                        </span>,
                        manage && (
                          <button
                            className="secondary small"
                            aria-label={t.svManage + ' ' + x.name}
                            onClick={() => setService(x.name)}
                          >
                            {t.svManage}
                          </button>
                        ),
                      ]),
                    [t.name, t.state, ''],
                  )
                : unknown)}
            {tab === 'ports' &&
              (s.ports ? (
                <>
                  <p className="muted tiny monitor-note">{t.sysPortsHelp}</p>
                  {rows(
                    s.ports
                      .map((p) => {
                        const owner = publishedBy(data.containers, p.protocol, p.port);
                        return { p, owner };
                      })
                      .filter(({ p, owner }) => match(String(p.port), p.process || '', owner))
                      .map(({ p, owner }) => [
                        <b>
                          {p.port}/{p.protocol}
                        </b>,
                        <>
                          <span className={'pill ' + (p.scope === 'all' ? 'warn' : 'neutral')}>
                            {{ all: t.sysAll, local: t.sysLocal, specific: t.sysOne }[p.scope]}
                          </span>
                          <small className="muted block">{p.addresses.join(', ')}</small>
                        </>,
                        owner ? `${t.sysContainer} ${owner}` : p.process || t.sysHidden,
                      ]),
                    [t.sysPort, t.sysScope, t.sysOwner],
                  )}
                </>
              ) : (
                unknown
              ))}
            {tab === 'processes' &&
              (s.processes ? (
                <>
                  <p className="muted tiny monitor-note">{t.sysProcHelp}</p>
                  {rows(
                    s.processes
                      .filter((x) => match(x.name, x.user, String(x.pid)))
                      .map((x) => [
                        <>
                          <b>{x.name}</b>
                          <small className="muted block">
                            {x.user} · PID {x.pid}
                          </small>
                        </>,
                        formatBytes(x.memory),
                        x.cpu.toFixed(1) + ' %',
                        ago(x.seconds),
                      ]),
                    [t.sysProcess, t.memory, t.sysCpu, t.sysAge],
                  )}
                </>
              ) : (
                unknown
              ))}
            {tab === 'updates' &&
              (s.updates ? (
                <>
                  <p className="muted tiny monitor-note">
                    {s.updates.total} {t.sysPending}{' '}
                    {s.updates.checkedAt &&
                      t.sysChecked +
                        ' ' +
                        new Date(s.updates.checkedAt).toLocaleString(
                          lang === 'es' ? 'es-419' : 'en-GB',
                          { dateStyle: 'medium', timeStyle: 'short' },
                        ) +
                        '.'}{' '}
                    {t.sysUpdatesHelp}
                    {s.updates.total > s.updates.packages.length && ' ' + t.sysPart}
                  </p>
                  {rows(
                    s.updates.packages
                      .filter((x) => match(x.name))
                      .map((x) => [
                        <b>{x.name}</b>,
                        `${x.from} → ${x.to}`,
                        x.security ? <span className="pill warn">{t.sysSecurityOne}</span> : '',
                      ]),
                    [t.name, t.sysVersion, t.sysKind],
                  )}
                </>
              ) : (
                <p className="muted jobs-empty">{t.sysNoApt}</p>
              ))}
          </section>
        </>
      )}
      {service && server && (
        <ServiceDialog
          server={server}
          name={service}
          lang={lang}
          onClose={(changed) => {
            setService('');
            if (changed) setRound((n) => n + 1);
          }}
        />
      )}
    </>
  );
}
