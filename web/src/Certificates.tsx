import { useState } from 'react';
import type { Server, SiteCertificate } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// Which certificate the server itself shows for each of its sites.
export function Certificates({ server, lang }: { server: Server; lang: Language }) {
  const t = copy[lang];
  const [list, setList] = useState<SiteCertificate[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const faults: Record<string, string> = {
    none: t.ceNone,
    name: t.ceName,
    expired: t.ceExpired,
    unknown: t.ceUnknown,
  };
  return (
    <div className="certificates">
      <button
        className="secondary small"
        disabled={busy}
        onClick={async () => {
          setBusy(true);
          setError('');
          try {
            setList(await api.certificates(server.id));
          } catch (e) {
            setError(formatApiError(e, lang));
          } finally {
            setBusy(false);
          }
        }}
      >
        {busy ? t.loading : t.ceShow}
      </button>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {list && (
        <ul className="plain-list">
          {list.map((c) => {
            const days = c.expires
              ? Math.floor((new Date(c.expires).getTime() - Date.now()) / 86400000)
              : 0;
            return (
              <li key={c.host}>
                <span>
                  <b>{c.host}</b>
                  <small className="muted block">
                    {c.issuer && `${t.ceBy} ${c.issuer}`}
                    {c.expires &&
                      ` · ${t.ceUntil} ${new Date(c.expires).toLocaleDateString(
                        lang === 'es' ? 'es-419' : 'en-GB',
                        { dateStyle: 'medium' },
                      )}`}
                    {c.error === 'unknown' && ` · ${t.ceUnknownHelp}`}
                  </small>
                </span>
                <span
                  className={
                    'pill ' +
                    (c.error === 'unknown' || (!c.error && days < 14)
                      ? 'warn'
                      : c.error
                        ? 'bad'
                        : 'ok')
                  }
                >
                  {c.error ? faults[c.error] || c.error : `${days} ${t.ceDays}`}
                </span>
              </li>
            );
          })}
          {!list.length && <li className="muted">{t.pbNone}</li>}
        </ul>
      )}
    </div>
  );
}
