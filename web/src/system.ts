import type { Container } from './types';

export function ago(seconds: number): string {
  if (seconds < 3600) return Math.floor(seconds / 60) + ' min';
  if (seconds < 86400) return Math.floor(seconds / 3600) + ' h';
  return Math.floor(seconds / 86400) + ' d';
}

// The container that publishes a port of the server, '' if none does.
export function publishedBy(
  containers: Pick<Container, 'name' | 'portBindings'>[],
  protocol: string,
  port: number,
): string {
  return (
    containers.find((c) =>
      c.portBindings?.some(
        (p) =>
          p.protocol === protocol &&
          p.publicStart > 0 &&
          port >= p.publicStart &&
          port <= p.publicEnd,
      ),
    )?.name || ''
  );
}
