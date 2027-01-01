import { closeReason } from './terminal.ts';
import { describeCode } from './api-errors.ts';
import type { Metrics } from './types.ts';
import type { Language } from './i18n.ts';

export type LiveStatus = 'connecting' | 'live' | 'retrying' | 'ended';
export interface LiveMessage {
  type: string;
  containers?: { id: string; cpu: number | null; memory: number; limit: number }[] | null;
  metrics?: Metrics;
  sizes?: Record<string, number>;
  reason?: string;
  code?: string;
  message?: string;
}

// Trying again cannot help after these.
const finalReasons = [
  'session_ended',
  'permission_revoked',
  'container_removed',
  'time_limit',
  'done',
];
const finalCodes = [
  'ssh_auth_failed',
  'ssh_identity_mismatch',
  'docker_permission_denied',
  'docker_not_found',
];
export function canRetry(m: LiveMessage | null): boolean {
  if (m?.type === 'closed') return !finalReasons.includes(m.reason || '');
  if (m?.type === 'error') return !finalCodes.includes(m.code || '');
  return true; // the connection dropped without an explanation
}
export const retryDelay = (attempt: number) => Math.min(2000 * 2 ** attempt, 30000);

// Keeps a read-only live view open. Returns a function that stops it.
export function openLive(
  path: string,
  lang: () => Language,
  on: {
    status: (s: LiveStatus, detail: string) => void;
    message?: (m: LiveMessage) => void;
    bytes?: (data: ArrayBuffer) => void;
    open?: () => void;
  },
): () => void {
  let stopped = false;
  let socket: WebSocket | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let attempt = 0;
  const connect = () => {
    const url = new URL('/api/v1' + path, location.origin);
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(url);
    socket = ws;
    ws.binaryType = 'arraybuffer';
    let last: LiveMessage | null = null;
    let opened = 0;
    ws.onopen = () => {
      if (stopped) return;
      opened = Date.now();
      on.open?.();
      on.status('live', '');
    };
    ws.onmessage = (event) => {
      if (stopped) return;
      if (typeof event.data !== 'string') return on.bytes?.(event.data);
      const m = JSON.parse(event.data) as LiveMessage;
      if (m.type === 'error' || m.type === 'closed') last = m;
      else on.message?.(m);
    };
    ws.onclose = () => {
      if (stopped) return;
      const detail =
        last?.type === 'error' && last.code !== 'remote_failed'
          ? describeCode(last.code || '', lang(), last.message)
          : closeReason(last?.reason || 'disconnected', lang());
      if (!canRetry(last)) return on.status('ended', detail);
      // Only a view that lasted counts as recovered.
      if (opened && Date.now() - opened > 30000) attempt = 0;
      on.status('retrying', detail);
      timer = setTimeout(connect, retryDelay(attempt++));
    };
  };
  on.status('connecting', '');
  connect();
  return () => {
    stopped = true;
    clearTimeout(timer);
    socket?.close();
  };
}
