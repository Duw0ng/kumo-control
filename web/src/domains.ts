import type { Container } from './types';

export interface DnsRecord {
  id: string;
  type: string;
  name: string;
  content: string;
  ttl: number;
  priority: number;
  proxied: boolean;
  canProxy: boolean;
  comment: string;
  editable: boolean;
  revision: string;
}
export interface DnsZone {
  id: string;
  name: string;
  status: string;
}
export interface Site {
  host: string;
  target: string; // container:port, or :port
  tls: boolean;
  redirect?: string; // the name where it sends its visits
}
export interface ProxyInfo {
  kind: 'none' | 'caddy' | 'nginx' | 'other';
  name: string;
  container: boolean;
  own: boolean;
  config: string;
  ready: boolean;
  reason?: string;
  privilege: boolean;
  https: boolean;
  sites: Site[];
  others: string[];
  installed?: boolean;
}
export interface SiteResult {
  upstream: string;
  reachable: boolean | null;
  https: 'automatic' | 'ok' | 'unavailable' | 'failed';
  detail?: string;
}
export interface SiteCheck {
  addresses: string[];
  ok: boolean;
  status: number;
  error?: string;
  expires?: string;
}
export const recordTypes = ['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA', 'NS'];

export const isAddress = (s: string) =>
  /^\d{1,3}(\.\d{1,3}){3}$/.test(s) || (s.includes(':') && /^[0-9a-fA-F:.]+$/.test(s));

// Addresses that only exist inside a house or a machine.
export const isPrivate = (s: string) =>
  /^(0|10|127|169\.254|192\.168|172\.(1[6-9]|2\d|3[01])|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7]))\./.test(
    s,
  ) || /^(::1$|f[cde])/i.test(s);

// The part before the domain, as people write it.
export const shortName = (name: string, zone: string) =>
  name === zone ? '@' : name.endsWith('.' + zone) ? name.slice(0, -zone.length - 1) : name;

// Accents and capitals in the way DNS writes them; '' when it is not a name.
export function fullName(sub: string, zone: string): string {
  const text = sub.trim().replace(/\.$/, '');
  const joined =
    !zone || text.toLowerCase().endsWith('.' + zone) || text.toLowerCase() === zone
      ? text
      : !text || text === '@'
        ? zone
        : text + '.' + zone;
  try {
    const host = new URL('http://' + joined).hostname;
    return /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/.test(host)
      ? host
      : '';
  } catch {
    return '';
  }
}

export type NameState =
  { state: 'ready' | 'wildcard' | 'missing' } | { state: 'elsewhere'; record: DnsRecord };

// Does a name already lead to this address?
export function nameState(records: DnsRecord[], host: string, address: string): NameState {
  const at = (name: string) =>
    records.filter((r) => r.name === name && ['A', 'AAAA', 'CNAME'].includes(r.type));
  const leads = (list: DnsRecord[], depth = 0): DnsRecord | null => {
    // Every address must be right: visitors get any of them.
    for (const r of list) {
      if (r.type === 'CNAME') {
        const next = at(r.content.toLowerCase().replace(/\.$/, ''));
        if (depth > 4 || !next.length || leads(next, depth + 1)) return r;
      } else if (r.content.toLowerCase() !== address.toLowerCase()) return r;
    }
    return null;
  };
  const exact = at(host);
  if (exact.length) {
    const wrong = leads(exact);
    return wrong ? { state: 'elsewhere', record: wrong } : { state: 'ready' };
  }
  // A name that exists with other records (TXT…) hides the wildcard.
  if (!records.some((r) => r.name === host)) {
    const parts = host.split('.');
    for (let i = 1; i < parts.length - 1; i++) {
      const wild = at('*.' + parts.slice(i).join('.'));
      if (wild.length) return leads(wild) ? { state: 'missing' } : { state: 'wildcard' };
    }
  }
  return { state: 'missing' };
}

export interface Target {
  container: string;
  port: number;
  open: string; // where it answers on the server; '' if nowhere
}

// Ports of running containers that could be a web page: TCP only.
export function targets(containers: Container[]): Target[] {
  const out: Target[] = [];
  for (const c of containers) {
    if (c.state !== 'running') continue;
    const seen = new Set<number>();
    for (const p of c.portBindings || []) {
      if (p.protocol !== 'tcp') continue;
      for (let n = p.privateStart; n <= p.privateEnd && n < p.privateStart + 20; n++) {
        if (seen.has(n)) continue;
        seen.add(n);
        const open = p.publicStart ? String(p.publicStart + n - p.privateStart) : '';
        out.push({ container: c.name, port: n, open });
      }
    }
  }
  return out;
}

export type PlacedSite = Site & { server: string; own: boolean };

// Each site under the longest domain that holds it; '' for the ones of none.
export function bySite<T extends { host: string }>(zones: string[], sites: T[]): Map<string, T[]> {
  const out = new Map<string, T[]>();
  const long = [...zones].sort((a, b) => b.length - a.length);
  for (const s of [...sites].sort((a, b) => a.host.localeCompare(b.host))) {
    const zone = long.find((z) => s.host === z || s.host.endsWith('.' + z)) || '';
    out.set(zone, [...(out.get(zone) || []), s]);
  }
  return out;
}

export type DiffLine = { kind: ' ' | '-' | '+'; text: string };
// What changes from one text to another, line by line, with little context.
export function lineDiff(from: string, to: string): DiffLine[] {
  const a = from.replace(/\n$/, '').split('\n').slice(0, 1500);
  const b = to.replace(/\n$/, '').split('\n').slice(0, 1500);
  const w = b.length + 1;
  const best = new Uint16Array((a.length + 1) * w);
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--)
      best[i * w + j] =
        a[i] === b[j]
          ? best[(i + 1) * w + j + 1]! + 1
          : Math.max(best[(i + 1) * w + j]!, best[i * w + j + 1]!);
  const all: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      all.push({ kind: ' ', text: a[i]! });
      i++;
      j++;
    } else if (i < a.length && (j >= b.length || best[(i + 1) * w + j]! >= best[i * w + j + 1]!))
      all.push({ kind: '-', text: a[i++]! });
    else all.push({ kind: '+', text: b[j++]! });
  }
  return all.filter((_, n) => all.slice(Math.max(0, n - 2), n + 3).some((l) => l.kind !== ' '));
}
