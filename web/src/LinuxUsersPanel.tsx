import { useEffect, useState } from 'react';
import type { LinuxChange, LinuxUser, Server } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { copy, type Language } from './i18n';

type Ask =
  | { kind: 'create' }
  | { kind: 'key'; user: LinuxUser }
  | { kind: 'sure'; change: LinuxChange; text: string; label: string };

// The accounts of people in the server, and the keys that let them in.
export function LinuxUsersPanel({ server, lang }: { server: Server; lang: Language }) {
  const t = copy[lang];
  const [data, setData] = useState<LinuxUser[] | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [ask, setAsk] = useState<Ask | null>(null);
  const [name, setName] = useState('');
  const [key, setKey] = useState('');
  const [admin, setAdmin] = useState(false);
  useEffect(() => {
    if (!server.terminal) return;
    let active = true;
    api
      .linuxUsers(server.id)
      .then((d) => active && setData(d))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [server.id, server.terminal, lang]);
  if (!server.terminal) return <p className="muted jobs-empty">{t.luPermission}</p>;
  const change = async (c: LinuxChange) => {
    setBusy(true);
    setError('');
    try {
      setData(await api.changeLinuxUser(server.id, c));
      setAsk(null);
      return '';
    } catch (e) {
      return formatApiError(e, lang);
    } finally {
      setBusy(false);
    }
  };
  const begin = (next: Ask) => {
    setName('');
    setKey('');
    setAdmin(false);
    setAsk(next);
  };
  const off = busy || !server.control;
  const keyField = (required: boolean) => (
    <label>
      {t.luKey}
      <textarea
        required={required}
        className="mono"
        rows={4}
        spellCheck={false}
        placeholder="ssh-ed25519 AAAA…"
        value={key}
        onChange={(e) => setKey(e.target.value)}
      />
    </label>
  );
  return (
    <div className="tasks">
      {ask?.kind === 'create' && (
        <AskDialog
          title={t.luNew}
          action={t.luCreate}
          lang={lang}
          onClose={() => setAsk(null)}
          run={() => change({ action: 'create', name: name.trim(), key: key.trim(), admin })}
        >
          <label>
            {t.name}
            <input
              required
              maxLength={31}
              pattern="[a-z_][a-z0-9_\-]*"
              title={t.luNameRule}
              autoComplete="off"
              spellCheck={false}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          {keyField(false)}
          <p className="muted tiny">{t.luKeyHelp}</p>
          <label className="checkbox-row">
            <input type="checkbox" checked={admin} onChange={(e) => setAdmin(e.target.checked)} />
            <span>{t.luMakeAdmin}</span>
          </label>
        </AskDialog>
      )}
      {ask?.kind === 'key' && (
        <AskDialog
          title={t.luAddKey + ' · ' + ask.user.name}
          action={t.luAddKey}
          lang={lang}
          onClose={() => setAsk(null)}
          run={() => change({ action: 'key', name: ask.user.name, key: key.trim() })}
        >
          {keyField(true)}
          <p className="muted tiny">{t.luKeyHelp}</p>
        </AskDialog>
      )}
      {ask?.kind === 'sure' && (
        <AskDialog
          title={ask.label + ' · ' + ask.change.name}
          action={ask.label}
          lang={lang}
          onClose={() => setAsk(null)}
          run={() => change(ask.change)}
        >
          <p>{ask.text}</p>
        </AskDialog>
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!data && !error && <p className="muted jobs-empty">{t.loading}</p>}
      {data && (
        <>
          <div className="monitor-note oracle">
            <span className="muted tiny">
              {t.luHelp} {!server.control && t.svControl}
            </span>
            <button
              className="primary small"
              disabled={off}
              onClick={() => begin({ kind: 'create' })}
            >
              + {t.luNew}
            </button>
          </div>
          <ul className="task-list">
            {data.map((u) => (
              <li key={u.name}>
                <div className="task-what">
                  <b>{u.name}</b> {u.current && <span className="pill neutral">{t.luKumo}</span>}{' '}
                  {u.admin && <span className="pill warn">{t.dbAdmin}</span>}{' '}
                  {u.docker && !u.admin && (
                    <span className="pill warn" title={t.luDockerHelp}>
                      Docker
                    </span>
                  )}{' '}
                  {u.locked && <span className="pill bad">{t.luLocked}</span>}
                  <small className="muted block">{u.home}</small>
                  {u.keys.map((k, i) => (
                    <div className="linux-key" key={k.fingerprint + i}>
                      <small>
                        🔑 {k.comment || t.luNoComment}{' '}
                        <span className="muted">
                          {k.type} · {k.fingerprint.slice(0, 20)}…
                        </span>{' '}
                        {k.kumo && <span className="pill neutral">{t.luKumo}</span>}
                      </small>
                      {!(k.kumo && u.current) && (
                        <button
                          className="secondary small"
                          disabled={off}
                          aria-label={`${t.luRemoveKey} ${k.comment || k.fingerprint}`}
                          onClick={() =>
                            begin({
                              kind: 'sure',
                              label: t.luRemoveKey,
                              text: `${k.comment || k.fingerprint}: ${t.luRemoveKeyHelp}`,
                              change: { action: 'unkey', name: u.name, key: k.fingerprint },
                            })
                          }
                        >
                          ×
                        </button>
                      )}
                    </div>
                  ))}
                  {!u.keys.length && <small className="muted block">{t.luNoKeys}</small>}
                </div>
                <div className="action-row">
                  <button
                    className="secondary small"
                    disabled={off}
                    onClick={() => begin({ kind: 'key', user: u })}
                  >
                    {t.luAddKey}
                  </button>
                  {!u.current && u.uid !== 0 && (
                    <>
                      <button
                        className="secondary small"
                        disabled={off}
                        onClick={() =>
                          begin({
                            kind: 'sure',
                            label: u.locked ? t.luUnlock : t.luLock,
                            text: u.locked ? t.luUnlockHelp : t.luLockHelp,
                            change: { action: u.locked ? 'unlock' : 'lock', name: u.name },
                          })
                        }
                      >
                        {u.locked ? t.luUnlock : t.luLock}
                      </button>
                      <button
                        className="secondary small"
                        disabled={off}
                        onClick={() =>
                          begin({
                            kind: 'sure',
                            label: t.tkDelete,
                            text: t.luDeleteHelp + ' ' + u.home,
                            change: { action: 'delete', name: u.name },
                          })
                        }
                      >
                        {t.tkDelete}
                      </button>
                    </>
                  )}
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
