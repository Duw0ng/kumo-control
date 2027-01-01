import { useCallback, useEffect, useState, type FormEvent } from 'react';
import type { Level, Me, Server, User } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { useDialogFocus } from './useDialogFocus';
import { copy, type Language } from './i18n';

const blank = { id: '', name: '', admin: false, disabled: false, grants: {} };
type Draft = {
  id: string;
  name: string;
  admin: boolean;
  disabled: boolean;
  grants: Record<string, Level>;
};
type Question = { user: User; what: 'password' | 'totp' | 'delete' };

export default function UsersPage({
  me,
  servers,
  lang,
}: {
  me: Me;
  servers: Server[];
  lang: Language;
}) {
  const t = copy[lang];
  const [list, setList] = useState<User[] | null>(null);
  const [error, setError] = useState('');
  const [failure, setFailure] = useState('');
  const [draft, setDraft] = useState<Draft | null>(null);
  const [ask, setAsk] = useState<Question | null>(null);
  const [secret, setSecret] = useState<{ name: string; password: string } | null>(null);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  useDialogFocus(draft ? 'draft' : ask ? 'ask' : secret ? 'secret' : '');
  const load = useCallback(
    () =>
      api
        .users()
        .then(setList)
        .catch((e) => setError(formatApiError(e, lang))),
    [lang],
  );
  useEffect(() => {
    void load();
  }, [load]);
  const open = (d: Draft | null, q: Question | null) => {
    setPassword('');
    setFailure('');
    setDraft(d);
    setAsk(q);
  };
  const run = (work: () => Promise<void>) => async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setFailure('');
    try {
      await work();
      open(null, null);
      await load();
    } catch (e) {
      setFailure(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const names: Record<Level, string> = { view: t.usView, operate: t.usOperate, manage: t.usManage };
  const summary = (u: User) => {
    if (u.admin) return t.usAdmin;
    const parts = servers
      .filter((s) => u.grants?.[s.id])
      .map((s) => s.name + ': ' + names[u.grants![s.id]]);
    return parts.join(' · ') || t.usNone;
  };
  const confirmField = (
    <>
      <label>
        {t.usYourPassword}
        <input
          type="password"
          required
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </label>
      {failure && (
        <div className="alert" role="alert">
          {failure}
        </div>
      )}
    </>
  );
  const footer = (label: string) => (
    <div className="modal-footer">
      <button type="button" className="secondary" disabled={busy} onClick={() => open(null, null)}>
        {t.cancel}
      </button>
      <button className="primary" disabled={busy}>
        {busy ? t.loading : label}
      </button>
    </div>
  );
  const questions = {
    password: [t.usReset, t.usResetHelp],
    totp: [t.usReset2fa, t.usReset2faHelp],
    delete: [t.usDelete, t.usDeleteHelp],
  };
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.users}</h1>
          <p>{t.usSub}</p>
        </div>
        <button className="primary" onClick={() => open({ ...blank }, null)}>
          ＋ {t.usNew}
        </button>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!list && !error && <div className="empty">{t.loading}</div>}
      {list && (
        <section className="panel table-scroll">
          <table>
            <thead>
              <tr>
                <th>{t.acUser}</th>
                <th>{t.usServers}</th>
                <th>{t.us2fa}</th>
                <th>{t.usLast}</th>
                <th>{t.rsActions}</th>
              </tr>
            </thead>
            <tbody>
              {list.map((u) => {
                const owner = u.id === 'owner';
                const mine = owner || (u.admin && !me.owner);
                return (
                  <tr key={u.id}>
                    <td>
                      <strong>{u.name}</strong>{' '}
                      {owner && <span className="pill green">{t.usOwner}</span>}
                      {u.disabled && <span className="pill job-warning">{t.usDisabled}</span>}
                      {u.mustChange && <small className="muted"> {t.usPending}</small>}
                    </td>
                    <td>{summary(u)}</td>
                    <td>{u.totp ? '✓' : '—'}</td>
                    <td>{u.lastLogin ? new Date(u.lastLogin).toLocaleString(lang) : t.usNever}</td>
                    <td>
                      {!mine && (
                        <span className="action-row">
                          <button
                            className="small"
                            onClick={() => open({ ...u, grants: { ...u.grants } }, null)}
                          >
                            {t.usPermissions}
                          </button>
                          <button
                            className="small"
                            onClick={() => open(null, { user: u, what: 'password' })}
                          >
                            {t.usReset}
                          </button>
                          {u.totp && (
                            <button
                              className="small"
                              onClick={() => open(null, { user: u, what: 'totp' })}
                            >
                              {t.usReset2fa}
                            </button>
                          )}
                          <button
                            className="small"
                            onClick={() => open(null, { user: u, what: 'delete' })}
                          >
                            {t.usDelete}
                          </button>
                        </span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      )}
      {draft && (
        <div className="overlay">
          <section className="modal" role="dialog" aria-modal="true" aria-labelledby="user-title">
            <h2 id="user-title">{draft.id ? t.usEdit + ' ' + draft.name : t.usNew}</h2>
            <form
              onSubmit={run(async () => {
                const { id, ...change } = draft;
                const body = {
                  name: change.name,
                  admin: change.admin,
                  disabled: change.disabled,
                  grants: change.grants,
                };
                if (id) await api.updateUser(id, body, password);
                else {
                  const r = await api.addUser(body, password);
                  setSecret({ name: body.name, password: r.temporary });
                }
              })}
            >
              {!draft.id && (
                <>
                  <p className="muted tiny">{t.usNewHelp}</p>
                  <label>
                    {t.usName}
                    <input
                      required
                      autoFocus
                      autoComplete="off"
                      spellCheck={false}
                      pattern="[a-z0-9][a-z0-9._\-]{1,31}"
                      title={t.usNameHelp}
                      value={draft.name}
                      onChange={(e) => setDraft({ ...draft, name: e.target.value.toLowerCase() })}
                    />
                  </label>
                </>
              )}
              {me.owner && (
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={draft.admin}
                    onChange={(e) => setDraft({ ...draft, admin: e.target.checked })}
                  />
                  <span>
                    {t.usAdmin}
                    <br />
                    <small className="muted">{t.usAdminHelp}</small>
                  </span>
                </label>
              )}
              {!draft.admin && (
                <fieldset className="grants">
                  <legend>{t.usServers}</legend>
                  {servers.map((s) => (
                    <label key={s.id}>
                      <span>{s.name}</span>
                      <select
                        value={draft.grants[s.id] || ''}
                        onChange={(e) => {
                          const grants = { ...draft.grants };
                          if (e.target.value) grants[s.id] = e.target.value as Level;
                          else delete grants[s.id];
                          setDraft({ ...draft, grants });
                        }}
                      >
                        <option value="">{t.usNone}</option>
                        {(['view', 'operate', 'manage'] as const).map((l) => (
                          <option key={l} value={l}>
                            {names[l]}
                          </option>
                        ))}
                      </select>
                    </label>
                  ))}
                  <p className="muted tiny">{t.usLevels}</p>
                  {Object.values(draft.grants).includes('manage') && (
                    <p className="warning-box">⚠ {t.usManageRisk}</p>
                  )}
                </fieldset>
              )}
              {draft.id && (
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={draft.disabled}
                    onChange={(e) => setDraft({ ...draft, disabled: e.target.checked })}
                  />
                  <span>{t.usBlock}</span>
                </label>
              )}
              {confirmField}
              {footer(draft.id ? t.usSave : t.usCreate)}
            </form>
          </section>
        </div>
      )}
      {ask && (
        <div className="overlay">
          <section
            className="modal narrow"
            role="dialog"
            aria-modal="true"
            aria-labelledby="user-ask"
          >
            <h2 id="user-ask">{questions[ask.what][0]}</h2>
            <p className="confirm-target">{ask.user.name}</p>
            <p className="muted">{questions[ask.what][1]}</p>
            <form
              onSubmit={run(async () => {
                if (ask.what === 'delete') await api.deleteUser(ask.user.id, password);
                else {
                  const r = await api.resetUser(ask.user.id, ask.what, password);
                  if (r.temporary) setSecret({ name: ask.user.name, password: r.temporary });
                }
              })}
            >
              {confirmField}
              {footer(questions[ask.what][0])}
            </form>
          </section>
        </div>
      )}
      {secret && !draft && !ask && (
        <div className="overlay">
          <section
            className="modal narrow"
            role="dialog"
            aria-modal="true"
            aria-labelledby="user-secret"
          >
            <h2 id="user-secret">
              {t.usTemporary} {secret.name}
            </h2>
            <pre className="command">{secret.password}</pre>
            <p className="warning-box">⚠ {t.usTemporaryHelp}</p>
            <div className="modal-footer">
              <button className="primary" onClick={() => setSecret(null)}>
                {t.close}
              </button>
            </div>
          </section>
        </div>
      )}
    </>
  );
}
