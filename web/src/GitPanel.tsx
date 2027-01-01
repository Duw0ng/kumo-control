import { useCallback, useEffect, useState } from 'react';
import type { GitStatus } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { CopyPanel } from './CopyPanel';
import { HookPanel } from './HookPanel';
import { deployText } from './job-state';
import { copy, type Language } from './i18n';

export type GitChoice =
  | { branch: string }
  | { commit: string; subject: string; from?: string }
  | { upload: string; name: string }
  | { back: string; name: string };

// What the repository of a project has, and what Kumo did with it.
export function GitPanel({
  server,
  project,
  lang,
  onChoose,
}: {
  server: string;
  project: string;
  lang: Language;
  onChoose: (c: GitChoice) => void;
}) {
  const t = copy[lang];
  const [git, setGit] = useState<GitStatus | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [branch, setBranch] = useState('');
  const [name, setName] = useState('');
  const load = useCallback(
    () =>
      api
        .gitStatus(server, project)
        .then((g) => {
          setGit(g);
          setBranch(g.branch);
        })
        .catch((e) => setError(formatApiError(e, lang))),
    [server, project, lang],
  );
  useEffect(() => {
    void load();
  }, [load]);
  const toggle = async (enabled: boolean) => {
    setBusy(true);
    setError('');
    try {
      await api.gitAuto(server, project, enabled, name);
      setName('');
      await load();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const date = (s: string) => new Date(s).toLocaleString(lang);
  const results: Record<string, [string, string]> = {
    ok: ['ok', t.gtResOk],
    review: ['warn', t.gtResReview],
    failed: ['job-warning', t.gtResFailed],
    rolled_back: ['warn', t.gtResBack],
    rollback_failed: ['job-warning', t.gtResStuck],
    unknown: ['neutral', t.gtResUnknown],
  };
  const news = !!git?.latest && git.latest !== git.head.id;
  const auto = git?.auto;
  return (
    <div className="versions">
      <h3>{t.gtTitle}</h3>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!git && !error && <p className="muted">{t.loading}</p>}
      {git && (
        <>
          <p className="tiny">
            {git.url && <span className="mono">{git.url} </span>}
            <br />
            {t.gtNow}: <b>{git.branch || '—'}</b> ·{' '}
            <span className="mono">{git.head.id.slice(0, 7)}</span> {git.head.subject}
          </p>
          {git.problem ? (
            <>
              <p className="warning-box">⚠ {t.gtProblem}</p>
              <pre className="command">{git.problem}</pre>
            </>
          ) : (
            <p className={news ? 'warning-box' : 'muted'}>
              {news ? '↑ ' + t.gtNews : '✓ ' + t.gtUpToDate}
            </p>
          )}
          {git.edited.length > 0 && (
            <p className="muted tiny">
              {t.gtEdited} <span className="mono">{git.edited.join(', ')}</span>
            </p>
          )}
          {git.branches.length > 1 && (
            <div className="git-branch">
              <label>
                {t.gtBranch}
                <select value={branch} onChange={(e) => setBranch(e.target.value)}>
                  {!git.branches.includes(branch) && <option>{branch}</option>}
                  {git.branches.map((b) => (
                    <option key={b}>{b}</option>
                  ))}
                </select>
              </label>
              <button
                className="secondary small"
                disabled={!branch || branch === git.branch}
                onClick={() => onChoose({ branch })}
              >
                {t.gtSwitch}
              </button>
            </div>
          )}
          <CopyPanel
            server={server}
            project={project}
            git={git}
            lang={lang}
            onChoose={onChoose}
            onMade={load}
          />
          <h3>{t.gtAuto}</h3>
          <p className="muted tiny">{t.gtAutoHelp}</p>
          {auto ? (
            <>
              <p>
                <span className="pill ok">✓</span>{' '}
                {auto.checkedAt ? t.gtAutoActive + ' ' + date(auto.checkedAt) : t.gtAutoWaiting}
              </p>
              {(auto.error || auto.failed) && (
                <p className="warning-box">
                  ⚠{' '}
                  {auto.error === 'paused'
                    ? t.gtPaused
                    : (deployText(auto.error || '', t) || auto.error) +
                      (auto.failed ? ' ' + t.gtFailedOnce : '')}
                </p>
              )}
              <button className="secondary small" disabled={busy} onClick={() => toggle(false)}>
                {t.gtAutoOff}
              </button>
              <HookPanel
                server={server}
                project={project}
                hooked={auto.hooked}
                lang={lang}
                onChange={load}
              />
            </>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void toggle(true);
              }}
            >
              <p className="warning-box">⚠ {t.gtAutoRisk}</p>
              <label className="permission-field">
                {t.gtAutoType} <strong className="mono">{project}</strong>
                <input
                  autoComplete="off"
                  spellCheck={false}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </label>
              <button className="secondary small" disabled={busy || name !== project}>
                {t.gtAutoOn}
              </button>
            </form>
          )}
          {git.deployments.length > 0 && (
            <>
              <h3>{t.gtDeploys}</h3>
              <ul className="compose-changes">
                {git.deployments.map((d) => (
                  <li key={d.id}>
                    <span>
                      <span className="mono">{d.to.slice(0, 7)}</span> {d.subject}
                      <small className="muted">
                        {' '}
                        {date(d.at)}
                        {d.auto && ' · ' + t.gtAutoMark}
                      </small>
                    </span>
                    <span className={'pill ' + (results[d.result]?.[0] || 'neutral')}>
                      {results[d.result]?.[1] || d.result}
                    </span>
                  </li>
                ))}
              </ul>
            </>
          )}
          {git.log.length > 1 && (
            <>
              <h3>{t.gtHistory}</h3>
              <p className="muted tiny">{t.gtReturnHelp}</p>
              <ul className="compose-changes">
                {git.log.map((c, i) => (
                  <li key={c.id}>
                    <span>
                      <span className="mono">{c.id.slice(0, 7)}</span> {c.subject}
                      {c.at && <small className="muted"> {date(c.at)}</small>}
                    </span>
                    {i === 0 ? (
                      <span className="pill ok">{t.vsCurrent}</span>
                    ) : (
                      <button
                        className="secondary small"
                        onClick={() => onChoose({ commit: c.id, subject: c.subject })}
                      >
                        {t.gtReturn}
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
    </div>
  );
}
