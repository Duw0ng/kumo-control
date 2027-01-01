import type { Job, Server } from './types';
import { deployText, groupJobs, jobActive, jobForced, jobOfProject } from './job-state';
import { describeCode } from './api-errors';
import { copy, type Language } from './i18n';

export function JobPanel({
  jobs,
  servers,
  lang,
  error,
  onCancel,
}: {
  jobs: Job[];
  servers: Server[];
  lang: Language;
  error: string;
  onCancel: (batch: string) => void;
}) {
  const t = copy[lang];
  const descriptions: Record<string, string> = {
    confirmed: t.jobConfirmed,
    stopped_forced: t.jobForced,
    stopped_oom: t.jobOom,
    restart_confirmed: t.jobRestartConfirmed,
    action_rejected: t.jobRejected,
    dispatch_not_started: t.jobNotStarted,
    permission_or_server_unavailable: t.jobPermission,
    credential_unavailable: t.jobCredential,
    preflight_failed: t.jobPreflight,
    state_changed: t.jobStateChanged,
    verification_failed: t.jobVerifyFailed,
    action_uncertain: t.jobUncertain,
    state_unconfirmed: t.jobStateUnconfirmed,
    interrupted: t.jobInterrupted,
    interrupted_before_dispatch: t.jobNotStarted,
    default_timeout_ack_required: t.jobTimeoutAck,
    name_confirmation_required: t.jobNameRequired,
    batch_stopped: t.batchStopped,
    batch_cancelled: t.batchCancelled,
    batch_interrupted: t.batchInterrupted,
    dependency_not_ready: t.batchNotReady,
    compose_failed: t.cmFailedShort,
    compose_unhealthy: t.gtUnhealthy.replace(':', '.'),
    clone_failed: t.imCloneFailed,
    cloned: t.imCloned,
    import_exists: t.imTaken,
    compose_not_running: t.cmNotRunningShort,
    plan_changed: t.cmPlanChanged,
  };
  const describe = (d: string) => descriptions[d] || deployText(d, t);
  const statusText: Record<Job['status'], string> = {
    pending: t.jobPending,
    queued: t.jobQueued,
    running: t.jobRunning,
    verifying: t.jobVerifying,
    succeeded: t.jobSucceeded,
    failed: t.jobFailed,
    unknown: t.jobUnknown,
  };
  const active = jobs.filter(jobActive);
  const units = groupJobs(jobs);
  const row = (j: Job) => (
    <article className="job-row" key={j.id}>
      <span className={'job-dot ' + (jobForced(j) ? 'unknown' : j.status)} aria-hidden="true" />
      <div className="job-target">
        <strong>
          {t[j.action]}
          {j.auto ? ' (' + t.gtAutoMark + ')' : ''} ·{' '}
          {j.containerName ||
            (jobOfProject(j) ? t.project + ' ' + j.project : j.containerId.slice(0, 12))}
        </strong>
        <small>
          {servers.find((s) => s.id === j.serverId)?.name || j.serverId.slice(0, 12)}
          {j.actor && !['admin', 'kumo'].includes(j.actor) ? ' · ' + j.actor : ''} ·{' '}
          <span className="mono">{j.project || j.containerId.slice(0, 12)}</span>
        </small>
      </div>
      <div className="job-detail">
        <span
          className={
            'pill ' +
            (j.status === 'succeeded' && !jobForced(j)
              ? 'green'
              : jobForced(j) || j.status === 'unknown' || j.status === 'failed'
                ? 'job-warning'
                : 'neutral')
          }
        >
          {jobForced(j)
            ? t.jobForcedPill
            : j.status === 'failed' && j.detail?.startsWith('compose_')
              ? t.cmPill
              : statusText[j.status]}
        </span>
        <small>
          {describe(j.detail || '') ||
            (j.status === 'pending' ? t.jobPendingHelp : jobActive(j) ? t.jobWaiting : '')}
          {j.observedState ? ' · ' + t.state + ': ' + j.observedState : ''}
        </small>
        {j.errorCode && (
          <small className="job-diagnostic">
            {describeCode(j.errorCode, lang, j.errorMessage)}
          </small>
        )}
      </div>
      <small className="job-time">
        {new Date(j.createdAt).toLocaleTimeString(lang === 'es' ? 'es-419' : 'en', {
          hour: '2-digit',
          minute: '2-digit',
        })}
      </small>
    </article>
  );
  return (
    <section className="panel job-panel" aria-label={t.jobs}>
      <div className="panel-head">
        <div>
          <h2>
            {t.jobs}{' '}
            <span className="count">
              {active.length} {t.jobActive}
            </span>
          </h2>
          <p className="muted tiny">{t.jobHelp}</p>
        </div>
      </div>
      {error && (
        <div className="alert job-alert" role="alert">
          {t.jobPollingError}: {error}
        </div>
      )}
      {units.length === 0 ? (
        <div className="jobs-empty">{t.noJobs}</div>
      ) : (
        <div className="job-list" aria-live="polite">
          {units.map((unit) => {
            if (!unit[0].batch) return row(unit[0]);
            const waiting = unit.some((j) => j.status === 'pending');
            const finished = unit.filter((j) => !jobActive(j)).length;
            return (
              <div className="job-batch" key={unit[0].batch}>
                <div className="job-batch-head">
                  <strong>
                    {t[unit[0].action]} · {t.project} {unit[0].project}
                  </strong>
                  <span className="count">
                    {finished}/{unit[0].steps}
                  </span>
                  {waiting && (
                    <button className="small" onClick={() => onCancel(unit[0].batch!)}>
                      {t.batchCancel}
                    </button>
                  )}
                </div>
                {unit.map(row)}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
