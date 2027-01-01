import type { Audit } from './types.ts';

export const filterAudit = (
  list: Audit[],
  text: string,
  server: (id: string) => string,
): Audit[] => {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  return list.filter((a) => {
    const all = [a.at, a.actor, a.sourceIp, a.action, server(a.serverId), a.target, a.result]
      .join(' ')
      .toLowerCase();
    return words.every((w) => all.includes(w));
  });
};

// A spreadsheet runs cells that begin like a formula, so those get a quote.
const cell = (v: string) => '"' + (/^[=+\-@\t\r]/.test(v) ? "'" + v : v).replace(/"/g, '""') + '"';

export const auditCsv = (list: Audit[], server: (id: string) => string): string =>
  [
    ['at', 'actor', 'ip', 'action', 'server', 'target', 'result'],
    ...list.map((a) => [
      a.at,
      a.actor,
      a.sourceIp || '',
      a.action,
      server(a.serverId),
      a.target,
      a.result,
    ]),
  ]
    .map((row) => row.map(cell).join(',') + '\r\n')
    .join('');
