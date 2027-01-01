import type { Action, Job } from './types.ts';

export const jobActive = (j: Job) =>
  j.status === 'pending' ||
  j.status === 'queued' ||
  j.status === 'running' ||
  j.status === 'verifying';
export const canAction = (action: Action, state: string): boolean => {
  switch (action) {
    case 'start':
      return state === 'created' || state === 'exited';
    case 'stop':
      return state === 'running' || state === 'restarting';
    case 'restart':
    case 'pause':
      return state === 'running';
    case 'unpause':
      return state === 'paused';
  }
};
export function mergeJobs(previous: Job[], incoming: Job[], now = Date.now()): Job[] {
  // An in-flight poll may have begun before a recently accepted job committed.
  // Keep a recent optimistic admission until the list catches up.
  const ids = new Set(incoming.map((j) => j.id));
  const pending = previous.filter(
    (j) => !ids.has(j.id) && jobActive(j) && now - Date.parse(j.createdAt) < 15_000,
  );
  const prior = new Map(previous.map((j) => [j.id, j]));
  const enriched = incoming.map((j) =>
    j.containerName ? j : { ...j, containerName: prior.get(j.id)?.containerName },
  );
  return [...pending, ...enriched].sort(
    (a, b) =>
      Number(jobActive(b)) - Number(jobActive(a)) ||
      Date.parse(b.createdAt) - Date.parse(a.createdAt) ||
      (a.step || 0) - (b.step || 0),
  );
}
// The container stopped, but its process was killed instead of exiting by itself.
export const jobForced = (j: Job) => j.detail === 'stopped_forced' || j.detail === 'stopped_oom';

// Steps of one project action are shown together. Order: active first, then
// newest. Keeps every active unit and the most recent finished ones.
export function groupJobs(jobs: Job[], finished = 6): Job[][] {
  const units = new Map<string, Job[]>();
  for (const j of jobs) {
    const key = j.batch || j.id;
    units.set(key, [...(units.get(key) || []), j]);
  }
  let left = finished;
  return [...units.values()]
    .filter((unit) => unit.some(jobActive) || left-- > 0)
    .map((unit) => unit.sort((a, b) => (a.step || 0) - (b.step || 0)));
}
export const jobOfProject = (j: Job) =>
  ['apply', 'pull', 'rebuild', 'update', 'release', 'down', 'clone', 'move', 'home'].includes(
    j.action,
  );

// How an update from Git ended, when it was not simply a success.
export function deployText(detail: string, t: Record<string, unknown>): string {
  const moved: Record<string, string> = {
    moved: 'mvDone',
    copied: 'mvCopied',
    move_problem: 'mvRefused',
    move_undone: 'mvUndone',
    move_left: 'mvLeft',
    move_stopped: 'mvStopped',
    move_original: 'mvBoth',
  };
  if (moved[detail]) return String(t[moved[detail]]);
  if (detail.startsWith('rolled_back_')) return String(t.gtRolledBack);
  const key = {
    git_failed: 'gtGitFailed',
    upload_failed: 'ulFailed',
    new_files_invalid: 'gtInvalid',
    new_risks: 'gtNewRisks',
    review_needed: 'gtReview',
    rollback_failed: 'gtStuck',
    git_unreachable: 'gtProblem',
  }[detail];
  return key ? String(t[key]).replace(/:$/, '.') : '';
}
