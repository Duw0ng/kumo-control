import { useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// Alerts by mail, with an account of the user.
export function MailPanel({
  to,
  lang,
  onChange,
}: {
  to: string; // who receives them; empty: not connected
  lang: Language;
  onChange: (to: string) => void;
}) {
  const t = copy[lang];
  const empty = { host: '', port: 465, user: '', password: '', from: '', to: '' };
  const [v, setV] = useState(empty);
  const [open, setOpen] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const act = async (work: () => Promise<string>) => {
    setBusy(true);
    setError('');
    setMessage('');
    try {
      setMessage(await work());
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const field = (
    name: 'host' | 'user' | 'password' | 'from' | 'to',
    label: string,
    more: { type?: string; placeholder?: string; required?: boolean } = {},
  ) => (
    <label>
      {label}
      <input
        autoComplete={name === 'password' ? 'new-password' : 'off'}
        spellCheck={false}
        value={v[name]}
        onChange={(e) => setV({ ...v, [name]: e.target.value })}
        {...more}
      />
    </label>
  );
  return (
    <div className="monitor-note telegram">
      <b>{t.mlTitle}</b>{' '}
      <span className={'pill ' + (to ? 'green' : 'neutral')}>{to || t.disOff}</span>
      {to ? (
        <div className="action-row">
          <button
            className="secondary small"
            disabled={busy}
            onClick={() =>
              act(async () => {
                await api.testNotification('mail');
                return t.mlSent;
              })
            }
          >
            {t.disTest}
          </button>
          <button
            className="secondary small"
            disabled={busy}
            onClick={() =>
              act(async () => {
                onChange((await api.setMail({ ...empty, to: [] }, lang)).mail);
                return t.disRemoved;
              })
            }
          >
            {t.disRemove}
          </button>
        </div>
      ) : !open ? (
        <div className="action-row">
          <button className="secondary small" onClick={() => setOpen(true)}>
            {t.mlConnect}
          </button>
        </div>
      ) : (
        <form
          className="mail-form"
          onSubmit={(e) => {
            e.preventDefault();
            void act(async () => {
              const saved = await api.setMail(
                {
                  ...v,
                  host: v.host.trim(),
                  user: v.user.trim(),
                  // Google shows its application passwords in groups of four.
                  password: /(^|\.)gmail\.com$/i.test(v.host.trim())
                    ? v.password.replace(/\s/g, '')
                    : v.password,
                  from: v.from.trim() || v.user.trim(),
                  to: v.to.split(/[\s,;]+/).filter(Boolean),
                },
                lang,
              );
              setV(empty);
              setOpen(false);
              onChange(saved.mail);
              return t.mlSaved;
            });
          }}
        >
          <p className="muted tiny">{t.mlHelp}</p>
          <p className="muted tiny">
            {t.mlGmail}{' '}
            <a href="https://myaccount.google.com/apppasswords" target="_blank" rel="noreferrer">
              myaccount.google.com/apppasswords ↗
            </a>
          </p>
          {field('host', t.mlHost, { placeholder: 'smtp.gmail.com', required: true })}
          <label>
            {t.mlPort}
            <select value={v.port} onChange={(e) => setV({ ...v, port: Number(e.target.value) })}>
              <option value={465}>465 · TLS</option>
              <option value={587}>587 · STARTTLS</option>
              <option value={2525}>2525 · STARTTLS</option>
              <option value={25}>25 · STARTTLS</option>
            </select>
          </label>
          {field('user', t.mlUser)}
          {field('password', t.password, { type: 'password' })}
          {field('from', t.mlFrom, { placeholder: v.user })}
          {field('to', t.mlTo, { required: true })}
          <div className="action-row">
            <button
              type="button"
              className="secondary small"
              disabled={busy}
              onClick={() => {
                setV(empty);
                setOpen(false);
                setError('');
              }}
            >
              {t.cancel}
            </button>
            <button className="primary small" disabled={busy}>
              {busy ? t.loading : t.mlSave}
            </button>
          </div>
        </form>
      )}
      {message && (
        <p className="muted tiny" role="status">
          {message}
        </p>
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
    </div>
  );
}
