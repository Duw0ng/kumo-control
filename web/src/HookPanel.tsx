import { useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// The repository tells Kumo about each change instead of waiting to be asked.
export function HookPanel({
  server,
  project,
  hooked,
  lang,
  onChange,
}: {
  server: string;
  project: string;
  hooked: boolean;
  lang: Language;
  onChange: () => Promise<void>;
}) {
  const t = copy[lang];
  const [made, setMade] = useState<{ path?: string; secret?: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const local = /^(localhost|127\.|10\.|192\.168\.|\[::1\])/.test(location.hostname);
  const set = async (enabled: boolean) => {
    setBusy(true);
    setError('');
    try {
      setMade(await api.gitHook(server, project, enabled));
      await onChange();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <h3>
        {t.whTitle} {hooked && <span className="pill ok">✓</span>}
      </h3>
      <p className="muted tiny">{t.whHelp}</p>
      {local && <p className="warning-box">⚠ {t.whLocal}</p>}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {made?.path && (
        <div className="hook">
          <label>
            {t.whAddress}
            <input
              readOnly
              value={location.origin + made.path}
              onFocus={(e) => e.target.select()}
            />
          </label>
          <label>
            {t.whSecret}
            <input readOnly value={made.secret} onFocus={(e) => e.target.select()} />
          </label>
          <p className="muted tiny">{t.whOnce}</p>
        </div>
      )}
      <div className="action-row">
        <button className="secondary small" disabled={busy} onClick={() => void set(true)}>
          {hooked ? t.whAgain : t.whMake}
        </button>
        {hooked && (
          <button className="secondary small" disabled={busy} onClick={() => void set(false)}>
            {t.whRemove}
          </button>
        )}
      </div>
    </>
  );
}
