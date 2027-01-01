import { useCallback, useEffect, useState } from 'react';
import type { Server } from './types';
import type { Place } from './DomainsPage';
import { api } from './api';
import { formatApiError } from './api-errors';
import { bySite, type PlacedSite, type SiteCheck } from './domains';
import { copy, type Language } from './i18n';

// Every domain of every account, and what each one shows in every server.
export function DomainList({
  servers,
  places,
  accounts,
  onPublish,
  onRecords,
  onConnect,
  lang,
}: {
  servers: Server[];
  places: Place[];
  accounts: { id: string; name: string }[];
  onPublish: (zone: string) => void;
  onRecords: (zone: string) => void;
  onConnect: () => void;
  lang: Language;
}) {
  const t = copy[lang];
  const [sites, setSites] = useState<PlacedSite[] | null>(null);
  const [errors, setErrors] = useState<string[]>([]);
  const [checks, setChecks] = useState<Record<string, SiteCheck | 'busy'>>({});
  const reachable = servers.filter((s) => s.terminal && s.control);
  const ids = reachable.map((s) => s.id).join();
  const load = useCallback(async () => {
    setSites(null);
    const found: PlacedSite[] = [];
    const failed: string[] = [];
    const queue = [...reachable];
    const work = async () => {
      for (let s = queue.shift(); s; s = queue.shift())
        try {
          const proxy = await api.proxy(s.id);
          for (const x of proxy.sites) found.push({ ...x, server: s.name, own: true });
          for (const host of proxy.others)
            found.push({ host, target: '', tls: false, server: s.name, own: false });
        } catch (e) {
          failed.push(s.name + ': ' + formatApiError(e, lang));
        }
    };
    await Promise.all([work(), work(), work(), work()]);
    setSites(found);
    setErrors(failed);
  }, [ids, lang]);
  useEffect(() => void load(), [load]);

  const check = async (host: string) => {
    setChecks((c) => ({ ...c, [host]: 'busy' }));
    try {
      const answer = await api.checkSite(host);
      setChecks((c) => ({ ...c, [host]: answer }));
    } catch {
      setChecks(({ [host]: _, ...rest }) => rest);
    }
  };
  const checkAll = async () => {
    const queue = [...new Set((sites || []).map((s) => s.host).filter((h) => !h.startsWith('*')))];
    const work = async () => {
      for (let h = queue.shift(); h; h = queue.shift()) await check(h);
    };
    await Promise.all([work(), work(), work()]);
  };
  const groups = bySite(
    places.map((p) => p.zone.name),
    sites || [],
  );
  const row = (s: PlacedSite) => {
    const c = checks[s.host];
    return (
      <li key={s.host + s.server}>
        <a href={'https://' + s.host} target="_blank" rel="noreferrer">
          <strong>{s.host}</strong>
        </a>
        <span className="muted tiny">
          {s.server}
          {s.redirect
            ? ` · ${t.dlGoes} ${s.redirect}`
            : s.own
              ? ' · ' + s.target
              : ' · ' + t.dlOther}
        </span>
        {c && (
          <span
            className={'pill ' + (c === 'busy' ? 'neutral' : c.ok ? 'ok' : 'warn')}
            title={c === 'busy' ? undefined : c.error}
          >
            {c === 'busy' ? t.pbChecking : c.ok ? '✓ ' + t.pbWorks : t.dlFails}
          </span>
        )}
      </li>
    );
  };
  return (
    <>
      {errors.map((e) => (
        <p className="warning-box" key={e}>
          ⚠ {e}
        </p>
      ))}
      <div className="action-row domain-tools">
        <button className="secondary small" onClick={() => void load()}>
          ↻ {t.refresh}
        </button>
        <button className="secondary small" disabled={!sites?.length} onClick={checkAll}>
          {t.dlCheckAll}
        </button>
        <button className="primary small" onClick={onConnect}>
          + {t.dlAdd}
        </button>
      </div>
      {places.map((p) => {
        const list = groups.get(p.zone.name) || [];
        return (
          <section className="panel import-panel" key={p.zone.id} aria-label={p.zone.name}>
            <div className="panel-head">
              <div>
                <h2>
                  {p.zone.name}{' '}
                  <span className={'pill ' + (p.zone.status === 'active' ? 'ok' : 'warn')}>
                    {p.zone.status === 'active' ? t.dlActive : t.dlPending}
                  </span>
                </h2>
                <p className="muted tiny">{accounts.find((a) => a.id === p.account)?.name}</p>
              </div>
              <div className="action-row">
                <button className="secondary small" onClick={() => onRecords(p.zone.id)}>
                  {t.dnRecords}
                </button>
                <button className="primary small" onClick={() => onPublish(p.zone.id)}>
                  {t.pbTab}
                </button>
              </div>
            </div>
            <ul className="compose-changes import-list">
              {list.map(row)}
              {!list.length && <li className="muted">{sites ? t.dlEmpty : t.loading}</li>}
            </ul>
          </section>
        );
      })}
      {(groups.get('') || []).length > 0 && (
        <section className="panel import-panel" aria-label={t.dlLoose}>
          <div className="panel-head">
            <div>
              <h2>{t.dlLoose}</h2>
              <p className="muted tiny">{t.dlLooseHelp}</p>
            </div>
          </div>
          <ul className="compose-changes import-list">{groups.get('')!.map(row)}</ul>
        </section>
      )}
      {!places.length && sites?.length === 0 && <div className="empty">{t.dlNone}</div>}
      <p className="muted tiny">{t.dlMore}</p>
    </>
  );
}
