import { useCallback, useEffect, useState } from 'react';
import type { HomePlan, HomeStatus, Job, Server } from './types';
import { api } from './api';
import { describeCode, formatApiError } from './api-errors';
import { jobActive } from './job-state';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

// The tab is opened before asking: a browser blocks the ones that come later.
export async function openHome(lang: Language, fail: (text: string) => void) {
  const tab = window.open('about:blank');
  try {
    const { address } = await api.openHome();
    if (!tab) {
      window.location.assign(address);
      return;
    }
    tab.opener = null;
    tab.location.replace(address);
  } catch (e) {
    tab?.close();
    fail(formatApiError(e, lang));
  }
}

// Puts Kumo itself in a server, so that it works with this computer off.
export function HomePage({
  servers,
  status,
  lang,
  onStatus,
  onJob,
  onReturn,
  onEnable,
}: {
  servers: Server[];
  status: HomeStatus | null;
  lang: Language;
  onStatus: () => void;
  onJob: (j: Job) => void;
  onReturn: () => void;
  onEnable: (s: Server) => void;
}) {
  const t = copy[lang];
  const home = status?.home || null;
  const [id, setId] = useState(home?.server || (servers.length === 1 ? servers[0].id : ''));
  const server = servers.find((s) => s.id === id);
  const allowed = !!server?.terminal && server.control;
  const [plan, setPlan] = useState<HomePlan | null>(null);
  const [mode, setMode] = useState<'private' | 'domain'>(home?.mode || 'private');
  const [host, setHost] = useState(home?.host || '');
  const [password, setPassword] = useState('');
  const [job, setJob] = useState<Job | null>(null);
  const [output, setOutput] = useState('');
  const [sending, setSending] = useState(false);
  const [returning, setReturning] = useState(false);
  const [without, setWithout] = useState(false);
  const [error, setError] = useState('');
  const running = !!job && jobActive(job);
  useEffect(() => {
    if (!home) return;
    setId(home.server);
    setMode(home.mode);
    setHost(home.host || '');
  }, [home?.server, home?.mode, home?.host]);
  const look = useCallback(() => {
    setPlan(null);
    if (!id || !allowed) return () => {};
    let active = true;
    api
      .homePlan(id)
      .then((p) => active && setPlan(p))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [id, allowed, lang]);
  useEffect(look, [look]);
  useEffect(() => {
    if (!job || !running) return;
    const timer = window.setInterval(async () => {
      try {
        const [now, text] = await Promise.all([
          api.job(job.id),
          api.jobOutput(job.id).catch(() => null),
        ]);
        if (text) setOutput(text.text);
        setJob(now);
        if (!jobActive(now)) {
          onStatus();
          look();
        }
      } catch {
        // The next turn asks again.
      }
    }, 1500);
    return () => window.clearInterval(timer);
  }, [job, running, onStatus, look]);
  const problems: Record<string, string> = {
    arch: t.hoArch,
    docker: t.hoDocker,
    compose: t.mvCompose,
    certs: t.hoCerts,
    space: t.hoSpace,
    taken: t.hoTaken,
    working: t.hoWorking,
    newer: t.hoNewer,
    lock: t.hoLock,
  };
  const notes: Record<string, string> = {
    memory: t.hoMemory,
    boot: t.hoBoot,
    cron: t.hoCron,
    managers: t.hoManagers,
    near: t.hoNear,
    copies: t.hoCopies,
    cut: t.hoCut,
  };
  const [hosts, setHosts] = useState<string[]>([]);
  useEffect(() => {
    if (mode !== 'domain') return;
    void (async () => {
      const found = new Set<string>();
      for (const a of await api.dnsAccounts().catch(() => []))
        for (const z of await api.dnsZones(a.id).catch(() => [])) found.add('kumo.' + z.name);
      setHosts([...found].sort());
    })();
  }, [mode]);
  const installed = plan?.installed || null;
  const mine = home && home.server === id ? home : null;
  const factor = plan?.notes.find((n) => n.code === 'factor');
  const blocked =
    mode === 'domain' && !!plan && (!plan.proxy || !!factor || !/^[^\s/:]+\.[^\s/:]+$/.test(host));
  const date = (text: string) =>
    new Date(text).toLocaleString(lang === 'es' ? 'es-419' : 'en-GB', {
      dateStyle: 'medium',
      timeStyle: 'short',
    });
  if (!status) return <div className="empty">{t.loading}</div>;
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.home}</h1>
          <p>{t.hoHelp}</p>
        </div>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
          <button className="text-button" onClick={() => setError('')}>
            ×
          </button>
        </div>
      )}
      {home && (
        <section className="panel home-state">
          <h2>{home.away ? `${t.hoLives} ${home.name}` : t.hoHere}</h2>
          <p className="muted">{home.away ? t.hoLivesHelp : t.hoHereHelp}</p>
          {home.away && (
            <>
              <p>
                <code>{status.address}</code> · v{home.version}
                {home.version !== status.version && (
                  <span className="pill warn">{t.hoOutdated}</span>
                )}
              </p>
              <p className="muted tiny">
                {t.hoSaved}: {status.homeCopy ? date(status.homeCopy) : t.hoSavedNone}
                {status.copyError && ` · ⚠ ${describeCode(status.copyError, lang)}`}
              </p>
              <div className="button-row">
                <button className="primary" onClick={() => openHome(lang, setError)}>
                  {t.hoOpen} ↗
                </button>
                <button className="secondary" onClick={() => setReturning((v) => !v)}>
                  {t.hoReturn}
                </button>
              </div>
            </>
          )}
          {home.away && returning && (
            <form
              className="warning-box"
              onSubmit={async (e) => {
                e.preventDefault();
                setSending(true);
                setError('');
                try {
                  await api.returnHome(password, without);
                  setPassword('');
                  setReturning(false);
                  onReturn();
                } catch (e) {
                  setError(formatApiError(e, lang));
                } finally {
                  setSending(false);
                }
              }}
            >
              <p>{t.hoReturnHelp}</p>
              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={without}
                  onChange={(e) => setWithout(e.target.checked)}
                />
                <span>{t.hoWithout}</span>
              </label>
              <label className="permission-field">
                {t.hoPassword}
                <input
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </label>
              <button className="primary" disabled={sending || !password}>
                {sending ? t.loading : t.hoReturn}
              </button>
            </form>
          )}
        </section>
      )}
      {!returning && (
        <section className="panel home-install">
          <h2>{installed || mine ? t.hoChange : t.hoInstall}</h2>
          {!status.available ? (
            <p className="muted">{t.hoUnavailable}</p>
          ) : (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                setSending(true);
                setError('');
                setOutput('');
                try {
                  const j = await api.installHome(id, {
                    mode,
                    host: mode === 'domain' ? host.trim() : '',
                    password,
                  });
                  setPassword('');
                  setJob(j);
                  onJob(j);
                } catch (e) {
                  setError(formatApiError(e, lang));
                } finally {
                  setSending(false);
                }
              }}
            >
              <label className="permission-field">
                {t.hoServer}
                <select
                  value={id}
                  disabled={running || !!home?.away}
                  onChange={(e) => setId(e.target.value)}
                >
                  <option value="">{t.mvChoose}</option>
                  {servers.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </label>
              {server && !allowed && (
                <div className="warning-box">
                  <p>{server.terminal ? t.cmNeedsControl : t.cmNeedsTerminal}</p>
                  {!server.terminal && (
                    <button
                      type="button"
                      className="secondary small"
                      onClick={() => onEnable(server)}
                    >
                      {t.cmGrant}
                    </button>
                  )}
                </div>
              )}
              {allowed && !plan && !error && <p className="muted">{t.mvChecking}</p>}
              {plan && plan.problems.length > 0 && (
                <div className="warning-box">
                  <b>{t.hoCannot}</b>
                  <ul>
                    {plan.problems.map((p) => (
                      <li key={p.code}>
                        {problems[p.code] || p.code}{' '}
                        {p.detail &&
                          (p.code === 'docker' ? (
                            describeCode(p.detail, lang)
                          ) : (
                            <code>{p.detail}</code>
                          ))}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              {plan && !plan.problems.length && (
                <>
                  {installed && !mine && <p className="warning-box">⚠ {t.hoFound}</p>}
                  {installed && mine && !mine.away && <p className="warning-box">⚠ {t.hoAgain}</p>}
                  <fieldset className="home-modes">
                    <legend>{t.hoHow}</legend>
                    {(['private', 'domain'] as const).map((m) => (
                      <label key={m} className="checkbox-row">
                        <input
                          type="radio"
                          name="home-mode"
                          checked={mode === m}
                          onChange={() => setMode(m)}
                        />
                        <span>
                          <b>{m === 'private' ? t.hoPrivate : t.hoDomain}</b>
                          <small className="muted block">
                            {m === 'private' ? t.hoPrivateHelp : t.hoDomainHelp}
                          </small>
                        </span>
                      </label>
                    ))}
                  </fieldset>
                  {mode === 'domain' && (
                    <>
                      <label className="permission-field">
                        {t.hoHost}
                        <input
                          placeholder="kumo.example.com"
                          list="home-hosts"
                          autoComplete="off"
                          spellCheck={false}
                          value={host}
                          onChange={(e) => setHost(e.target.value.toLowerCase())}
                        />
                      </label>
                      <datalist id="home-hosts">
                        {hosts.map((h) => (
                          <option key={h} value={h} />
                        ))}
                      </datalist>
                      {!plan.proxy && <p className="warning-box">⚠ {t.hoProxy}</p>}
                      {factor && (
                        <p className="warning-box">
                          ⚠ {t.hoFactor} <b>{factor.detail}</b>
                        </p>
                      )}
                    </>
                  )}
                  {plan.notes
                    .filter((n) => notes[n.code])
                    .map((n) => (
                      <p className="warning-box" key={n.code + n.detail}>
                        ⚠ {notes[n.code]} {n.detail && <b>{n.detail}</b>}
                      </p>
                    ))}
                  <p className="muted tiny">
                    {t.hoFacts} · {t.mvFree}: {formatBytes(plan.free)}
                  </p>
                  <p className="muted tiny">{t.hoTrust}</p>
                  <label className="permission-field">
                    {t.hoPassword}
                    <input
                      type="password"
                      autoComplete="current-password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                    />
                  </label>
                  <button className="primary" disabled={sending || running || !password || blocked}>
                    {sending || running
                      ? t.hoDoing
                      : !installed
                        ? t.hoInstallNow
                        : installed.version !== status.version
                          ? `${t.hoUpdate} v${status.version}`
                          : t.hoApply}
                  </button>
                </>
              )}
            </form>
          )}
          {job && (
            <>
              {!running && (
                <div className={job.status === 'succeeded' ? 'success' : 'alert'} role="status">
                  {job.status === 'succeeded'
                    ? t.hoDone
                    : job.detail === 'home_busy'
                      ? describeCode('home_busy', lang)
                      : job.detail === 'home_site'
                        ? `${t.hoSite} ${describeCode(job.errorCode || 'remote_failed', lang, job.errorMessage)}`
                        : job.status === 'unknown'
                          ? t.hoUnknown
                          : describeCode(job.errorCode || 'remote_failed', lang, job.errorMessage)}
                </div>
              )}
              {output && (
                <pre className="compose-output" tabIndex={0}>
                  {output}
                </pre>
              )}
            </>
          )}
        </section>
      )}
    </>
  );
}
