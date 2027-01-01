import { useEffect, useRef, useState } from 'react';
import type { ComposePlan, Job, Server } from './types';
import { api } from './api';
import { ApiError, describeCode, formatApiError } from './api-errors';
import { deployText, jobActive } from './job-state';
import { GitPanel, type GitChoice } from './GitPanel';
import { MovePanel } from './MovePanel';
import { UploadPanel } from './UploadPanel';
import { VariablesPanel } from './VariablesPanel';
import { VersionsPanel } from './VersionsPanel';
import { copy, type Language } from './i18n';

// Applies the project's own files: simulate, review, confirm, watch.
export function ComposeDialog({
  server,
  servers,
  project,
  file = '',
  busy: serverBusy,
  lang,
  onJob,
  onGrant,
  onFolder,
  onClose,
}: {
  server: Server;
  servers: Server[];
  project: string;
  file?: string; // of an imported project that never ran
  busy: boolean; // another action is active on the server
  lang: Language;
  onJob: (j: Job) => void;
  onGrant: () => void;
  onFolder: (path: string) => void;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [plan, setPlan] = useState<ComposePlan | null>(null);
  const [error, setError] = useState('');
  const [refused, setRefused] = useState(''); // stays while the new plan loads
  const [sending, setSending] = useState(false);
  const [job, setJob] = useState<Job | null>(null);
  const [output, setOutput] = useState('');
  const [name, setName] = useState('');
  const [accepted, setAccepted] = useState(false);
  const [round, setRound] = useState(0);
  const [panel, setPanel] = useState(false);
  const [restored, setRestored] = useState(false);
  const [git, setGit] = useState(false);
  const [move, setMove] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [choice, setChoice] = useState<GitChoice | null>(null);
  const box = useRef<HTMLPreElement>(null);
  const allowed = server.terminal && server.control;
  const running = !!job && jobActive(job);

  useEffect(() => {
    if (!allowed) return;
    let active = true;
    setPlan(null);
    setName('');
    setAccepted(false);
    api
      .composePlan(server.id, project, file)
      .then((p) => {
        if (!active) return;
        setPlan(p);
        setError('');
      })
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [server.id, project, file, allowed, round, lang]);

  useEffect(() => {
    if (!job || !jobActive(job)) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const next = await api.job(job.id);
        // Read after the state, so the last lines are never missed.
        const text = await api.jobOutput(job.id).catch((e) => {
          if (e instanceof ApiError && e.status === 404) return null;
          throw e;
        });
        if (!active) return;
        if (text) setOutput(text.text);
        setError('');
        if (!jobActive(next)) {
          setJob(next);
          setRound((n) => n + 1);
          return;
        }
      } catch (e) {
        if (active) setError(formatApiError(e, lang));
      }
      if (active) timer = setTimeout(poll, 1000);
    };
    void poll();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [job?.id, running, lang]);
  useEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [output]);

  const send = async (action: 'apply' | 'pull' | 'rebuild' | 'update' | 'release' | 'down') => {
    setSending(true);
    setError('');
    setRefused('');
    setOutput('');
    setPanel(false);
    setGit(false);
    setMove(false);
    setUploading(false);
    setRestored(false);
    try {
      const j = await api.compose(server.id, project, {
        action,
        file,
        branch: action === 'update' && choice && 'branch' in choice ? choice.branch : '',
        commit: action === 'release' && choice && 'commit' in choice ? choice.commit : '',
        from: action === 'release' && choice && 'commit' in choice ? choice.from || '' : '',
        ...(choice && 'upload' in choice && { upload: choice.upload, name: choice.name }),
        ...(choice && 'back' in choice && { back: choice.back }),
        revision: plan?.revision || '',
        confirmName: name,
        defaultTimeoutAcknowledged: accepted,
      });
      setJob(j);
      setChoice(null);
      onJob(j);
    } catch (e) {
      setRefused(formatApiError(e, lang));
      if (e instanceof ApiError && e.code === 'plan_changed') setRound((n) => n + 1);
    } finally {
      setSending(false);
    }
  };
  const versions = panel || git || move || uploading; // one of them replaces the plan
  const all = !!plan && (plan.builds || plan.imported || !!choice); // actions that can reach every container
  const recreated = plan?.changes.filter((c) => c.change === 'recreate') || [];
  const existing = plan?.changes.filter((c) => c.state) || [];
  const pending = plan?.changes.filter((c) => !['same', 'orphan'].includes(c.change)) || [];
  const touched = all ? existing : recreated;
  const guarded = touched.some((c) => c.protected);
  const byDefault = touched.filter((c) => c.stopTimeout === null && c.state === 'running');
  const busy = sending || running || serverBusy;
  const consent = (!guarded || name === project) && (!byDefault.length || accepted) && !busy;
  const ready = !!plan && !plan.problem && pending.length > 0 && consent;
  const risks: Record<string, string> = {
    privileged: t.rkPrivileged,
    docker_socket: t.rkSocket,
    host_network: t.rkNetwork,
    host_pid: t.rkPid,
    capability: t.rkCapability,
    host_folder: t.rkFolder,
    public_port: t.rkPort,
    no_restart: t.rkRestart,
  };
  const labels = {
    recreate: t.cmRecreate,
    create: t.cmCreate,
    start: t.cmStart,
    same: t.cmSame,
    orphan: t.cmOrphan,
  };
  const outcome = job && !running && (
    <div className={job.status === 'succeeded' ? 'success' : 'alert'} role="status">
      {job.action === 'move'
        ? deployText(job.detail || '', t) ||
          (job.status === 'unknown'
            ? t.mvInterrupted
            : describeCode(job.errorCode || 'remote_failed', lang, job.errorMessage))
        : job.status === 'succeeded'
          ? job.action === 'pull'
            ? t.cmPulled
            : job.action === 'down'
              ? t.cmDownDone
              : t.cmApplied
          : job.detail === 'compose_not_running'
            ? t.cmNotRunning + ' ' + job.containerName + '.'
            : job.detail === 'compose_unhealthy'
              ? t.gtUnhealthy + ' ' + job.containerName + '.'
              : deployText(job.detail || '', t)
                ? deployText(job.detail || '', t)
                : job.detail === 'plan_changed'
                  ? describeCode('plan_changed', lang)
                  : job.status === 'unknown'
                    ? t.cmUnknown
                    : job.errorCode
                      ? describeCode(job.errorCode, lang, job.errorMessage)
                      : job.action === 'pull'
                        ? t.cmPullFailed
                        : t.cmFailed}
    </div>
  );
  return (
    <div className="overlay">
      <section
        className="modal project-action"
        role="dialog"
        aria-modal="true"
        aria-labelledby="compose-title"
      >
        <div className="modal-title">
          <h2 id="compose-title">
            {t.cmTitle} · {project}
          </h2>
          <button className="icon-button" onClick={onClose} aria-label={t.close}>
            ×
          </button>
        </div>
        {!allowed ? (
          <>
            <p>{server.terminal ? t.cmNeedsControl : t.cmNeedsTerminal}</p>
            <div className="modal-footer">
              <button className="secondary" onClick={onClose}>
                {t.close}
              </button>
              {!server.terminal && (
                <button className="primary" onClick={onGrant}>
                  {t.cmGrant}
                </button>
              )}
            </div>
          </>
        ) : (
          <>
            <p className="muted tiny">{t.cmHelp}</p>
            {(refused || error) && (
              <div className="alert" role="alert">
                {refused || error}
              </div>
            )}
            {outcome}
            {restored && <div className="success">{t.vsRestored}</div>}
            <div className="details-body">
              {plan && (
                <p className="tiny compose-files">
                  {[...plan.source.files, ...plan.source.envFiles].map((f) => (
                    <span className="mono" key={f}>
                      {f}
                    </span>
                  ))}
                  <button
                    className="small accent-text"
                    disabled={running}
                    onClick={() => onFolder(plan.source.dir)}
                  >
                    {t.cmOpen}
                  </button>
                  <button
                    className="small accent-text"
                    disabled={running}
                    aria-expanded={panel}
                    onClick={() => {
                      setPanel(!panel);
                      setUploading(false);
                      setGit(false);
                      setMove(false);
                      setRestored(false);
                    }}
                  >
                    {t.vsButton}
                  </button>
                  {plan.git && existing.length > 0 && (
                    <button
                      className="small accent-text"
                      disabled={running}
                      aria-expanded={git}
                      onClick={() => {
                        setGit(!git);
                        setPanel(false);
                        setMove(false);
                        setRestored(false);
                      }}
                    >
                      {t.gtButton}
                    </button>
                  )}
                  {plan.imported && !plan.git && project !== 'kumo-control' && (
                    <button
                      className="small accent-text"
                      disabled={running}
                      aria-expanded={uploading}
                      onClick={() => {
                        setUploading(!uploading);
                        setPanel(false);
                        setMove(false);
                        setRestored(false);
                      }}
                    >
                      {t.ulButton}
                    </button>
                  )}
                  <button
                    className="small accent-text"
                    disabled={running}
                    aria-expanded={move}
                    onClick={() => {
                      setMove(!move);
                      setUploading(false);
                      setGit(false);
                      setPanel(false);
                      setRestored(false);
                    }}
                  >
                    {t.move}
                  </button>
                </p>
              )}
              {git && (
                <GitPanel
                  server={server.id}
                  project={project}
                  lang={lang}
                  onChoose={(c) => {
                    setChoice(c);
                    setGit(false);
                    setJob(null);
                    setOutput('');
                  }}
                />
              )}
              {uploading && (
                <UploadPanel
                  server={server.id}
                  project={project}
                  file={file}
                  lang={lang}
                  onChoose={(c) => {
                    setChoice(c);
                    setUploading(false);
                    setJob(null);
                    setOutput('');
                  }}
                />
              )}
              {move && (
                <MovePanel
                  server={server}
                  servers={servers}
                  project={project}
                  busy={busy}
                  lang={lang}
                  onJob={(j) => {
                    setMove(false);
                    setOutput('');
                    setJob(j);
                    onJob(j);
                  }}
                />
              )}
              {panel && (
                <VersionsPanel
                  server={server.id}
                  project={project}
                  lang={lang}
                  onRestored={() => {
                    setPanel(false);
                    setRestored(true);
                    setJob(null);
                    setOutput('');
                    setRound((n) => n + 1);
                  }}
                />
              )}
              {!plan && !error && !running && (
                <p className="muted" role="status">
                  {t.cmChecking}
                </p>
              )}
              {plan && !running && !versions && (
                <VariablesPanel
                  key={round + plan.revision}
                  server={server.id}
                  project={project}
                  file={file}
                  plan={plan}
                  busy={busy}
                  lang={lang}
                  onSaved={() => {
                    setJob(null);
                    setOutput('');
                    setRefused('');
                    setRound((n) => n + 1);
                  }}
                />
              )}
              {plan?.problem && (
                <>
                  <p>
                    <b>{t.cmProblem}</b>
                  </p>
                  <pre className="command">{plan.problem}</pre>
                </>
              )}
              {plan?.warnings.map((w) => (
                <p className="warning-box" key={w}>
                  ⚠ {w.startsWith('kept:') ? w.slice(5) + ': ' + t.cmKept : w}
                </p>
              ))}
              {plan && !running && !versions && plan.risks && plan.risks.length > 0 && (
                <details className="risks" open={!existing.length}>
                  <summary>
                    {t.rkTitle} ({plan.risks.length})
                  </summary>
                  <ul>
                    {plan.risks.map((r) => (
                      <li key={r.service + r.code + r.detail}>
                        <b>{r.service}</b>: {risks[r.code] || r.code}
                        {r.detail && <span className="mono"> {r.detail}</span>}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
              {plan && !plan.problem && !plan.reviewed && (
                <p className="warning-box">⚠ {t.rkUnknown}</p>
              )}
              {plan && !plan.problem && !running && !versions && (
                <ul className="compose-changes">
                  {plan.changes.map((c) => (
                    <li key={c.name}>
                      <strong>
                        {c.name}
                        {c.protected && (
                          <span role="img" aria-label={t.protected}>
                            {' '}
                            🔒
                          </span>
                        )}
                      </strong>
                      <span
                        className={
                          'pill ' +
                          (c.change === 'recreate'
                            ? 'warn'
                            : c.change === 'create' || c.change === 'start'
                              ? 'ok'
                              : 'neutral')
                        }
                      >
                        {labels[c.change]}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
              {plan && !plan.problem && !pending.length && !running && (
                <p className="muted">✓ {t.cmNothing}</p>
              )}
              {recreated.length > 0 && !running && <p className="muted tiny">{t.cmRecreateHelp}</p>}
              {((output && !versions) || running) && (
                <pre
                  className="command compose-output"
                  ref={box}
                  tabIndex={0}
                  aria-label={t.cmOutput}
                >
                  {output || t.loading}
                </pre>
              )}
            </div>
            {!running && !versions && byDefault.length > 0 && (
              <label className="checkbox-row plan-accept">
                <input
                  type="checkbox"
                  checked={accepted}
                  onChange={(e) => setAccepted(e.target.checked)}
                />
                <span>
                  {t.planAccept} <b>{byDefault.map((c) => c.name).join(', ')}</b>
                </span>
              </label>
            )}
            {!running &&
              !versions &&
              (guarded || (!choice && plan?.imported && existing.length > 0)) && (
                <label className="permission-field">
                  {guarded ? t.planTypeProject : t.cmTypeToRemove}{' '}
                  <strong className="mono">{project}</strong>
                  <input
                    autoComplete="off"
                    spellCheck={false}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                  />
                </label>
              )}
            {choice && !running && !versions && (
              <p className="warning-box">
                {'name' in choice
                  ? 'upload' in choice
                    ? t.ulReady + ' ' + choice.name + '. ' + t.ulData
                    : t.ulUndo + ' ' + choice.name + '. ' + t.gtReturnHelp
                  : 'branch' in choice
                    ? t.gtToBranch + ' ' + choice.branch + '.'
                    : (choice.from ? t.cpPromote : t.gtToCommit) +
                      ' ' +
                      choice.commit.slice(0, 7) +
                      ' “' +
                      choice.subject +
                      '”. ' +
                      (choice.from ? t.cpPromoteHelp : t.gtReturnHelp) +
                      ' ' +
                      (choice.from ? t.cpTurnsOff : t.gtTurnsOff)}{' '}
                <button className="small accent-text" onClick={() => setChoice(null)}>
                  {t.gtForget}
                </button>
              </p>
            )}
            {running && <p className="muted tiny">{t.cmLeave}</p>}
            {versions ? (
              <div className="modal-footer">
                <button
                  className="secondary"
                  onClick={() => {
                    setPanel(false);
                    setGit(false);
                    setMove(false);
                    setUploading(false);
                  }}
                >
                  {t.vsBack}
                </button>
              </div>
            ) : (
              <div className="modal-footer">
                <button
                  className="secondary"
                  disabled={busy || (!plan && !error)}
                  onClick={() => {
                    setJob(null);
                    setOutput('');
                    setError('');
                    setRefused('');
                    setRound((n) => n + 1);
                  }}
                >
                  ↻ {t.cmAgain}
                </button>
                {!choice && (
                  <button
                    className="secondary"
                    disabled={busy || !plan || !!plan.problem}
                    title={t.cmPullHelp}
                    onClick={() => send('pull')}
                  >
                    {t.cmPull}
                  </button>
                )}
                {!choice && plan?.imported && existing.length > 0 && (
                  <button
                    className="secondary"
                    disabled={!consent || name !== project}
                    title={t.cmDownHelp}
                    onClick={() => send('down')}
                  >
                    {t.cmDown}
                  </button>
                )}
                {plan && ((plan.git && existing.length > 0) || (choice && 'name' in choice)) && (
                  <button
                    className={choice ? 'primary' : 'secondary'}
                    disabled={!consent || !!plan.problem}
                    title={choice ? undefined : t.cmUpdateHelp}
                    onClick={() =>
                      send(
                        choice && ('commit' in choice || 'back' in choice) ? 'release' : 'update',
                      )
                    }
                  >
                    {!choice
                      ? t.cmUpdate
                      : 'name' in choice
                        ? 'upload' in choice
                          ? t.ulApply
                          : t.ulBack
                        : 'branch' in choice
                          ? t.gtToBranch + ' ' + choice.branch
                          : (choice.from ? t.cpPromote : t.gtToCommit) +
                            ' ' +
                            choice.commit.slice(0, 7)}
                  </button>
                )}
                {!choice && plan?.builds && existing.length > 0 && (
                  <button
                    className="secondary"
                    disabled={!consent || !!plan.problem}
                    title={t.cmRebuildHelp}
                    onClick={() => send('rebuild')}
                  >
                    {t.cmRebuild}
                  </button>
                )}
                {!choice && (
                  <button className="primary" disabled={!ready} onClick={() => send('apply')}>
                    {running
                      ? t.loading
                      : t.cmApply + (pending.length ? ' (' + pending.length + ')' : '')}
                  </button>
                )}
              </div>
            )}
          </>
        )}
      </section>
    </div>
  );
}
