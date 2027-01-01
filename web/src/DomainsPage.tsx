import { useCallback, useEffect, useState, type ReactNode } from 'react';
import type { Server } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { DomainList } from './DomainList';
import { PublishPanel } from './PublishPanel';
import { recordTypes, shortName, type DnsRecord, type DnsZone } from './domains';
import { copy, type Language } from './i18n';

export type Place = { account: string; zone: DnsZone };
type Draft = Omit<DnsRecord, 'canProxy' | 'editable'>;
type Ask =
  | { kind: 'connect' }
  | { kind: 'disconnect'; account: string; name: string }
  | { kind: 'edit'; old: DnsRecord | null; draft: Draft }
  | { kind: 'delete'; record: DnsRecord };
const fresh: Draft = {
  id: '',
  type: 'A',
  name: '',
  content: '',
  ttl: 1,
  priority: 10,
  proxied: false,
  comment: '',
  revision: '',
};

export function DomainsPage({
  servers,
  selected,
  onSelect,
  onEnable,
  onRun,
  round,
  demo,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  onEnable: (s: Server) => void;
  onRun: (server: string, project: string) => void;
  round: number;
  demo: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const [tab, setTab] = useState<'all' | 'publish' | 'dns'>('all');
  const [accounts, setAccounts] = useState<{ id: string; name: string }[]>([]);
  const [places, setPlaces] = useState<Place[]>([]);
  const [chosen, setChosen] = useState('');
  const [book, setBook] = useState<Record<string, DnsRecord[]>>({}); // by domain
  const [search, setSearch] = useState('');
  const [ask, setAsk] = useState<Ask | null>(null);
  const [error, setError] = useState('');
  const place = places.find((p) => p.zone.id === chosen);
  const records = book[chosen] || null;

  const load = useCallback(async () => {
    if (demo) return;
    try {
      const list = await api.dnsAccounts();
      setAccounts(list);
      const found: Place[] = [];
      let failure = '';
      for (const a of list)
        try {
          for (const zone of await api.dnsZones(a.id))
            if (!found.some((p) => p.zone.id === zone.id)) found.push({ account: a.id, zone });
        } catch (e) {
          failure = a.name + ': ' + formatApiError(e, lang);
        }
      found.sort((a, b) => a.zone.name.localeCompare(b.zone.name));
      setPlaces(found);
      setError(failure);
      setChosen((c) => (found.some((p) => p.zone.id === c) ? c : found[0]?.zone.id || ''));
    } catch (e) {
      setError(formatApiError(e, lang));
    }
  }, [demo, lang]);
  useEffect(() => void load(), [load]);

  const loadZone = useCallback(
    async (id: string) => {
      const p = places.find((x) => x.zone.id === id);
      if (!p) return;
      try {
        const list = await api.dnsRecords(p.account, id);
        setBook((b) => ({ ...b, [id]: list }));
        setError('');
      } catch (e) {
        setBook(({ [id]: _, ...rest }) => rest);
        setError(p.zone.name + ': ' + formatApiError(e, lang));
      }
    },
    [places, lang],
  );
  const loadRecords = useCallback(() => loadZone(chosen), [loadZone, chosen]);
  useEffect(() => void loadRecords(), [loadRecords]);

  // Runs a change and returns the message to show inside the dialog.
  const attempt = async (work: () => Promise<unknown>, after: () => Promise<void>) => {
    try {
      await work();
    } catch (e) {
      return formatApiError(e, lang);
    }
    setAsk(null);
    await after();
    return '';
  };
  const download = async () => {
    if (!place) return;
    try {
      const { text } = await api.dnsExport(place.account, place.zone.id);
      const link = document.createElement('a');
      link.href = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
      link.download = place.zone.name + '_' + new Date().toISOString().slice(0, 10) + '.txt';
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 60000);
    } catch (e) {
      setError(formatApiError(e, lang));
    }
  };
  const examples: Record<string, [string, string]> = {
    A: [t.dnIPv4, '203.0.113.10'],
    AAAA: [t.dnIPv6, '2001:db8::10'],
    CNAME: [t.dnTargetName, 'example.com'],
    MX: [t.dnMail, 'mail.example.com'],
    TXT: [t.dnText, 'v=spf1 -all'],
    SRV: [t.dnSrv, '5 25565 mc.example.com'],
    CAA: [t.dnCaa, '0 issue "letsencrypt.org"'],
    NS: [t.dnNs, 'ns1.example.com'],
  };
  const delicate = (r: { type: string; name: string }): ReactNode =>
    ['MX', 'NS', 'CAA'].includes(r.type) ||
    (r.type === 'TXT' && /^(@|_|[^.]*\._)|_domainkey|_dmarc/.test(r.name)) ? (
      <p className="warning-box">⚠ {t.dnDelicate}</p>
    ) : null;
  const shown = records?.filter((r) =>
    (r.type + ' ' + r.name + ' ' + r.content + ' ' + r.comment)
      .toLowerCase()
      .includes(search.toLowerCase()),
  );
  const edit = ask?.kind === 'edit' ? ask : null;
  const set = (part: Partial<Draft>) =>
    edit && setAsk({ ...edit, draft: { ...edit.draft, ...part } });
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.domains}</h1>
          <p>{t.dnSub}</p>
        </div>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {demo ? (
        <div className="empty">{t.notInDemo}</div>
      ) : (
        <>
          <div className="tabs" role="group" aria-label={t.domains}>
            <button
              className={'small ' + (tab === 'all' ? 'active' : '')}
              aria-pressed={tab === 'all'}
              onClick={() => setTab('all')}
            >
              {t.dlTab}
            </button>
            <button
              className={'small ' + (tab === 'publish' ? 'active' : '')}
              aria-pressed={tab === 'publish'}
              onClick={() => setTab('publish')}
            >
              {t.pbTab}
            </button>
            <button
              className={'small ' + (tab === 'dns' ? 'active' : '')}
              aria-pressed={tab === 'dns'}
              onClick={() => setTab('dns')}
            >
              {t.dnTab}
            </button>
          </div>
          {tab === 'all' ? (
            <DomainList
              servers={servers}
              places={places}
              accounts={accounts}
              onPublish={(id) => {
                setChosen(id);
                setTab('publish');
              }}
              onRecords={(id) => {
                setChosen(id);
                setTab('dns');
              }}
              onConnect={() => setAsk({ kind: 'connect' })}
              lang={lang}
            />
          ) : tab === 'publish' ? (
            <PublishPanel
              servers={servers}
              selected={selected}
              onSelect={onSelect}
              onEnable={onEnable}
              onRun={onRun}
              round={round}
              places={places}
              zone={chosen}
              onZone={setChosen}
              book={book}
              onRecords={loadZone}
              onConnect={() => setAsk({ kind: 'connect' })}
              lang={lang}
            />
          ) : (
            <>
              <section className="panel import-panel" aria-label={t.dnAccounts}>
                <div className="panel-head">
                  <div>
                    <h2>{t.dnAccounts}</h2>
                    <p className="muted tiny">{t.dnAccountsHelp}</p>
                  </div>
                  <button className="primary small" onClick={() => setAsk({ kind: 'connect' })}>
                    {t.dnConnect}
                  </button>
                </div>
                <ul className="compose-changes import-list">
                  {accounts.map((a) => (
                    <li key={a.id}>
                      <strong>{a.name}</strong>
                      <span className="muted tiny">
                        {places
                          .filter((p) => p.account === a.id)
                          .map((p) => p.zone.name)
                          .join(', ')}
                      </span>
                      <button
                        className="secondary small"
                        onClick={() => setAsk({ kind: 'disconnect', account: a.id, name: a.name })}
                      >
                        {t.dnDisconnect}
                      </button>
                    </li>
                  ))}
                  {!accounts.length && <li className="muted">{t.dnNoAccounts}</li>}
                </ul>
              </section>
              {places.length > 0 && (
                <section className="panel import-panel" aria-label={t.dnRecords}>
                  <div className="panel-head">
                    <h2>
                      {t.dnRecords} <span className="count">{records?.length ?? '…'}</span>
                    </h2>
                    <div className="action-row">
                      <button className="secondary small" onClick={() => void loadRecords()}>
                        ↻ {t.refresh}
                      </button>
                      <button className="secondary small" onClick={download}>
                        {t.dnExport}
                      </button>
                      <button
                        className="primary small"
                        onClick={() => setAsk({ kind: 'edit', old: null, draft: fresh })}
                      >
                        + {t.dnAdd}
                      </button>
                    </div>
                  </div>
                  <div className="form-grid page-filter">
                    <label>
                      {t.dnZone}
                      <select value={chosen} onChange={(e) => setChosen(e.target.value)}>
                        {places.map((p) => (
                          <option key={p.zone.id} value={p.zone.id}>
                            {p.zone.name}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label>
                      {t.dnSearch}
                      <input
                        type="search"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                      />
                    </label>
                  </div>
                  {place && place.zone.status !== 'active' && (
                    <p className="warning-box">⚠ {t.dnPending}</p>
                  )}
                  <div className="table-scroll">
                    <table className="dns-table">
                      <thead>
                        <tr>
                          <th>{t.dnType}</th>
                          <th>{t.name}</th>
                          <th>{t.dnContent}</th>
                          <th>{t.dnProxy}</th>
                          <th>
                            <span className="sr-only">{t.dnActions}</span>
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {shown?.map((r) => (
                          <tr key={r.id}>
                            <td>
                              <span className="pill neutral">{r.type}</span>
                            </td>
                            <td className="mono">{place && shortName(r.name, place.zone.name)}</td>
                            <td className="mono dns-content">
                              {['MX', 'SRV'].includes(r.type) && r.priority + ' '}
                              {r.content}
                              {r.comment && <small className="muted">{r.comment}</small>}
                            </td>
                            <td>{r.proxied ? '☁ ' + t.dnYes : '—'}</td>
                            <td>
                              {r.editable && (
                                <div className="action-row">
                                  <button
                                    className="secondary small"
                                    aria-label={t.dnEdit + ' ' + r.type + ' ' + r.name}
                                    onClick={() =>
                                      setAsk({
                                        kind: 'edit',
                                        old: r,
                                        draft: {
                                          ...r,
                                          name: shortName(r.name, place?.zone.name || ''),
                                        },
                                      })
                                    }
                                  >
                                    {t.dnEdit}
                                  </button>
                                  <button
                                    className="danger-outline small"
                                    aria-label={t.dnDelete + ' ' + r.type + ' ' + r.name}
                                    onClick={() => setAsk({ kind: 'delete', record: r })}
                                  >
                                    {t.dnDelete}
                                  </button>
                                </div>
                              )}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                    {shown && !shown.length && <p className="muted">{t.dnNoRecords}</p>}
                    {!records && !error && <p className="muted">{t.loading}</p>}
                  </div>
                </section>
              )}
            </>
          )}
        </>
      )}
      {ask?.kind === 'connect' && (
        <AskDialog
          title={t.dnConnect}
          action={t.dnConnectAction}
          lang={lang}
          fields={[
            { name: 'token', label: t.dnToken, type: 'password', minLength: 20 },
            {
              name: 'password',
              label: t.password,
              type: 'password',
              complete: 'current-password',
            },
          ]}
          run={(v) => attempt(() => api.addDns(v.token || '', v.password || ''), load)}
          onClose={() => setAsk(null)}
        >
          <ol className="steps-list">
            <li>
              {t.dnStep1}{' '}
              <a
                href="https://dash.cloudflare.com/profile/api-tokens"
                target="_blank"
                rel="noreferrer"
              >
                {t.dnStep1Link}
              </a>
            </li>
            <li>{t.dnStep2}</li>
            <li>{t.dnStep3}</li>
            <li>{t.dnStep4}</li>
          </ol>
          <p className="muted tiny">{t.dnTokenHelp}</p>
        </AskDialog>
      )}
      {ask?.kind === 'disconnect' && (
        <AskDialog
          title={t.dnDisconnect}
          action={t.dnDisconnect}
          lang={lang}
          run={() => attempt(() => api.removeDns(ask.account), load)}
          onClose={() => setAsk(null)}
        >
          <p>
            <b>{ask.name}</b>
          </p>
          <p>{t.dnDisconnectHelp}</p>
        </AskDialog>
      )}
      {edit && place && (
        <AskDialog
          title={edit.old ? t.dnEdit + ' ' + edit.old.type : t.dnAdd}
          action={edit.old ? t.dnSave : t.dnAdd}
          lang={lang}
          run={() =>
            attempt(
              () =>
                edit.old
                  ? api.updateRecord(place.account, place.zone.id, edit.draft)
                  : api.createRecord(place.account, place.zone.id, edit.draft),
              loadRecords,
            )
          }
          onClose={() => setAsk(null)}
        >
          {!edit.old && (
            <label>
              {t.dnType}
              <select value={edit.draft.type} onChange={(e) => set({ type: e.target.value })}>
                {recordTypes.map((x) => (
                  <option key={x}>{x}</option>
                ))}
              </select>
            </label>
          )}
          <label>
            {t.name}
            <input
              autoComplete="off"
              spellCheck={false}
              placeholder="@"
              value={edit.draft.name}
              onChange={(e) => set({ name: e.target.value })}
            />
            <small className="muted">
              {t.dnNameHelp} {place.zone.name}
            </small>
          </label>
          <label>
            {examples[edit.draft.type]?.[0]}
            <input
              required
              autoComplete="off"
              spellCheck={false}
              placeholder={examples[edit.draft.type]?.[1]}
              value={edit.draft.content}
              onChange={(e) => set({ content: e.target.value })}
            />
          </label>
          {['MX', 'SRV'].includes(edit.draft.type) && (
            <label>
              {t.dnPriority}
              <input
                type="number"
                min={0}
                max={65535}
                value={edit.draft.priority}
                onChange={(e) => set({ priority: Number(e.target.value) })}
              />
            </label>
          )}
          <label>
            {t.dnTtl}
            <select value={edit.draft.ttl} onChange={(e) => set({ ttl: Number(e.target.value) })}>
              {[...new Set([1, 60, 300, 3600, 86400, edit.draft.ttl])].map((n) => (
                <option key={n} value={n}>
                  {n === 1 ? t.dnAutomatic : n + ' s'}
                </option>
              ))}
            </select>
          </label>
          <label>
            {t.dnComment}
            <input
              maxLength={100}
              value={edit.draft.comment}
              onChange={(e) => set({ comment: e.target.value })}
            />
          </label>
          {['A', 'AAAA', 'CNAME'].includes(edit.draft.type) && (
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={edit.draft.proxied}
                onChange={(e) => set({ proxied: e.target.checked })}
              />
              <span>{t.dnProxyHelp}</span>
            </label>
          )}
          {edit.old && (
            <p className="muted tiny">
              {t.dnBefore} <span className="mono">{edit.old.content}</span>
            </p>
          )}
          {delicate(edit.draft)}
        </AskDialog>
      )}
      {ask?.kind === 'delete' && place && (
        <AskDialog
          title={t.dnDelete}
          action={t.dnDelete}
          lang={lang}
          run={() =>
            attempt(() => api.deleteRecord(place.account, place.zone.id, ask.record), loadRecords)
          }
          onClose={() => setAsk(null)}
        >
          <p className="mono">
            {ask.record.type} {ask.record.name} → {ask.record.content}
          </p>
          <p>{t.dnDeleteHelp}</p>
          {delicate({ type: ask.record.type, name: shortName(ask.record.name, place.zone.name) })}
        </AskDialog>
      )}
    </>
  );
}
