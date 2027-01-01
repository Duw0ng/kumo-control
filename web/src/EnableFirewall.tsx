import { useState } from 'react';
import type { Firewall, Server, SystemInfo } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// Turns on the firewall of a server that has none working. SSH is always left
// open, and the server turns it off by itself if Kumo cannot come back in.
export function EnableFirewall({
  server,
  ssh,
  ports,
  lang,
  onDone,
}: {
  server: Server;
  ssh: number;
  ports: SystemInfo['ports'];
  lang: Language;
  onDone: (f: Firewall) => void;
}) {
  const t = copy[lang];
  const found = (ports || [])
    .filter((p) => p.scope === 'all' && p.port !== ssh)
    .map((p) => ({ id: `${p.port}/${p.protocol}`, process: p.process || '' }))
    .filter((p, i, all) => all.findIndex((x) => x.id === p.id) === i);
  const [chosen, setChosen] = useState<string[]>(
    found.map((p) => p.id).filter((id) => id === '80/tcp' || id === '443/tcp'),
  );
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  return (
    <div className="warning-box monitor-note">
      <p>{t.feHelp}</p>
      {!open ? (
        <button
          className="secondary small"
          disabled={!server.control}
          onClick={() => setOpen(true)}
        >
          {t.feStart}
        </button>
      ) : (
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            setError('');
            try {
              onDone(
                await api.enableFirewall(
                  server.id,
                  chosen.map((id) => ({ port: id.split('/')[0], proto: id.split('/')[1] })),
                ),
              );
            } catch (e) {
              setError(formatApiError(e, lang));
              setBusy(false);
            }
          }}
        >
          <p>{t.feChoose}</p>
          <label className="checkbox-row">
            <input type="checkbox" checked disabled />
            <span>
              <b>{ssh}/tcp</b> SSH
            </span>
          </label>
          {found.map((p) => (
            <label className="checkbox-row" key={p.id}>
              <input
                type="checkbox"
                checked={chosen.includes(p.id)}
                onChange={(e) =>
                  setChosen(e.target.checked ? [...chosen, p.id] : chosen.filter((x) => x !== p.id))
                }
              />
              <span>
                <b>{p.id}</b> {p.process}
              </span>
            </label>
          ))}
          <p className="tiny">{t.feDocker}</p>
          {error && (
            <div className="alert" role="alert">
              {error}
            </div>
          )}
          <div className="action-row">
            <button
              type="button"
              className="secondary small"
              disabled={busy}
              onClick={() => setOpen(false)}
            >
              {t.cancel}
            </button>
            <button className="primary small" disabled={busy}>
              {busy ? t.feBusy : t.feTurnOn}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}
