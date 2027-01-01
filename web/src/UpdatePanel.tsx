import { useCallback, useEffect, useState } from 'react';
import type { UpdateStatus } from './types';
import { api } from './api';
import { describeCode, formatApiError } from './api-errors';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

// New versions of Kumo itself. While one is installed the server stops
// answering, and what comes back tells how it ended.
export function UpdatePanel({
  status,
  lang,
  onStatus,
}: {
  status: UpdateStatus;
  lang: Language;
  onStatus: (s: UpdateStatus) => void;
}) {
  const t = copy[lang];
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(false);
  const [started, setStarted] = useState(false);
  const [away, setAway] = useState(false);
  const [error, setError] = useState('');
  const working = !!status.phase || started || status.trial;
  const run = useCallback(
    async (work: () => Promise<UpdateStatus>) => {
      setBusy(true);
      setError('');
      try {
        onStatus(await work());
      } catch (e) {
        setError(formatApiError(e, lang));
      } finally {
        setBusy(false);
      }
    },
    [lang, onStatus],
  );
  useEffect(() => {
    if (!working) return;
    const from = status.version;
    const timer = window.setInterval(async () => {
      try {
        const answer = await fetch('/api/v1/health', { cache: 'no-store' });
        const now = (await answer.json()) as { version?: string };
        if (answer.ok && now.version && now.version !== from) {
          window.location.reload();
          return;
        }
        const s = await api.update();
        setAway(false);
        onStatus(s);
        if (!s.phase) setStarted(false); // it ended without changing the version
      } catch {
        setAway(true);
      }
    }, 1500);
    return () => window.clearInterval(timer);
  }, [working, status.version, onStatus]);
  const date = (text: string) =>
    new Date(text).toLocaleString(lang === 'es' ? 'es-419' : 'en-GB', {
      dateStyle: 'medium',
      timeStyle: 'short',
    });
  const found = status.available;
  return (
    <section className="panel updates">
      <h2>{t.upTitle}</h2>
      <p className="muted">
        {t.upNow} <b>v{status.version}</b>
        {status.checkedAt && ` · ${t.upChecked} ${date(status.checkedAt)}`}
      </p>
      {status.last &&
        (status.last.ok ? (
          <p className="muted tiny">
            {t.upLast} v{status.last.to} · {date(status.last.at)}
          </p>
        ) : (
          <div className="alert" role="alert">
            {t.upFailed} v{status.last.to}:{' '}
            {describeCode(status.last.code || 'update_failed', lang)}
          </div>
        ))}
      {!status.signed ? (
        <p className="warning-box">{t.upNoKey}</p>
      ) : (
        <>
          {(error || status.error) && !working && (
            <div className="alert" role="alert">
              {error || describeCode(status.error, lang)}
            </div>
          )}
          {working ? (
            <div role="status">
              <p>
                <b>{status.phase === 'download' && !away ? t.upDownloading : t.upInstalling}</b>
                {status.phase === 'download' &&
                  !away &&
                  ` ${formatBytes(status.done)} / ${formatBytes(status.total)}`}
              </p>
              <progress
                max={status.total || 1}
                value={status.phase === 'download' && !away ? status.done : undefined}
              />
              <p className="muted tiny">{t.upWait}</p>
            </div>
          ) : found ? (
            <div className="update-found">
              <h3>
                {t.upFound} v{found.version}
              </h3>
              <p className="muted tiny">
                {new Date(found.at).toLocaleDateString(lang === 'es' ? 'es-419' : 'en-GB', {
                  dateStyle: 'medium',
                  timeZone: 'UTC',
                })}{' '}
                · {formatBytes(found.size)} ·{' '}
                <a href={found.page} target="_blank" rel="noreferrer noopener">
                  GitHub ↗
                </a>
              </p>
              {found.notes && (
                <pre className="update-notes" tabIndex={0}>
                  {found.notes}
                </pre>
              )}
              {status.method === 'manual' ? (
                <p className="warning-box">{t.upManual}</p>
              ) : asking ? (
                <div className="warning-box">
                  <p>{status.method === 'desktop' ? t.upAskDesktop : t.upAskServer}</p>
                  <div className="button-row">
                    <button
                      className="primary"
                      disabled={busy}
                      onClick={() =>
                        run(async () => {
                          const s = await api.applyUpdate(found.version, found.fingerprint);
                          setAsking(false);
                          setStarted(true);
                          return s;
                        })
                      }
                    >
                      {t.upApply} v{found.version}
                    </button>
                    <button className="secondary" onClick={() => setAsking(false)}>
                      {t.cancel}
                    </button>
                  </div>
                </div>
              ) : (
                <button className="primary" onClick={() => setAsking(true)}>
                  {t.upApply}
                </button>
              )}
            </div>
          ) : (
            status.checkedAt && !status.error && <p>✓ {t.upNone}</p>
          )}
          {!working && (
            <div className="button-row">
              <button className="secondary" disabled={busy} onClick={() => run(api.checkUpdate)}>
                {busy ? t.loading : t.upCheck}
              </button>
              <label>
                {t.upMode}
                <select
                  value={status.mode}
                  disabled={busy}
                  onChange={(e) => run(() => api.setUpdate(e.target.value))}
                >
                  <option value="notify">{t.upNotify}</option>
                  <option value="off">{t.upOff}</option>
                </select>
              </label>
            </div>
          )}
          <p className="muted tiny">{t.upHelp}</p>
        </>
      )}
    </section>
  );
}
