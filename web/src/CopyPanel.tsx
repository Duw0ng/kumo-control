import { useState } from 'react';
import type { GitStatus, ProjectCopy } from './types';
import type { GitChoice } from './GitPanel';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// Test copies of a project, and passing what was tried there to the original.
export function CopyPanel({
  server,
  project,
  git,
  lang,
  onChoose,
  onMade,
}: {
  server: string;
  project: string;
  git: GitStatus;
  lang: Language;
  onChoose: (c: GitChoice) => void;
  onMade: () => Promise<void>;
}) {
  const t = copy[lang];
  const [open, setOpen] = useState(false);
  const [name, setName] = useState((project + (lang === 'es' ? '-prueba' : '-test')).slice(0, 63));
  const [branch, setBranch] = useState(git.branch);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [made, setMade] = useState<ProjectCopy | null>(null);
  if (git.copyOf)
    return (
      <p className="alert calm">
        <span>
          {t.cpIsCopy} <b>{git.copyOf}</b>. {t.cpIsCopyHelp}
        </span>
      </p>
    );
  const make = async () => {
    setBusy(true);
    setError('');
    setMade(null);
    try {
      setMade(await api.copyProject(server, project, name, branch));
      setOpen(false);
      await onMade();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <h3>{t.cpTitle}</h3>
      <p className="muted tiny">{t.cpHelp}</p>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {made && (
        <div className="success" role="status">
          {t.cpMade} <b>{made.name}</b>. {t.cpNext}
          {made.ports.map((p) => (
            <span className="block" key={p.service + p.to}>
              {p.service}: {p.from} → <b>{p.to}</b>
            </span>
          ))}
        </div>
      )}
      {git.copies.length > 0 && (
        <ul className="compose-changes">
          {git.copies.map((c) => (
            <li key={c.name}>
              <span>
                <b>{c.name}</b> <span className="mono">{c.head.id.slice(0, 7)}</span>{' '}
                {c.head.subject}
              </span>
              {c.head.id === git.head.id ? (
                <span className="pill ok">{t.cpSame}</span>
              ) : (
                <button
                  className="secondary small"
                  onClick={() =>
                    onChoose({ commit: c.head.id, subject: c.head.subject, from: c.name })
                  }
                >
                  {t.cpPromote}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {open ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void make();
          }}
        >
          <label className="permission-field">
            {t.name}
            <input
              required
              pattern="[a-z0-9][a-z0-9_\-]{0,62}"
              autoComplete="off"
              spellCheck={false}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="permission-field">
            {t.gtBranch}
            <select value={branch} onChange={(e) => setBranch(e.target.value)}>
              {!git.branches.includes(branch) && <option>{branch}</option>}
              {git.branches.map((b) => (
                <option key={b}>{b}</option>
              ))}
            </select>
          </label>
          <p className="warning-box">⚠ {t.cpEnv}</p>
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
              {busy ? t.loading : t.cpMake}
            </button>
          </div>
        </form>
      ) : (
        <button className="secondary small" onClick={() => setOpen(true)}>
          {t.cpMake}
        </button>
      )}
    </>
  );
}
