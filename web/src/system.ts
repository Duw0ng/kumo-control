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

// coreDatabase recognizes what the database server itself needs, so the panel
// does not offer to delete it. The server of Kumo refuses it anyway.
export const coreDatabase = (name: string) =>
  !name ||
  /^(pg_|mysql\.|mariadb\.)/.test(name) ||
  /^(postgres|template[01]|mysql|sys|information_schema|performance_schema|root|admin|public|none|user|all|default)$/i.test(
    name,
  );
