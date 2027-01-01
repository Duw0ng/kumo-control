import { useState } from 'react';
import type { ComposePlan } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// The values and profiles that the files of a project ask for. Kumo knows which
// ones are missing, never what the others say.
export function VariablesPanel({
  server,
  project,
  file,
  plan,
  busy,
  lang,
  onSaved,
}: {
  server: string;
  project: string;
  file: string;
  plan: ComposePlan;
  busy: boolean;
  lang: Language;
  onSaved: () => void;
}) {
  const t = copy[lang];
  const variables = plan.variables || [];
  const [values, setValues] = useState<Record<string, string>>({});
  const [profiles, setProfiles] = useState(plan.activeProfiles || []);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState('');
  const missing = variables.filter((v) => v.state === 'missing');
  const all = plan.profiles || [];
  if (!variables.length && !all.length) return null;
  const moved =
    profiles.length !== plan.activeProfiles.length ||
    profiles.some((p) => !plan.activeProfiles.includes(p));
  const written = Object.fromEntries(Object.entries(values).filter(([, v]) => v !== ''));
  const save = async () => {
    setSending(true);
    setError('');
    try {
      await api.setVariables(server, project, file, written, moved ? profiles : null);
      setValues({});
      onSaved();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setSending(false);
    }
  };
  const states = {
    set: t.vaSet,
    empty: t.vaEmpty,
    default: t.vaDefault,
    missing: t.vaMissing,
  };
  return (
    <details className="risks variables" open={missing.length > 0}>
      <summary>
        {missing.length
          ? `⚠ ${t.vaNeeded} (${missing.length})`
          : `${t.vaTitle} (${variables.length + all.length})`}
      </summary>
      <p className="muted tiny">{t.vaHelp}</p>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {[...missing, ...variables.filter((v) => v.state !== 'missing')].map((v) => (
        <label key={v.name}>
          <span>
            <b className="mono">{v.name}</b>{' '}
            <span className={'pill ' + (v.state === 'missing' ? 'warn' : 'neutral')}>
              {v.state === 'missing' && v.required ? t.vaRequired : states[v.state]}
            </span>
          </span>
          <input
            autoComplete="off"
            spellCheck={false}
            placeholder={v.default || (v.state === 'set' ? t.vaKeep : '')}
            value={values[v.name] || ''}
            onChange={(e) => setValues({ ...values, [v.name]: e.target.value })}
          />
        </label>
      ))}
      {all.length > 0 && (
        <fieldset>
          <legend>{t.vaProfiles}</legend>
          <p className="muted tiny">{t.vaProfilesHelp}</p>
          {all.map((p) => (
            <label className="checkbox-row" key={p}>
              <input
                type="checkbox"
                checked={profiles.includes(p)}
                onChange={(e) =>
                  setProfiles(e.target.checked ? [...profiles, p] : profiles.filter((x) => x !== p))
                }
              />
              <span className="mono">{p}</span>
            </label>
          ))}
        </fieldset>
      )}
      <button
        className="secondary small"
        disabled={busy || sending || (!moved && !Object.keys(written).length)}
        onClick={() => void save()}
      >
        {sending ? t.loading : t.vaSave}
      </button>
    </details>
  );
}
