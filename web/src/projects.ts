import type { Container, ContainerDetails } from './types.ts';

export interface ProjectGroup {
  project: string; // empty for containers created outside Compose
  containers: Container[];
}
// Compose projects first in alphabetical order, standalone containers last.
export function groupByProject(containers: Container[]): ProjectGroup[] {
  const groups = new Map<string, Container[]>();
  for (const c of containers) {
    const key = c.project || '';
    groups.set(key, [...(groups.get(key) || []), c]);
  }
  return [...groups]
    .map(([project, items]) => ({ project, containers: items }))
    .sort((a, b) =>
      !a.project ? 1 : !b.project ? -1 : a.project < b.project ? -1 : a.project > b.project ? 1 : 0,
    );
}

export interface Advice {
  id:
    | 'privileged'
    | 'dockerSocket'
    | 'anonymousVolume'
    | 'noStopTimeout'
    | 'noStopDatabase'
    | 'noStopGame'
    | 'noStopProxy'
    | 'noRestart'
    | 'noMounts';
  level: 'high' | 'normal' | 'low';
}
const rank = { high: 0, normal: 1, low: 2 };
// Facts worth a second look, most serious first. They describe configuration;
// they do not prove that something is wrong. The kind is guessed by the server
// from the image name and only changes the tone.
export function adviceFor(d: ContainerDetails): Advice[] {
  const writable = d.mounts.some((m) => !m.readOnly && m.type !== 'tmpfs');
  const found: Advice[] = [];
  if (d.privileged) found.push({ id: 'privileged', level: 'high' });
  if (d.dockerSocket) found.push({ id: 'dockerSocket', level: 'high' });
  if (d.mounts.some((m) => m.anonymous)) found.push({ id: 'anonymousVolume', level: 'normal' });
  if (d.stopTimeout === null) {
    if (d.kind === 'database') found.push({ id: 'noStopDatabase', level: 'high' });
    else if (d.kind === 'game') found.push({ id: 'noStopGame', level: 'high' });
    else if (d.kind === 'proxy') found.push({ id: 'noStopProxy', level: 'low' });
    else if (writable) found.push({ id: 'noStopTimeout', level: 'normal' });
  }
  if (d.restartPolicy === 'no') found.push({ id: 'noRestart', level: 'normal' });
  if (!d.mounts.length)
    found.push({
      id: 'noMounts',
      level: d.kind === 'database' || d.kind === 'game' ? 'high' : 'low',
    });
  return found.sort((a, b) => rank[a.level] - rank[b.level]);
}
export const needsAttention = (advice: Advice[]) => advice.some((a) => a.level !== 'low');

// Runs work over every item with a limited number in flight.
export async function inBatches<T>(items: T[], limit: number, work: (item: T) => Promise<void>) {
  const queue = [...items];
  await Promise.all(
    Array.from({ length: limit }, async () => {
      for (let item = queue.shift(); item !== undefined; item = queue.shift()) await work(item);
    }),
  );
}
