import type { Container } from './types.ts';

export interface Usage {
  cpu: number | null; // share of the whole server, 0 to 100
  memory: number;
  limit: number;
}
export type UsageMap = Record<string, Usage>;

export function formatBytes(n: number): string {
  if (n >= 1024 ** 3) return (n / 1024 ** 3).toFixed(1) + ' GiB';
  if (n > 0 && n < 1024 ** 2) return Math.ceil(n / 1024) + ' KiB';
  return Math.round(n / 1024 ** 2) + ' MiB';
}
export function formatRate(n: number): string {
  if (n >= 1024 ** 2) return (n / 1024 ** 2).toFixed(1) + ' MiB/s';
  return (n < 1024 && n > 0 ? '<1' : Math.round(n / 1024)) + ' KiB/s';
}
export const degrees = (n: number) => Math.round(n) + ' °C';
export function formatCpu(n: number | null): string {
  if (n === null) return '…';
  return (n > 0 && n < 0.1 ? '<0.1' : n.toFixed(1)) + '%';
}
// Total of the containers that have a sample; null when none has.
export function totalUsage(containers: Container[], usage: UsageMap): Usage | null {
  const found = containers.flatMap((c) => usage[c.id] || []);
  if (!found.length) return null;
  const known = found.filter((u) => u.cpu !== null);
  return {
    cpu: known.length ? known.reduce((sum, u) => sum + u.cpu!, 0) : null,
    memory: found.reduce((sum, u) => sum + u.memory, 0),
    limit: 0,
  };
}
export const isHigh = (u: Usage) =>
  (u.cpu ?? 0) >= 80 || (u.limit > 0 && u.memory / u.limit >= 0.9);

// Containers Docker is running, to notice changes made outside this page.
export const runningKey = (ids: string[]) => [...ids].sort().join();
