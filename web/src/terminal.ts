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
const reasons: Record<string, [string, string, string]> = {
  exited: ['The session ended.', 'La sesión terminó.', 'セッションが終了しました。'],
  disconnected: ['Connection lost.', 'Se perdió la conexión.', '接続が切れました。'],
  idle_timeout: [
    'Closed after 30 minutes without typing.',
    'Se cerró tras 30 minutos sin escribir.',
    '30 分間入力がなかったため閉じました。',
  ],
  time_limit: [
    'Closed: 4-hour limit reached.',
    'Se cerró: llegó al límite de 4 horas.',
    '4 時間の上限に達したため閉じました。',
  ],
  session_ended: [
    'Your Kumo session ended.',
    'Tu sesión de Kumo terminó.',
    'Kumo のセッションが終了しました。',
  ],
  permission_revoked: [
    'Terminal access was disabled.',
    'Se deshabilitó el acceso a la terminal.',
    'ターミナルの許可が取り消されました。',
  ],
  container_removed: [
    'The container was removed.',
    'El contenedor fue eliminado.',
    'コンテナが削除されました。',
  ],
  controller_stopping: [
    'Kumo is shutting down.',
    'Kumo se está cerrando.',
    'Kumo を終了しています。',
  ],
};
export function closeReason(reason: string, lang: Language): string {
  return (reasons[reason] || reasons.disconnected)[{ en: 0, es: 1, ja: 2 }[lang]];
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
