import type { Language } from './i18n.ts';

export function terminalUrl(
  server: string,
  cols: number,
  rows: number,
  container?: string,
  base: string = location.origin,
): string {
  const url = new URL('/api/v1/servers/' + encodeURIComponent(server) + '/terminal', base);
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  url.searchParams.set('cols', String(cols));
  url.searchParams.set('rows', String(rows));
  if (container) url.searchParams.set('container', container);
  return url.href;
}
const reasons: Record<string, [string, string]> = {
  exited: ['The session ended.', 'La sesión terminó.'],
  disconnected: ['Connection lost.', 'Se perdió la conexión.'],
  idle_timeout: [
    'Closed after 30 minutes without typing.',
    'Se cerró tras 30 minutos sin escribir.',
  ],
  time_limit: ['Closed: 4-hour limit reached.', 'Se cerró: llegó al límite de 4 horas.'],
  session_ended: ['Your Kumo session ended.', 'Tu sesión de Kumo terminó.'],
  permission_revoked: ['Terminal access was disabled.', 'Se deshabilitó el acceso a la terminal.'],
  container_removed: ['The container was removed.', 'El contenedor fue eliminado.'],
  controller_stopping: ['Kumo is shutting down.', 'Kumo se está cerrando.'],
};
export function closeReason(reason: string, lang: Language): string {
  return (reasons[reason] || reasons.disconnected)[lang === 'es' ? 1 : 0];
}

// The tab address carries IDs in the fragment, which browsers never send.
export function terminalTabHash(server: string, container?: string): string {
  return '#terminal/' + encodeURIComponent(server) + (container ? '/' + container : '');
}
export function parseTerminalHash(hash: string): { server: string; container?: string } | null {
  const match = /^#terminal\/([^/]+)(?:\/([a-f0-9]{64}))?$/.exec(hash);
  if (!match) return null;
  try {
    return { server: decodeURIComponent(match[1]), container: match[2] };
  } catch {
    return null;
  }
}
