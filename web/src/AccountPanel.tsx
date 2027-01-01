import { useCallback, useEffect, useState, type FormEvent } from 'react';
import qrcode from 'qrcode-generator';
import type { Me, Session } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { PasswordForm } from './PasswordForm';
import { copy, type Language } from './i18n';

function Qr({ text, label }: { text: string; label: string }) {
  const code = qrcode(0, 'M');
  code.addData(text);
  code.make();
  const n = code.getModuleCount();
  let path = '';
  for (let y = 0; y < n; y++)
    for (let x = 0; x < n; x++) if (code.isDark(y, x)) path += `M${x + 4} ${y + 4}h1v1h-1z`;
  // Always dark on white: many cameras do not read the opposite.
  return (
    <svg className="qr" viewBox={`0 0 ${n + 8} ${n + 8}`} role="img" aria-label={label}>
      <rect width="100%" height="100%" fill="#fff" />
      <path d={path} fill="#000" shapeRendering="crispEdges" />
    </svg>
  );
}

function SecondFactor({ me, lang, onChange }: { me: Me; lang: Language; onChange: () => void }) {
  const t = copy[lang];
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [proposal, setProposal] = useState<{ secret: string; address: string } | null>(null);
  const [codes, setCodes] = useState<string[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const run = (work: () => Promise<void>) => async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await work();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const alert = error && (
    <div className="alert" role="alert">
      {error}
    </div>
  );
  const codeField = (label: string) => (
    <label>
      {label}
      <input
        required
        autoComplete="one-time-code"
        spellCheck={false}
        value={code}
        onChange={(e) => setCode(e.target.value)}
      />
    </label>
  );
  const passwordField = (
    <label>
      {t.acCurrent}
      <input
        type="password"
        required
        autoComplete="current-password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
      />
    </label>
  );
  if (codes.length)
    return (
      <div className="account-form">
        <h3>{t.ac2faSave}</h3>
        <p className="warning-box">⚠ {t.ac2faSaveHelp}</p>
        <pre className="command">{codes.join('\n')}</pre>
        <button
          className="primary"
          onClick={() => {
            setCodes([]);
            onChange();
          }}
        >
          {t.ac2faSaved}
        </button>
      </div>
    );
  if (proposal)
    return (
      <form
        className="account-form"
        onSubmit={run(async () => {
          const r = await api.confirmTotp(code);
          setProposal(null);
          setCode('');
          setPassword('');
          setCodes(r.codes);
        })}
      >
        <p>{t.ac2faScan}</p>
        <Qr text={proposal.address} label={t.ac2faQr} />
        <pre className="command">{proposal.secret.replace(/(.{4})/g, '$1 ').trim()}</pre>
        {codeField(t.ac2faCode)}
        {alert}
        <div className="action-row">
          <button type="button" className="secondary" onClick={() => setProposal(null)}>
            {t.cancel}
          </button>
          <button className="primary" disabled={busy}>
            {busy ? t.loading : t.confirm}
          </button>
        </div>
      </form>
    );
  return (
    <form
      className="account-form"
      onSubmit={run(async () => {
        if (!me.totp) return setProposal(await api.startTotp(password));
        await api.stopTotp(password, code);
        setCode('');
        setPassword('');
        onChange();
      })}
    >
      <p className="muted tiny">{t.ac2faHelp}</p>
      {me.totp && (
        <p>
          <span className="pill ok">✓</span> {t.ac2faOn} <b>{me.recovery}</b>
        </p>
      )}
      {passwordField}
      {me.totp && codeField(t.ac2faAny)}
      {alert}
      <button className={me.totp ? 'secondary' : 'primary'} disabled={busy}>
        {busy ? t.loading : me.totp ? t.ac2faStop : t.ac2faStart}
      </button>
    </form>
  );
}

export default function AccountPanel({
  me,
  lang,
  onChange,
}: {
  me: Me;
  lang: Language;
  onChange: () => void;
}) {
  const t = copy[lang];
  const [list, setList] = useState<Session[]>([]);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');
  const load = useCallback(
    () =>
      api
        .sessions()
        .then(setList)
        .catch((e) => setError(formatApiError(e, lang))),
    [lang],
  );
  useEffect(() => {
    void load();
  }, [load, me]);
  return (
    <div className="account-grid">
      <section className="panel" aria-label={t.acTitle}>
        <div className="panel-head">
          <h2>
            {t.acTitle} · {me.name}
          </h2>
        </div>
        {note && (
          <div className="success" role="status">
            {note}
          </div>
        )}
        {me.owner ? (
          <p className="muted account-form">{t.acOwnerPassword}</p>
        ) : (
          <PasswordForm
            lang={lang}
            onDone={() => {
              setNote(t.acChanged);
              void load();
            }}
          />
        )}
      </section>
      <section className="panel" aria-label={t.us2fa}>
        <div className="panel-head">
          <h2>{t.us2fa}</h2>
        </div>
        <SecondFactor me={me} lang={lang} onChange={onChange} />
      </section>
      <section className="panel" aria-label={t.acSessions}>
        <div className="panel-head">
          <h2>{t.acSessions}</h2>
        </div>
        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}
        <ul className="compose-changes account-form">
          {list.map((s) => (
            <li key={s.id}>
              <span>
                <span className="mono">{s.ip}</span>{' '}
                {s.current && <span className="pill ok">{t.acThis}</span>}
                <br />
                <small className="muted">
                  {t.acSeen}: {new Date(s.seenAt).toLocaleString(lang)} · {browser(s.agent)}
                </small>
              </span>
              {!s.current && (
                <button
                  className="secondary small"
                  onClick={() =>
                    api
                      .endSession(s.id)
                      .then(load)
                      .catch((e) => setError(formatApiError(e, lang)))
                  }
                >
                  {t.acEnd}
                </button>
              )}
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}

// A short name is enough to recognize a session.
function browser(agent: string): string {
  const name = /(Edg|OPR|Firefox|Chrome|Safari)\//.exec(agent)?.[1];
  const system = /(Windows|Android|iPhone|iPad|Mac OS|Linux)/.exec(agent)?.[1];
  const names: Record<string, string> = { Edg: 'Edge', OPR: 'Opera' };
  return [name && (names[name] || name), system].filter(Boolean).join(' · ') || agent.slice(0, 40);
}
