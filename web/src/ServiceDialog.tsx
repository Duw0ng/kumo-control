import { useCallback, useEffect, useState } from 'react';
import type { Server, ServiceAction, ServiceDetail } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { useDialogFocus } from './useDialogFocus';
import { copy, type Language } from './i18n';

// One service of the server: how it is, the end of its log, and what can be
// done with it.
export function ServiceDialog({
  server,
  name,
  onClose,
  lang,
}: {
  server: Server;
  name: string;
  onClose: (changed: boolean) => void;
  lang: Language;
}) {
  const t = copy[lang];
  const [detail, setDetail] = useState<ServiceDetail | null>(null);
  const [asked, setAsked] = useState<ServiceAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [changed, setChanged] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  useDialogFocus(name);
  const load = useCallback(async () => {
    setBusy(true);
    setError('');
    try {
      setDetail(await api.service(server.id, name));
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  }, [server.id, name, lang]);
  useEffect(() => void load(), [load]);
  useEffect(() => {
    const key = (e: KeyboardEvent) => e.key === 'Escape' && !busy && onClose(changed);
    document.addEventListener('keydown', key);
    return () => document.removeEventListener('keydown', key);
  }, [busy, changed, onClose]);
  const names: Record<ServiceAction, string> = {
    start: t.start,
    stop: t.stop,
    restart: t.restart,
    enable: t.svEnable,
    disable: t.svDisable,
  };
  const act = async (action: ServiceAction) => {
    setAsked(null);
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const after = await api.serviceAction(server.id, name, action);
      setChanged(true);
      setDetail(after);
      if (after.slow) setNotice(t.svSlow);
      else if (after.done) setNotice(`✓ ${names[action]}`);
      else setError(t.svFailed);
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const d = detail;
  const active = d?.state === 'active' || d?.state === 'activating' || d?.state === 'reloading';
  const actions: ServiceAction[] = !d
    ? []
    : ([
        ...(active ? ['restart', 'stop'] : ['start']),
        ...(d.boot === 'enabled' ? ['disable'] : d.boot === 'disabled' ? ['enable'] : []),
      ] as ServiceAction[]);
  const blocked = (a: ServiceAction) =>
    !!d && (d.fixed || (d.core && (a === 'stop' || a === 'disable')));
  return (
    <div className="overlay" role="presentation">
      <section className="modal" role="dialog" aria-modal="true" aria-labelledby="service-title">
        <div className="modal-title">
          <div>
            <h2 id="service-title">{name}</h2>
            <p className="muted tiny">{d?.description || server.name}</p>
          </div>
          <button
            className="icon-button"
            disabled={busy}
            aria-label={t.close}
            onClick={() => onClose(changed)}
          >
            ×
          </button>
        </div>
        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}
        {notice && (
          <div className="success" role="status">
            {notice}
          </div>
        )}
        {!d && !error && <p className="muted">{t.loading}</p>}
        {d && (
          <>
            <p>
              <span
                className={
                  'pill ' + (d.state === 'failed' ? 'bad' : d.state === 'active' ? 'ok' : 'neutral')
                }
              >
                {{ failed: t.sysStFailed, active: t.sysStActive, inactive: t.sysStOff }[d.state] ||
                  d.state}{' '}
                · {d.detail}
                {d.result && ` · ${d.result}`}
              </span>{' '}
              {(d.boot === 'enabled' || d.boot === 'disabled') && (
                <span className="muted tiny">{d.boot === 'enabled' ? t.svBoot : t.svNoBoot}</span>
              )}
            </p>
            {!server.control && <p className="warning-box">{t.svControl}</p>}
            {d.core && <p className="muted tiny">{d.fixed ? t.svFixed : t.svEngine}</p>}
            {asked ? (
              <div className="warning-box" role="alertdialog" aria-label={names[asked]}>
                <p>
                  <b>
                    {names[asked]} · {name}
                  </b>
                  <br />
                  {asked === 'stop' || asked === 'restart'
                    ? d.core
                      ? t.svEngineRisk
                      : t.svStopRisk
                    : asked === 'disable'
                      ? t.svDisableHelp
                      : asked === 'enable'
                        ? t.svEnableHelp
                        : t.svStartHelp}
                </p>
                <div className="action-row">
                  <button className="secondary small" onClick={() => setAsked(null)}>
                    {t.cancel}
                  </button>
                  <button className="primary small" onClick={() => void act(asked)}>
                    {t.confirm}
                  </button>
                </div>
              </div>
            ) : (
              <div className="action-row">
                {actions.map((a) => (
                  <button
                    key={a}
                    className="secondary small"
                    disabled={busy || !server.control || blocked(a)}
                    onClick={() => setAsked(a)}
                  >
                    {names[a]}
                  </button>
                ))}
                <button className="secondary small" disabled={busy} onClick={() => void load()}>
                  ↻ {t.refresh}
                </button>
              </div>
            )}
            <h3>{t.svLog}</h3>
            <pre className="command service-log" tabIndex={0}>
              {d.log.length ? d.log.join('\n') : t.svNoLog}
            </pre>
          </>
        )}
      </section>
    </div>
  );
}
