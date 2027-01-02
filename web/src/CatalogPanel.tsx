import { useState, type FormEvent } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import {
  apps,
  findApps,
  groups,
  inLanguage,
  render,
  REVIEWED,
  validParam,
  type App,
  type Text,
} from './catalog-apps';
import { copy, type Language } from './i18n';

// Chooses an application and leaves its project ready to review and run.
export function CatalogPanel({
  server,
  taken,
  lang,
  onReady,
}: {
  server: string;
  taken: string[]; // names of projects that exist
  lang: Language;
  onReady: (project: string) => void;
}) {
  const t = copy[lang];
  const say = (text: Text) => inLanguage(text, lang);
  const [app, setApp] = useState<App | null>(null);
  const [search, setSearch] = useState('');
  const [group, setGroup] = useState('');
  const shown = findApps(search, group);
  const [name, setName] = useState('');
  const [port, setPort] = useState('');
  const [open, setOpen] = useState(false);
  const [accepted, setAccepted] = useState(false);
  const [values, setValues] = useState<Record<string, string>>({});
  const [done, setDone] = useState<{ app: App; name: string } | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const choose = (a: App) => {
    let free = a.id;
    for (let n = 2; taken.includes(free); n++) free = a.id + '-' + n;
    setApp(a);
    setName(free);
    setPort(String(a.port?.value || ''));
    setOpen(!!a.port?.open);
    setAccepted(false);
    setValues(Object.fromEntries((a.params || []).map((p) => [p.id, p.value])));
    setError('');
    setDone(null);
  };
  if (done)
    return (
      <div className="account-form">
        <h3>
          ✓ {done.app.name} · {done.name}
        </h3>
        <p>{t.caReady}</p>
        <p className="warning-box">⚠ {say(done.app.first)}</p>
        <div className="action-row">
          <button className="secondary" onClick={() => setDone(null)}>
            {t.caBack}
          </button>
          <button className="primary" onClick={() => onReady(done.name)}>
            {t.imReview}
          </button>
        </div>
      </div>
    );
  if (!app)
    return (
      <>
        <p className="muted tiny">
          {t.caHelp} {REVIEWED}.
        </p>
        <div className="catalog-filter">
          <input
            type="search"
            aria-label={t.caSearch}
            placeholder={t.caSearch}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <select aria-label={t.caGroup} value={group} onChange={(e) => setGroup(e.target.value)}>
            <option value="">
              {t.caAll} ({apps.length})
            </option>
            {groups.map(([id, name]) => (
              <option key={id} value={id}>
                {say(name)}
              </option>
            ))}
          </select>
        </div>
        {!shown.length && <p className="muted">{t.caNone}</p>}
        <div className="app-grid">
          {shown.map((a) => (
            <button key={a.id} type="button" className="app-card" onClick={() => choose(a)}>
              <strong>{a.name}</strong>
              <span>{say(a.about)}</span>
              <small className="muted">
                {t.caMemory} {a.memory >= 1024 ? a.memory / 1024 + ' GB' : a.memory + ' MB'} ·{' '}
                {a.license}
                {a.only && ' · ' + t.caOnly}
              </small>
            </button>
          ))}
        </div>
      </>
    );
  const number = Number(port);
  const valid =
    /^\d+$/.test(port) &&
    number > 0 &&
    number < 65536 &&
    (app.params || []).every((p) => validParam(p, values[p.id])) &&
    (!app.accept || accepted) &&
    !taken.includes(name);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      const { compose, env } = render(app, number, open, values);
      await api.importCompose(server, name, compose, env);
      setDone({ app, name });
      setApp(null);
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="account-form" onSubmit={submit}>
      <h3>{app.name}</h3>
      <p>{say(app.about)}</p>
      <div className="form-grid">
        <label>
          {t.imName}
          <input
            required
            pattern="[a-z0-9][a-z0-9_\-]{0,62}"
            title={t.imNameHelp}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          {taken.includes(name) && <small className="muted">{t.imTaken}</small>}
        </label>
        <label>
          {t.imOutside}
          <input
            required
            inputMode="numeric"
            pattern="[0-9]*"
            value={port}
            onChange={(e) => setPort(e.target.value)}
          />
        </label>
        {(app.params || []).map((p) => (
          <label key={p.id}>
            {say(p.label)}
            {p.options ? (
              <select
                value={values[p.id]}
                onChange={(e) => setValues({ ...values, [p.id]: e.target.value })}
              >
                {p.options.map((o) => (
                  <option key={o}>{o}</option>
                ))}
              </select>
            ) : (
              <input
                required={!p.optional}
                pattern={p.pattern}
                spellCheck={false}
                value={values[p.id]}
                onChange={(e) => setValues({ ...values, [p.id]: e.target.value })}
              />
            )}
          </label>
        ))}
      </div>
      <label className="checkbox-row">
        <input type="checkbox" checked={open} onChange={(e) => setOpen(e.target.checked)} />
        <span>{t.imOpen}</span>
      </label>
      {app.accept && (
        <label className="checkbox-row">
          <input
            type="checkbox"
            checked={accepted}
            onChange={(e) => setAccepted(e.target.checked)}
          />
          <span>
            {say(app.accept.text)} (
            <a href={app.accept.url} target="_blank" rel="noreferrer">
              {new URL(app.accept.url).hostname}
            </a>
            )
          </span>
        </label>
      )}
      {app.secrets && <p className="muted tiny">{t.caSecrets}</p>}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <div className="action-row">
        <button type="button" className="secondary" disabled={busy} onClick={() => setApp(null)}>
          {t.caBack}
        </button>
        <button className="primary" disabled={busy || !valid}>
          {busy ? t.loading : t.caPrepare}
        </button>
      </div>
    </form>
  );
}
