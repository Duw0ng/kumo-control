import { useEffect, useState } from 'react';
import type { Backup } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { newest } from './backups';
import { copy, localeOf, type Language } from './i18n';

export interface Doomed {
  database?: string;
  user?: string;
  host?: string;
}

// Deletes one database or one user. It lives inside the form of a dialog, so it
// is not a form: Enter must not close it.
export function DropDatabase({
  server,
  container,
  name,
  target,
  lang,
  onClose,
  onDone,
}: {
  server: string;
  container: string;
  name: string; // of the container
  target: Doomed;
  lang: Language;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = copy[lang];
  const what = target.database || target.user || '';
  const [typed, setTyped] = useState('');
  const [last, setLast] = useState<Backup | null | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    api
      .backups()
      .then((b) => active && setLast(newest(b.backups, server, name) || null))
      .catch(() => {}); // without an answer, nothing is said about the copies
    return () => {
      active = false;
    };
  }, [server, name]);
  const send = async () => {
    setBusy(true);
    setError('');
    try {
      await api.dropDatabase(server, container, target, typed);
      onDone();
    } catch (e) {
      setError(formatApiError(e, lang));
      setBusy(false);
    }
  };
  return (
    <div className="warning-box" role="group" aria-label={t.ddDelete + ' ' + what}>
      <p>
        <b>
          {t.ddDelete} {what}
          {target.host && '@' + target.host}
        </b>
      </p>
      <p>{target.database ? t.ddDatabaseRisk : t.ddUserRisk}</p>
      {target.database && last !== undefined && (
        <p>
          {last
            ? t.ddLastCopy + ' ' + new Date(last.startedAt).toLocaleString(localeOf(lang)) + '.'
            : '⚠ ' + t.ddNoCopy}
        </p>
      )}
      <label>
        {t.typeName} <span className="mono">{what}</span>
        <input
          autoComplete="off"
          spellCheck={false}
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return;
            e.preventDefault();
            if (typed === what && !busy) void send();
          }}
        />
      </label>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <div className="action-row">
        <button type="button" className="secondary small" disabled={busy} onClick={onClose}>
          {t.cancel}
        </button>
        <button
          type="button"
          className="danger-outline small"
          disabled={busy || typed !== what}
          onClick={() => void send()}
        >
          {busy ? t.loading : t.ddDelete}
        </button>
      </div>
    </div>
  );
}
