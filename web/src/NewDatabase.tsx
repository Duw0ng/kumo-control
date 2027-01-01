import { useState } from 'react';
import type { DatabaseStatus, NewDatabase as Made } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// A database with a user of its own, or a new password for a user. The password
// is made by Kumo, shown once and kept nowhere.
export function NewDatabase({
  server,
  container,
  name,
  data,
  lang,
  onChange,
}: {
  server: string;
  container: string;
  name: string; // of the container
  data: DatabaseStatus;
  lang: Language;
  onChange: () => void;
}) {
  const t = copy[lang];
  const [mode, setMode] = useState<'' | 'create' | 'password'>('');
  const [database, setDatabase] = useState('');
  const [user, setUser] = useState('');
  const [made, setMade] = useState<Made | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const mysql = data.engine === 'mysql';
  const users = data.users.filter((u) => u.login && !u.admin && (!mysql || u.host === '%'));
  const port = mysql ? 3306 : 5432;
  const start = (m: typeof mode) => {
    setMode(m);
    setDatabase('');
    setUser(m === 'password' ? users[0]?.name || '' : '');
    setMade(null);
    setError('');
  };
  const send = async () => {
    setBusy(true);
    setError('');
    try {
      setMade(
        await api.makeDatabase(
          server,
          container,
          mode === 'create' ? database : '',
          mode === 'create' ? user || database : user,
        ),
      );
      setMode('');
      onChange();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  // Inside the form of a dialog, so these are not forms: Enter must not close it.
  return (
    <div
      className="new-database"
      onKeyDown={(e) => {
        if (e.key !== 'Enter' || (e.target as HTMLElement).tagName !== 'INPUT') return;
        e.preventDefault();
        if (database && !busy) void send();
      }}
    >
      {!mode && (
        <div className="action-row">
          <button type="button" className="secondary small" onClick={() => start('create')}>
            + {t.ndCreate}
          </button>
          {users.length > 0 && (
            <button type="button" className="secondary small" onClick={() => start('password')}>
              {t.ndPassword}
            </button>
          )}
        </div>
      )}
      {mode && (
        <div className="warning-box">
          {mode === 'create' ? (
            <>
              <label>
                {t.ndName}
                <input
                  maxLength={31}
                  autoComplete="off"
                  spellCheck={false}
                  value={database}
                  onChange={(e) => setDatabase(e.target.value.trim())}
                />
              </label>
              <label>
                {t.ndUser}
                <input
                  maxLength={31}
                  autoComplete="off"
                  spellCheck={false}
                  placeholder={database}
                  value={user}
                  onChange={(e) => setUser(e.target.value.trim())}
                />
              </label>
              <p className="tiny">{t.ndHelp}</p>
            </>
          ) : (
            <>
              <label>
                {t.ndWho}
                <select value={user} onChange={(e) => setUser(e.target.value)}>
                  {users.map((u) => (
                    <option key={u.name}>{u.name}</option>
                  ))}
                </select>
              </label>
              <p className="tiny">{t.ndPasswordHelp}</p>
            </>
          )}
          <div className="action-row">
            <button
              type="button"
              className="secondary small"
              disabled={busy}
              onClick={() => start('')}
            >
              {t.cancel}
            </button>
            <button
              type="button"
              className="primary small"
              disabled={busy || (mode === 'create' ? !database : !user)}
              onClick={() => void send()}
            >
              {busy ? t.loading : mode === 'create' ? t.ndCreate : t.ndPassword}
            </button>
          </div>
        </div>
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {made && (
        <div className="success" role="status">
          <p>
            <b>{t.ndDone}</b> {t.ndOnce}
          </p>
          <dl className="facts">
            {made.database && (
              <>
                <dt>{t.ndDatabase}</dt>
                <dd className="mono">{made.database}</dd>
              </>
            )}
            <dt>{t.ndUserShort}</dt>
            <dd className="mono">{made.user}</dd>
            <dt>{t.password}</dt>
            <dd className="mono">{made.password}</dd>
          </dl>
          {made.database && (
            <>
              <p className="tiny">{t.ndAddress}</p>
              <pre className="command" tabIndex={0}>
                {`${mysql ? 'mysql' : 'postgresql'}://${made.user}:${made.password}@${name}:${port}/${made.database}`}
              </pre>
            </>
          )}
        </div>
      )}
    </div>
  );
}
