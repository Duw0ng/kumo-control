import { useEffect, useState } from 'react';
import type { ProjectAction, ProjectPlan } from './types';
import { copy, type Language } from './i18n';

export interface ProjectActionTarget {
  server: string;
  serverName: string;
  project: string;
  action: ProjectAction;
}

// Shows exactly what will be sent and in which order, before anything is sent.
export function ProjectActionDialog({
  target,
  lang,
  load,
  run,
  onClose,
}: {
  target: ProjectActionTarget;
  lang: Language;
  load: () => Promise<{ plan?: ProjectPlan; error?: string }>;
  run: (ids: string[], timeoutAccepted: boolean, name: string) => Promise<string>;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [plan, setPlan] = useState<ProjectPlan | null>(null);
  const [excluded, setExcluded] = useState<string[]>([]);
  const [accepted, setAccepted] = useState(false);
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [round, setRound] = useState(0);
  useEffect(() => {
    let active = true;
    setPlan(null);
    setError('');
    void load().then((r) => {
      if (!active) return;
      setPlan(r.plan || null);
      setError(r.error || '');
    });
    return () => {
      active = false;
    };
  }, [round]);
  const stops = target.action !== 'start';
  const steps = plan?.steps.filter((s) => !excluded.includes(s.id)) || [];
  const guarded = stops && steps.some((s) => s.protected);
  const byDefault = stops ? steps.filter((s) => s.stopTimeout === null) : [];
  const ready =
    steps.length > 0 &&
    (!guarded || name === target.project) &&
    (!byDefault.length || accepted) &&
    !busy;
  const reasons: Record<string, string> = {
    state: t.skipState,
    completed: t.skipCompleted,
    one_off: t.skipOneOff,
  };
  const submit = async () => {
    setBusy(true);
    const failure = await run(
      steps.map((s) => s.id),
      accepted,
      guarded ? name : '',
    );
    setBusy(false);
    if (failure) setError(failure);
  };
  return (
    <div className="overlay">
      <section
        className="modal project-action"
        role="dialog"
        aria-modal="true"
        aria-labelledby="project-action-title"
      >
        <div className="modal-title">
          <h2 id="project-action-title">
            {t[target.action]} · {target.project}
          </h2>
          <button className="icon-button" disabled={busy} onClick={onClose} aria-label={t.close}>
            ×
          </button>
        </div>
        <p className="muted tiny">
          {target.serverName} · {target.action === 'stop' ? t.planStopHelp : t.planStartHelp}
        </p>
        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}
        {!plan && !error && (
          <p className="muted" role="status">
            {t.loading}
          </p>
        )}
        {plan && (
          <div className="details-body">
            {!plan.steps.length && <p className="muted">{t.planEmpty}</p>}
            <ol className="plan">
              {plan.steps.map((s) => {
                const on = !excluded.includes(s.id);
                return (
                  <li key={s.id} className={on ? '' : 'off'}>
                    <label>
                      <input
                        type="checkbox"
                        checked={on}
                        disabled={busy}
                        onChange={() =>
                          setExcluded(on ? [...excluded, s.id] : excluded.filter((x) => x !== s.id))
                        }
                      />
                      <span>
                        <strong>
                          {s.name}
                          {s.protected && (
                            <span role="img" aria-label={t.protected}>
                              {' '}
                              🔒
                            </span>
                          )}
                        </strong>
                        <small>
                          {stops &&
                            (s.stopTimeout === null
                              ? t.planDefaultTimeout
                              : s.stopTimeout < 0
                                ? t.planNoLimit
                                : t.planTimeout + ' ' + s.stopTimeout + ' s')}
                          {!stops && s.state}
                          {s.waitHealthy && ' · ' + t.planWaitHealthy}
                        </small>
                      </span>
                    </label>
                  </li>
                );
              })}
            </ol>
            {plan.skipped.length > 0 && (
              <p className="muted tiny">
                {t.planSkipped}{' '}
                {plan.skipped
                  .map((s) => s.name + ' (' + (reasons[s.reason] || s.reason) + ')')
                  .join(', ')}
              </p>
            )}
          </div>
        )}
        {steps.length > 0 && <p className="muted tiny">{t.planFailure}</p>}
        {byDefault.length > 0 && (
          <label className="checkbox-row plan-accept">
            <input
              type="checkbox"
              checked={accepted}
              disabled={busy}
              onChange={(e) => setAccepted(e.target.checked)}
            />
            <span>
              {t.planAccept} <b>{byDefault.map((s) => s.name).join(', ')}</b>
            </span>
          </label>
        )}
        {guarded && (
          <label className="permission-field">
            {t.planTypeProject} <strong className="mono">{target.project}</strong>
            <input
              autoComplete="off"
              spellCheck={false}
              value={name}
              disabled={busy}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
        )}
        <div className="modal-footer">
          {error && (
            <button className="secondary" disabled={busy} onClick={() => setRound((n) => n + 1)}>
              ↻ {t.planReload}
            </button>
          )}
          <button className="secondary" disabled={busy} onClick={onClose}>
            {t.cancel}
          </button>
          <button className="primary" disabled={!ready} onClick={submit}>
            {busy ? t.loading : t[target.action] + ' (' + steps.length + ')'}
          </button>
        </div>
      </section>
    </div>
  );
}
