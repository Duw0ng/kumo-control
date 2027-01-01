import { useCallback, useEffect, useState, type FormEvent } from 'react';
import type { Asset, Server } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { daysLeft, monthly } from './assets';
import { useDialogFocus } from './useDialogFocus';
import { copy, type Language } from './i18n';

const blank: Asset = {
  id: '',
  kind: 'domain',
  name: '',
  provider: '',
  cost: 0,
  currency: 'USD',
  months: 12,
  renewsOn: '',
  auto: false,
  notice: 30,
  serverId: '',
  url: '',
  note: '',
  checkedAt: null,
};

export default function AssetsPage({ servers, lang }: { servers: Server[]; lang: Language }) {
  const t = copy[lang];
  const [list, setList] = useState<Asset[] | null>(null);
  const [certificates, setCertificates] = useState<{ url: string; expires: string }[]>([]);
  const [hints, setHints] = useState<Asset[]>([]);
  const [draft, setDraft] = useState<Asset | null>(null);
  const [remove, setRemove] = useState<Asset | null>(null);
  const [error, setError] = useState('');
  const [failure, setFailure] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState('');
  useDialogFocus(draft ? 'draft' : remove ? 'remove' : '');
  const load = useCallback(() => {
    api
      .assetHints()
      .then(setHints)
      .catch(() => setHints([]));
    return api
      .assets()
      .then((r) => {
        setList(r.assets);
        setCertificates(r.certificates);
      })
      .catch((e) => setError(formatApiError(e, lang)));
  }, [lang]);
  useEffect(() => {
    void load();
  }, [load]);
  const kinds = { domain: t.asDomain, server: t.asServer, other: t.asOther };
  const date = (s: string) =>
    new Date(s.slice(0, 10) + 'T12:00:00').toLocaleDateString(lang === 'es' ? 'es-419' : 'en-GB');
  const left = (s: string, notice: number, auto = false) => {
    const n = daysLeft(s);
    if (n === null) return <span className="pill neutral">{t.asUnknown}</span>;
    const text = n < 0 ? t.asPast + ' ' + -n + ' d' : n === 0 ? t.asToday : n + ' ' + t.asDays;
    return (
      <span className={'pill ' + (auto ? 'neutral' : n <= notice ? 'job-warning' : 'green')}>
        {text}
      </span>
    );
  };
  const act = async (id: string, work: () => Promise<unknown>) => {
    setBusy(id);
    setError('');
    setNote('');
    try {
      await work();
      await load();
      setNote(t.rsDone);
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy('');
    }
  };
  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!draft) return;
    setBusy('draft');
    setFailure('');
    try {
      const saved = await api.saveAsset(draft);
      setDraft(null);
      // Its registry usually knows the date better than anybody.
      if (saved.kind === 'domain' && !saved.renewsOn)
        await api.checkAsset(saved.id).catch(() => {});
      await load();
    } catch (e) {
      setFailure(formatApiError(e, lang));
    } finally {
      setBusy('');
    }
  };
  const total = monthly(list || []);
  const money = (n: number, currency: string) =>
    n.toLocaleString(lang === 'es' ? 'es-419' : 'en', { maximumFractionDigits: 2 }) +
    ' ' +
    currency;
  const open = (a: Asset) => {
    setFailure('');
    setNote('');
    setDraft({ ...blank, ...a, currency: a.currency || blank.currency });
  };
  const set = (change: Partial<Asset>) => setDraft((d) => d && { ...d, ...change });
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.assets}</h1>
          <p>{t.asSub}</p>
        </div>
        <button className="primary" onClick={() => open(blank)}>
          ＋ {t.asNew}
        </button>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {note && (
        <div className="success" role="status">
          {note}
        </div>
      )}
      {!list && !error && <div className="empty">{t.loading}</div>}
      {hints.length > 0 && (
        <section className="panel" aria-label={t.asHints}>
          <div className="panel-head">
            <div>
              <h2>{t.asHints}</h2>
              <p className="muted tiny">{t.asHintsHelp}</p>
            </div>
          </div>
          <div className="action-row account-form">
            {hints.map((h) => (
              <button key={h.kind + h.name} className="secondary small" onClick={() => open(h)}>
                ＋ {h.name} <span className="muted">({kinds[h.kind]})</span>
              </button>
            ))}
          </div>
        </section>
      )}
      {list && (
        <section className="panel table-scroll" aria-label={t.assets}>
          {total.length > 0 && (
            <p className="inventory-note">
              {t.asTotal}{' '}
              {total.map(([c, n]) => (
                <b key={c}>
                  {money(n, c)} {t.asMonth} ({money(n * 12, c)} {t.asYear}){' '}
                </b>
              ))}
            </p>
          )}
          <table>
            <thead>
              <tr>
                <th>{t.name}</th>
                <th>{t.asWhen}</th>
                <th>{t.asCost}</th>
                <th>{t.rsActions}</th>
              </tr>
            </thead>
            <tbody>
              {list.map((a) => (
                <tr key={a.id}>
                  <td>
                    <strong>{a.name}</strong>
                    <br />
                    <small className="muted">
                      {[kinds[a.kind], a.provider, servers.find((s) => s.id === a.serverId)?.name]
                        .filter((x, i, all) => x && x !== a.name && all.indexOf(x) === i)
                        .join(' · ')}
                    </small>
                    {a.note && (
                      <>
                        <br />
                        <small>{a.note}</small>
                      </>
                    )}
                  </td>
                  <td>
                    {left(a.renewsOn, a.notice, a.auto)} {a.renewsOn && date(a.renewsOn)}
                    <br />
                    <small className="muted">
                      {[a.auto && t.asAutoShort, a.checkedAt && t.asRegistry]
                        .filter(Boolean)
                        .join(' · ')}
                    </small>
                  </td>
                  <td>
                    {a.cost > 0 ? money(a.cost, a.currency) : '—'}
                    {a.cost > 0 && a.months > 0 && (
                      <small className="muted">
                        {' '}
                        /{' '}
                        {a.months === 1
                          ? t.asMonth
                          : a.months === 12
                            ? t.asYear
                            : a.months + ' ' + t.asMonths}
                      </small>
                    )}
                  </td>
                  <td>
                    <span className="action-row">
                      {a.months > 0 && a.renewsOn && (
                        <button
                          className="small"
                          disabled={!!busy}
                          title={t.asRenewedHelp}
                          onClick={() => act(a.id, () => api.renewAsset(a.id))}
                        >
                          {t.asRenewed}
                        </button>
                      )}
                      {a.kind === 'domain' && (
                        <button
                          className="small"
                          disabled={!!busy}
                          onClick={() => act(a.id, () => api.checkAsset(a.id))}
                        >
                          {busy === a.id ? t.loading : t.asCheck}
                        </button>
                      )}
                      {a.url && (
                        <a className="small" href={a.url} target="_blank" rel="noreferrer">
                          {t.asSite} ↗
                        </a>
                      )}
                      <button className="small" onClick={() => open(a)}>
                        {t.asEdit}
                      </button>
                      <button className="small" onClick={() => setRemove(a)}>
                        {t.rsRemove}
                      </button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!list.length && <div className="empty">{t.asNone}</div>}
        </section>
      )}
      <section className="panel table-scroll" aria-label={t.asCertificates}>
        <div className="panel-head">
          <div>
            <h2>{t.asCertificates}</h2>
            <p className="muted tiny">{t.asCertificatesHelp}</p>
          </div>
        </div>
        <table>
          <tbody>
            {certificates.map((c) => (
              <tr key={c.url}>
                <td>{c.url}</td>
                <td>
                  {left(c.expires, 14)} {date(c.expires)}
                </td>
              </tr>
            ))}
            {!certificates.length && (
              <tr>
                <td className="muted">{t.asNoCertificates}</td>
              </tr>
            )}
          </tbody>
        </table>
      </section>
      {remove && (
        <div className="overlay">
          <section
            className="modal narrow"
            role="dialog"
            aria-modal="true"
            aria-labelledby="asset-remove"
          >
            <h2 id="asset-remove">{t.rsRemove}</h2>
            <p className="confirm-target">{remove.name}</p>
            <p className="muted">{t.asRemoveHelp}</p>
            <div className="modal-footer">
              <button className="secondary" onClick={() => setRemove(null)}>
                {t.cancel}
              </button>
              <button
                className="primary"
                onClick={() => {
                  const a = remove;
                  setRemove(null);
                  void act(a.id, () => api.deleteAsset(a.id));
                }}
              >
                {t.rsRemove}
              </button>
            </div>
          </section>
        </div>
      )}
      {draft && (
        <div className="overlay">
          <section className="modal" role="dialog" aria-modal="true" aria-labelledby="asset-title">
            <h2 id="asset-title">{draft.id ? t.asEdit + ' ' + draft.name : t.asNew}</h2>
            <form onSubmit={save}>
              <div className="form-grid">
                <label>
                  {t.asKind}
                  <select
                    value={draft.kind}
                    onChange={(e) => {
                      const kind = e.target.value as Asset['kind'];
                      set({
                        kind,
                        months: kind === 'server' ? 1 : 12,
                        notice: kind === 'server' ? 7 : 30,
                      });
                    }}
                  >
                    {(['domain', 'server', 'other'] as const).map((k) => (
                      <option key={k} value={k}>
                        {kinds[k]}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  {t.name}
                  <input
                    required
                    autoFocus
                    maxLength={253}
                    placeholder={draft.kind === 'domain' ? 'ejemplo.com' : ''}
                    value={draft.name}
                    onChange={(e) => set({ name: e.target.value })}
                  />
                </label>
                <label>
                  {t.asProvider}
                  <input
                    maxLength={100}
                    value={draft.provider}
                    onChange={(e) => set({ provider: e.target.value })}
                  />
                </label>
                <label>
                  {t.asWhen}
                  <input
                    type="date"
                    value={draft.renewsOn}
                    onChange={(e) => set({ renewsOn: e.target.value })}
                  />
                  {draft.kind === 'domain' && <small className="muted">{t.asDateHelp}</small>}
                </label>
                <label>
                  {t.asCost}
                  <input
                    type="number"
                    min={0}
                    step="0.01"
                    value={draft.cost}
                    onChange={(e) => set({ cost: Number(e.target.value) })}
                  />
                </label>
                <label>
                  {t.asCurrency}
                  <input
                    pattern="[A-Za-z]{3}"
                    maxLength={3}
                    value={draft.currency}
                    onChange={(e) => set({ currency: e.target.value.toUpperCase() })}
                  />
                </label>
                <label>
                  {t.asEvery}
                  <select
                    value={draft.months}
                    onChange={(e) => set({ months: Number(e.target.value) })}
                  >
                    {[...new Set([0, 1, 3, 6, 12, 24, 36, draft.months])]
                      .sort((a, b) => a - b)
                      .map((m) => (
                        <option key={m} value={m}>
                          {m === 0
                            ? t.asOnce
                            : m === 1
                              ? t.asMonth
                              : m === 12
                                ? t.asYear
                                : m + ' ' + t.asMonths}
                        </option>
                      ))}
                  </select>
                </label>
                <label>
                  {t.asNotice}
                  <input
                    type="number"
                    min={1}
                    max={180}
                    required
                    value={draft.notice}
                    onChange={(e) => set({ notice: Number(e.target.value) })}
                  />
                </label>
                <label>
                  {t.asUrl}
                  <input
                    type="url"
                    pattern="https://.*"
                    maxLength={500}
                    value={draft.url}
                    onChange={(e) => set({ url: e.target.value })}
                  />
                </label>
                {draft.kind === 'server' && (
                  <label>
                    {t.asLinked}
                    <select
                      value={draft.serverId}
                      onChange={(e) => set({ serverId: e.target.value })}
                    >
                      <option value="">—</option>
                      {servers.map((s) => (
                        <option key={s.id} value={s.id}>
                          {s.name}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              </div>
              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={draft.auto}
                  onChange={(e) => set({ auto: e.target.checked })}
                />
                <span>
                  {t.asAuto}
                  <br />
                  <small className="muted">{t.asAutoHelp}</small>
                </span>
              </label>
              <label>
                {t.asNote}
                <input
                  maxLength={1000}
                  value={draft.note}
                  onChange={(e) => set({ note: e.target.value })}
                />
              </label>
              {failure && (
                <div className="alert" role="alert">
                  {failure}
                </div>
              )}
              <div className="modal-footer">
                <button type="button" className="secondary" onClick={() => setDraft(null)}>
                  {t.cancel}
                </button>
                <button className="primary" disabled={busy === 'draft'}>
                  {busy === 'draft' ? t.loading : t.usSave}
                </button>
              </div>
            </form>
          </section>
        </div>
      )}
    </>
  );
}
